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
	"fmt"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
	"github.com/golgoth31/sreportal/internal/adapter"
	scalerctrl "github.com/golgoth31/sreportal/internal/controller/scaler"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	"github.com/golgoth31/sreportal/internal/log"
	"github.com/golgoth31/sreportal/internal/reconciler"
	"github.com/golgoth31/sreportal/internal/remoteclient"
	"github.com/golgoth31/sreportal/internal/tlsutil"
)

const (
	scalerGroup   = "kubecloudscaler.cloud"
	scalerVersion = "v1alpha3"
	defaultPortal = "main"
	flowLabel     = "flow"
	resourceLabel = "resource"
)

var scalerKinds = []string{scalerctrl.KindK8s, scalerctrl.KindGcp, scalerctrl.KindFlow}

// SyncScalersHandler purges or refills the scaler read store when the
// cloudScaler flag changes, and syncs a remote portal's scaler list.
type SyncScalersHandler struct {
	client client.Client
	cache  *remoteclient.Cache
	now    func() time.Time
}

// NewSyncScalersHandler creates a new SyncScalersHandler.
func NewSyncScalersHandler(c client.Client, cache *remoteclient.Cache) *SyncScalersHandler {
	return &SyncScalersHandler{client: c, cache: cache, now: time.Now}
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
		return nil
	}

	if portal.Spec.Remote != nil {
		return h.syncRemote(ctx, portal, writer)
	}
	return h.refillLocal(ctx, portal, writer)
}

func (h *SyncScalersHandler) syncRemote(ctx context.Context, portal *sreportalv1alpha1.Portal, writer domainscaler.Writer) error {
	remoteClient, err := h.remoteClientFor(ctx, portal)
	if err != nil {
		return fmt.Errorf("build remote client for portal %s: %w", portal.Name, err)
	}

	views, err := remoteClient.FetchScalers(ctx, portal.Spec.Remote.URL, portal.Spec.Remote.Portal)
	if err != nil {
		return fmt.Errorf("fetch remote scalers for portal %s: %w", portal.Name, err)
	}
	if err := writer.ReplacePortal(ctx, portal.Name, views); err != nil {
		return fmt.Errorf("replace remote scaler projection for portal %s: %w", portal.Name, err)
	}
	return nil
}

func (h *SyncScalersHandler) refillLocal(ctx context.Context, portal *sreportalv1alpha1.Portal, writer domainscaler.Writer) error {
	listed, err := h.listScalerObjects(ctx)
	if err != nil {
		return err
	}

	now := h.now()
	views := make([]domainscaler.View, 0)
	for _, kind := range scalerKinds {
		for i := range listed[kind] {
			obj := listed[kind][i]
			if _, child := flowParentName(&obj); child {
				continue
			}
			if portalOf(&obj) != portal.Name {
				continue
			}
			view, err := scalerctrl.Decode(&obj, now)
			if err != nil {
				return fmt.Errorf("decode %s %s: %w", obj.GetKind(), obj.GetName(), err)
			}
			view.Portal = portal.Name
			if view.Kind == scalerctrl.KindFlow {
				if err := fillFlowSteps(listed, &obj, &view, now); err != nil {
					return err
				}
			}
			views = append(views, view)
		}
	}

	if err := writer.ReplacePortal(ctx, portal.Name, views); err != nil {
		return fmt.Errorf("replace scaler projection for portal %s: %w", portal.Name, err)
	}
	return nil
}

func (h *SyncScalersHandler) listScalerObjects(ctx context.Context) (map[string][]unstructured.Unstructured, error) {
	listed := make(map[string][]unstructured.Unstructured, len(scalerKinds))
	for _, kind := range scalerKinds {
		items, err := h.listKind(ctx, kind)
		if err != nil {
			return nil, err
		}
		listed[kind] = items
	}
	return listed, nil
}

func (h *SyncScalersHandler) listKind(ctx context.Context, kind string) ([]unstructured.Unstructured, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{
		Group: scalerGroup, Version: scalerVersion, Kind: kind + "List",
	})
	if err := h.client.List(ctx, list); err != nil {
		if meta.IsNoMatchError(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("list %s: %w", kind, err)
	}
	return list.Items, nil
}

func (h *SyncScalersHandler) remoteClientFor(ctx context.Context, portal *sreportalv1alpha1.Portal) (*remoteclient.Client, error) {
	remote := portal.Spec.Remote
	if remote.TLS == nil {
		if h.cache != nil {
			return h.cache.Fallback(), nil
		}
		return remoteclient.NewClient(), nil
	}

	if h.cache != nil {
		key := portal.Namespace + "/" + portal.Name
		versions, err := tlsutil.SecretVersions(ctx, h.client, portal.Namespace, remote.TLS)
		if err != nil {
			return nil, fmt.Errorf("read TLS secret versions: %w", err)
		}
		if cached := h.cache.Get(key, versions); cached != nil {
			return cached, nil
		}
		tlsConfig, err := tlsutil.BuildTLSConfig(ctx, h.client, portal.Namespace, remote.TLS)
		if err != nil {
			return nil, fmt.Errorf("build TLS config: %w", err)
		}
		c := remoteclient.NewClient(remoteclient.WithTLSConfig(tlsConfig))
		h.cache.Put(key, versions, c)
		return c, nil
	}

	tlsConfig, err := tlsutil.BuildTLSConfig(ctx, h.client, portal.Namespace, remote.TLS)
	if err != nil {
		return nil, fmt.Errorf("build TLS config: %w", err)
	}
	return remoteclient.NewClient(remoteclient.WithTLSConfig(tlsConfig)), nil
}

func fillFlowSteps(listed map[string][]unstructured.Unstructured, flow *unstructured.Unstructured, view *domainscaler.View, now time.Time) error {
	children := flowChildren(listed, flow.GetName())
	if view.Steps != nil {
		return attachChildFailures(children, view, now)
	}
	steps := make([]domainscaler.Step, 0, len(children))
	for i := range children {
		step, err := stepFromChild(&children[i], now)
		if err != nil {
			return err
		}
		steps = append(steps, step)
	}
	view.Steps = steps
	return nil
}

func flowChildren(listed map[string][]unstructured.Unstructured, flowName string) []unstructured.Unstructured {
	var owned, labeled []unstructured.Unstructured
	for _, kind := range []string{scalerctrl.KindK8s, scalerctrl.KindGcp} {
		for i := range listed[kind] {
			obj := listed[kind][i]
			if parent, ok := flowParentName(&obj); ok && parent == flowName {
				owned = append(owned, obj)
				continue
			}
			if obj.GetLabels()[flowLabel] == flowName {
				labeled = append(labeled, obj)
			}
		}
	}
	if len(owned) > 0 {
		return owned
	}
	return labeled
}

func attachChildFailures(children []unstructured.Unstructured, view *domainscaler.View, now time.Time) error {
	byName := make(map[string]unstructured.Unstructured, len(children))
	for i := range children {
		byName[stepName(&children[i])] = children[i]
	}
	for i := range view.Steps {
		child, ok := byName[view.Steps[i].Name]
		if !ok {
			continue
		}
		decoded, err := scalerctrl.Decode(&child, now)
		if err != nil {
			return err
		}
		view.Steps[i].Failed = decoded.Failed
	}
	return nil
}

func stepFromChild(obj *unstructured.Unstructured, now time.Time) (domainscaler.Step, error) {
	view, err := scalerctrl.Decode(obj, now)
	if err != nil {
		return domainscaler.Step{}, err
	}
	return domainscaler.Step{
		Name:         stepName(obj),
		Kind:         view.Kind,
		PeriodType:   view.PeriodType,
		PeriodName:   view.PeriodName,
		Ready:        view.Ready.Status,
		SuccessCount: int32(len(view.Success)), //nolint:gosec // status row counts fit in int32
		FailedCount:  int32(len(view.Failed)),  //nolint:gosec // status row counts fit in int32
		Failed:       view.Failed,
	}, nil
}

func portalOf(obj *unstructured.Unstructured) string {
	if v := obj.GetAnnotations()[adapter.PortalAnnotationKey]; v != "" {
		return v
	}
	return defaultPortal
}

func flowParentName(obj *unstructured.Unstructured) (string, bool) {
	ref := metav1.GetControllerOf(obj)
	if ref == nil {
		return "", false
	}
	if ref.Kind != scalerctrl.KindFlow {
		return "", false
	}
	if apiGroup(ref.APIVersion) != scalerGroup {
		return "", false
	}
	return ref.Name, true
}

func apiGroup(apiVersion string) string {
	group, _, _ := strings.Cut(apiVersion, "/")
	return group
}

func stepName(obj *unstructured.Unstructured) string {
	if name := obj.GetLabels()[resourceLabel]; name != "" {
		return name
	}
	return obj.GetName()
}
