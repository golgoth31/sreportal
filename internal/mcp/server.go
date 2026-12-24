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
	"errors"
	"fmt"
	"net/http"
	"strings"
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

// Readers holds the read stores used by the MCP server. All are required.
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

// missing returns the names of the unset readers.
func (r Readers) missing() []string {
	var names []string
	for _, reader := range []struct {
		name  string
		unset bool
	}{
		{"FQDN", r.FQDN == nil},
		{"Portal", r.Portal == nil},
		{"Alerts", r.Alerts == nil},
		{"Metrics", r.Metrics == nil},
		{"Releases", r.Releases == nil},
		{"Flows", r.Flows == nil},
		{"Components", r.Components == nil},
		{"Maintenances", r.Maintenances == nil},
		{"Incidents", r.Incidents == nil},
		{"Images", r.Images == nil},
		{"Scalers", r.Scalers == nil},
	} {
		if reader.unset {
			names = append(names, reader.name)
		}
	}
	return names
}

// NewServer creates the unified MCP server. Every reader is required.
func NewServer(r Readers) (*Server, error) {
	if names := r.missing(); len(names) > 0 {
		return nil, fmt.Errorf("missing MCP readers: %s", strings.Join(names, ", "))
	}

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

	return s, nil
}

func (s *Server) registerDNSTools() {
	s.mcpServer.AddTool(
		readOnlyTool("search_fqdns", "Search FQDNs",
			"Search for FQDNs (Fully Qualified Domain Names) in the SRE Portal. "+
				"Returns a list of DNS entries matching the search criteria, one per name and record type.",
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
			withLimit(),
			withCursor(),
		),
		withToolMetrics("search_fqdns", s.handleSearchFQDNs),
	)

	s.mcpServer.AddTool(
		readOnlyTool("list_portals", "List portals",
			"List all available portals in the SRE Portal. "+
				"Portals are entry points that group DNS entries together. "+
				"For remote portals, includes remoteSync (lastSyncTime, lastSyncError, remoteTitle, fqdnCount) when status is available.",
			withLimit(),
			withCursor(),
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

func withResourceMetrics(name string, handler server.ResourceTemplateHandlerFunc) func(context.Context, mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	return func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		metrics.MCPResourceReadsTotal.WithLabelValues(mcpMetricsServer, name).Inc()

		contents, err := handler(ctx, request)
		if err != nil {
			metrics.MCPResourceReadErrorsTotal.WithLabelValues(mcpMetricsServer, name).Inc()
			logger := log.FromContext(ctx).WithName("mcp")
			if errors.Is(err, server.ErrResourceNotFound) {
				logger.Info("resource not found", "resource", name, "uri", request.Params.URI)
			} else {
				logger.Error(err, "resource read failed", "resource", name, "uri", request.Params.URI)
			}
		}

		return contents, err
	}
}

func withPromptMetrics(name string, handler server.PromptHandlerFunc) server.PromptHandlerFunc {
	return func(ctx context.Context, request mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		metrics.MCPPromptGetsTotal.WithLabelValues(mcpMetricsServer, name).Inc()

		result, err := handler(ctx, request)
		if err != nil {
			metrics.MCPPromptGetErrorsTotal.WithLabelValues(mcpMetricsServer, name).Inc()
			// Prompt handlers fail only on invalid arguments.
			log.FromContext(ctx).WithName("mcp").Info("prompt rejected", "prompt", name, "reason", err.Error())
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

// HTTPPath is the endpoint of the MCP Streamable HTTP transport.
const HTTPPath = "/mcp"

// HTTPAliases returns the former per-domain paths. They serve the same catalog
// as HTTPPath so that existing client configurations keep working.
func HTTPAliases() []string {
	return []string{
		"/mcp/dns", "/mcp/alerts", "/mcp/metrics", "/mcp/releases",
		"/mcp/netpol", "/mcp/status", "/mcp/image", "/mcp/scalers",
	}
}

// Mount registers one shared handler on HTTPPath and every alias.
func (s *Server) Mount(mount func(path string, handler http.Handler)) {
	handler := s.Handler()
	mount(HTTPPath, handler)
	for _, alias := range HTTPAliases() {
		mount(alias, handler)
	}
}
