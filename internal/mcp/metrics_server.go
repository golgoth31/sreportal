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
	"sort"

	domainmetrics "github.com/golgoth31/sreportal/internal/domain/metrics"
	"github.com/mark3labs/mcp-go/mcp"
)

// registerTools registers metrics MCP tools.
func (s *Server) registerMetricsTools() {
	s.mcpServer.AddTool(
		readOnlyTool("list_metrics", "List metrics",
			"List current values of SRE Portal Prometheus metrics. "+
				"Returns sreportal_* custom metrics with their current values, labels, and types.",
			mcp.WithString("subsystem",
				mcp.Description("Filter by metric subsystem: controller, dns, source, alertmanager, portal, http, mcp"),
			),
			mcp.WithString("search",
				mcp.Description("Filter by metric name substring match"),
			),
			mcp.WithNumber("limit", mcp.Description("Page size, default 50, max 200")),
			mcp.WithString("cursor", mcp.Description("Opaque cursor from the previous page")),
		),
		withToolMetrics("list_metrics", s.handleListMetrics),
	)
}

// handleListMetrics handles the list_metrics tool call.
func (s *Server) handleListMetrics(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	subsystem := request.GetString("subsystem", "")
	search := request.GetString("search", "")

	limit, offset, fingerprint, err := resolveListPage(request, "list_metrics", map[string]string{
		"subsystem": subsystem,
		argSearch:   search,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	families, err := domainmetrics.Gather(s.metricsGatherer, subsystem, search)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to gather metrics: %v", err)), nil
	}

	if len(families) == 0 {
		return mcp.NewToolResultText("No metrics found matching the criteria."), nil
	}

	sort.Slice(families, func(i, j int) bool { return families[i].Name < families[j].Name })
	page := applyListPage(families, limit, offset, fingerprint)

	jsonBytes, err := json.MarshalIndent(page, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal metrics: %v", err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Found %d metric family(ies):\n\n%s", page.Count, string(jsonBytes))), nil
}
