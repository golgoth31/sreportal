package scaler

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/discovery/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
	ctrl "sigs.k8s.io/controller-runtime"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	scalerreadstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
)

const (
	resK8s         = "k8s"
	resGcps        = "gcps"
	resFlows       = "flows"
	portalRemote   = "remote-eu"
	portalDisabled = "disabled"
	portalMissing  = "typo"
)

// seedRemote fills the remote portal bucket as the Portal chain does.
func seedRemote(t *testing.T, store *scalerreadstore.Store, kind, name string) {
	t.Helper()
	if err := store.ReplacePortal(context.Background(), portalRemote, []domainscaler.View{{Kind: kind, Name: name, UID: "remote"}}); err != nil {
		t.Fatalf("ReplacePortal: %v", err)
	}
}

func TestRemoteBucketSurvivesLocalReconcileAndDelete(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	seedRemote(t, store, KindK8s, standaloneK8s)
	obj := k8sScaler(standaloneK8s, nil)
	r := newTestReconciler(t, store, mainPortal(), remotePortal(portalRemote), obj)

	reconcileName(t, r, standaloneK8s)
	if got := listPortal(t, store, portalRemote); len(got) != 1 || got[0].UID != "remote" {
		t.Fatalf("remote bucket after local reconcile = %+v, want kept", got)
	}
	if got := listPortal(t, store, portalMain); len(got) != 1 {
		t.Fatalf("main bucket = %+v, want the local card", got)
	}

	if err := r.Delete(context.Background(), obj); err != nil {
		t.Fatalf("delete: %v", err)
	}
	reconcileName(t, r, standaloneK8s)
	if got := listPortal(t, store, portalRemote); len(got) != 1 {
		t.Fatalf("remote bucket after local delete = %+v, want kept", got)
	}
	if got := listPortal(t, store, portalMain); len(got) != 0 {
		t.Fatalf("main bucket after delete = %+v, want empty", got)
	}
}

func TestMoveToSkippedPortalClearsOldCard(t *testing.T) {
	t.Parallel()

	for _, target := range []string{portalDisabled, portalRemote, portalMissing} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			store := scalerreadstore.NewStore()
			obj := k8sScaler(standaloneK8s, nil)
			r := newTestReconciler(t, store, mainPortal(), localPortal(portalDisabled, false), remotePortal(portalRemote), obj)
			reconcileName(t, r, standaloneK8s)
			if got := listPortal(t, store, portalMain); len(got) != 1 {
				t.Fatalf("main = %+v, want the card", got)
			}

			obj.SetAnnotations(map[string]string{portalAnnotation: target})
			if err := r.Update(context.Background(), obj); err != nil {
				t.Fatalf("update: %v", err)
			}
			res, err := r.Reconcile(context.Background(), ctrlRequest(standaloneK8s))
			if err != nil {
				t.Fatalf("Reconcile: %v", err)
			}
			if res.RequeueAfter != 0 {
				t.Errorf("RequeueAfter = %s, want none for a skipped card", res.RequeueAfter)
			}
			if got := listPortal(t, store, portalMain); len(got) != 0 {
				t.Errorf("main after move to %s = %+v, want empty", target, got)
			}
			if got := listPortal(t, store, target); len(got) != 0 {
				t.Errorf("%s = %+v, want empty", target, got)
			}
		})
	}
}

func TestCloudScalerEnabledRules(t *testing.T) {
	t.Parallel()

	portals := map[string]*sreportalv1alpha1Portal{
		portalMain:     mainPortal(),
		portalDisabled: localPortal(portalDisabled, false),
		portalRemote:   remotePortal(portalRemote),
	}
	cases := map[string]bool{portalMain: true, portalDisabled: false, portalRemote: false, portalMissing: false}
	for name, want := range cases {
		if got, reason := cloudScalerEnabled(portals, name); got != want || (!got && reason == "") {
			t.Errorf("cloudScalerEnabled(%s) = %v %q, want %v with a reason when false", name, got, reason, want)
		}
	}
}

func TestLabelOnlyChildIsAFlowStep(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	flow := flowScaler()
	child := k8sScaler(childApps, nil)
	child.SetLabels(map[string]string{flowLabel: flowNightly})
	r := newTestReconciler(t, store, mainPortal(), flow, child)

	reconcileName(t, r, childApps)
	views := listPortal(t, store, portalMain)
	if containsView(views, KindK8s, childApps) {
		t.Fatalf("label-only child is a standalone card: %+v", views)
	}
	flowView, ok := findView(views, KindFlow, flowNightly)
	if !ok || len(flowView.Steps) != 1 || flowView.Steps[0].Name != childApps {
		t.Fatalf("Flow = %+v, want one step named after the child (no resource label)", flowView)
	}

	// A child change re-projects the Flow.
	if err := unstructured.SetNestedSlice(child.Object, []any{map[string]any{
		keyKind: typeDeployments, keyName: failedAPI, keyReason: reasonConflict,
	}}, keyStatus, keyCurrentPeriod, "failed"); err != nil {
		t.Fatal(err)
	}
	if err := r.Update(context.Background(), child); err != nil {
		t.Fatalf("update child: %v", err)
	}
	reconcileName(t, r, childApps)
	flowView, _ = findView(listPortal(t, store, portalMain), KindFlow, flowNightly)
	if len(flowView.Steps) != 1 || flowView.Steps[0].FailedTotal() != 1 || !flowView.HasFailures() {
		t.Fatalf("Flow after child change = %+v, want one failing step", flowView)
	}
}

func TestChildOfMissingFlowIsStandaloneUntilFlowExists(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	child := k8sScaler(childApps, nil)
	child.SetLabels(map[string]string{flowLabel: flowNightly})
	r := newTestReconciler(t, store, mainPortal(), child)

	reconcileName(t, r, childApps)
	if !containsView(listPortal(t, store, portalMain), KindK8s, childApps) {
		t.Fatal("child of a missing Flow is not shown")
	}

	if err := r.Create(context.Background(), flowScaler()); err != nil {
		t.Fatalf("create Flow: %v", err)
	}
	reconcileName(t, r, flowNightly)
	views := listPortal(t, store, portalMain)
	if containsView(views, KindK8s, childApps) {
		t.Errorf("standalone child card kept after its Flow appeared: %+v", views)
	}
	if !containsView(views, KindFlow, flowNightly) {
		t.Errorf("Flow missing: %+v", views)
	}

	// Deleting the Flow turns the remaining child back into a card.
	if err := r.Delete(context.Background(), flowScaler()); err != nil {
		t.Fatalf("delete Flow: %v", err)
	}
	reconcileName(t, r, flowNightly)
	views = listPortal(t, store, portalMain)
	if containsView(views, KindFlow, flowNightly) || !containsView(views, KindK8s, childApps) {
		t.Errorf("after Flow delete = %+v, want only the child card", views)
	}
}

func TestDetachedChildLeavesFlow(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	child := k8sScaler(childApps, nil)
	child.SetLabels(map[string]string{flowLabel: flowNightly})
	r := newTestReconciler(t, store, mainPortal(), flowScaler(), child)
	reconcileName(t, r, childApps)

	child.SetLabels(nil)
	if err := r.Update(context.Background(), child); err != nil {
		t.Fatalf("update: %v", err)
	}
	reconcileName(t, r, childApps)
	views := listPortal(t, store, portalMain)
	flowView, _ := findView(views, KindFlow, flowNightly)
	if len(flowView.Steps) != 0 || !containsView(views, KindK8s, childApps) {
		t.Errorf("after detach = %+v, want an empty Flow and a child card", views)
	}
}

func TestFlowParentNameRules(t *testing.T) {
	t.Parallel()

	foreign := k8sScaler(childApps, nil)
	foreign.SetOwnerReferences([]metav1.OwnerReference{{
		APIVersion: "example.com/v1", Kind: KindFlow, Name: "other", Controller: new(true),
	}})
	if _, ok := FlowParentName(foreign); ok {
		t.Error("foreign apiGroup ownerRef counted as a Flow parent")
	}
	foreign.SetLabels(map[string]string{flowLabel: flowNightly})
	if p, ok := FlowParentName(foreign); !ok || p != flowNightly {
		t.Errorf("FlowParentName = %q %v, want the label parent", p, ok)
	}

	owned := flowChild()
	owned.SetLabels(map[string]string{flowLabel: "other"})
	if p, _ := FlowParentName(owned); p != flowNightly {
		t.Errorf("FlowParentName = %q, want ownerRef parent %s over the label", p, flowNightly)
	}

	got := FlowChildren([]unstructured.Unstructured{*foreign, *owned, *k8sScaler("plain", nil)}, flowNightly)
	if len(got) != 2 {
		t.Errorf("FlowChildren = %d objects, want 2", len(got))
	}
}

func TestStepNameFallsBackToObjectName(t *testing.T) {
	t.Parallel()

	obj := k8sScaler(childApps, nil)
	if got := stepName(obj); got != childApps {
		t.Errorf("stepName = %q, want object name", got)
	}
	obj.SetLabels(map[string]string{resourceLabel: stepApps})
	if got := stepName(obj); got != stepApps {
		t.Errorf("stepName = %q, want resource label", got)
	}
}

func TestInt64Value(t *testing.T) {
	t.Parallel()

	for _, v := range []any{int64(3), int32(3), 3, float64(3.9)} {
		if got, ok := int64Value(v); !ok || got != 3 {
			t.Errorf("int64Value(%T %v) = %d %v, want 3 true", v, v, got, ok)
		}
	}
	if _, ok := int64Value("3"); ok {
		t.Error(`int64Value("3") ok, want false`)
	}
}

func TestDecodeMalformedDaysIsAScheduleError(t *testing.T) {
	t.Parallel()

	obj := loadFixture(t, "status-current.json")
	periods, _, _ := unstructured.NestedSlice(obj.Object, "spec", "periods")
	rec := periods[0].(map[string]any)[keyTime].(map[string]any)["recurring"].(map[string]any)
	rec["days"] = []any{dayMonday, int64(2)}
	if err := unstructured.SetNestedSlice(obj.Object, periods, "spec", "periods"); err != nil {
		t.Fatal(err)
	}
	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !strings.Contains(view.ScheduleError, "days") || view.InWindow || !view.NextTransition.IsZero() {
		t.Errorf("view = %+v, want a days schedule error and no schedule fields", view)
	}
}

func TestDecodeScheduleErrorAndTimezone(t *testing.T) {
	t.Parallel()

	obj := loadFixture(t, "status-current.json")
	view, err := Decode(obj, decodeNow)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if view.ScheduleError != "" || view.NextTransition.IsZero() {
		t.Fatalf("view = %+v, want a schedule", view)
	}
	if view.NextTransitionTimezone != view.Periods[0].Timezone {
		t.Errorf("NextTransitionTimezone = %q, want %q", view.NextTransitionTimezone, view.Periods[0].Timezone)
	}

	periods, _, _ := unstructured.NestedSlice(obj.Object, "spec", "periods")
	rec := periods[0].(map[string]any)[keyTime].(map[string]any)["recurring"].(map[string]any)
	rec["timezone"] = "Nowhere/Land"
	_ = unstructured.SetNestedSlice(obj.Object, periods, "spec", "periods")
	view, _ = Decode(obj, decodeNow)
	if !strings.Contains(view.ScheduleError, "Nowhere/Land") {
		t.Errorf("ScheduleError = %q, want the bad timezone", view.ScheduleError)
	}
}

func TestServedKinds(t *testing.T) {
	t.Parallel()

	if kinds, err := ServedKinds(nil); err != nil || kinds != nil {
		t.Errorf("ServedKinds(nil) = %v %v", kinds, err)
	}

	disco := kubefake.NewClientset().Discovery().(*fake.FakeDiscovery)
	if kinds, err := ServedKinds(disco); err != nil || len(kinds) != 0 {
		t.Errorf("not served = %v %v, want none and no error", kinds, err)
	}

	disco.Resources = []*metav1.APIResourceList{{
		GroupVersion: scalerAPI,
		APIResources: []metav1.APIResource{{Name: resFlows}, {Name: resK8s}, {Name: resK8s + "/status"}},
	}}
	kinds, err := ServedKinds(disco)
	if err != nil || !slices.Equal(kinds, []string{KindK8s, KindFlow}) {
		t.Errorf("partial = %v %v, want [K8s Flow]", kinds, err)
	}

	cs := kubefake.NewClientset()
	cs.PrependReactor("get", "resource", func(clienttesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("connection refused")
	})
	if _, err := ServedKinds(cs.Discovery()); err == nil {
		t.Error("transient discovery error swallowed")
	}
}

func TestCRDWatcherSetsUpKindsAsTheyAppear(t *testing.T) {
	t.Parallel()

	cs := kubefake.NewClientset()
	disco := cs.Discovery().(*fake.FakeDiscovery)
	var (
		mu    sync.Mutex
		calls int
		got   [][]string
	)
	cs.PrependReactor("get", "resource", func(clienttesting.Action) (bool, runtime.Object, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		switch calls {
		case 1:
			return true, nil, errors.New("connection refused")
		case 2:
			return false, nil, nil // not served yet
		case 3:
			disco.Resources = []*metav1.APIResourceList{{GroupVersion: scalerAPI, APIResources: []metav1.APIResource{{Name: resK8s}}}}
		default:
			disco.Resources = []*metav1.APIResourceList{{GroupVersion: scalerAPI, APIResources: []metav1.APIResource{
				{Name: resK8s}, {Name: resGcps}, {Name: resFlows},
			}}}
		}
		return false, nil, nil
	})
	var resynced [][]string
	w := &CRDWatcher{
		Discovery: disco,
		Interval:  time.Millisecond,
		Setup: func(kinds []string) error {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, kinds)
			return nil
		},
		OnKindsAdded: func(_ context.Context, kinds []string) {
			mu.Lock()
			defer mu.Unlock()
			resynced = append(resynced, kinds)
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := w.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if ctx.Err() != nil {
		t.Fatal("watcher did not return once every kind was set up")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 || !slices.Equal(got[0], []string{KindK8s}) || !slices.Equal(got[1], []string{KindGcp}) || !slices.Equal(got[2], []string{KindFlow}) {
		t.Errorf("Setup calls = %v, want [[K8s] [Gcp] [Flow]]", got)
	}
	// Each tick that set up a kind asks a resync of the portal lists.
	var added []string
	for _, kinds := range resynced {
		added = append(added, kinds...)
	}
	if !slices.Equal(added, []string{KindK8s, KindGcp, KindFlow}) {
		t.Errorf("OnKindsAdded calls = %v, want every added kind reported once", resynced)
	}
}

func TestCRDWatcherStopsOnContextAndSetupError(t *testing.T) {
	t.Parallel()

	disco := kubefake.NewClientset().Discovery()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := &CRDWatcher{Discovery: disco, Setup: func([]string) error { return nil }}
	if err := w.Start(ctx); err != nil {
		t.Errorf("Start on cancelled ctx = %v, want nil", err)
	}

}

// A Setup failure must not stop the manager: the watcher retries the failed
// kind at the next tick and keeps setting up the others.
func TestCRDWatcherRetriesFailedSetup(t *testing.T) {
	t.Parallel()

	served := kubefake.NewClientset().Discovery().(*fake.FakeDiscovery)
	served.Resources = []*metav1.APIResourceList{{GroupVersion: scalerAPI, APIResources: []metav1.APIResource{
		{Name: resK8s}, {Name: resGcps}, {Name: resFlows},
	}}}
	var (
		mu       sync.Mutex
		gcpTries int
		done     []string
	)
	w := &CRDWatcher{
		Discovery: served,
		Interval:  time.Millisecond,
		Setup: func(kinds []string) error {
			mu.Lock()
			defer mu.Unlock()
			if slices.Contains(kinds, KindGcp) {
				gcpTries++
				if gcpTries < 3 {
					return errors.New("boom")
				}
			}
			done = append(done, kinds...)
			return nil
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := w.Start(ctx); err != nil {
		t.Fatalf("Start = %v, want nil: a Setup error must not stop the manager", err)
	}
	if ctx.Err() != nil {
		t.Fatal("watcher did not return once every kind was set up")
	}
	mu.Lock()
	defer mu.Unlock()
	if gcpTries != 3 || !slices.Equal(done, []string{KindK8s, KindFlow, KindGcp}) {
		t.Errorf("gcp tries = %d, set up = %v; want 3 and [K8s Flow Gcp]", gcpTries, done)
	}
}

// Deleting a Flow re-projects its children as standalone cards; the
// reconcile must requeue so their schedule state is re-evaluated.
func TestDeleteFlowRequeuesReprojectedChildren(t *testing.T) {
	t.Parallel()

	store := scalerreadstore.NewStore()
	flow := flowScaler()
	child := flowChild()
	r := newTestReconciler(t, store, mainPortal(), localPortal(portalProd, true), flow, child)
	reconcileName(t, r, flowNightly)
	reconcileName(t, r, childApps)

	if err := r.Delete(context.Background(), flow); err != nil {
		t.Fatalf("delete flow: %v", err)
	}
	res, err := r.Reconcile(context.Background(), ctrlRequest(flowNightly))
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if !containsView(listPortal(t, store, portalProd), KindK8s, childApps) {
		t.Fatal("child not projected as a standalone card after its Flow was deleted")
	}
	if res.RequeueAfter != requeueHorizon {
		t.Errorf("RequeueAfter = %s, want %s from the re-projected child", res.RequeueAfter, requeueHorizon)
	}
}

func TestMinResult(t *testing.T) {
	t.Parallel()

	cases := []struct{ a, b, want time.Duration }{
		{0, 0, 0}, {0, time.Minute, time.Minute}, {time.Minute, 0, time.Minute},
		{time.Minute, time.Hour, time.Minute}, {time.Hour, time.Minute, time.Minute},
	}
	for _, c := range cases {
		got := minResult(ctrl.Result{RequeueAfter: c.a}, ctrl.Result{RequeueAfter: c.b})
		if got.RequeueAfter != c.want {
			t.Errorf("minResult(%s, %s) = %s, want %s", c.a, c.b, got.RequeueAfter, c.want)
		}
	}
}

type sreportalv1alpha1Portal = sreportalv1alpha1.Portal

func ctrlRequest(name string) ctrl.Request {
	return ctrl.Request{Name: name}
}
