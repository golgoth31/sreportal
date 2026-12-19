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

	"github.com/stretchr/testify/require"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	scalerstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
)

const (
	kindK8s           = "K8s"
	scalerNightly     = "nightly"
	scalerNightwatch  = "nightwatch"
	scalerOther       = "other"
	portalProduction  = "production"
	keySearch         = "search"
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
			Kind: kindDeployments, Namespace: "prod", Name: keyAPI, Detail: detailTimeout,
		}},
	}))

	server := NewScalerServer(store)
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

	server := NewScalerServer(store)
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

	server := NewScalerServer(store)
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
