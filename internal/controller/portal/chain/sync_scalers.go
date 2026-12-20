/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package chain

import (
	"context"
	"errors"
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
	scalerctrl "github.com/golgoth31/sreportal/internal/controller/scaler"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	"github.com/golgoth31/sreportal/internal/log"
	"github.com/golgoth31/sreportal/internal/metrics"
	"github.com/golgoth31/sreportal/internal/reconciler"
	"github.com/golgoth31/sreportal/internal/remoteclient"
)

// Condition reported by SyncScalersHandler on the Portal status.
const (
	conditionTypeScalersSynced = "ScalersSynced"

	reasonScalersSynced     = "ScalersSynced"
	reasonScalersSyncFailed = "ScalersSyncFailed"
	reasonScalersPartial    = "ScalersPartiallySynced"
	reasonRemoteUnsupported = "RemoteUnsupported"
	reasonRemoteUnreachable = "RemoteUnreachable"
	reasonCRDsNotInstalled  = "CRDsNotInstalled"
	reasonRemoteSyncFailed  = "RemoteScalersSyncFailed"

	msgCRDsNotInstalled = "kubecloudscaler CRDs are not installed"
	msgRemoteNoClient   = "no remote client available for the remote portal"
)

var scalerKinds = []string{scalerctrl.KindK8s, scalerctrl.KindGcp, scalerctrl.KindFlow}

// errCRDsNotInstalled marks a refill where no kubecloudscaler kind is served.
var errCRDsNotInstalled = errors.New(msgCRDsNotInstalled)

// SyncScalersHandler keeps a portal's scaler bucket in step with the portal.
// It runs on every Portal reconcile, just before UpdateStatusHandler:
//   - cloudScaler disabled: it purges the bucket;
//   - local portal: it replaces the bucket from the full list of local
//     kubecloudscaler objects annotated for the portal;
//   - remote portal: it replaces the bucket from the remote ListScalers.
//
// It records the outcome as the bucket's sync state and as the
// ScalersSynced condition. A failure never stops the chain.
type SyncScalersHandler struct {
	client client.Client
	now    func() time.Time
}

// NewSyncScalersHandler creates a new SyncScalersHandler.
func NewSyncScalersHandler(c client.Client) *SyncScalersHandler {
	return &SyncScalersHandler{client: c, now: time.Now}
}

// syncOutcome is the result of one sync, applied to the store and status.
type syncOutcome struct {
	err     error
	reason  string
	message string
	// replaced is true when the bucket now holds the data of the portal's
	// current mode (local or remote), also when it was purged.
	replaced bool
	// refreshed is true when the bucket was refilled, also when err reports
	// objects left out of it.
	refreshed bool
	// syncedAt, when set, is the LastSynced to record for a refresh,
	// instead of now: a remote mirror is only as fresh as the remote list.
	syncedAt *time.Time
	// benign marks an err that is a normal state, not a failure: the
	// condition stays True and no requeue is asked. The error is still
	// recorded in the sync state, for the Scalers page.
	benign bool
}

// requeueReasons are the failures retried after DefaultRemoteSyncInterval.
// CRDsNotInstalled is not among them: the scaler CRD watcher triggers a
// Portal reconcile when kubecloudscaler gets installed.
var requeueReasons = map[string]bool{
	reasonScalersSyncFailed: true,
	reasonScalersPartial:    true,
}

// Handle implements reconciler.Handler.
func (h *SyncScalersHandler) Handle(ctx context.Context, rc *reconciler.ReconcileContext[*sreportalv1alpha1.Portal, ChainData]) error {
	writer := rc.Data.ScalerWriter
	if writer == nil {
		return nil
	}

	portal := rc.Resource
	logger := log.FromContext(ctx).WithName("sync-scalers")
	if !ownsScalerBucket(rc) {
		// Scaler buckets are keyed by portal name, for the portals of the
		// portal namespace only: a same-name Portal elsewhere must not
		// purge or overwrite them.
		logger.V(1).Info("portal outside the portal namespace; scaler list not synced",
			"portal", portal.Name, "namespace", portal.Namespace)
		return nil
	}

	if !portal.Spec.Features.IsCloudScalerEnabled() {
		if err := writer.DeletePortal(ctx, portal.Name); err != nil {
			return fmt.Errorf("delete scaler projection for portal %s: %w", portal.Name, err)
		}
		logger.V(1).Info("purged scaler projection", "portal", portal.Name)
		return h.removeCondition(ctx, portal)
	}

	prev, err := h.previousState(ctx, writer, portal.Name)
	if err != nil {
		return err
	}
	var out syncOutcome
	if portal.Spec.Remote != nil {
		out = h.syncRemote(ctx, rc, writer, prev)
	} else {
		out = h.refillLocal(ctx, portal, writer, prev)
	}
	return h.record(ctx, rc, writer, out)
}

// ownsScalerBucket reports whether the portal's scaler bucket is synced by
// this portal: it is when the chain has no ScalerNamespace set, or the
// portal lives in it.
func ownsScalerBucket(rc *reconciler.ReconcileContext[*sreportalv1alpha1.Portal, ChainData]) bool {
	ns := rc.Data.ScalerNamespace
	return ns == "" || rc.Resource.Namespace == ns
}

// recordScalerRemoteFailure records, for a remote portal whose remote could
// not be reached, that its scaler list was not refreshed. The handlers that
// stop the chain on such a failure call it, since SyncScalersHandler then
// never runs. A bucket still holding local cards, from before the portal
// became remote, is purged so they are not shown as the remote's data.
func recordScalerRemoteFailure(ctx context.Context, c client.Client, rc *reconciler.ReconcileContext[*sreportalv1alpha1.Portal, ChainData], cause error) error {
	writer := rc.Data.ScalerWriter
	portal := rc.Resource
	if writer == nil || portal.Spec.Remote == nil || !portal.Spec.Features.IsCloudScalerEnabled() || !ownsScalerBucket(rc) {
		return nil
	}
	h := NewSyncScalersHandler(c)
	prev, err := h.previousState(ctx, writer, portal.Name)
	if err != nil {
		return err
	}
	out := syncOutcome{
		err:     cause,
		reason:  reasonRemoteUnreachable,
		message: "Remote portal unreachable, scaler list not refreshed: " + cause.Error(),
	}
	if err := purgeLocalCards(ctx, writer, portal.Name, prev, &out); err != nil {
		return err
	}
	return h.record(ctx, rc, writer, out)
}

// purgeLocalCards empties, for a remote portal whose list could not be
// refreshed, a bucket still holding local cards from before the portal
// became remote, so they are not shown as the remote's data.
func purgeLocalCards(ctx context.Context, writer domainscaler.Writer, portal string, prev domainscaler.SyncState, out *syncOutcome) error {
	if prev.Remote {
		return nil
	}
	if err := writer.ReplaceRemote(ctx, portal, nil); err != nil {
		return fmt.Errorf("purge local scaler list of remote portal %s: %w", portal, err)
	}
	out.replaced = true
	return nil
}

// record stores the sync state, sets the ScalersSynced condition, and asks
// for a requeue after a failure.
func (h *SyncScalersHandler) record(ctx context.Context, rc *reconciler.ReconcileContext[*sreportalv1alpha1.Portal, ChainData], writer domainscaler.Writer, out syncOutcome) error {
	portal := rc.Resource
	prev, err := h.previousState(ctx, writer, portal.Name)
	if err != nil {
		return err
	}
	cond := metav1.Condition{Type: conditionTypeScalersSynced, LastTransitionTime: metav1.Now()}
	state := prev
	syncedAt := h.now()
	if out.syncedAt != nil {
		syncedAt = *out.syncedAt
	}
	switch {
	case out.err == nil:
		state = domainscaler.SyncState{LastSynced: syncedAt, Remote: prev.Remote}
		cond.Status = metav1.ConditionTrue
		cond.Reason = reasonScalersSynced
		cond.Message = "Scaler list synced"
	case out.benign:
		state.Error = out.err.Error()
		if out.refreshed {
			state.LastSynced = syncedAt
		}
		cond.Status = metav1.ConditionTrue
		cond.Reason = out.reason
		cond.Message = out.message
	default:
		state.Error = out.err.Error()
		if out.refreshed {
			state.LastSynced = syncedAt
		}
		cond.Status = metav1.ConditionFalse
		cond.Reason = out.reason
		cond.Message = out.message
		if requeueReasons[out.reason] {
			rc.Data.RequestRequeue(DefaultRemoteSyncInterval)
		}
	}
	if out.replaced {
		state.Remote = portal.Spec.Remote != nil
	}
	if err := writer.RecordSync(ctx, portal.Name, state); err != nil {
		return fmt.Errorf("record scaler sync for portal %s: %w", portal.Name, err)
	}
	return h.setCondition(ctx, portal, cond)
}

// previousState keeps LastSynced across failures when the writer can read.
func (h *SyncScalersHandler) previousState(ctx context.Context, writer domainscaler.Writer, portal string) (domainscaler.SyncState, error) {
	reader, ok := writer.(domainscaler.Reader)
	if !ok {
		return domainscaler.SyncState{}, nil
	}
	state, err := reader.SyncState(ctx, portal)
	if err != nil {
		return domainscaler.SyncState{}, fmt.Errorf("read scaler sync state for portal %s: %w", portal, err)
	}
	return state, nil
}

// setCondition patches the ScalersSynced condition right away when it
// changed. Later handlers patch with a base taken after this change, so they
// would not send it themselves.
func (h *SyncScalersHandler) setCondition(ctx context.Context, portal *sreportalv1alpha1.Portal, cond metav1.Condition) error {
	if cur := meta.FindStatusCondition(portal.Status.Conditions, cond.Type); cur != nil &&
		cur.Status == cond.Status && cur.Reason == cond.Reason && cur.Message == cond.Message {
		return nil
	}
	base := portal.DeepCopy()
	meta.SetStatusCondition(&portal.Status.Conditions, cond)
	if err := h.client.Status().Patch(ctx, portal, client.MergeFrom(base)); err != nil {
		return fmt.Errorf("patch Portal status: %w", err)
	}
	return nil
}

func (h *SyncScalersHandler) removeCondition(ctx context.Context, portal *sreportalv1alpha1.Portal) error {
	if meta.FindStatusCondition(portal.Status.Conditions, conditionTypeScalersSynced) == nil {
		return nil
	}
	base := portal.DeepCopy()
	meta.RemoveStatusCondition(&portal.Status.Conditions, conditionTypeScalersSynced)
	if err := h.client.Status().Patch(ctx, portal, client.MergeFrom(base)); err != nil {
		return fmt.Errorf("patch Portal status: %w", err)
	}
	return nil
}

func (h *SyncScalersHandler) syncRemote(ctx context.Context, rc *reconciler.ReconcileContext[*sreportalv1alpha1.Portal, ChainData], writer domainscaler.Writer, prev domainscaler.SyncState) syncOutcome {
	portal := rc.Resource
	remote := portal.Spec.Remote
	remoteLog := log.Default().WithName("portal").WithName("remote")

	unsupported := func(err error) syncOutcome {
		if purgeErr := writer.ReplaceRemote(ctx, portal.Name, nil); purgeErr != nil {
			return syncOutcome{err: purgeErr, reason: reasonScalersSyncFailed, message: "Failed to purge scaler list: " + purgeErr.Error()}
		}
		remoteLog.V(1).Info("remote portal does not serve scalers", "name", portal.Name, "url", remote.URL, "reason", err.Error())
		return syncOutcome{err: err, reason: reasonRemoteUnsupported, message: "Remote portal does not serve scalers: " + err.Error(), replaced: true}
	}

	if f := rc.Data.FetchResult; f != nil && f.RemoteFeatures != nil && !f.RemoteFeatures.CloudScaler {
		return unsupported(errors.New("remote portal does not serve scalers: cloudScaler is disabled or unknown there"))
	}

	// failed reports a failure that keeps the previous remote list. A
	// bucket still holding local cards is purged instead.
	failed := func(out syncOutcome) syncOutcome {
		if err := purgeLocalCards(ctx, writer, portal.Name, prev, &out); err != nil {
			log.FromContext(ctx).WithName("sync-scalers").Error(err, "failed to purge the local scaler list of a remote portal", "portal", portal.Name)
		}
		return out
	}

	if rc.Data.RemoteClient == nil {
		return failed(syncOutcome{err: errors.New(msgRemoteNoClient), reason: reasonScalersSyncFailed, message: msgRemoteNoClient})
	}

	fetched, err := rc.Data.RemoteClient.FetchScalers(ctx, remote.URL, remote.Portal)
	if err != nil {
		if errors.Is(err, remoteclient.ErrScalersUnsupported) {
			return unsupported(err)
		}
		metrics.PortalRemoteSyncErrorsTotal.WithLabelValues(portal.Name).Inc()
		remoteLog.Warn("failed to fetch scalers from remote portal; keeping the previous list",
			"name", portal.Name, "url", remote.URL, "remotePortal", remote.Portal, "error", err.Error())
		return failed(syncOutcome{err: err, reason: reasonScalersSyncFailed, message: "Failed to fetch scalers from remote portal: " + err.Error()})
	}
	if err := writer.ReplaceRemote(ctx, portal.Name, fetched.Views); err != nil {
		return failed(syncOutcome{err: err, reason: reasonScalersSyncFailed, message: "Failed to store remote scaler list: " + err.Error()})
	}
	// The mirror is only as fresh, and as complete, as the remote's list.
	// A remote that reports no refresh time and no error is taken as
	// fresh.
	syncedAt := fetched.LastSynced
	if syncedAt.IsZero() && fetched.SyncError == "" {
		syncedAt = h.now()
	}
	out := syncOutcome{replaced: true, refreshed: true, syncedAt: &syncedAt}
	if fetched.SyncError != "" {
		out.err = fmt.Errorf("remote portal: %s", fetched.SyncError)
		out.reason = reasonRemoteSyncFailed
		out.message = "Remote portal scaler list may be incomplete or stale: " + fetched.SyncError
	}
	return out
}

// refillLocal replaces the bucket with the local cards annotated for
// portal. prev is the bucket's sync state before this refill.
func (h *SyncScalersHandler) refillLocal(ctx context.Context, portal *sreportalv1alpha1.Portal, writer domainscaler.Writer, prev domainscaler.SyncState) syncOutcome {
	logger := log.FromContext(ctx).WithName("sync-scalers")
	// The mark is taken before listing, so the scaler writes made while
	// the list runs are replayed over it rather than undone.
	mark, err := writer.BeginRefill(ctx, portal.Name)
	if err != nil {
		return syncOutcome{err: err, reason: reasonScalersSyncFailed, message: "Failed to begin scaler refill: " + err.Error()}
	}
	ended := false
	defer func() {
		if !ended {
			if endErr := writer.EndRefill(ctx, portal.Name); endErr != nil {
				logger.Error(endErr, "failed to end scaler refill", "portal", portal.Name)
			}
		}
	}()
	replace := func(views []domainscaler.View) error {
		ended = true
		return writer.ReplacePortalSince(ctx, portal.Name, views, mark)
	}

	views, skipped, err := h.localViews(ctx, portal.Name)
	if errors.Is(err, errCRDsNotInstalled) {
		logger.V(1).Info("kubecloudscaler CRDs are not installed; scaler list left empty", "portal", portal.Name)
		if replErr := replace(nil); replErr != nil {
			return syncOutcome{err: replErr, reason: reasonScalersSyncFailed, message: "Failed to purge scaler list: " + replErr.Error()}
		}
		return syncOutcome{err: err, reason: reasonCRDsNotInstalled, message: msgCRDsNotInstalled, replaced: true, refreshed: true, benign: true}
	}
	if err != nil {
		out := syncOutcome{err: err, reason: reasonScalersSyncFailed, message: "Failed to list kubecloudscaler objects: " + err.Error()}
		if prev.Remote {
			// The bucket still mirrors the remote portal this portal was:
			// drop it rather than show it as local data.
			if replErr := replace(nil); replErr != nil {
				logger.Error(replErr, "failed to purge the remote scaler list of a local portal", "portal", portal.Name)
				return out
			}
			out.replaced = true
		}
		logger.Error(err, "failed to refill scaler list; keeping the previous list", "portal", portal.Name)
		return out
	}
	if err := replace(views); err != nil {
		return syncOutcome{err: err, reason: reasonScalersSyncFailed, message: "Failed to store scaler list: " + err.Error()}
	}
	if len(skipped) > 0 {
		joined := errors.Join(skipped...)
		return syncOutcome{
			err:       joined,
			reason:    reasonScalersPartial,
			message:   fmt.Sprintf("Skipped %d kubecloudscaler object(s) that could not be read: %s", len(skipped), joined.Error()),
			replaced:  true,
			refreshed: true,
		}
	}
	return syncOutcome{replaced: true, refreshed: true}
}

// localViews decodes every local kubecloudscaler card annotated for portal.
// Flow children join their Flow; a child whose Flow does not exist is a
// standalone card, as in the scaler reconciler. An object that cannot be
// decoded, or a Flow whose steps cannot be joined, is left out and reported
// in skipped, so one bad object does not block the refill of the others.
func (h *SyncScalersHandler) localViews(ctx context.Context, portal string) (views []domainscaler.View, skipped []error, err error) {
	logger := log.FromContext(ctx).WithName("sync-scalers")
	listed, err := h.listScalerObjects(ctx)
	if err != nil {
		return nil, nil, err
	}

	flows := make(map[string]bool, len(listed[scalerctrl.KindFlow]))
	for i := range listed[scalerctrl.KindFlow] {
		flows[listed[scalerctrl.KindFlow][i].GetName()] = true
	}

	now := h.now()
	views = make([]domainscaler.View, 0)
	childObjects := append(append([]unstructured.Unstructured{}, listed[scalerctrl.KindK8s]...), listed[scalerctrl.KindGcp]...)
	skip := func(err error) {
		logger.Warn("skipping kubecloudscaler object", "portal", portal, "error", err.Error())
		skipped = append(skipped, err)
	}
	for _, kind := range scalerKinds {
		for i := range listed[kind] {
			obj := &listed[kind][i]
			if parent, child := scalerctrl.FlowParentName(obj); child && flows[parent] {
				continue
			}
			if scalerctrl.PortalOf(obj) != portal {
				continue
			}
			view, err := scalerctrl.Decode(obj, now)
			if err != nil {
				skip(fmt.Errorf("decode %s %s: %w", obj.GetKind(), obj.GetName(), err))
				continue
			}
			view.Portal = portal
			if view.Kind == scalerctrl.KindFlow {
				children := scalerctrl.FlowChildren(childObjects, obj.GetName())
				if err := scalerctrl.JoinFlowSteps(children, &view, now); err != nil {
					skip(fmt.Errorf("join Flow %s steps: %w", obj.GetName(), err))
					continue
				}
			}
			views = append(views, view)
		}
	}
	return views, skipped, nil
}

// listScalerObjects lists every watched kind. A kind the cluster does not
// serve lists as empty; errCRDsNotInstalled is returned when none is served.
func (h *SyncScalersHandler) listScalerObjects(ctx context.Context) (map[string][]unstructured.Unstructured, error) {
	listed := make(map[string][]unstructured.Unstructured, len(scalerKinds))
	served := 0
	for _, kind := range scalerKinds {
		items, ok, err := h.listKind(ctx, kind)
		if err != nil {
			return nil, err
		}
		if ok {
			served++
		}
		listed[kind] = items
	}
	if served == 0 {
		return nil, errCRDsNotInstalled
	}
	return listed, nil
}

// listKind lists kind. ok is false when the cluster does not serve it.
func (h *SyncScalersHandler) listKind(ctx context.Context, kind string) (items []unstructured.Unstructured, ok bool, err error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{
		Group: scalerctrl.APIGroup, Version: scalerctrl.APIVersion, Kind: kind + "List",
	})
	if err := h.client.List(ctx, list); err != nil {
		if meta.IsNoMatchError(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("list %s: %w", kind, err)
	}
	return list.Items, true, nil
}
