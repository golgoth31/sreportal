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
	"encoding/json"
	"fmt"
	"strings"

	domainalertmanager "github.com/golgoth31/sreportal/internal/domain/alertmanagerreadmodel"
	"github.com/mark3labs/mcp-go/mcp"
)

// registerAlertTools registers alert-related MCP tools.
func (s *Server) registerAlertTools() {
	s.mcpServer.AddTool(
		readOnlyTool("list_alerts", "List alerts",
			"List Alertmanager resources in the SRE Portal with their alerts and silences. "+
				"Returns alerts in every state unless state is set; use state=active for firing alerts.",
			mcp.WithString("portal",
				mcp.Description("Filter by portal name (portalRef)"),
			),
			mcp.WithString("namespace",
				mcp.Description("Filter by Kubernetes namespace"),
			),
			mcp.WithString("search",
				mcp.Description("Search in label or annotation values (substring match)"),
			),
			mcp.WithString("state",
				mcp.Description("Filter by alert state: active, suppressed, or unprocessed"),
			),
			withLimit(),
			withCursor(),
		),
		withToolMetrics("list_alerts", s.handleListAlerts),
	)
}

// AlertResult represents a single alert in the list results.
type AlertResult struct {
	Fingerprint string            `json:"fingerprint"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations,omitempty"`
	State       string            `json:"state"`
	StartsAt    string            `json:"starts_at"`
	EndsAt      string            `json:"ends_at,omitempty"`
	UpdatedAt   string            `json:"updated_at"`
	AlertName   string            `json:"alertname,omitempty"`
	Receivers   []string          `json:"receivers,omitempty"`
	SilencedBy  []string          `json:"silenced_by,omitempty"`
}

// MatcherResult represents a label matcher within a silence.
type MatcherResult struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	IsRegex bool   `json:"is_regex"`
}

// SilenceResult represents a silence from Alertmanager (for identifying silenced alerts).
type SilenceResult struct {
	ID        string          `json:"id"`
	Matchers  []MatcherResult `json:"matchers"`
	StartsAt  string          `json:"starts_at"`
	EndsAt    string          `json:"ends_at"`
	Status    string          `json:"status"`
	CreatedBy string          `json:"created_by"`
	Comment   string          `json:"comment"`
	UpdatedAt string          `json:"updated_at"`
}

// AlertmanagerResult represents an Alertmanager resource with its alerts.
type AlertmanagerResult struct {
	Name              string          `json:"name"`
	Namespace         string          `json:"namespace"`
	PortalRef         string          `json:"portal_ref"`
	LocalURL          string          `json:"local_url"`
	RemoteURL         string          `json:"remote_url,omitempty"`
	Ready             bool            `json:"ready"`
	LastReconcileTime string          `json:"last_reconcile_time,omitempty"`
	Alerts            []AlertResult   `json:"alerts"`
	Silences          []SilenceResult `json:"silences,omitempty"`
}

const timeFormat = "2006-01-02T15:04:05Z07:00"

// handleListAlerts handles the list_alerts tool call.
func (s *Server) handleListAlerts(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	portal := request.GetString("portal", "")
	namespace := request.GetString("namespace", "")
	search := request.GetString("search", "")
	stateFilter := request.GetString("state", "")

	limit, offset, fingerprint, err := resolveListPage(request, "list_alerts", map[string]string{
		argPortal:    portal,
		argNamespace: namespace,
		argSearch:    search,
		"state":      stateFilter,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	filters := domainalertmanager.AlertmanagerFilters{
		Portal:    portal,
		Namespace: namespace,
	}

	views, err := s.alertReader.List(ctx, filters)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list Alertmanager resources: %v", err)), nil
	}

	searchLower := strings.ToLower(search)
	results := alertmanagerResultsFromViews(views, func(a domainalertmanager.AlertView) bool {
		return (stateFilter == "" || a.State == stateFilter) &&
			(search == "" || matchesAlertSearch(a, searchLower))
	})

	if len(results) == 0 {
		return mcp.NewToolResultText("No Alertmanager resources or alerts found matching the criteria."), nil
	}

	page := applyListPage(results, limit, offset, fingerprint)

	jsonBytes, err := json.MarshalIndent(page, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal results: %v", err)), nil
	}

	return mcp.NewToolResultText(foundText("Alertmanager resource(s)", page.Count, page.Total, jsonBytes)), nil
}

func matchesAlertSearch(a domainalertmanager.AlertView, searchLower string) bool {
	for _, v := range a.Labels {
		if strings.Contains(strings.ToLower(v), searchLower) {
			return true
		}
	}
	for _, v := range a.Annotations {
		if strings.Contains(strings.ToLower(v), searchLower) {
			return true
		}
	}
	return false
}
