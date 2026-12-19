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
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
	sreportalv1alpha2 "github.com/golgoth31/sreportal/api/v1alpha2"
	portalctrl "github.com/golgoth31/sreportal/internal/controller/portal"
	scalerctrl "github.com/golgoth31/sreportal/internal/controller/scaler"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	scalerreadstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
	"github.com/golgoth31/sreportal/internal/remoteclient"
)

const (
	portalNS         = "sreportal-system"
	scalerAPI        = "kubecloudscaler.cloud/v1alpha3"
	standaloneK8s    = "nightly-downscale"
	kindK8s          = "K8s"
	cloudScalerOff   = false
	cloudScalerOn    = true
	networkPolicyOff = false
	remotePortalName = "prod-us"
	keptRemoteScaler = "kept-remote"
	unreachableURL   = "http://127.0.0.1:1"
)

func TestFlagOffPurgesAndStaysEmpty(t *testing.T) {
	ctx := context.Background()
	store := scalerreadstore.NewStore()
	if err := store.Upsert(ctx, domainscaler.View{
		Portal: tPortalMain,
		Kind:   kindK8s,
		Name:   standaloneK8s,
	}); err != nil {
		t.Fatalf("seed store: %v", err)
	}

	portal := scalerMainPortal(cloudScalerOff)
	obj := scalerK8sObject(standaloneK8s)
	cli := newScalerPortalClient(t, portal, obj)
	r := portalctrl.NewPortalReconciler(cli, cli.Scheme(), remoteclient.NewCache(), nil)
	r.SetScalerWriter(store)

	if _, err := r.Reconcile(ctx, ctrl.Request{
		Namespace: portalNS,
		Name:      tPortalMain,
	}); err != nil {
		t.Fatalf("Portal reconcile: %v", err)
	}

	views, err := store.List(ctx, tPortalMain)
	if err != nil {
		t.Fatalf("List(main): %v", err)
	}
	if len(views) != 0 {
		t.Fatalf("List(main) after flag off = %+v, want empty", views)
	}

	scalerReconciler := scalerctrl.NewReconciler(cli, store, portalNS)
	if _, err := scalerReconciler.Reconcile(ctx, ctrl.Request{Name: standaloneK8s}); err != nil {
		t.Fatalf("scaler reconcile: %v", err)
	}

	views, err = store.List(ctx, tPortalMain)
	if err != nil {
		t.Fatalf("List(main) after scaler reconcile: %v", err)
	}
	if len(views) != 0 {
		t.Fatalf("List(main) after scaler reconcile = %+v, want empty", views)
	}
}

func TestFlagOnRefills(t *testing.T) {
	ctx := context.Background()
	store := scalerreadstore.NewStore()
	portal := scalerMainPortal(cloudScalerOn)
	obj := scalerK8sObject(standaloneK8s)
	cli := newScalerPortalClient(t, portal, obj)
	r := portalctrl.NewPortalReconciler(cli, cli.Scheme(), remoteclient.NewCache(), nil)
	r.SetScalerWriter(store)

	if _, err := r.Reconcile(ctx, ctrl.Request{
		Namespace: portalNS,
		Name:      tPortalMain,
	}); err != nil {
		t.Fatalf("Portal reconcile: %v", err)
	}

	views, err := store.List(ctx, tPortalMain)
	if err != nil {
		t.Fatalf("List(main): %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("List(main) = %+v, want one scaler", views)
	}
	if views[0].Kind != kindK8s || views[0].Name != standaloneK8s {
		t.Errorf("stored identity = %s/%s, want %s/%s", views[0].Kind, views[0].Name, kindK8s, standaloneK8s)
	}
	if views[0].Portal != tPortalMain {
		t.Errorf("Portal = %q, want %q", views[0].Portal, tPortalMain)
	}
}

func TestSyncScalersSkipsTypedConversionError(t *testing.T) {
	ctx := context.Background()
	store := scalerreadstore.NewStore()
	portal := scalerMainPortal(cloudScalerOn)
	valid := scalerK8sObject(standaloneK8s)
	invalid := scalerK8sObject("bad-scaler")
	if err := unstructured.SetNestedField(invalid.Object, "not-a-bool", "spec", "dryRun"); err != nil {
		t.Fatal(err)
	}
	cli := newScalerPortalClient(t, portal, valid, invalid)
	r := portalctrl.NewPortalReconciler(cli, cli.Scheme(), remoteclient.NewCache(), nil)
	r.SetScalerWriter(store)
	if _, err := r.Reconcile(ctx, ctrl.Request{Namespace: portalNS, Name: tPortalMain}); err != nil {
		t.Fatalf("Portal reconcile: %v", err)
	}
	views, err := store.List(ctx, tPortalMain)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || views[0].Name != standaloneK8s {
		t.Fatalf("List(main) = %+v, want only the valid scaler", views)
	}
	state, err := store.SyncState(ctx, tPortalMain)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(state.Error, "bad-scaler") {
		t.Fatalf("SyncState.Error = %q, want the skipped object", state.Error)
	}
}

func TestPortalDeletePurgesScalerSlice(t *testing.T) {
	ctx := context.Background()
	store := scalerreadstore.NewStore()
	if err := store.Upsert(ctx, domainscaler.View{
		Portal: tPortalMain,
		Kind:   kindK8s,
		Name:   standaloneK8s,
	}); err != nil {
		t.Fatalf("seed store: %v", err)
	}

	cli := newScalerPortalClient(t)
	r := portalctrl.NewPortalReconciler(cli, cli.Scheme(), remoteclient.NewCache(), nil)
	r.SetScalerWriter(store)

	if _, err := r.Reconcile(ctx, ctrl.Request{
		Namespace: portalNS,
		Name:      tPortalMain,
	}); err != nil {
		t.Fatalf("Portal reconcile: %v", err)
	}

	views, err := store.List(ctx, tPortalMain)
	if err != nil {
		t.Fatalf("List(main): %v", err)
	}
	if len(views) != 0 {
		t.Fatalf("List(main) after Portal delete = %+v, want empty", views)
	}
}

func TestRemoteScalerFetchFailureContinuesChain(t *testing.T) {
	ctx := context.Background()
	store := scalerreadstore.NewStore()
	if err := store.Upsert(ctx, domainscaler.View{
		Portal: remotePortalName,
		Kind:   kindK8s,
		Name:   keptRemoteScaler,
	}); err != nil {
		t.Fatalf("seed store: %v", err)
	}
	// The seeded bucket mirrors the remote, from an earlier sync.
	if err := store.RecordSync(ctx, remotePortalName, domainscaler.SyncState{Remote: true}); err != nil {
		t.Fatalf("seed sync state: %v", err)
	}

	portal := &sreportalv1alpha1.Portal{
		Name:      remotePortalName,
		Namespace: portalNS,
		Spec: sreportalv1alpha1.PortalSpec{
			Title: "Remote US",
			Remote: &sreportalv1alpha1.RemotePortalSpec{
				URL:    unreachableURL,
				Portal: tPortalMain,
			},
			Features: &sreportalv1alpha1.PortalFeatures{
				CloudScaler:   new(cloudScalerOn),
				NetworkPolicy: new(networkPolicyOff),
			},
		},
	}
	cli := newScalerPortalClient(t, portal)
	r := portalctrl.NewPortalReconciler(cli, cli.Scheme(), remoteclient.NewCache(remoteclient.WithRetryAttempts(1)), nil)
	r.SetScalerWriter(store)

	if _, err := r.Reconcile(ctx, ctrl.Request{
		Namespace: portalNS,
		Name:      remotePortalName,
	}); err != nil {
		t.Fatalf("Portal reconcile: %v", err)
	}

	views, err := store.List(ctx, remotePortalName)
	if err != nil {
		t.Fatalf("List(%s): %v", remotePortalName, err)
	}
	if len(views) != 1 || views[0].Name != keptRemoteScaler {
		t.Fatalf("List(%s) = %+v, want previous slice kept", remotePortalName, views)
	}
	if state, _ := store.SyncState(ctx, remotePortalName); state.Error == "" {
		t.Errorf("sync state = %+v, want the unreachable remote reported", state)
	}

	got := &sreportalv1alpha1.Portal{}
	if err := cli.Get(ctx, types.NamespacedName{Namespace: portalNS, Name: remotePortalName}, got); err != nil {
		t.Fatalf("get portal: %v", err)
	}
	if got.Status.RemoteSync == nil || got.Status.RemoteSync.LastSyncError == "" {
		t.Fatalf("later chain work did not run: status = %+v", got.Status)
	}
}

func newScalerPortalClient(t *testing.T, objs ...client.Object) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := sreportalv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("v1alpha1 scheme: %v", err)
	}
	if err := sreportalv1alpha2.AddToScheme(scheme); err != nil {
		t.Fatalf("v1alpha2 scheme: %v", err)
	}
	return fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(objs...).
		WithStatusSubresource(&sreportalv1alpha1.Portal{}).
		Build()
}

func scalerMainPortal(cloudScaler bool) *sreportalv1alpha1.Portal {
	return &sreportalv1alpha1.Portal{
		Name:      tPortalMain,
		Namespace: portalNS,
		Spec: sreportalv1alpha1.PortalSpec{
			Title: "Scaler Main",
			Features: &sreportalv1alpha1.PortalFeatures{
				CloudScaler:   new(cloudScaler),
				NetworkPolicy: new(networkPolicyOff),
			},
		},
	}
}

func scalerK8sObject(name string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": scalerAPI,
		"kind":       kindK8s,
		"metadata": map[string]any{
			"name": name,
		},
		"spec": map[string]any{
			"periods": []any{},
		},
	}}
}
