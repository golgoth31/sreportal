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

	domaincomponent "github.com/golgoth31/sreportal/internal/domain/component"
	domainincident "github.com/golgoth31/sreportal/internal/domain/incident"
	domainmaint "github.com/golgoth31/sreportal/internal/domain/maintenance"
	"github.com/mark3labs/mcp-go/mcp"
)

const (
	statusOperational = "operational"
	statusUnknown     = "unknown"
)

func (s *Server) registerStatusTools() {
	s.mcpServer.AddTool(
		readOnlyTool("list_components", "List components",
			"List platform components with their operational status from the SRE Portal status page.",
			mcp.WithString("portal", mcp.Description("Filter by portal name (portalRef)")),
			mcp.WithString("group", mcp.Description("Filter by component group name")),
			mcp.WithNumber("limit", mcp.Description("Page size, default 50, max 200")),
			mcp.WithString("cursor", mcp.Description("Opaque cursor from the previous page")),
		),
		withToolMetrics("list_components", s.handleListComponents),
	)

	s.mcpServer.AddTool(
		readOnlyTool("list_maintenances", "List maintenances",
			"List scheduled maintenance windows from the SRE Portal status page.",
			mcp.WithString("portal", mcp.Description("Filter by portal name (portalRef)")),
			mcp.WithString("phase", mcp.Description("Filter by phase: upcoming, in_progress, or completed")),
			mcp.WithNumber("limit", mcp.Description("Page size, default 50, max 200")),
			mcp.WithString("cursor", mcp.Description("Opaque cursor from the previous page")),
		),
		withToolMetrics("list_maintenances", s.handleListMaintenances),
	)

	s.mcpServer.AddTool(
		readOnlyTool("list_incidents", "List incidents",
			"List declared incidents from the SRE Portal status page.",
			mcp.WithString("portal", mcp.Description("Filter by portal name (portalRef)")),
			mcp.WithString("phase", mcp.Description("Filter by phase: investigating, identified, monitoring, or resolved")),
			mcp.WithNumber("limit", mcp.Description("Page size, default 50, max 200")),
			mcp.WithString("cursor", mcp.Description("Opaque cursor from the previous page")),
		),
		withToolMetrics("list_incidents", s.handleListIncidents),
	)

	s.mcpServer.AddTool(
		readOnlyTool("get_platform_status", "Get platform status",
			"Get the overall platform status (aggregated from all components) for a portal.",
			mcp.WithString("portal", mcp.Description("Portal name to check (defaults to all portals)")),
		),
		withToolMetrics("get_platform_status", s.handleGetPlatformStatus),
	)
}

// --- MCP Result types (stable JSON contract, decoupled from domain) ---

// DailyStatusResult is the MCP JSON representation of a daily worst status entry.
type DailyStatusResult struct {
	Date        string `json:"date"`
	WorstStatus string `json:"worst_status"`
}

// ComponentResult is the MCP JSON representation of a platform component.
type ComponentResult struct {
	Name             string              `json:"name"`
	DisplayName      string              `json:"display_name"`
	Description      string              `json:"description,omitempty"`
	Group            string              `json:"group"`
	Link             string              `json:"link,omitempty"`
	PortalRef        string              `json:"portal_ref"`
	DeclaredStatus   string              `json:"declared_status"`
	ComputedStatus   string              `json:"computed_status"`
	ActiveIncidents  int                 `json:"active_incidents"`
	DailyWorstStatus []DailyStatusResult `json:"daily_worst_status,omitempty"`
}

// MaintenanceResult is the MCP JSON representation of a maintenance window.
type MaintenanceResult struct {
	Name           string   `json:"name"`
	Title          string   `json:"title"`
	Description    string   `json:"description,omitempty"`
	PortalRef      string   `json:"portal_ref"`
	Components     []string `json:"components,omitempty"`
	ScheduledStart string   `json:"scheduled_start"`
	ScheduledEnd   string   `json:"scheduled_end"`
	AffectedStatus string   `json:"affected_status"`
	Phase          string   `json:"phase"`
}

// IncidentUpdateResult is the MCP JSON representation of a single incident timeline entry.
type IncidentUpdateResult struct {
	Timestamp string `json:"timestamp"`
	Phase     string `json:"phase"`
	Message   string `json:"message"`
}

// IncidentResult is the MCP JSON representation of an incident.
type IncidentResult struct {
	Name            string                 `json:"name"`
	Title           string                 `json:"title"`
	PortalRef       string                 `json:"portal_ref"`
	Components      []string               `json:"components,omitempty"`
	Severity        string                 `json:"severity"`
	CurrentPhase    string                 `json:"current_phase"`
	Updates         []IncidentUpdateResult `json:"updates,omitempty"`
	StartedAt       string                 `json:"started_at,omitempty"`
	ResolvedAt      string                 `json:"resolved_at,omitempty"`
	DurationMinutes int                    `json:"duration_minutes,omitempty"`
}

func (s *Server) handleListComponents(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	portal := request.GetString("portal", "")
	group := request.GetString("group", "")
	limit, offset, fingerprint, err := resolveListPage(request, "list_components", map[string]string{
		argPortal: portal,
		"group":   group,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	opts := domaincomponent.ListOptions{
		PortalRef: portal,
		Group:     group,
	}

	views, err := s.componentReader.List(ctx, opts)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list components: %v", err)), nil
	}

	if len(views) == 0 {
		return mcp.NewToolResultText("No components found."), nil
	}

	results := make([]ComponentResult, 0, len(views))
	for _, v := range views {
		cr := ComponentResult{
			Name:            v.Name,
			DisplayName:     v.DisplayName,
			Description:     v.Description,
			Group:           v.Group,
			Link:            v.Link,
			PortalRef:       v.PortalRef,
			DeclaredStatus:  string(v.DeclaredStatus),
			ComputedStatus:  string(v.ComputedStatus),
			ActiveIncidents: v.ActiveIncidents,
		}
		if len(v.DailyWorstStatus) > 0 {
			cr.DailyWorstStatus = make([]DailyStatusResult, len(v.DailyWorstStatus))
			for j, d := range v.DailyWorstStatus {
				cr.DailyWorstStatus[j] = DailyStatusResult{
					Date:        d.Date,
					WorstStatus: string(d.WorstStatus),
				}
			}
		}
		results = append(results, cr)
	}

	sortComponentResults(results)
	page := applyListPage(results, limit, offset, fingerprint)

	jsonBytes, err := json.MarshalIndent(page, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal: %v", err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Found %d component(s):\n\n%s", page.Count, string(jsonBytes))), nil
}

func (s *Server) handleListMaintenances(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	portal := request.GetString("portal", "")
	phase := request.GetString("phase", "")
	limit, offset, fingerprint, err := resolveListPage(request, "list_maintenances", map[string]string{
		argPortal: portal,
		"phase":   phase,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	opts := domainmaint.ListOptions{
		PortalRef: portal,
		Phase:     domainmaint.MaintenancePhase(phase),
	}

	views, err := s.maintenanceReader.List(ctx, opts)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list maintenances: %v", err)), nil
	}

	if len(views) == 0 {
		return mcp.NewToolResultText("No maintenances found."), nil
	}

	results := make([]MaintenanceResult, 0, len(views))
	for _, v := range views {
		results = append(results, MaintenanceResult{
			Name:           v.Name,
			Title:          v.Title,
			Description:    v.Description,
			PortalRef:      v.PortalRef,
			Components:     v.Components,
			ScheduledStart: v.ScheduledStart.Format(timeFormat),
			ScheduledEnd:   v.ScheduledEnd.Format(timeFormat),
			AffectedStatus: v.AffectedStatus,
			Phase:          string(v.Phase),
		})
	}

	sortMaintenanceResults(results)
	page := applyListPage(results, limit, offset, fingerprint)

	jsonBytes, err := json.MarshalIndent(page, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal: %v", err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Found %d maintenance(s):\n\n%s", page.Count, string(jsonBytes))), nil
}

func (s *Server) handleListIncidents(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	portal := request.GetString("portal", "")
	phase := request.GetString("phase", "")
	limit, offset, fingerprint, err := resolveListPage(request, "list_incidents", map[string]string{
		argPortal: portal,
		"phase":   phase,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	opts := domainincident.ListOptions{
		PortalRef: portal,
		Phase:     domainincident.IncidentPhase(phase),
	}

	views, err := s.incidentReader.List(ctx, opts)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list incidents: %v", err)), nil
	}

	if len(views) == 0 {
		return mcp.NewToolResultText("No incidents found."), nil
	}

	results := make([]IncidentResult, 0, len(views))
	for _, v := range views {
		updates := make([]IncidentUpdateResult, 0, len(v.Updates))
		for _, u := range v.Updates {
			updates = append(updates, IncidentUpdateResult{
				Timestamp: u.Timestamp.Format(timeFormat),
				Phase:     string(u.Phase),
				Message:   u.Message,
			})
		}
		startedAt := ""
		if !v.StartedAt.IsZero() {
			startedAt = v.StartedAt.Format(timeFormat)
		}
		resolvedAt := ""
		if !v.ResolvedAt.IsZero() {
			resolvedAt = v.ResolvedAt.Format(timeFormat)
		}
		results = append(results, IncidentResult{
			Name:            v.Name,
			Title:           v.Title,
			PortalRef:       v.PortalRef,
			Components:      v.Components,
			Severity:        string(v.Severity),
			CurrentPhase:    string(v.CurrentPhase),
			Updates:         updates,
			StartedAt:       startedAt,
			ResolvedAt:      resolvedAt,
			DurationMinutes: v.DurationMinutes,
		})
	}

	sortIncidentResults(results)
	page := applyListPage(results, limit, offset, fingerprint)

	jsonBytes, err := json.MarshalIndent(page, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal: %v", err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Found %d incident(s):\n\n%s", page.Count, string(jsonBytes))), nil
}

func (s *Server) handleGetPlatformStatus(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	portal := request.GetString("portal", "")

	views, err := s.componentReader.List(ctx, domaincomponent.ListOptions{PortalRef: portal})
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list components: %v", err)), nil
	}

	if len(views) == 0 {
		return mcp.NewToolResultText("No components found. Platform status unknown."), nil
	}

	type statusSummary struct {
		TotalComponents int            `json:"total_components"`
		StatusCounts    map[string]int `json:"status_counts"`
		GlobalStatus    string         `json:"global_status"`
	}

	statusCounts, global := summarizeComponentStatus(views, false)
	summary := statusSummary{
		TotalComponents: len(views),
		StatusCounts:    statusCounts,
		GlobalStatus:    global,
	}

	jsonBytes, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal: %v", err)), nil
	}

	return mcp.NewToolResultText(string(jsonBytes)), nil
}
