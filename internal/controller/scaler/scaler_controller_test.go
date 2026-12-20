package scaler

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlfake "sigs.k8s.io/controller-runtime/pkg/client/fake"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	scalerreadstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
)

const (
	portalNS         = "sreportal-system"
	portalMain       = "main"
	portalProd       = "production"
	flowNightly      = "nightly"
	childApps        = "flow-nightly-apps"
	stepApps         = "apps"
	standaloneK8s    = "nightly-downscale"
	portalAnnotation = "sreportal.io/portal"
)

func TestDefaultPortalIsMain(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	r := newTestReconciler(t, store, mainPortal(), k8sScaler(standaloneK8s, nil))
	reconcileName(t, r, standaloneK8s)

	views := listPortal(t, store, portalMain)
	if len(views) != 1 {
		t.Fatalf("List(main) = %+v, want one scaler", views)
	}
	if views[0].Kind != KindK8s || views[0].Name != standaloneK8s {
		t.Errorf("stored identity = %s/%s, want K8s/%s", views[0].Kind, views[0].Name, standaloneK8s)
	}
	if views[0].Portal != portalMain {
		t.Errorf("Portal = %q, want %q", views[0].Portal, portalMain)
	}
}

func TestAnnotationRoutesPortal(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	obj := k8sScaler(standaloneK8s, map[string]string{portalAnnotation: portalProd})
	r := newTestReconciler(t, store, mainPortal(), localPortal(portalProd, true), obj)
	reconcileName(t, r, standaloneK8s)

	if got := listPortal(t, store, portalMain); len(got) != 0 {
		t.Errorf("List(main) = %+v, want empty", got)
	}
	views := listPortal(t, store, portalProd)
	if len(views) != 1 {
		t.Fatalf("List(production) = %+v, want one scaler", views)
	}
	if views[0].Name != standaloneK8s || views[0].Portal != portalProd {
		t.Errorf("stored = %+v, want %s on %s", views[0], standaloneK8s, portalProd)
	}
}

func TestFlowChildIsNotATopLevelCard(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	flow := flowScaler()
	child := flowChild()
	r := newTestReconciler(t, store, mainPortal(), flow, child)

	reconcileName(t, r, flowNightly)
	reconcileName(t, r, childApps)

	views := listPortal(t, store, portalMain)
	if containsView(views, KindK8s, childApps) {
		t.Errorf("List(main) contains Flow child %s: %+v", childApps, views)
	}
	if got := listPortal(t, store, portalProd); len(got) != 0 {
		t.Errorf("List(production) = %+v, want empty: child annotation is ignored", got)
	}
	flowView, ok := findView(views, KindFlow, flowNightly)
	if !ok {
		t.Fatalf("List(main) missing Flow %s: %+v", flowNightly, views)
	}
	if len(flowView.Steps) != 1 || flowView.Steps[0].Name != stepApps {
		t.Errorf("Flow steps = %+v, want one step named %s", flowView.Steps, stepApps)
	}
}

func TestRemotePortalSkipsLocalProjection(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	remote := &sreportalv1alpha1.Portal{
		Name:      portalProd,
		Namespace: portalNS,
		Spec: sreportalv1alpha1.PortalSpec{
			Title:  "Production",
			Remote: &sreportalv1alpha1.RemotePortalSpec{URL: "http://remote.example/", Portal: portalMain},
		},
	}
	obj := k8sScaler(standaloneK8s, map[string]string{portalAnnotation: portalProd})
	r := newTestReconciler(t, store, remote, obj)
	reconcileName(t, r, standaloneK8s)

	if got := listPortal(t, store, portalProd); len(got) != 0 {
		t.Errorf("List(production) = %+v, want empty for a remote portal", got)
	}
}

func TestFlagOffSkipsWrite(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	r := newTestReconciler(t, store, mainPortalFlag(false), k8sScaler(standaloneK8s, nil))
	reconcileName(t, r, standaloneK8s)

	if got := listPortal(t, store, portalMain); len(got) != 0 {
		t.Errorf("List(main) = %+v, want empty when cloudScaler is off", got)
	}
}

func TestDeleteAfterReplacePortalWithoutWatcherUpsert(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	if err := store.ReplacePortal(context.Background(), portalMain, []domainscaler.View{{
		Portal: portalMain,
		Kind:   KindK8s,
		Name:   standaloneK8s,
	}}); err != nil {
		t.Fatalf("ReplacePortal: %v", err)
	}

	obj := k8sScaler(standaloneK8s, nil)
	r := newTestReconciler(t, store, mainPortal(), obj)
	if err := r.Delete(context.Background(), obj); err != nil {
		t.Fatalf("delete scaler: %v", err)
	}
	reconcileName(t, r, standaloneK8s)
	if got := listPortal(t, store, portalMain); len(got) != 0 {
		t.Errorf("List(main) after refill-then-delete = %+v, want empty", got)
	}
}

func TestAnnotationMoveWithoutProjectedMap(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	if err := store.ReplacePortal(context.Background(), portalProd, []domainscaler.View{{
		Portal: portalProd,
		Kind:   KindK8s,
		Name:   standaloneK8s,
	}}); err != nil {
		t.Fatalf("ReplacePortal: %v", err)
	}

	obj := k8sScaler(standaloneK8s, nil)
	r := newTestReconciler(t, store, mainPortal(), localPortal(portalProd, true), obj)
	reconcileName(t, r, standaloneK8s)

	if got := listPortal(t, store, portalProd); len(got) != 0 {
		t.Errorf("List(production) after annotation move = %+v, want empty", got)
	}
	views := listPortal(t, store, portalMain)
	if len(views) != 1 || views[0].Name != standaloneK8s {
		t.Errorf("List(main) after annotation move = %+v, want %s", views, standaloneK8s)
	}
}

func TestDeleteRemovesStoreEntry(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	obj := k8sScaler(standaloneK8s, nil)
	r := newTestReconciler(t, store, mainPortal(), obj)
	reconcileName(t, r, standaloneK8s)
	if got := listPortal(t, store, portalMain); len(got) != 1 {
		t.Fatalf("List(main) after upsert = %+v, want one scaler", got)
	}

	if err := r.Delete(context.Background(), obj); err != nil {
		t.Fatalf("delete scaler: %v", err)
	}
	reconcileName(t, r, standaloneK8s)
	if got := listPortal(t, store, portalMain); len(got) != 0 {
		t.Errorf("List(main) after delete = %+v, want empty", got)
	}
}

func TestRequeueUsesFifteenMinutesWhenNoTransition(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	r := newTestReconciler(t, store, mainPortal(), k8sScaler(standaloneK8s, nil))
	res, err := r.Reconcile(context.Background(), ctrl.Request{Name: standaloneK8s})
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if res.RequeueAfter != 15*time.Minute {
		t.Errorf("RequeueAfter = %s, want 15m when NextTransition is zero", res.RequeueAfter)
	}
}

// TestReconcileUnreadableObjectDropsCard: a conversion error is permanent
// until the object changes, so the reconcile removes the old card and asks
// no retry, as the Portal refill does.
func TestReconcileUnreadableObjectDropsCard(t *testing.T) {
	store := scalerreadstore.NewStore()
	if err := store.Upsert(context.Background(), domainscaler.View{Portal: portalMain, Kind: KindK8s, Name: standaloneK8s}); err != nil {
		t.Fatal(err)
	}
	obj := k8sScaler(standaloneK8s, nil)
	if err := unstructured.SetNestedField(obj.Object, "not-a-bool", "spec", keyDryRun); err != nil {
		t.Fatal(err)
	}
	r := newTestReconciler(t, store, mainPortal(), obj)
	res, err := r.Reconcile(context.Background(), ctrl.Request{Name: standaloneK8s})
	if err != nil {
		t.Fatalf("Reconcile: %v, want no error for a permanent conversion error", err)
	}
	if res.RequeueAfter != 0 {
		t.Errorf("RequeueAfter = %s, want none", res.RequeueAfter)
	}
	if got := listPortal(t, store, portalMain); len(got) != 0 {
		t.Fatalf("stored views after failed decode = %+v, want the old card removed", got)
	}
}

func TestReconcileKindProjectsAndDeletes(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	obj := k8sScaler(standaloneK8s, nil)
	r := newTestReconciler(t, store, mainPortal(), obj)
	if _, err := r.reconcileKind(context.Background(), KindK8s, standaloneK8s); err != nil {
		t.Fatalf("reconcileKind: %v", err)
	}
	if got := listPortal(t, store, portalMain); len(got) != 1 {
		t.Fatalf("List(main) = %+v, want one scaler", got)
	}
	if err := r.Delete(context.Background(), obj); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := r.reconcileKind(context.Background(), KindK8s, standaloneK8s); err != nil {
		t.Fatalf("reconcileKind delete: %v", err)
	}
	if got := listPortal(t, store, portalMain); len(got) != 0 {
		t.Errorf("List(main) after delete = %+v, want empty", got)
	}
}

func TestFlowPrefersStatusResourcesAndFillsFailed(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	flow := flowScaler()
	if err := unstructured.SetNestedSlice(flow.Object, []any{map[string]any{
		keyName: stepApps, keyKind: KindK8s, keyPeriodType: domainscaler.PeriodDown, keyFailedCount: int64(1),
	}}, keyStatus, "resources"); err != nil {
		t.Fatalf("set status.resources: %v", err)
	}
	child := flowChild()
	if err := unstructured.SetNestedSlice(child.Object, []any{map[string]any{
		keyKind: "deployments", keyName: failedAPI, keyReason: reasonConflict,
	}}, keyStatus, keyCurrentPeriod, "failed"); err != nil {
		t.Fatalf("set child failed: %v", err)
	}
	r := newTestReconciler(t, store, mainPortal(), flow, child)
	reconcileName(t, r, flowNightly)

	flowView, ok := findView(listPortal(t, store, portalMain), KindFlow, flowNightly)
	if !ok {
		t.Fatal("Flow missing from store")
	}
	if len(flowView.Steps) != 1 || flowView.Steps[0].Name != stepApps {
		t.Fatalf("Steps = %+v, want status.resources step %s", flowView.Steps, stepApps)
	}
	if len(flowView.Steps[0].Failed) != 1 || flowView.Steps[0].Failed[0].Name != failedAPI {
		t.Errorf("step Failed = %+v, want child failure api", flowView.Steps[0].Failed)
	}
}

func TestAttachChildFailuresRefreshesFailedCount(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	flow := flowScaler()
	if err := unstructured.SetNestedSlice(flow.Object, []any{map[string]any{
		keyName: stepApps, keyKind: KindK8s, keyPeriodType: domainscaler.PeriodDown,
	}}, keyStatus, "resources"); err != nil {
		t.Fatalf("set status.resources: %v", err)
	}
	child := flowChild()
	if err := unstructured.SetNestedSlice(child.Object, []any{map[string]any{
		keyKind: "deployments", keyName: failedAPI, keyReason: reasonConflict,
	}}, keyStatus, keyCurrentPeriod, "failed"); err != nil {
		t.Fatalf("set child failed: %v", err)
	}
	r := newTestReconciler(t, store, mainPortal(), flow, child)
	reconcileName(t, r, flowNightly)

	flowView, ok := findView(listPortal(t, store, portalMain), KindFlow, flowNightly)
	if !ok {
		t.Fatal("Flow missing from store")
	}
	if len(flowView.Steps) != 1 {
		t.Fatalf("Steps = %+v, want one step", flowView.Steps)
	}
	if flowView.Steps[0].FailedCount != 1 {
		t.Errorf("FailedCount = %d, want 1 after copying child failure rows", flowView.Steps[0].FailedCount)
	}
}

func TestFlowJoinsChildrenByLabel(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	flow := flowScaler()
	child := k8sScaler(childApps, nil)
	child.SetLabels(map[string]string{flowLabel: flowNightly, resourceLabel: stepApps})
	r := newTestReconciler(t, store, mainPortal(), flow, child)
	reconcileName(t, r, flowNightly)

	flowView, ok := findView(listPortal(t, store, portalMain), KindFlow, flowNightly)
	if !ok {
		t.Fatal("Flow missing from store")
	}
	if len(flowView.Steps) != 1 || flowView.Steps[0].Name != stepApps {
		t.Errorf("Steps = %+v, want label join step %s", flowView.Steps, stepApps)
	}
}

func TestDeleteFlowChildRefreshesParent(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	flow := flowScaler()
	child := flowChild()
	r := newTestReconciler(t, store, mainPortal(), flow, child)
	reconcileName(t, r, flowNightly)
	reconcileName(t, r, childApps)

	if err := r.Delete(context.Background(), child); err != nil {
		t.Fatalf("delete child: %v", err)
	}
	reconcileName(t, r, childApps)

	flowView, ok := findView(listPortal(t, store, portalMain), KindFlow, flowNightly)
	if !ok {
		t.Fatal("Flow missing after child delete")
	}
	if len(flowView.Steps) != 0 {
		t.Errorf("Steps = %+v, want empty after child delete", flowView.Steps)
	}
}

func TestRequeueAfterBounds(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 19, 12, 0, 0, 0, time.UTC)
	if got := requeueAfter(time.Time{}, now); got != 15*time.Minute {
		t.Errorf("zero NextTransition = %s, want 15m", got)
	}
	if got := requeueAfter(now.Add(2*time.Minute), now); got != 2*time.Minute {
		t.Errorf("near transition = %s, want 2m", got)
	}
	if got := requeueAfter(now.Add(time.Hour), now); got != 15*time.Minute {
		t.Errorf("far transition = %s, want 15m", got)
	}
	if got := requeueAfter(now.Add(-time.Minute), now); got != time.Second {
		t.Errorf("past transition = %s, want 1s", got)
	}
}

func newTestReconciler(t *testing.T, store *scalerreadstore.Store, objs ...client.Object) *Reconciler {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := sreportalv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("scheme: %v", err)
	}
	c := ctrlfake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	return NewReconciler(c, store, portalNS)
}

func reconcileName(t *testing.T, r *Reconciler, name string) {
	t.Helper()
	if _, err := r.Reconcile(context.Background(), ctrl.Request{Name: name}); err != nil {
		t.Fatalf("Reconcile %s: %v", name, err)
	}
}

func listPortal(t *testing.T, store *scalerreadstore.Store, portal string) []domainscaler.View {
	t.Helper()
	views, err := store.List(context.Background(), portal)
	if err != nil {
		t.Fatalf("List(%s): %v", portal, err)
	}
	return views
}

func mainPortal() *sreportalv1alpha1.Portal {
	return mainPortalFlag(true)
}

func localPortal(name string, enabled bool) *sreportalv1alpha1.Portal {
	p := mainPortalFlag(enabled)
	p.Name = name
	return p
}

func remotePortal(name string) *sreportalv1alpha1.Portal {
	return &sreportalv1alpha1.Portal{
		Name:      name,
		Namespace: portalNS,
		Spec: sreportalv1alpha1.PortalSpec{
			Title:  name,
			Remote: &sreportalv1alpha1.RemotePortalSpec{URL: "http://remote.example/", Portal: portalMain},
		},
	}
}

func mainPortalFlag(enabled bool) *sreportalv1alpha1.Portal {
	p := &sreportalv1alpha1.Portal{
		Name:      portalMain,
		Namespace: portalNS,
		Spec:      sreportalv1alpha1.PortalSpec{Title: "Main"},
	}
	if !enabled {
		p.Spec.Features = &sreportalv1alpha1.PortalFeatures{CloudScaler: new(false)}
	}
	return p
}

func k8sScaler(name string, annotations map[string]string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{Object: map[string]any{
		keyAPIVersion: scalerAPI,
		keyKind:       KindK8s,
		keyMetadata: map[string]any{
			keyName: name,
		},
		keySpec: map[string]any{
			keyPeriods: []any{},
		},
	}}
	if len(annotations) > 0 {
		obj.SetAnnotations(annotations)
	}
	return obj
}

func flowScaler() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		keyAPIVersion: scalerAPI,
		keyKind:       KindFlow,
		keyMetadata: map[string]any{
			keyName: flowNightly,
		},
		keySpec: map[string]any{
			keyPeriods: []any{},
		},
	}}
}

func flowChild() *unstructured.Unstructured {
	obj := k8sScaler(childApps, map[string]string{portalAnnotation: portalProd})
	obj.SetLabels(map[string]string{"flow": flowNightly, "resource": stepApps})
	obj.SetOwnerReferences([]metav1.OwnerReference{{
		APIVersion: scalerAPI,
		Kind:       KindFlow,
		Name:       flowNightly,
		UID:        "flow-uid",
		Controller: new(true),
	}})
	return obj
}

func containsView(views []domainscaler.View, kind, name string) bool {
	_, ok := findView(views, kind, name)
	return ok
}

func findView(views []domainscaler.View, kind, name string) (domainscaler.View, bool) {
	for _, v := range views {
		if v.Kind == kind && v.Name == name {
			return v, true
		}
	}
	return domainscaler.View{}, false
}
