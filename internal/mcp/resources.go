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
	"net/url"
	"slices"
	"strings"

	domainalertmanager "github.com/golgoth31/sreportal/internal/domain/alertmanagerreadmodel"
	domaincomponent "github.com/golgoth31/sreportal/internal/domain/component"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
	domainimage "github.com/golgoth31/sreportal/internal/domain/image"
	domainincident "github.com/golgoth31/sreportal/internal/domain/incident"
	domainmaint "github.com/golgoth31/sreportal/internal/domain/maintenance"
	domainportal "github.com/golgoth31/sreportal/internal/domain/portal"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const (
	resourceMIMEJSON     = "application/json"
	portalsResourceURI   = "sreportal://portals"
	portalResourcePrefix = "sreportal://portal/"
	// fqdnResourceTemplate uses reserved expansion so that a wildcard name such
	// as *.example.com matches with or without percent-encoding.
	fqdnResourceTemplate = "sreportal://portal/{portal}/fqdn/{+fqdn}"
)

type portalStatusResource struct {
	GlobalStatus string              `json:"global_status"`
	StatusCounts map[string]int      `json:"status_counts"`
	Components   []ComponentResult   `json:"components"`
	Incidents    []IncidentResult    `json:"incidents"`
	Maintenances []MaintenanceResult `json:"maintenances"`
	Truncated    bool                `json:"truncated,omitempty"`
	Totals       map[string]int      `json:"totals,omitempty"`
}

type resourceCollection[T any] struct {
	Items     []T  `json:"items"`
	Truncated bool `json:"truncated,omitempty"`
	Total     int  `json:"total,omitempty"`
}

// portalScalersResource carries the sync state beside the cards, so a failed
// sync does not read as a portal without scalers.
type portalScalersResource struct {
	Portal     string `json:"portal"`
	LastSynced string `json:"last_synced,omitempty"`
	SyncError  string `json:"sync_error,omitempty"`
	resourceCollection[ScalerResult]
}

func (s *Server) registerResources() {
	s.mcpServer.AddResource(
		mcp.NewResource(portalsResourceURI, "portals",
			mcp.WithResourceDescription("Portal index for SRE Portal."),
			mcp.WithMIMEType(resourceMIMEJSON),
		),
		withResourceMetrics("portals", s.handlePortalsResource),
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/status", "portal-status",
			mcp.WithTemplateDescription("Status snapshot for one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		withResourceMetrics("portal-status", s.portalResource("status", s.readPortalStatus)),
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/alerts", "portal-alerts",
			mcp.WithTemplateDescription("Active alerts snapshot for one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		withResourceMetrics("portal-alerts", s.portalResource("alerts", s.readPortalAlerts)),
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate(fqdnResourceTemplate, "portal-fqdn",
			mcp.WithTemplateDescription("FQDN details for one name on one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		withResourceMetrics("portal-fqdn", s.handlePortalFQDNResource),
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/images", "portal-images",
			mcp.WithTemplateDescription("Image registry host summary for one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		withResourceMetrics("portal-images", s.portalResource("images", s.readPortalImages)),
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/scalers", "portal-scalers",
			mcp.WithTemplateDescription("Scaler cards and sync state for one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		withResourceMetrics("portal-scalers", s.portalResource("scalers", s.readPortalScalers)),
	)
}

func jsonResource(uri string, v any) ([]mcp.ResourceContents, error) {
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return []mcp.ResourceContents{mcp.TextResourceContents{
		URI: uri, MIMEType: resourceMIMEJSON, Text: string(body),
	}}, nil
}

func validResourceSegments(segments []string) bool {
	return !slices.ContainsFunc(segments, func(segment string) bool {
		return segment == "" || strings.Contains(segment, "/")
	})
}

type resourceNotFoundError struct {
	code int
}

func (e resourceNotFoundError) Error() string {
	return server.ErrResourceNotFound.Error()
}

func (e resourceNotFoundError) Unwrap() error {
	return server.ErrResourceNotFound
}

func (e resourceNotFoundError) JSONRPCError() mcp.JSONRPCError {
	return mcp.NewJSONRPCError(mcp.RequestId{}, e.code, e.Error(), nil)
}

func missingResource(ctx context.Context) error {
	code := mcp.RESOURCE_NOT_FOUND
	if mcp.IsModernProtocol(server.RequestProtocolVersion(ctx)) {
		code = mcp.INVALID_PARAMS
	}
	return server.NewHandlerError(resourceNotFoundError{code: code})
}

// findPortal returns the first portal called name.
func (s *Server) findPortal(ctx context.Context, name string) (view domainportal.PortalView, found bool, err error) {
	views, err := s.readers.Portal.List(ctx, domainportal.PortalFilters{})
	if err != nil {
		return domainportal.PortalView{}, false, fmt.Errorf("list portals: %w", err)
	}
	for _, view := range views {
		if view.Name == name {
			return view, true, nil
		}
	}
	return domainportal.PortalView{}, false, nil
}

// resolvePortalURI matches uri against sreportal://portal/{portal}/{kind}
// followed by extra segments. It returns the portal and those segments, or a
// missing resource error.
func (s *Server) resolvePortalURI(ctx context.Context, uri, kind string, extra int) (domainportal.PortalView, []string, error) {
	parts := portalPathParts(uri)
	if len(parts) != 2+extra || parts[1] != kind || !validResourceSegments(parts) {
		return domainportal.PortalView{}, nil, missingResource(ctx)
	}
	portal, found, err := s.findPortal(ctx, parts[0])
	if err != nil {
		return domainportal.PortalView{}, nil, err
	}
	if !found {
		return domainportal.PortalView{}, nil, missingResource(ctx)
	}
	return portal, parts[2:], nil
}

// portalResource serves the value read returns for the portal in the URI.
func (s *Server) portalResource(
	kind string, read func(ctx context.Context, portal domainportal.PortalView) (any, error),
) server.ResourceTemplateHandlerFunc {
	return func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		portal, _, err := s.resolvePortalURI(ctx, request.Params.URI, kind, 0)
		if err != nil {
			return nil, err
		}
		snapshot, err := read(ctx, portal)
		if err != nil {
			return nil, err
		}
		return jsonResource(request.Params.URI, snapshot)
	}
}

// portalPathParts splits a portal resource URI into decoded path segments. It
// decodes after the split, so an encoded slash stays inside its segment and
// validResourceSegments rejects it.
func portalPathParts(uri string) []string {
	path, ok := strings.CutPrefix(uri, portalResourcePrefix)
	if !ok {
		return nil
	}
	parts := strings.Split(path, "/")
	for i, part := range parts {
		decoded, err := url.PathUnescape(part)
		if err != nil {
			return nil
		}
		parts[i] = decoded
	}
	return parts
}

func capItems[T any](items []T) (capped []T, truncated bool) {
	if len(items) > defaultListLimit {
		return items[:defaultListLimit], true
	}
	if items == nil {
		items = []T{}
	}
	return items, false
}

func newResourceCollection[T any](items []T) resourceCollection[T] {
	capped, truncated := capItems(items)
	snapshot := resourceCollection[T]{Items: capped, Truncated: truncated}
	if truncated {
		snapshot.Total = len(items)
	}
	return snapshot
}

func (s *Server) handlePortalsResource(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	views, err := s.readers.Portal.List(ctx, domainportal.PortalFilters{})
	if err != nil {
		return nil, fmt.Errorf("list portals: %w", err)
	}

	return jsonResource(request.Params.URI, portalResultsFromViews(views))
}

func (s *Server) readPortalStatus(ctx context.Context, portal domainportal.PortalView) (any, error) {
	views, err := s.readers.Components.List(ctx, domaincomponent.ListOptions{PortalRef: portal.Name})
	if err != nil {
		return nil, fmt.Errorf("list components for portal %q: %w", portal.Name, err)
	}
	incidents, err := s.portalIncidentResults(ctx, portal.Name)
	if err != nil {
		return nil, err
	}
	maintenances, err := s.portalMaintenanceResults(ctx, portal.Name)
	if err != nil {
		return nil, err
	}

	cappedComponents, componentsTruncated := capItems(componentResultsFromViews(views))
	cappedIncidents, incidentsTruncated := capItems(incidents)
	cappedMaintenances, maintenancesTruncated := capItems(maintenances)

	snapshot := portalStatusResource{
		GlobalStatus: string(domaincomponent.ComputeGlobalStatus(views)),
		StatusCounts: componentStatusCounts(views),
		Components:   cappedComponents,
		Incidents:    cappedIncidents,
		Maintenances: cappedMaintenances,
		Truncated:    componentsTruncated || incidentsTruncated || maintenancesTruncated,
	}
	if snapshot.Truncated {
		snapshot.Totals = map[string]int{
			"components":   len(views),
			"incidents":    len(incidents),
			"maintenances": len(maintenances),
		}
	}
	return snapshot, nil
}

// portalIncidentResults returns the unresolved incidents of portal.
func (s *Server) portalIncidentResults(ctx context.Context, portal string) ([]IncidentResult, error) {
	views, err := s.readers.Incidents.List(ctx, domainincident.ListOptions{PortalRef: portal})
	if err != nil {
		return nil, fmt.Errorf("list incidents for portal %q: %w", portal, err)
	}
	open := make([]domainincident.IncidentView, 0, len(views))
	for _, v := range views {
		if v.CurrentPhase != domainincident.PhaseResolved {
			open = append(open, v)
		}
	}
	return incidentResultsFromViews(open), nil
}

// portalMaintenanceResults returns the upcoming and in-progress maintenances
// of portal.
func (s *Server) portalMaintenanceResults(ctx context.Context, portal string) ([]MaintenanceResult, error) {
	views, err := s.readers.Maintenances.List(ctx, domainmaint.ListOptions{PortalRef: portal})
	if err != nil {
		return nil, fmt.Errorf("list maintenances for portal %q: %w", portal, err)
	}
	pending := make([]domainmaint.MaintenanceView, 0, len(views))
	for _, v := range views {
		if v.Phase == domainmaint.PhaseUpcoming || v.Phase == domainmaint.PhaseInProgress {
			pending = append(pending, v)
		}
	}
	return maintenanceResultsFromViews(pending), nil
}

func (s *Server) readPortalAlerts(ctx context.Context, portal domainportal.PortalView) (any, error) {
	views, err := s.readers.Alerts.List(ctx, domainalertmanager.AlertmanagerFilters{Portal: portal.Name})
	if err != nil {
		return nil, fmt.Errorf("list alerts for portal %q: %w", portal.Name, err)
	}
	return newResourceCollection(alertmanagerResultsFromViews(views, func(a domainalertmanager.AlertView) bool {
		return a.State == "active"
	})), nil
}

func (s *Server) handlePortalFQDNResource(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	portal, rest, err := s.resolvePortalURI(ctx, request.Params.URI, "fqdn", 1)
	if err != nil {
		return nil, err
	}
	fqdn := normalizeFQDN(rest[0])

	views, err := s.readers.FQDN.List(ctx, domaindns.FQDNFilters{Portal: portal.Name, Search: fqdn})
	if err != nil {
		return nil, fmt.Errorf("list FQDNs for portal %q: %w", portal.Name, err)
	}
	match := firstFQDNMatch(views, fqdn)
	if match == nil {
		return nil, missingResource(ctx)
	}
	return jsonResource(request.Params.URI, fqdnDetailsFromView(*match, portal.Name))
}

func (s *Server) readPortalImages(ctx context.Context, portal domainportal.PortalView) (any, error) {
	views, err := s.readers.Images.List(ctx, domainimage.ImageFilters{Portal: portal.Name})
	if err != nil {
		return nil, fmt.Errorf("list images for portal %q: %w", portal.Name, err)
	}
	return newResourceCollection(hostSummariesFromViews(views)), nil
}

func (s *Server) readPortalScalers(ctx context.Context, portal domainportal.PortalView) (any, error) {
	if !portal.Features.CloudScaler {
		return map[string]string{"message": cloudScalerDisabledText(portal.Name)}, nil
	}

	views, err := s.readers.Scalers.List(ctx, portal.Name)
	if err != nil {
		return nil, fmt.Errorf("list scalers for portal %q: %w", portal.Name, err)
	}
	state, err := s.readers.Scalers.SyncState(ctx, portal.Name)
	if err != nil {
		return nil, fmt.Errorf("read scaler sync state for portal %q: %w", portal.Name, err)
	}

	results := make([]ScalerResult, 0, len(views))
	for _, v := range views {
		results = append(results, toScalerResult(v))
	}
	sortScalerResults(results)
	return portalScalersResource{
		Portal:             portal.Name,
		LastSynced:         formatLastSynced(state),
		SyncError:          state.Error,
		resourceCollection: newResourceCollection(results),
	}, nil
}
