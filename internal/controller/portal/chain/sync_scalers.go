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
	reasonRemoteUnsupported = "RemoteUnsupported"
	reasonCRDsNotInstalled  = "CRDsNotInstalled"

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
}

// Handle implements reconciler.Handler.
func (h *SyncScalersHandler) Handle(ctx context.Context, rc *reconciler.ReconcileContext[*sreportalv1alpha1.Portal, ChainData]) error {
	writer := rc.Data.ScalerWriter
	if writer == nil {
		return nil
	}

	portal := rc.Resource
	logger := log.FromContext(ctx).WithName("sync-scalers")

	if !portal.Spec.Features.IsCloudScalerEnabled() {
		if err := writer.DeletePortal(ctx, portal.Name); err != nil {
			return fmt.Errorf("delete scaler projection for portal %s: %w", portal.Name, err)
		}
		logger.V(1).Info("purged scaler projection", "portal", portal.Name)
		return h.removeCondition(ctx, portal)
	}

	var out syncOutcome
	if portal.Spec.Remote != nil {
		out = h.syncRemote(ctx, rc, writer)
	} else {
		out = h.refillLocal(ctx, portal, writer)
	}
	return h.record(ctx, rc, writer, out)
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
	if out.err == nil {
		state = domainscaler.SyncState{LastSynced: h.now()}
		cond.Status = metav1.ConditionTrue
		cond.Reason = reasonScalersSynced
		cond.Message = "Scaler list synced"
	} else {
		state.Error = out.err.Error()
		cond.Status = metav1.ConditionFalse
		cond.Reason = out.reason
		cond.Message = out.message
		if out.reason == reasonScalersSyncFailed {
			rc.Data.RequestRequeue(DefaultRemoteSyncInterval)
		}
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

func (h *SyncScalersHandler) syncRemote(ctx context.Context, rc *reconciler.ReconcileContext[*sreportalv1alpha1.Portal, ChainData], writer domainscaler.Writer) syncOutcome {
	portal := rc.Resource
	remote := portal.Spec.Remote
	remoteLog := log.Default().WithName("portal").WithName("remote")

	unsupported := func(err error) syncOutcome {
		if purgeErr := writer.ReplacePortal(ctx, portal.Name, nil); purgeErr != nil {
			return syncOutcome{err: purgeErr, reason: reasonScalersSyncFailed, message: "Failed to purge scaler list: " + purgeErr.Error()}
		}
		remoteLog.V(1).Info("remote portal does not serve scalers", "name", portal.Name, "url", remote.URL, "reason", err.Error())
		return syncOutcome{err: err, reason: reasonRemoteUnsupported, message: "Remote portal does not serve scalers: " + err.Error()}
	}

	if f := rc.Data.FetchResult; f != nil && f.RemoteFeatures != nil && !f.RemoteFeatures.CloudScaler {
		return unsupported(errors.New("remote portal does not serve scalers: cloudScaler is disabled or unknown there"))
	}

	if rc.Data.RemoteClient == nil {
		return syncOutcome{err: errors.New(msgRemoteNoClient), reason: reasonScalersSyncFailed, message: msgRemoteNoClient}
	}

	views, err := rc.Data.RemoteClient.FetchScalers(ctx, remote.URL, remote.Portal)
	if err != nil {
		if errors.Is(err, remoteclient.ErrScalersUnsupported) {
			return unsupported(err)
		}
		metrics.PortalRemoteSyncErrorsTotal.WithLabelValues(portal.Name).Inc()
		remoteLog.Warn("failed to fetch scalers from remote portal; keeping the previous list",
			"name", portal.Name, "url", remote.URL, "remotePortal", remote.Portal, "error", err.Error())
		return syncOutcome{err: err, reason: reasonScalersSyncFailed, message: "Failed to fetch scalers from remote portal: " + err.Error()}
	}
	if err := writer.ReplacePortal(ctx, portal.Name, views); err != nil {
		return syncOutcome{err: err, reason: reasonScalersSyncFailed, message: "Failed to store remote scaler list: " + err.Error()}
	}
	return syncOutcome{}
}

func (h *SyncScalersHandler) refillLocal(ctx context.Context, portal *sreportalv1alpha1.Portal, writer domainscaler.Writer) syncOutcome {
	logger := log.FromContext(ctx).WithName("sync-scalers")
	views, err := h.localViews(ctx, portal.Name)
	if errors.Is(err, errCRDsNotInstalled) {
		logger.V(1).Info("kubecloudscaler CRDs are not installed; scaler list left empty", "portal", portal.Name)
		if replErr := writer.ReplacePortal(ctx, portal.Name, nil); replErr != nil {
			return syncOutcome{err: replErr, reason: reasonScalersSyncFailed, message: "Failed to purge scaler list: " + replErr.Error()}
		}
		return syncOutcome{err: err, reason: reasonCRDsNotInstalled, message: msgCRDsNotInstalled}
	}
	if err != nil {
		logger.Error(err, "failed to refill scaler list; keeping the previous list", "portal", portal.Name)
		return syncOutcome{err: err, reason: reasonScalersSyncFailed, message: "Failed to list kubecloudscaler objects: " + err.Error()}
	}
	if err := writer.ReplacePortal(ctx, portal.Name, views); err != nil {
		return syncOutcome{err: err, reason: reasonScalersSyncFailed, message: "Failed to store scaler list: " + err.Error()}
	}
	return syncOutcome{}
}

// localViews decodes every local kubecloudscaler card annotated for portal.
// Flow children join their Flow; a child whose Flow does not exist is a
// standalone card, as in the scaler reconciler.
func (h *SyncScalersHandler) localViews(ctx context.Context, portal string) ([]domainscaler.View, error) {
	listed, err := h.listScalerObjects(ctx)
	if err != nil {
		return nil, err
	}

	flows := make(map[string]bool, len(listed[scalerctrl.KindFlow]))
	for i := range listed[scalerctrl.KindFlow] {
		flows[listed[scalerctrl.KindFlow][i].GetName()] = true
	}

	now := h.now()
	views := make([]domainscaler.View, 0)
	childObjects := append(append([]unstructured.Unstructured{}, listed[scalerctrl.KindK8s]...), listed[scalerctrl.KindGcp]...)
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
				return nil, fmt.Errorf("decode %s %s: %w", obj.GetKind(), obj.GetName(), err)
			}
			view.Portal = portal
			if view.Kind == scalerctrl.KindFlow {
				children := scalerctrl.FlowChildren(childObjects, obj.GetName())
				if err := scalerctrl.JoinFlowSteps(children, &view, now); err != nil {
					return nil, fmt.Errorf("join Flow %s steps: %w", obj.GetName(), err)
				}
			}
			views = append(views, view)
		}
	}
	return views, nil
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
