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
	"strconv"
	"strings"
	"time"

	domainportal "github.com/golgoth31/sreportal/internal/domain/portal"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	"github.com/mark3labs/mcp-go/mcp"
)

// defaultScalerPortal is the portal listed when the portal argument is empty.
const defaultScalerPortal = "main"

func (s *Server) registerScalerTools() {
	s.mcpServer.AddTool(
		readOnlyTool("list_scalers", "List scalers",
			"List kubecloudscaler resources projected for a portal. "+
				"Returns K8s, Gcp, and Flow cards with current period, ready status, "+
				"success and failure rows, Flow steps, schedule errors, and the "+
				"portal's last sync time and sync error.",
			mcp.WithString("portal",
				mcp.Description("Portal name (defaults to main)"),
			),
			mcp.WithString("search",
				mcp.Description("Search in scaler name (substring match)"),
			),
			mcp.WithString("kind",
				mcp.Description("Filter by kind: K8s, Gcp, or Flow"),
			),
			mcp.WithBoolean("failing_only",
				mcp.Description("When true, keep only failing scalers: failed rows, "+
					"a Flow step with failures, or a Ready condition of False"),
			),
			mcp.WithNumber("limit", mcp.Description("Page size, default 50, max 200")),
			mcp.WithString("cursor", mcp.Description("Opaque cursor from the previous page")),
		),
		withToolMetrics("list_scalers", s.handleListScalers),
	)
}

// ScalerResourceResult is one success or failure row in MCP output.
type ScalerResourceResult struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
	Detail    string `json:"detail,omitempty"`
}

// ScalerPeriodResult is one scheduling window in MCP output.
type ScalerPeriodResult struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Timezone    string   `json:"timezone,omitempty"`
	Recurring   bool     `json:"recurring,omitempty"`
	Days        []string `json:"days,omitempty"`
	Start       string   `json:"start,omitempty"`
	End         string   `json:"end,omitempty"`
	Once        bool     `json:"once,omitempty"`
	Reverse     bool     `json:"reverse,omitempty"`
	GracePeriod string   `json:"grace_period,omitempty"`
	Approximate bool     `json:"approximate,omitempty"`
}

// ScalerStepResult is one Flow step in MCP output.
type ScalerStepResult struct {
	Name         string                 `json:"name"`
	Kind         string                 `json:"kind"`
	PeriodType   string                 `json:"period_type,omitempty"`
	PeriodName   string                 `json:"period_name,omitempty"`
	Ready        string                 `json:"ready,omitempty"`
	SuccessCount int32                  `json:"success_count"`
	FailedCount  int32                  `json:"failed_count"`
	Failed       []ScalerResourceResult `json:"failed,omitempty"`
}

// ScalerResult is one projected scaler card in MCP output.
type ScalerResult struct {
	Portal             string                 `json:"portal"`
	Kind               string                 `json:"kind"`
	Name               string                 `json:"name"`
	UID                string                 `json:"uid,omitempty"`
	DryRun             bool                   `json:"dry_run,omitempty"`
	Stale              bool                   `json:"stale,omitempty"`
	Approximate        bool                   `json:"approximate,omitempty"`
	Generation         int64                  `json:"generation,omitempty"`
	ObservedGeneration int64                  `json:"observed_generation,omitempty"`
	Ready              string                 `json:"ready,omitempty"`
	ReadyReason        string                 `json:"ready_reason,omitempty"`
	ReadyMessage       string                 `json:"ready_message,omitempty"`
	PeriodType         string                 `json:"period_type,omitempty"`
	PeriodName         string                 `json:"period_name,omitempty"`
	LastTransition     string                 `json:"last_transition,omitempty"`
	NextTransition     string                 `json:"next_transition,omitempty"`
	InWindow           bool                   `json:"in_window,omitempty"`
	ResourceTypes      []string               `json:"resource_types,omitempty"`
	Namespaces         []string               `json:"namespaces,omitempty"`
	ExcludeNamespaces  []string               `json:"exclude_namespaces,omitempty"`
	ProjectID          string                 `json:"project_id,omitempty"`
	Region             string                 `json:"region,omitempty"`
	Periods            []ScalerPeriodResult   `json:"periods,omitempty"`
	Success            []ScalerResourceResult `json:"success,omitempty"`
	Failed             []ScalerResourceResult `json:"failed,omitempty"`
	Steps              []ScalerStepResult     `json:"steps,omitempty"`
	SuccessCount       int32                  `json:"success_count"`
	FailedCount        int32                  `json:"failed_count"`
	Failing            bool                   `json:"failing"`
	ScheduleError      string                 `json:"schedule_error,omitempty"`
	NextTransitionTZ   string                 `json:"next_transition_timezone,omitempty"`
}

// ScalerListResult is the list_scalers output: the portal's cards and its
// sync state.
type ScalerListResult struct {
	Portal     string         `json:"portal"`
	LastSynced string         `json:"last_synced,omitempty"`
	SyncError  string         `json:"sync_error,omitempty"`
	Items      []ScalerResult `json:"items"`
	Total      int            `json:"total"`
	Count      int            `json:"count"`
	HasMore    bool           `json:"has_more"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

func (s *Server) handleListScalers(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	portal := request.GetString("portal", "")
	if portal == "" {
		portal = defaultScalerPortal
	}

	enabled, err := s.cloudScalerEnabled(ctx, portal)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to read portal %q: %v", portal, err)), nil
	}
	if !enabled {
		return mcp.NewToolResultText(fmt.Sprintf("The cloudScaler feature is disabled on portal %q.", portal)), nil
	}

	search := request.GetString("search", "")
	kind := request.GetString("kind", "")
	failingOnly := request.GetBool("failing_only", false)
	limit, offset, fingerprint, err := resolveListPage(request, "list_scalers", map[string]string{
		argPortal:      portal,
		argSearch:      search,
		"kind":         kind,
		"failing_only": strconv.FormatBool(failingOnly),
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	views, err := s.scalerReader.List(ctx, portal)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list scalers: %v", err)), nil
	}
	state, err := s.scalerReader.SyncState(ctx, portal)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to read scaler sync state: %v", err)), nil
	}

	out := ScalerListResult{Portal: portal, SyncError: state.Error, Items: make([]ScalerResult, 0, len(views))}
	if !state.LastSynced.IsZero() {
		out.LastSynced = state.LastSynced.UTC().Format(time.RFC3339)
	}
	for _, v := range views {
		if !matchesScalerView(v, search, kind, failingOnly) {
			continue
		}
		out.Items = append(out.Items, toScalerResult(v))
	}

	if len(out.Items) == 0 && out.SyncError == "" {
		return mcp.NewToolResultText("No scalers found matching the criteria."), nil
	}

	sortScalerResults(out.Items)
	page := applyListPage(out.Items, limit, offset, fingerprint)
	out.Items = page.Items
	out.Total = page.Total
	out.Count = page.Count
	out.HasMore = page.HasMore
	out.NextCursor = page.NextCursor

	jsonBytes, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal results: %v", err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Found %d scaler(s):\n\n%s", page.Count, string(jsonBytes))), nil
}

// cloudScalerEnabled reports whether portal has the cloudScaler feature. Like
// the ScalerService gate, it is true without a portal reader or when the
// portal is unknown.
func (s *Server) cloudScalerEnabled(ctx context.Context, portal string) (bool, error) {
	if s.portalReader == nil {
		return true, nil
	}
	portals, err := s.portalReader.List(ctx, domainportal.PortalFilters{})
	if err != nil {
		return false, err
	}
	for _, p := range portals {
		if p.Name == portal {
			return p.Features.CloudScaler, nil
		}
	}
	return true, nil
}

func matchesScalerView(v domainscaler.View, search, kind string, failingOnly bool) bool {
	if kind != "" && v.Kind != kind {
		return false
	}
	if search != "" && !strings.Contains(strings.ToLower(v.Name), strings.ToLower(search)) {
		return false
	}
	if failingOnly && !v.HasFailures() {
		return false
	}
	return true
}

func toScalerResult(v domainscaler.View) ScalerResult {
	r := ScalerResult{
		Portal:             v.Portal,
		Kind:               v.Kind,
		Name:               v.Name,
		UID:                v.UID,
		DryRun:             v.DryRun,
		Stale:              v.Stale,
		Approximate:        v.Approximate,
		Generation:         v.Generation,
		ObservedGeneration: v.ObservedGeneration,
		Ready:              v.Ready.Status,
		ReadyReason:        v.Ready.Reason,
		ReadyMessage:       v.Ready.Message,
		PeriodType:         v.PeriodType,
		PeriodName:         v.PeriodName,
		InWindow:           v.InWindow,
		ResourceTypes:      v.ResourceTypes,
		Namespaces:         v.Namespaces,
		ExcludeNamespaces:  v.ExcludeNamespaces,
		ProjectID:          v.ProjectID,
		Region:             v.Region,
		Periods:            toScalerPeriods(v.Periods),
		Success:            toScalerResources(v.Success),
		Failed:             toScalerResources(v.Failed),
		Steps:              toScalerSteps(v.Steps),
	}
	r.SuccessCount, r.FailedCount = v.CardCounts()
	r.Failing = v.HasFailures()
	r.ScheduleError = v.ScheduleError
	r.NextTransitionTZ = v.NextTransitionTimezone
	if !v.LastTransition.IsZero() {
		r.LastTransition = v.LastTransition.UTC().Format(time.RFC3339)
	}
	if !v.NextTransition.IsZero() {
		r.NextTransition = v.NextTransition.UTC().Format(time.RFC3339)
	}
	return r
}

func toScalerPeriods(in []domainscaler.PeriodWindow) []ScalerPeriodResult {
	if len(in) == 0 {
		return nil
	}
	out := make([]ScalerPeriodResult, 0, len(in))
	for _, p := range in {
		out = append(out, ScalerPeriodResult{
			Name:        p.Name,
			Type:        p.Type,
			Timezone:    p.Timezone,
			Recurring:   p.Recurring,
			Days:        p.Days,
			Start:       p.Start,
			End:         p.End,
			Once:        p.Once,
			Reverse:     p.Reverse,
			GracePeriod: p.GracePeriod,
			Approximate: p.IsApproximate(),
		})
	}
	return out
}

func toScalerResources(in []domainscaler.ResourceResult) []ScalerResourceResult {
	if len(in) == 0 {
		return nil
	}
	out := make([]ScalerResourceResult, 0, len(in))
	for _, r := range in {
		out = append(out, ScalerResourceResult{
			Kind:      r.Kind,
			Namespace: r.Namespace,
			Name:      r.Name,
			Detail:    r.Detail,
		})
	}
	return out
}

func toScalerSteps(in []domainscaler.Step) []ScalerStepResult {
	if len(in) == 0 {
		return nil
	}
	out := make([]ScalerStepResult, 0, len(in))
	for _, s := range in {
		out = append(out, ScalerStepResult{
			Name:         s.Name,
			Kind:         s.Kind,
			PeriodType:   s.PeriodType,
			PeriodName:   s.PeriodName,
			Ready:        s.Ready,
			SuccessCount: s.SuccessCount,
			FailedCount:  s.FailedCount,
			Failed:       toScalerResources(s.Failed),
		})
	}
	return out
}
