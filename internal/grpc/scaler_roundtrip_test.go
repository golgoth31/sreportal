package grpc_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	svcgrpc "github.com/golgoth31/sreportal/internal/grpc"
	scalerv1 "github.com/golgoth31/sreportal/internal/grpc/gen/sreportal/v1"
	"github.com/golgoth31/sreportal/internal/grpc/gen/sreportal/v1/sreportalv1connect"
	scalerstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
	"github.com/golgoth31/sreportal/internal/remoteclient"
)

const tPeriodNight = "night"

func serveScalers(t *testing.T, register func(*connect.Server)) string {
	t.Helper()
	mux := http.NewServeMux()
	srv := connect.NewServer()
	register(srv)
	connecthttp.Mount(mux, srv, connecthttp.WithReadMaxBytes(0))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestScalerRemoteRoundTrip(t *testing.T) {
	ctx := context.Background()
	last := time.Date(2026, 12, 19, 7, 0, 0, 0, time.UTC)
	next := time.Date(2026, 12, 19, 18, 0, 0, 0, time.UTC)
	views := []domainscaler.View{
		{
			Portal: tPortalMain, Kind: tKindFlow, Name: tScalerFullEnv, UID: "u1",
			Approximate: true, Generation: 3, ObservedGeneration: 2, Stale: true,
			Ready:      domainscaler.ReadyView{Status: domainscaler.ReadyFalse, Reason: "ScalingFailed", Message: "m"},
			PeriodType: domainscaler.PeriodDown, PeriodName: tPeriodNight,
			LastTransition: last, NextTransition: next, NextTransitionTimezone: "Europe/Paris",
			InWindow: true,
			Periods: []domainscaler.PeriodWindow{{
				Name: tPeriodNight, Type: domainscaler.PeriodDown, Timezone: "Europe/Paris", Recurring: true,
				Days: []string{"mon", "fri"}, Start: "19:00", End: "07:00", Once: true, GracePeriod: "5m",
			}},
			Failed: []domainscaler.ResourceResult{{Kind: tKindDeployments, Namespace: tNsStaging, Name: tNameAPI, Detail: tDetailTimeout}},
			Steps: []domainscaler.Step{{
				Name: tStepApps, Kind: tKindK8s, PeriodType: domainscaler.PeriodDown, PeriodName: tPeriodNight, Ready: "False",
				SuccessCount: 2, FailedCount: 1,
				Failed: []domainscaler.ResourceResult{{Kind: tKindDeployments, Name: tNameAPI, Detail: tDetailTimeout}},
			}},
		},
		{Portal: tPortalMain, Kind: tKindFlow, Name: tScalerHealthyFlow, Steps: []domainscaler.Step{}},
		{
			Portal: tPortalMain, Kind: tKindK8s, Name: tScalerNightly, DryRun: true,
			ScheduleError: `period "x": invalid day "funday"`,
			ResourceTypes: []string{"deployments"}, Namespaces: []string{tNsStaging}, ExcludeNamespaces: []string{"kube-system"},
			Success: []domainscaler.ResourceResult{{Kind: tKindDeployments, Name: "web", Detail: "scaled"}},
		},
		{Portal: tPortalMain, Kind: "Gcp", Name: "vms", ProjectID: "p", Region: "europe-west1"},
	}
	store := scalerstore.NewStore()
	require.NoError(t, store.ReplacePortal(ctx, tPortalMain, views))

	url := serveScalers(t, func(srv *connect.Server) {
		sreportalv1connect.RegisterScalerServiceHandler(srv, svcgrpc.NewScalerService(store, nil))
	})
	got, err := remoteclient.NewClient(remoteclient.WithRetryAttempts(1)).FetchScalers(ctx, url, tPortalMain)
	require.NoError(t, err)

	want, err := store.List(ctx, tPortalMain)
	require.NoError(t, err)
	require.Equal(t, want, got.Views)
}

type unimplementedScalers struct {
	sreportalv1connect.UnimplementedScalerServiceHandler
	calls *atomic.Int32
}

func (u unimplementedScalers) ListScalers(context.Context, *scalerv1.ListScalersRequest) (*scalerv1.ListScalersResponse, error) {
	u.calls.Add(1)
	return nil, connect.NewError(connect.CodeUnimplemented, "no scalers here")
}

func TestFetchScalersUnimplementedIsUnsupportedWithoutRetry(t *testing.T) {
	calls := &atomic.Int32{}
	url := serveScalers(t, func(srv *connect.Server) {
		sreportalv1connect.RegisterScalerServiceHandler(srv, unimplementedScalers{calls: calls})
	})
	_, err := remoteclient.NewClient(remoteclient.WithRetryAttempts(3), remoteclient.WithRetryDelay(time.Millisecond)).
		FetchScalers(context.Background(), url, tPortalMain)
	require.True(t, errors.Is(err, remoteclient.ErrScalersUnsupported), "err = %v", err)
	require.Equal(t, int32(1), calls.Load())

	// No ScalerService at all (older sreportal) is also unsupported.
	empty := serveScalers(t, func(*connect.Server) {})
	_, err = remoteclient.NewClient(remoteclient.WithRetryAttempts(1)).FetchScalers(context.Background(), empty, tPortalMain)
	require.True(t, errors.Is(err, remoteclient.ErrScalersUnsupported), "err = %v", err)
}

type deniedScalers struct {
	sreportalv1connect.UnimplementedScalerServiceHandler
	calls *atomic.Int32
}

func (d deniedScalers) ListScalers(context.Context, *scalerv1.ListScalersRequest) (*scalerv1.ListScalersResponse, error) {
	d.calls.Add(1)
	return nil, connect.NewError(connect.CodePermissionDenied, "denied")
}

func TestFetchScalersPermanentErrorIsNotRetried(t *testing.T) {
	calls := &atomic.Int32{}
	url := serveScalers(t, func(srv *connect.Server) {
		sreportalv1connect.RegisterScalerServiceHandler(srv, deniedScalers{calls: calls})
	})
	_, err := remoteclient.NewClient(remoteclient.WithRetryAttempts(3), remoteclient.WithRetryDelay(time.Millisecond)).
		FetchScalers(context.Background(), url, tPortalMain)
	require.Error(t, err)
	require.False(t, errors.Is(err, remoteclient.ErrScalersUnsupported))
	require.Equal(t, int32(1), calls.Load())
}

func TestListScalersFailingAndSyncFields(t *testing.T) {
	ctx := context.Background()
	store := scalerstore.NewStore()
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: tPortalMain, Kind: tKindK8s, Name: tScalerNightly,
		Ready: domainscaler.ReadyView{Status: domainscaler.ReadyFalse},
	}))
	require.NoError(t, store.Upsert(ctx, domainscaler.View{Portal: tPortalMain, Kind: tKindK8s, Name: tScalerNightwatch}))
	synced := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	require.NoError(t, store.RecordSync(ctx, tPortalMain, domainscaler.SyncState{LastSynced: synced, Error: "remote down"}))

	svc := svcgrpc.NewScalerService(store, nil)
	resp, err := svc.ListScalers(ctx, &scalerv1.ListScalersRequest{Portal: tPortalMain})
	require.NoError(t, err)
	require.Equal(t, "remote down", resp.SyncError)
	require.True(t, resp.LastSynced.AsTime().Equal(synced))
	require.Len(t, resp.Scalers, 2)
	require.True(t, resp.Scalers[0].Failing)
	require.False(t, resp.Scalers[1].Failing)

	resp, err = svc.ListScalers(ctx, &scalerv1.ListScalersRequest{Portal: tPortalMain, FailingOnly: true})
	require.NoError(t, err)
	require.Len(t, resp.Scalers, 1)
	require.Equal(t, tScalerNightly, resp.Scalers[0].Name)

	resp, err = svc.ListScalers(ctx, &scalerv1.ListScalersRequest{Portal: tPortalProduction})
	require.NoError(t, err)
	require.Nil(t, resp.LastSynced)
	require.Empty(t, resp.SyncError)
}

type mainPortals struct {
	sreportalv1connect.UnimplementedPortalServiceHandler
	portals []*scalerv1.Portal
}

func (m mainPortals) ListPortals(context.Context, *scalerv1.ListPortalsRequest) (*scalerv1.ListPortalsResponse, error) {
	return &scalerv1.ListPortalsResponse{Portals: m.portals}, nil
}

func TestFetchScalersEmptyPortalReadsRemoteMainPortal(t *testing.T) {
	ctx := context.Background()
	store := scalerstore.NewStore()
	require.NoError(t, store.ReplacePortal(ctx, "primary", []domainscaler.View{
		{Portal: "primary", Kind: tKindK8s, Name: tScalerNightly},
	}))

	url := serveScalers(t, func(srv *connect.Server) {
		sreportalv1connect.RegisterScalerServiceHandler(srv, svcgrpc.NewScalerService(store, nil))
		sreportalv1connect.RegisterPortalServiceHandler(srv, mainPortals{portals: []*scalerv1.Portal{
			{Name: "team-a"}, {Name: "primary", Main: true},
		}})
	})
	got, err := remoteclient.NewClient(remoteclient.WithRetryAttempts(1)).FetchScalers(ctx, url, "")
	require.NoError(t, err)
	require.Len(t, got.Views, 1)
	require.Equal(t, tScalerNightly, got.Views[0].Name)
}

func TestFetchScalersEmptyPortalWithoutRemoteMainFails(t *testing.T) {
	url := serveScalers(t, func(srv *connect.Server) {
		sreportalv1connect.RegisterScalerServiceHandler(srv, svcgrpc.NewScalerService(scalerstore.NewStore(), nil))
		sreportalv1connect.RegisterPortalServiceHandler(srv, mainPortals{portals: []*scalerv1.Portal{{Name: "team-a"}}})
	})
	_, err := remoteclient.NewClient(remoteclient.WithRetryAttempts(1)).FetchScalers(context.Background(), url, "")
	require.Error(t, err)
	require.False(t, errors.Is(err, remoteclient.ErrScalersUnsupported))
}
