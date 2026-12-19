package grpc_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	svcgrpc "github.com/golgoth31/sreportal/internal/grpc"
	scalerv1 "github.com/golgoth31/sreportal/internal/grpc/gen/sreportal/v1"
	scalerstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
)

const (
	tScalerNightly     = "nightly"
	tScalerNightwatch  = "nightwatch"
	tScalerOther       = "other"
	tPortalProduction  = "production"
	tKindK8s           = "K8s"
	tKindFlow          = "Flow"
	tScalerFullEnv     = "full-env-downscale"
	tScalerHealthyFlow = "healthy-flow"
	tKindDeployments   = "deployments"
	tNsStaging         = "staging"
	tDetailTimeout     = "timeout"
	tStepApps          = "apps"
)

func TestListScalersFilters(t *testing.T) {
	store := scalerstore.NewStore()
	ctx := context.Background()
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: tPortalMain,
		Kind:   tKindK8s,
		Name:   tScalerNightly,
		Failed: []domainscaler.ResourceResult{{
			Kind: tKindDeployments, Namespace: tNsStaging, Name: tNameAPI, Detail: tDetailTimeout,
		}},
	}))
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: tPortalMain,
		Kind:   tKindK8s,
		Name:   tScalerNightwatch,
	}))
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: tPortalProduction,
		Kind:   tKindK8s,
		Name:   tScalerOther,
		Failed: []domainscaler.ResourceResult{{
			Kind: tKindDeployments, Namespace: "prod", Name: tNameAPI, Detail: tDetailTimeout,
		}},
	}))

	svc := svcgrpc.NewScalerService(store, nil)
	resp, err := svc.ListScalers(ctx, &scalerv1.ListScalersRequest{
		Portal:      tPortalMain,
		FailingOnly: true,
		Search:      "night",
	})
	require.NoError(t, err)
	require.Len(t, resp.Scalers, 1)
	require.Equal(t, tScalerNightly, resp.Scalers[0].Name)
}

func TestListScalersFailingOnlyKeepsFlowStepFailures(t *testing.T) {
	store := scalerstore.NewStore()
	ctx := context.Background()
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: tPortalMain,
		Kind:   tKindFlow,
		Name:   tScalerFullEnv,
		Steps: []domainscaler.Step{{
			Name:        tStepApps,
			Kind:        tKindK8s,
			FailedCount: 1,
			Failed: []domainscaler.ResourceResult{{
				Kind: tKindDeployments, Namespace: tNsStaging, Name: tNameAPI, Detail: tDetailTimeout,
			}},
		}},
	}))
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: tPortalMain,
		Kind:   tKindFlow,
		Name:   tScalerHealthyFlow,
		Steps: []domainscaler.Step{{
			Name: tStepApps,
			Kind: tKindK8s,
		}},
	}))

	svc := svcgrpc.NewScalerService(store, nil)
	resp, err := svc.ListScalers(ctx, &scalerv1.ListScalersRequest{
		Portal:      tPortalMain,
		FailingOnly: true,
	})
	require.NoError(t, err)
	require.Len(t, resp.Scalers, 1)
	require.Equal(t, tScalerFullEnv, resp.Scalers[0].Name)
	require.Empty(t, resp.Scalers[0].Failed)
}

func TestListScalersFlowCountsFromSteps(t *testing.T) {
	store := scalerstore.NewStore()
	ctx := context.Background()
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: tPortalMain,
		Kind:   tKindFlow,
		Name:   tScalerFullEnv,
		Steps: []domainscaler.Step{{
			Name:         tStepApps,
			Kind:         tKindK8s,
			SuccessCount: 12,
			FailedCount:  0,
			Failed: []domainscaler.ResourceResult{{
				Kind: tKindDeployments, Namespace: tNsStaging, Name: tNameAPI, Detail: tDetailTimeout,
			}},
		}},
	}))

	svc := svcgrpc.NewScalerService(store, nil)
	resp, err := svc.ListScalers(ctx, &scalerv1.ListScalersRequest{Portal: tPortalMain})
	require.NoError(t, err)
	require.Len(t, resp.Scalers, 1)
	require.Empty(t, resp.Scalers[0].Failed)
	require.Equal(t, int32(12), resp.Scalers[0].SuccessCount)
	require.Equal(t, int32(1), resp.Scalers[0].FailedCount)
}

func TestListScalersEmptyWhenNoEntries(t *testing.T) {
	store := scalerstore.NewStore()
	svc := svcgrpc.NewScalerService(store, nil)
	resp, err := svc.ListScalers(context.Background(), &scalerv1.ListScalersRequest{
		Portal: tPortalMain,
	})
	require.NoError(t, err)
	require.Empty(t, resp.Scalers)
}
