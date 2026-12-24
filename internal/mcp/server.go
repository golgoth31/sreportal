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
	"net/http"
	"time"

	domainalertmanager "github.com/golgoth31/sreportal/internal/domain/alertmanagerreadmodel"
	domaincomponent "github.com/golgoth31/sreportal/internal/domain/component"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
	domainimage "github.com/golgoth31/sreportal/internal/domain/image"
	domainincident "github.com/golgoth31/sreportal/internal/domain/incident"
	domainmaint "github.com/golgoth31/sreportal/internal/domain/maintenance"
	domainnetpol "github.com/golgoth31/sreportal/internal/domain/netpol"
	domainportal "github.com/golgoth31/sreportal/internal/domain/portal"
	domainrelease "github.com/golgoth31/sreportal/internal/domain/release"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	"github.com/golgoth31/sreportal/internal/log"
	"github.com/golgoth31/sreportal/internal/metrics"
	"github.com/golgoth31/sreportal/internal/version"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/prometheus/client_golang/prometheus"
)

// Server is the unified SRE Portal MCP server.
type Server struct {
	mcpServer         *server.MCPServer
	fqdnReader        domaindns.FQDNReader
	portalReader      domainportal.PortalReader
	alertReader       domainalertmanager.AlertmanagerReader
	metricsGatherer   prometheus.Gatherer
	releaseReader     domainrelease.ReleaseReader
	flowReader        domainnetpol.FlowGraphReader
	componentReader   domaincomponent.ComponentReader
	maintenanceReader domainmaint.MaintenanceReader
	incidentReader    domainincident.IncidentReader
	imageReader       domainimage.ImageReader
	scalerReader      domainscaler.Reader
}

// Readers holds the read stores used by MCP tools.
type Readers struct {
	FQDN         domaindns.FQDNReader
	Portal       domainportal.PortalReader
	Alerts       domainalertmanager.AlertmanagerReader
	Metrics      prometheus.Gatherer
	Releases     domainrelease.ReleaseReader
	Flows        domainnetpol.FlowGraphReader
	Components   domaincomponent.ComponentReader
	Maintenances domainmaint.MaintenanceReader
	Incidents    domainincident.IncidentReader
	Images       domainimage.ImageReader
	Scalers      domainscaler.Reader
}

const (
	mcpMetricsServer = "sreportal"
	argPortal        = "portal"
	argNamespace     = "namespace"
	argSearch        = "search"
)

const serverInstructions = "Call list_portals when the portal name is unknown. Several tools treat an empty portal as every portal; list_releases and list_scalers default to main. Prefer the filtered list tool for the domain, then get_fqdn_details, get_service_flows, or get_platform_status for one object. List tools return at most 50 items unless limit is set, and at most 200; follow next_cursor while has_more is true. Read sreportal://portal/{portal}/status when a portal snapshot is enough. list_scalers returns no rows when cloudScaler is disabled on that portal. All tools are read-only."

func readOnlyTool(name, title, description string, opts ...mcp.ToolOption) mcp.Tool {
	toolOpts := make([]mcp.ToolOption, 0, 6+len(opts))
	toolOpts = append(toolOpts,
		mcp.WithDescription(description),
		mcp.WithTitleAnnotation(title),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithOpenWorldHintAnnotation(false),
	)
	toolOpts = append(toolOpts, opts...)
	return mcp.NewTool(name, toolOpts...)
}

// NewServer creates the unified MCP server.
func NewServer(r Readers) *Server {
	s := &Server{
		fqdnReader:        r.FQDN,
		portalReader:      r.Portal,
		alertReader:       r.Alerts,
		metricsGatherer:   r.Metrics,
		releaseReader:     r.Releases,
		flowReader:        r.Flows,
		componentReader:   r.Components,
		maintenanceReader: r.Maintenances,
		incidentReader:    r.Incidents,
		imageReader:       r.Images,
		scalerReader:      r.Scalers,
	}

	hooks := &server.Hooks{}
	hooks.AddOnRegisterSession(func(ctx context.Context, session server.ClientSession) {
		logger := log.FromContext(ctx).WithName("mcp")
		logger.Info("client session registered", "sessionID", session.SessionID())
		metrics.MCPSessionsActive.WithLabelValues("sreportal").Inc()
	})
	hooks.AddOnUnregisterSession(func(ctx context.Context, session server.ClientSession) {
		logger := log.FromContext(ctx).WithName("mcp")
		logger.Info("client session unregistered", "sessionID", session.SessionID())
		metrics.MCPSessionsActive.WithLabelValues("sreportal").Dec()
	})
	hooks.AddAfterInitialize(func(ctx context.Context, _ any, message *mcp.InitializeRequest, _ *mcp.InitializeResult) {
		logger := log.FromContext(ctx).WithName("mcp")
		logger.Info("client initialized",
			"clientName", message.Params.ClientInfo.Name,
			"clientVersion", message.Params.ClientInfo.Version,
			"protocolVersion", message.Params.ProtocolVersion,
		)
	})

	s.mcpServer = server.NewMCPServer(
		"sreportal",
		version.Version(),
		server.WithToolCapabilities(true),
		server.WithResourceCapabilities(false, false),
		server.WithPromptCapabilities(false),
		server.WithInstructions(serverInstructions),
		server.WithPaginationLimit(50),
		server.WithHooks(hooks),
	)

	s.registerDNSTools()
	s.registerAlertTools()
	s.registerMetricsTools()
	s.registerReleasesTools()
	s.registerNetpolTools()
	s.registerStatusTools()
	s.registerImageTools()
	s.registerScalerTools()
	s.registerResources()
	s.registerPrompts()

	return s
}

func (s *Server) registerDNSTools() {
	s.mcpServer.AddTool(
		readOnlyTool("search_fqdns", "Search FQDNs",
			"Search for FQDNs (Fully Qualified Domain Names) in the SRE Portal. "+
				"Returns a list of DNS entries matching the search criteria.",
			mcp.WithString("query",
				mcp.Description("Search query to filter FQDNs by name (substring match)"),
			),
			mcp.WithString("source",
				mcp.Description("Filter by source: 'manual' or 'external-dns'"),
			),
			mcp.WithString("group",
				mcp.Description("Filter by group name"),
			),
			mcp.WithString("portal",
				mcp.Description("Filter by portal name"),
			),
			mcp.WithString("namespace",
				mcp.Description("Filter by Kubernetes namespace"),
			),
			mcp.WithNumber("limit", mcp.Description("Page size, default 50, max 200")),
			mcp.WithString("cursor", mcp.Description("Opaque cursor from the previous page")),
		),
		withToolMetrics("search_fqdns", s.handleSearchFQDNs),
	)

	s.mcpServer.AddTool(
		readOnlyTool("list_portals", "List portals",
			"List all available portals in the SRE Portal. "+
				"Portals are entry points that group DNS entries together. "+
				"For remote portals, includes remoteSync (lastSyncTime, lastSyncError, remoteTitle, fqdnCount) when status is available.",
			mcp.WithNumber("limit", mcp.Description("Page size, default 50, max 200")),
			mcp.WithString("cursor", mcp.Description("Opaque cursor from the previous page")),
		),
		withToolMetrics("list_portals", s.handleListPortals),
	)

	s.mcpServer.AddTool(
		readOnlyTool("get_fqdn_details", "Get FQDN details",
			"Get detailed information about a specific FQDN. "+
				"Returns the full DNS record details including targets, record type, and metadata.",
			mcp.WithString("fqdn",
				mcp.Required(),
				mcp.Description("The exact FQDN to look up (e.g., 'api.example.com')"),
			),
		),
		withToolMetrics("get_fqdn_details", s.handleGetFQDNDetails),
	)
}

func withToolMetrics(toolName string, handler server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		start := time.Now()
		metrics.MCPToolCallsTotal.WithLabelValues(mcpMetricsServer, toolName).Inc()

		result, err := handler(ctx, request)

		metrics.MCPToolCallDuration.WithLabelValues(mcpMetricsServer, toolName).Observe(time.Since(start).Seconds())
		if err != nil || (result != nil && result.IsError) {
			metrics.MCPToolCallErrorsTotal.WithLabelValues(mcpMetricsServer, toolName).Inc()
		}

		return result, err
	}
}

// ServeStdio starts the MCP server using stdio transport.
func (s *Server) ServeStdio() error {
	return server.ServeStdio(s.mcpServer)
}

// Handler returns an http.Handler for the MCP Streamable HTTP transport.
func (s *Server) Handler() http.Handler {
	return server.NewStreamableHTTPServer(s.mcpServer)
}
