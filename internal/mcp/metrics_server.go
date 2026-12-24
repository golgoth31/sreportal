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
	"fmt"

	domainmetrics "github.com/golgoth31/sreportal/internal/domain/metrics"
	"github.com/mark3labs/mcp-go/mcp"
)

// registerMetricsTools registers metrics MCP tools.
func (s *Server) registerMetricsTools() {
	s.mcpServer.AddTool(
		readOnlyTool("list_metrics", "List metrics",
			"List current values of SRE Portal Prometheus metrics. "+
				"Returns sreportal_* custom metrics with their current values, labels, and types.",
			mcp.WithString("subsystem",
				mcp.Description("Filter by metric subsystem: controller, dns, source, alertmanager, portal, http, mcp, release, statuspage, imageregistry"),
			),
			mcp.WithString("search",
				mcp.Description("Filter by metric name substring match"),
			),
			withLimit(),
			withCursor(),
		),
		withToolMetrics("list_metrics", s.handleListMetrics),
	)
}

// handleListMetrics handles the list_metrics tool call.
func (s *Server) handleListMetrics(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	subsystem := request.GetString("subsystem", "")
	search := request.GetString("search", "")

	pageReq, err := resolveListPage(request, "list_metrics", map[string]string{
		"subsystem": subsystem,
		argSearch:   search,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	families, err := domainmetrics.Gather(s.readers.Metrics, subsystem, search)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to gather metrics: %v", err)), nil
	}

	if len(families) == 0 {
		return mcp.NewToolResultText("No metrics found matching the criteria."), nil
	}

	return pagedResult(metricFamilyResults(families), pageReq, "metric family(ies)"), nil
}
