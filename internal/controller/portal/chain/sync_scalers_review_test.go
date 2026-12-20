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

package chain_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/types/known/timestamppb"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
	portalctrl "github.com/golgoth31/sreportal/internal/controller/portal"
	"github.com/golgoth31/sreportal/internal/controller/portal/chain"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	sreportalv1 "github.com/golgoth31/sreportal/internal/grpc/gen/sreportal/v1"
	"github.com/golgoth31/sreportal/internal/grpc/gen/sreportal/v1/sreportalv1connect"
	scalerreadstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
	"github.com/golgoth31/sreportal/internal/reconciler"
	"github.com/golgoth31/sreportal/internal/remoteclient"
)

const (
	condScalersSynced = "ScalersSynced"
	remoteScalerName  = "remote-one"
	oldScalerName     = "old-one"
)

// fakeScalerService serves a configurable ListScalers.
type fakeScalerService struct {
	sreportalv1connect.UnimplementedScalerServiceHandler
	scalers    []*sreportalv1.Scaler
	err        error
	syncError  string
	lastSynced time.Time
	calls      atomic.Int32
}

func (f *fakeScalerService) ListScalers(context.Context, *sreportalv1.ListScalersRequest) (*sreportalv1.ListScalersResponse, error) {
	f.calls.Add(1)
	if f.err != nil {
		return nil, f.err
	}
	resp := &sreportalv1.ListScalersResponse{Scalers: f.scalers, SyncError: f.syncError}
	if !f.lastSynced.IsZero() {
		resp.LastSynced = timestamppb.New(f.lastSynced)
	}
	return resp, nil
}

// scalerServer starts a remote portal serving svc; a nil svc serves no
// ScalerService at all, like an older sreportal.
func scalerServer(t *testing.T, svc *fakeScalerService) string {
	t.Helper()
	mux := http.NewServeMux()
	srv := connect.NewServer()
	if svc != nil {
		sreportalv1connect.RegisterScalerServiceHandler(srv, svc)
	}
	connecthttp.Mount(mux, srv, connecthttp.WithReadMaxBytes(0))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts.URL
}

func remoteScalerPortal(url string) *sreportalv1alpha1.Portal {
	return &sreportalv1alpha1.Portal{
		Name:      remotePortalName,
		Namespace: portalNS,
		Spec: sreportalv1alpha1.PortalSpec{
			Title:  "Remote US",
			Remote: &sreportalv1alpha1.RemotePortalSpec{URL: url, Portal: tPortalMain},
		},
	}
}

// seededStore holds a remote mirror of one card for remotePortalName.
func seededStore(t *testing.T) *scalerreadstore.Store {
	t.Helper()
	store := scalerreadstore.NewStore()
	if err := store.ReplaceRemote(context.Background(), remotePortalName, []domainscaler.View{{Kind: kindK8s, Name: oldScalerName}}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordSync(context.Background(), remotePortalName, domainscaler.SyncState{Remote: true}); err != nil {
		t.Fatal(err)
	}
	return store
}

func runSync(t *testing.T, cli client.Client, portal *sreportalv1alpha1.Portal, store *scalerreadstore.Store, data chain.ChainData) *reconciler.ReconcileContext[*sreportalv1alpha1.Portal, chain.ChainData] {
	t.Helper()
	data.ScalerWriter = store
	rc := &reconciler.ReconcileContext[*sreportalv1alpha1.Portal, chain.ChainData]{Resource: portal, Data: data}
	if err := chain.NewSyncScalersHandler(cli).Handle(context.Background(), rc); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	return rc
}

func storedCondition(t *testing.T, cli client.Client, name string) *metav1.Condition {
	t.Helper()
	got := &sreportalv1alpha1.Portal{}
	if err := cli.Get(context.Background(), types.NamespacedName{Namespace: portalNS, Name: name}, got); err != nil {
		t.Fatalf("get portal: %v", err)
	}
	return meta.FindStatusCondition(got.Status.Conditions, condScalersSynced)
}

func viewNames(t *testing.T, store *scalerreadstore.Store, portal string) []string {
	t.Helper()
	views, err := store.List(context.Background(), portal)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(views))
	for _, v := range views {
		out = append(out, v.Name)
	}
	return out
}

func TestSyncRemoteSuccessReplacesBucket(t *testing.T) {
	svc := &fakeScalerService{scalers: []*sreportalv1.Scaler{{Kind: kindK8s, Name: remoteScalerName}, nil}}
	portal := remoteScalerPortal(scalerServer(t, svc))
	cli := newScalerPortalClient(t, portal)
	store := seededStore(t)

	rc := runSync(t, cli, portal, store, chain.ChainData{RemoteClient: remoteclient.NewClient(remoteclient.WithRetryAttempts(1))})

	if got := viewNames(t, store, remotePortalName); len(got) != 1 || got[0] != remoteScalerName {
		t.Fatalf("bucket = %v, want [%s]", got, remoteScalerName)
	}
	state, _ := store.SyncState(context.Background(), remotePortalName)
	if state.Error != "" || state.LastSynced.IsZero() {
		t.Errorf("sync state = %+v, want synced", state)
	}
	if c := storedCondition(t, cli, remotePortalName); c == nil || c.Status != metav1.ConditionTrue {
		t.Errorf("condition = %+v, want ScalersSynced=True", c)
	}
	if rc.Data.RequeueAfter != 0 || rc.Result.RequeueAfter != 0 {
		t.Errorf("requeue = %s/%s, want none (UpdateStatus requeues remote portals)", rc.Data.RequeueAfter, rc.Result.RequeueAfter)
	}
}

func TestSyncRemoteEmptyListPurges(t *testing.T) {
	portal := remoteScalerPortal(scalerServer(t, &fakeScalerService{}))
	cli := newScalerPortalClient(t, portal)
	store := seededStore(t)
	runSync(t, cli, portal, store, chain.ChainData{RemoteClient: remoteclient.NewClient(remoteclient.WithRetryAttempts(1))})
	if got := viewNames(t, store, remotePortalName); len(got) != 0 {
		t.Errorf("bucket = %v, want purged", got)
	}
}

func TestSyncRemoteFailureKeepsBucket(t *testing.T) {
	svc := &fakeScalerService{err: connect.NewError(connect.CodeUnavailable, "down")}
	portal := remoteScalerPortal(scalerServer(t, svc))
	cli := newScalerPortalClient(t, portal)
	store := seededStore(t)
	synced := time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC)
	_ = store.RecordSync(context.Background(), remotePortalName, domainscaler.SyncState{LastSynced: synced, Remote: true})

	rc := runSync(t, cli, portal, store, chain.ChainData{
		RemoteClient: remoteclient.NewClient(remoteclient.WithRetryAttempts(2), remoteclient.WithRetryDelay(time.Millisecond)),
	})

	if got := viewNames(t, store, remotePortalName); len(got) != 1 || got[0] != oldScalerName {
		t.Fatalf("bucket = %v, want previous list kept", got)
	}
	if svc.calls.Load() != 2 {
		t.Errorf("calls = %d, want 2 (Unavailable is retried)", svc.calls.Load())
	}
	state, _ := store.SyncState(context.Background(), remotePortalName)
	if state.Error == "" || !state.LastSynced.Equal(synced) {
		t.Errorf("sync state = %+v, want error and the previous LastSynced", state)
	}
	if c := storedCondition(t, cli, remotePortalName); c == nil || c.Status != metav1.ConditionFalse || c.Reason != "ScalersSyncFailed" {
		t.Errorf("condition = %+v, want ScalersSynced=False/ScalersSyncFailed", c)
	}
	if rc.Data.RequeueAfter != chain.DefaultRemoteSyncInterval || rc.Result.RequeueAfter != 0 {
		t.Errorf("requeue = data %s / result %s, want a chain-data requeue only", rc.Data.RequeueAfter, rc.Result.RequeueAfter)
	}
}

// TestSyncRemoteFailurePurgesLocalCards: a portal that just became remote
// must not show its old local cards as the remote's data when the remote
// fetch fails.
func TestSyncRemoteFailurePurgesLocalCards(t *testing.T) {
	svc := &fakeScalerService{err: connect.NewError(connect.CodeUnavailable, "down")}
	portal := remoteScalerPortal(scalerServer(t, svc))
	cli := newScalerPortalClient(t, portal)
	store := scalerreadstore.NewStore()
	if err := store.ReplacePortal(context.Background(), remotePortalName, []domainscaler.View{{Kind: kindK8s, Name: oldScalerName}}); err != nil {
		t.Fatal(err)
	}

	runSync(t, cli, portal, store, chain.ChainData{RemoteClient: remoteclient.NewClient(remoteclient.WithRetryAttempts(1))})

	if got := viewNames(t, store, remotePortalName); len(got) != 0 {
		t.Fatalf("bucket = %v, want the local cards purged", got)
	}
	state, _ := store.SyncState(context.Background(), remotePortalName)
	if !state.Remote || state.Error == "" {
		t.Errorf("sync state = %+v, want a remote bucket with the fetch error", state)
	}
}

// TestSyncRemoteKeepsRemoteSyncState: the mirror reports the remote's own
// sync error and refresh time.
func TestSyncRemoteKeepsRemoteSyncState(t *testing.T) {
	remoteSynced := time.Date(2026, 12, 19, 7, 0, 0, 0, time.UTC)
	svc := &fakeScalerService{syncError: "kubecloudscaler CRDs are not installed", lastSynced: remoteSynced}
	portal := remoteScalerPortal(scalerServer(t, svc))
	cli := newScalerPortalClient(t, portal)
	store := seededStore(t)

	rc := runSync(t, cli, portal, store, chain.ChainData{RemoteClient: remoteclient.NewClient(remoteclient.WithRetryAttempts(1))})

	state, _ := store.SyncState(context.Background(), remotePortalName)
	if !strings.Contains(state.Error, "CRDs are not installed") || !state.LastSynced.Equal(remoteSynced) {
		t.Errorf("sync state = %+v, want the remote error and refresh time", state)
	}
	if c := storedCondition(t, cli, remotePortalName); c == nil || c.Status != metav1.ConditionFalse || c.Reason != "RemoteScalersSyncFailed" {
		t.Errorf("condition = %+v, want ScalersSynced=False/RemoteScalersSyncFailed", c)
	}
	if rc.Data.RequeueAfter != 0 {
		t.Errorf("RequeueAfter = %s, want none: the remote chain resyncs", rc.Data.RequeueAfter)
	}
}

func TestSyncRemoteUnsupportedPurges(t *testing.T) {
	portal := remoteScalerPortal(scalerServer(t, nil))
	cli := newScalerPortalClient(t, portal)
	store := seededStore(t)

	rc := runSync(t, cli, portal, store, chain.ChainData{RemoteClient: remoteclient.NewClient()})

	if got := viewNames(t, store, remotePortalName); len(got) != 0 {
		t.Errorf("bucket = %v, want purged", got)
	}
	state, _ := store.SyncState(context.Background(), remotePortalName)
	if !strings.Contains(state.Error, "does not serve scalers") {
		t.Errorf("sync error = %q, want unsupported", state.Error)
	}
	if c := storedCondition(t, cli, remotePortalName); c == nil || c.Reason != "RemoteUnsupported" {
		t.Errorf("condition = %+v, want RemoteUnsupported", c)
	}
	if rc.Data.RequeueAfter != 0 {
		t.Errorf("RequeueAfter = %s, want none for an unsupported remote", rc.Data.RequeueAfter)
	}
}

func TestSyncRemoteFeatureOffSkipsCall(t *testing.T) {
	svc := &fakeScalerService{}
	portal := remoteScalerPortal(scalerServer(t, svc))
	cli := newScalerPortalClient(t, portal)
	store := seededStore(t)

	runSync(t, cli, portal, store, chain.ChainData{
		RemoteClient: remoteclient.NewClient(),
		FetchResult:  &remoteclient.FetchResult{RemoteFeatures: &sreportalv1alpha1.PortalFeaturesStatus{CloudScaler: false}},
	})
	if svc.calls.Load() != 0 {
		t.Errorf("ListScalers called %d times, want 0", svc.calls.Load())
	}
	if got := viewNames(t, store, remotePortalName); len(got) != 0 {
		t.Errorf("bucket = %v, want purged", got)
	}
	if c := storedCondition(t, cli, remotePortalName); c == nil || c.Reason != "RemoteUnsupported" {
		t.Errorf("condition = %+v, want RemoteUnsupported", c)
	}
}

func TestSyncRemoteWithoutClientRecordsError(t *testing.T) {
	portal := remoteScalerPortal("http://unused")
	cli := newScalerPortalClient(t, portal)
	store := seededStore(t)
	runSync(t, cli, portal, store, chain.ChainData{})
	state, _ := store.SyncState(context.Background(), remotePortalName)
	if state.Error == "" {
		t.Error("no sync error without a remote client")
	}
	if got := viewNames(t, store, remotePortalName); len(got) != 1 {
		t.Errorf("bucket = %v, want kept", got)
	}
}

func failingListClient(t *testing.T, listErr error, objs ...client.Object) client.Client {
	t.Helper()
	base := newScalerPortalClient(t, objs...)
	return interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if _, ok := list.(*unstructured.UnstructuredList); ok {
				return listErr
			}
			return c.List(ctx, list, opts...)
		},
	})
}

func TestRefillLocalListErrorDoesNotAbortChain(t *testing.T) {
	ctx := context.Background()
	portal := scalerMainPortal(cloudScalerOn)
	cli := failingListClient(t, errors.New("etcd timeout"), portal)
	store := scalerreadstore.NewStore()
	_ = store.Upsert(ctx, domainscaler.View{Portal: tPortalMain, Kind: kindK8s, Name: oldScalerName})

	r := portalctrl.NewPortalReconciler(cli, cli.Scheme(), remoteclient.NewCache(), nil)
	r.SetScalerWriter(store)
	res, err := r.Reconcile(ctx, ctrl.Request{Namespace: portalNS, Name: tPortalMain})
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if res.RequeueAfter != chain.DefaultRemoteSyncInterval {
		t.Errorf("RequeueAfter = %s, want %s after a refill error", res.RequeueAfter, chain.DefaultRemoteSyncInterval)
	}
	if got := viewNames(t, store, tPortalMain); len(got) != 1 {
		t.Errorf("bucket = %v, want previous list kept", got)
	}
	state, _ := store.SyncState(ctx, tPortalMain)
	if !strings.Contains(state.Error, "etcd timeout") {
		t.Errorf("sync error = %q", state.Error)
	}
	got := &sreportalv1alpha1.Portal{}
	if err := cli.Get(ctx, types.NamespacedName{Namespace: portalNS, Name: tPortalMain}, got); err != nil {
		t.Fatal(err)
	}
	if c := meta.FindStatusCondition(got.Status.Conditions, condScalersSynced); c == nil || c.Status != metav1.ConditionFalse {
		t.Errorf("ScalersSynced = %+v, want False", c)
	}
	if c := meta.FindStatusCondition(got.Status.Conditions, "Ready"); c == nil || c.Status != metav1.ConditionTrue {
		t.Errorf("Ready = %+v, want True: UpdateStatus must still run", c)
	}
}

func TestRefillLocalNoMatchRecordsCRDMessage(t *testing.T) {
	ctx := context.Background()
	portal := scalerMainPortal(cloudScalerOn)
	noMatch := &meta.NoKindMatchError{GroupKind: schema.GroupKind{Group: "kubecloudscaler.cloud", Kind: kindK8s}}
	cli := failingListClient(t, noMatch, portal)
	store := scalerreadstore.NewStore()

	res := runSync(t, cli, portal, store, chain.ChainData{})
	state, _ := store.SyncState(ctx, tPortalMain)
	if state.Error != "kubecloudscaler CRDs are not installed" {
		t.Errorf("sync error = %q", state.Error)
	}
	if res.Data.RequeueAfter != 0 {
		t.Errorf("RequeueAfter = %s, want none: the CRD watcher resyncs portals when the CRDs appear", res.Data.RequeueAfter)
	}
	if c := storedCondition(t, cli, tPortalMain); c == nil || c.Status != metav1.ConditionTrue || c.Reason != "CRDsNotInstalled" {
		t.Errorf("condition = %+v, want ScalersSynced=True/CRDsNotInstalled", c)
	}
}

func TestRefillLocalSuccessRecordsSyncAndChildOfMissingFlow(t *testing.T) {
	ctx := context.Background()
	portal := scalerMainPortal(cloudScalerOn)
	orphan := scalerK8sObject("orphan")
	orphan.SetLabels(map[string]string{"flow": "missing-flow"})
	cli := newScalerPortalClient(t, portal, orphan)
	store := scalerreadstore.NewStore()

	runSync(t, cli, portal, store, chain.ChainData{})
	if got := viewNames(t, store, tPortalMain); len(got) != 1 || got[0] != "orphan" {
		t.Errorf("bucket = %v, want the child of a missing Flow as a card", got)
	}
	state, _ := store.SyncState(ctx, tPortalMain)
	if state.Error != "" || state.LastSynced.IsZero() {
		t.Errorf("sync state = %+v", state)
	}
	if c := storedCondition(t, cli, tPortalMain); c == nil || c.Status != metav1.ConditionTrue {
		t.Errorf("condition = %+v, want True", c)
	}

	// Disabling the feature purges the bucket, its sync state and the condition.
	portal.Spec.Features.CloudScaler = new(cloudScalerOff)
	runSync(t, cli, portal, store, chain.ChainData{})
	if c := storedCondition(t, cli, tPortalMain); c != nil {
		t.Errorf("condition = %+v, want removed", c)
	}
	if state, _ := store.SyncState(ctx, tPortalMain); state != (domainscaler.SyncState{}) {
		t.Errorf("sync state = %+v, want cleared", state)
	}
}

// TestSyncScalersSkipsPortalOutsideNamespace: buckets are keyed by portal
// name; a same-name Portal in another namespace must not purge them.
func TestSyncScalersSkipsPortalOutsideNamespace(t *testing.T) {
	ctx := context.Background()
	stray := scalerMainPortal(cloudScalerOff)
	stray.Namespace = "team-x"
	cli := newScalerPortalClient(t, stray)
	store := scalerreadstore.NewStore()
	if err := store.Upsert(ctx, domainscaler.View{Portal: tPortalMain, Kind: kindK8s, Name: standaloneK8s}); err != nil {
		t.Fatal(err)
	}

	runSync(t, cli, stray, store, chain.ChainData{ScalerNamespace: portalNS})

	if got := viewNames(t, store, tPortalMain); len(got) != 1 {
		t.Fatalf("main bucket = %v, want untouched by a Portal of another namespace", got)
	}
	// The bucket is not closed either: the real main portal still writes.
	if err := store.Upsert(ctx, domainscaler.View{Portal: tPortalMain, Kind: kindK8s, Name: oldScalerName}); err != nil {
		t.Fatal(err)
	}
	if got := viewNames(t, store, tPortalMain); len(got) != 2 {
		t.Errorf("main bucket = %v, want still open", got)
	}
}
