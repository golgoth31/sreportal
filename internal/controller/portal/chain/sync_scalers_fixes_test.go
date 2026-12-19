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
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
	"github.com/golgoth31/sreportal/internal/controller/portal/chain"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	scalerreadstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
	"github.com/golgoth31/sreportal/internal/reconciler"
	"github.com/golgoth31/sreportal/internal/remoteclient"
)

// One object that cannot be decoded must not block the refill of the
// others: the bucket is refreshed without it and the skip is reported.
func TestRefillLocalSkipsUndecodableObject(t *testing.T) {
	ctx := context.Background()
	portal := scalerMainPortal(cloudScalerOn)
	base := newScalerPortalClient(t, portal, scalerK8sObject("good"))
	cli := interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if err := c.List(ctx, list, opts...); err != nil {
				return err
			}
			if ul, ok := list.(*unstructured.UnstructuredList); ok && ul.GetKind() == kindK8s+"List" {
				bad := unstructured.Unstructured{}
				bad.SetAPIVersion("kubecloudscaler.cloud/v1alpha3")
				bad.SetKind(kindK8s) // no name: Decode rejects it
				ul.Items = append(ul.Items, bad)
			}
			return nil
		},
	})
	store := scalerreadstore.NewStore()
	_ = store.Upsert(ctx, domainscaler.View{Portal: tPortalMain, Kind: kindK8s, Name: oldScalerName})

	rc := runSync(t, cli, portal, store, chain.ChainData{})

	if got := viewNames(t, store, tPortalMain); len(got) != 1 || got[0] != "good" {
		t.Fatalf("bucket = %v, want [good]: the refill must go on past a bad object", got)
	}
	state, _ := store.SyncState(ctx, tPortalMain)
	if !strings.Contains(state.Error, "no name") || state.LastSynced.IsZero() {
		t.Errorf("sync state = %+v, want the skip reported and LastSynced set", state)
	}
	if c := storedCondition(t, cli, tPortalMain); c == nil || c.Status != metav1.ConditionFalse || c.Reason != "ScalersPartiallySynced" {
		t.Errorf("condition = %+v, want ScalersSynced=False/ScalersPartiallySynced", c)
	}
	if rc.Data.RequeueAfter != chain.DefaultRemoteSyncInterval {
		t.Errorf("RequeueAfter = %s, want %s", rc.Data.RequeueAfter, chain.DefaultRemoteSyncInterval)
	}
}

func deadRemoteURL(t *testing.T) string {
	t.Helper()
	ts := httptest.NewServer(nil)
	url := ts.URL
	ts.Close()
	return url
}

func runHealthCheck(t *testing.T, cli client.Client, portal *sreportalv1alpha1.Portal, store *scalerreadstore.Store) {
	t.Helper()
	rc := &reconciler.ReconcileContext[*sreportalv1alpha1.Portal, chain.ChainData]{
		Resource: portal,
		Data: chain.ChainData{
			ScalerWriter: store,
			RemoteClient: remoteclient.NewClient(remoteclient.WithRetryAttempts(1), remoteclient.WithTimeout(time.Second)),
		},
	}
	if err := chain.NewHealthCheckRemoteHandler(cli).Handle(context.Background(), rc); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if rc.Result.RequeueAfter == 0 {
		t.Fatal("health check did not fail against a dead remote")
	}
}

// When the remote cannot be reached the chain stops before
// SyncScalersHandler: the scaler list must still report the failure.
func TestRemoteUnreachableRecordsScalerError(t *testing.T) {
	ctx := context.Background()
	portal := remoteScalerPortal(deadRemoteURL(t))
	cli := newScalerPortalClient(t, portal)
	store := seededStore(t)
	synced := time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC)
	_ = store.RecordSync(ctx, remotePortalName, domainscaler.SyncState{LastSynced: synced, Remote: true})

	runHealthCheck(t, cli, portal, store)

	if got := viewNames(t, store, remotePortalName); len(got) != 1 || got[0] != oldScalerName {
		t.Errorf("bucket = %v, want the last remote list kept", got)
	}
	state, _ := store.SyncState(ctx, remotePortalName)
	if state.Error == "" || !state.LastSynced.Equal(synced) || !state.Remote {
		t.Errorf("sync state = %+v, want an error, the previous LastSynced and Remote", state)
	}
	if c := storedCondition(t, cli, remotePortalName); c == nil || c.Status != metav1.ConditionFalse || c.Reason != "RemoteUnreachable" {
		t.Errorf("condition = %+v, want ScalersSynced=False/RemoteUnreachable", c)
	}
}

// A portal switched from local to remote must not show its old local cards
// as the remote's data when the first remote fetch fails.
func TestRemoteUnreachableAfterLocalSwitchPurgesLocalCards(t *testing.T) {
	ctx := context.Background()
	portal := remoteScalerPortal(deadRemoteURL(t))
	cli := newScalerPortalClient(t, portal)
	store := seededStore(t)
	_ = store.RecordSync(ctx, remotePortalName, domainscaler.SyncState{LastSynced: time.Now()}) // local refill

	runHealthCheck(t, cli, portal, store)

	if got := viewNames(t, store, remotePortalName); len(got) != 0 {
		t.Errorf("bucket = %v, want the local cards purged", got)
	}
	state, _ := store.SyncState(ctx, remotePortalName)
	if state.Error == "" || !state.Remote {
		t.Errorf("sync state = %+v, want an error and Remote", state)
	}
}

// A successful remote sync marks the bucket as remote, a local refill as
// local.
func TestSyncMarksBucketMode(t *testing.T) {
	ctx := context.Background()
	svc := &fakeScalerService{}
	portal := remoteScalerPortal(scalerServer(t, svc))
	cli := newScalerPortalClient(t, portal)
	store := seededStore(t)
	runSync(t, cli, portal, store, chain.ChainData{RemoteClient: remoteclient.NewClient(remoteclient.WithRetryAttempts(1))})
	if state, _ := store.SyncState(ctx, remotePortalName); !state.Remote {
		t.Errorf("sync state = %+v, want Remote after a remote sync", state)
	}

	local := scalerMainPortal(cloudScalerOn)
	cli = newScalerPortalClient(t, local, scalerK8sObject("good"))
	_ = store.RecordSync(ctx, tPortalMain, domainscaler.SyncState{Remote: true})
	runSync(t, cli, local, store, chain.ChainData{})
	if state, _ := store.SyncState(ctx, tPortalMain); state.Remote {
		t.Errorf("sync state = %+v, want local after a local refill", state)
	}
}
