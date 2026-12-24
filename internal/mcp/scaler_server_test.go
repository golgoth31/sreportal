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

package mcp

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	domainportal "github.com/golgoth31/sreportal/internal/domain/portal"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	portalstore "github.com/golgoth31/sreportal/internal/readstore/portal"
	scalerstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
)

const (
	kindK8s           = "K8s"
	scalerNightly     = "nightly"
	scalerNightwatch  = "nightwatch"
	scalerOther       = "other"
	portalProduction  = "production"
	keySearch         = argSearch
	keyPortal         = "portal"
	keyFailingOnly    = "failing_only"
	toolListScalers   = "list_scalers"
	kindFlow          = "Flow"
	scalerFullEnv     = "full-env-downscale"
	scalerHealthyFlow = "healthy-flow"
	kindDeployments   = "deployments"
	nsStaging         = "staging"
	detailTimeout     = "timeout"
	stepApps          = "apps"
)

func TestListScalersTool(t *testing.T) {
	store := scalerstore.NewStore()
	ctx := context.Background()
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: portalMain,
		Kind:   kindK8s,
		Name:   scalerNightly,
		Failed: []domainscaler.ResourceResult{{
			Kind: kindDeployments, Namespace: nsStaging, Name: keyAPI, Detail: detailTimeout,
		}},
	}))
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: portalMain,
		Kind:   kindK8s,
		Name:   scalerNightwatch,
	}))
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: portalProduction,
		Kind:   kindK8s,
		Name:   scalerOther,
		Failed: []domainscaler.ResourceResult{{
			Kind: kindDeployments, Namespace: portalProd, Name: keyAPI, Detail: detailTimeout,
		}},
	}))

	server := newTestServer(Readers{Scalers: store})
	result, err := server.handleListScalers(ctx, newCallToolRequest(toolListScalers, map[string]any{
		keyPortal:      portalMain,
		keyFailingOnly: true,
		keySearch:      "night",
	}))
	require.NoError(t, err)
	require.False(t, isErrorResult(result))

	text := extractTextContent(result)
	require.Contains(t, text, scalerNightly)
	require.NotContains(t, text, scalerNightwatch)
	require.NotContains(t, text, scalerOther)
}

func TestListScalersToolKeepsFlowStepFailures(t *testing.T) {
	store := scalerstore.NewStore()
	ctx := context.Background()
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: portalMain,
		Kind:   kindFlow,
		Name:   scalerFullEnv,
		Steps: []domainscaler.Step{{
			Name:        stepApps,
			Kind:        kindK8s,
			FailedCount: 1,
			Failed: []domainscaler.ResourceResult{{
				Kind: kindDeployments, Namespace: nsStaging, Name: keyAPI, Detail: detailTimeout,
			}},
		}},
	}))
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: portalMain,
		Kind:   kindFlow,
		Name:   scalerHealthyFlow,
		Steps: []domainscaler.Step{{
			Name: stepApps,
			Kind: kindK8s,
		}},
	}))

	server := newTestServer(Readers{Scalers: store})
	result, err := server.handleListScalers(ctx, newCallToolRequest(toolListScalers, map[string]any{
		keyPortal:      portalMain,
		keyFailingOnly: true,
	}))
	require.NoError(t, err)
	require.False(t, isErrorResult(result))

	text := extractTextContent(result)
	require.Contains(t, text, scalerFullEnv)
	require.NotContains(t, text, scalerHealthyFlow)
}

func TestListScalersToolFlowCountsFromSteps(t *testing.T) {
	store := scalerstore.NewStore()
	ctx := context.Background()
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: portalMain,
		Kind:   kindFlow,
		Name:   scalerFullEnv,
		Steps: []domainscaler.Step{{
			Name:         stepApps,
			Kind:         kindK8s,
			SuccessCount: 12,
			FailedCount:  0,
			Failed: []domainscaler.ResourceResult{{
				Kind: kindDeployments, Namespace: nsStaging, Name: keyAPI, Detail: detailTimeout,
			}},
		}},
	}))

	server := newTestServer(Readers{Scalers: store})
	result, err := server.handleListScalers(ctx, newCallToolRequest(toolListScalers, map[string]any{
		keyPortal: portalMain,
	}))
	require.NoError(t, err)
	require.False(t, isErrorResult(result))

	text := extractTextContent(result)
	require.Contains(t, text, scalerFullEnv)
	require.Contains(t, text, `"success_count": 12`)
	require.Contains(t, text, `"failed_count": 1`)
}

func TestListScalersToolDefaultsToMainAndShowsDetails(t *testing.T) {
	store := scalerstore.NewStore()
	ctx := context.Background()
	next := time.Date(2026, 12, 19, 18, 0, 0, 0, time.UTC)
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal:                 portalMain,
		Kind:                   kindK8s,
		Name:                   scalerNightly,
		Ready:                  domainscaler.ReadyView{Status: domainscaler.ReadyFalse, Reason: "ScalingFailed"},
		NextTransition:         next,
		NextTransitionTimezone: "Europe/Paris",
		ScheduleError:          "",
		Periods: []domainscaler.PeriodWindow{{
			Name: "night", Type: domainscaler.PeriodDown, Timezone: "Europe/Paris",
			Recurring: true, Days: []string{"mon"}, Start: "19:00", End: "07:00", Once: true,
		}},
	}))
	require.NoError(t, store.Upsert(ctx, domainscaler.View{
		Portal: portalMain, Kind: kindK8s, Name: scalerOther, ScheduleError: `period "x": bad day`,
	}))
	require.NoError(t, store.RecordSync(ctx, portalMain, domainscaler.SyncState{
		LastSynced: next, Error: "kubecloudscaler CRDs are not installed",
	}))

	server := newTestServer(Readers{Scalers: store})
	result, err := server.handleListScalers(ctx, newCallToolRequest(toolListScalers, map[string]any{}))
	require.NoError(t, err)
	require.False(t, isErrorResult(result))
	text := extractTextContent(result)
	require.Contains(t, text, `"portal": "main"`)
	require.Contains(t, text, `"failing": true`)
	require.Contains(t, text, `"approximate": true`)
	require.Contains(t, text, `"next_transition": "2026-12-19T18:00:00Z"`)
	require.Contains(t, text, `"next_transition_timezone": "Europe/Paris"`)
	require.Contains(t, text, `bad day`)
	require.Contains(t, text, `"sync_error": "kubecloudscaler CRDs are not installed"`)
	require.Contains(t, text, `"last_synced": "2026-12-19T18:00:00Z"`)

	// failing_only uses the single failure rule: Ready=False counts.
	result, err = server.handleListScalers(ctx, newCallToolRequest(toolListScalers, map[string]any{keyFailingOnly: true}))
	require.NoError(t, err)
	text = extractTextContent(result)
	require.Contains(t, text, scalerNightly)
	require.NotContains(t, text, `"name": "`+scalerOther+`"`)
}

func TestListScalersToolGatesOnFeature(t *testing.T) {
	store := scalerstore.NewStore()
	ctx := context.Background()
	require.NoError(t, store.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: scalerNightly}))
	portals := portalstore.NewPortalStore()
	require.NoError(t, portals.Replace(ctx, "ns/main", domainportal.PortalView{Name: portalMain, Main: true}))

	server := newTestServer(Readers{Scalers: store, Portal: portals})
	result, err := server.handleListScalers(ctx, newCallToolRequest(toolListScalers, map[string]any{keyPortal: portalMain}))
	require.NoError(t, err)
	text := extractTextContent(result)
	require.Contains(t, text, "disabled")
	require.NotContains(t, text, scalerNightly)

	require.NoError(t, portals.Replace(ctx, "ns/main", domainportal.PortalView{
		Name: portalMain, Main: true, Features: domainportal.PortalFeatures{CloudScaler: true},
	}))
	result, err = server.handleListScalers(ctx, newCallToolRequest(toolListScalers, map[string]any{}))
	require.NoError(t, err)
	require.Contains(t, extractTextContent(result), scalerNightly)

	result, err = server.handleListScalers(ctx, newCallToolRequest(toolListScalers, map[string]any{keyPortal: "unknown"}))
	require.NoError(t, err)
	require.Contains(t, extractTextContent(result), "No scalers found")

	require.NoError(t, portals.Replace(ctx, "ns/production", domainportal.PortalView{Name: portalProduction}))
	result, err = server.handleListScalers(ctx, newCallToolRequest(toolListScalers, map[string]any{keyPortal: portalProduction}))
	require.NoError(t, err)
	require.Equal(t, `The cloudScaler feature is disabled on portal "production".`, extractTextContent(result))
}
