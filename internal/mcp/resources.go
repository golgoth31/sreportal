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
		withResourceMetrics("portal-status", s.handlePortalStatusResource),
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/alerts", "portal-alerts",
			mcp.WithTemplateDescription("Active alerts snapshot for one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		withResourceMetrics("portal-alerts", s.handlePortalAlertsResource),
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
		withResourceMetrics("portal-images", s.handlePortalImagesResource),
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/scalers", "portal-scalers",
			mcp.WithTemplateDescription("Scaler cards and sync state for one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		withResourceMetrics("portal-scalers", s.handlePortalScalersResource),
	)
}

func jsonResource(uri, body string) []mcp.ResourceContents {
	return []mcp.ResourceContents{mcp.TextResourceContents{
		URI: uri, MIMEType: resourceMIMEJSON, Text: body,
	}}
}

func marshalResource(v any) (string, error) {
	jsonBytes, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(jsonBytes), nil
}

func validResourceSegment(segment string) bool {
	return segment != "" && !strings.Contains(segment, "/")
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
	return mcp.JSONRPCError{
		JSONRPC: mcp.JSONRPC_VERSION,
		Error: mcp.JSONRPCErrorDetails{
			Code:    e.code,
			Message: server.ErrResourceNotFound.Error(),
		},
	}
}

func missingResource(ctx context.Context) error {
	code := mcp.RESOURCE_NOT_FOUND
	if mcp.IsModernProtocol(server.RequestProtocolVersion(ctx)) {
		code = mcp.INVALID_PARAMS
	}
	return server.NewHandlerError(resourceNotFoundError{code: code})
}

func (s *Server) requirePortal(ctx context.Context, portal string) error {
	if !validResourceSegment(portal) {
		return missingResource(ctx)
	}
	views, err := s.portalReader.List(ctx, domainportal.PortalFilters{})
	if err != nil {
		return fmt.Errorf("list portals: %w", err)
	}
	for _, view := range views {
		if view.Name == portal {
			return nil
		}
	}
	return missingResource(ctx)
}

// portalPathParts splits a portal resource URI into decoded path segments. It
// decodes after the split, so an encoded slash stays inside its segment and
// validResourceSegment rejects it.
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

func capItems[T any](items []T) (capped []T, truncated bool, total int) {
	total = len(items)
	if total > defaultListLimit {
		return items[:defaultListLimit], true, total
	}
	if items == nil {
		items = []T{}
	}
	return items, false, total
}

func newResourceCollection[T any](items []T) resourceCollection[T] {
	capped, truncated, total := capItems(items)
	snapshot := resourceCollection[T]{Items: capped}
	if truncated {
		snapshot.Truncated = true
		snapshot.Total = total
	}
	return snapshot
}

func collectionBody[T any](items []T) (string, error) {
	return marshalResource(newResourceCollection(items))
}

func (s *Server) handlePortalsResource(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	views, err := s.portalReader.List(ctx, domainportal.PortalFilters{})
	if err != nil {
		return nil, fmt.Errorf("list portals: %w", err)
	}

	body, err := marshalResource(portalResultsFromViews(views))
	if err != nil {
		return nil, err
	}
	return jsonResource(request.Params.URI, body), nil
}

func (s *Server) handlePortalStatusResource(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	parts := portalPathParts(request.Params.URI)
	if len(parts) != 2 || parts[1] != "status" || !validResourceSegment(parts[0]) {
		return nil, missingResource(ctx)
	}
	portal := parts[0]
	if err := s.requirePortal(ctx, portal); err != nil {
		return nil, err
	}

	componentViews, err := s.componentReader.List(ctx, domaincomponent.ListOptions{PortalRef: portal})
	if err != nil {
		return nil, fmt.Errorf("list components for portal %q: %w", portal, err)
	}

	statusCounts, global := summarizeComponentStatus(componentViews, true)
	components := componentResultsFromViews(componentViews)

	incidents, err := s.portalIncidentResults(ctx, portal)
	if err != nil {
		return nil, err
	}
	maintenances, err := s.portalMaintenanceResults(ctx, portal)
	if err != nil {
		return nil, err
	}

	componentTotal := len(components)
	incidentTotal := len(incidents)
	maintenanceTotal := len(maintenances)
	cappedComponents, componentsTruncated, _ := capItems(components)
	cappedIncidents, incidentsTruncated, _ := capItems(incidents)
	cappedMaintenances, maintenancesTruncated, _ := capItems(maintenances)

	snapshot := portalStatusResource{
		GlobalStatus: global,
		StatusCounts: statusCounts,
		Components:   cappedComponents,
		Incidents:    cappedIncidents,
		Maintenances: cappedMaintenances,
	}
	if componentsTruncated || incidentsTruncated || maintenancesTruncated {
		snapshot.Truncated = true
		snapshot.Totals = map[string]int{
			"components":   componentTotal,
			"incidents":    incidentTotal,
			"maintenances": maintenanceTotal,
		}
	}

	body, err := marshalResource(snapshot)
	if err != nil {
		return nil, err
	}
	return jsonResource(request.Params.URI, body), nil
}

// portalIncidentResults returns the unresolved incidents of portal.
func (s *Server) portalIncidentResults(ctx context.Context, portal string) ([]IncidentResult, error) {
	views, err := s.incidentReader.List(ctx, domainincident.ListOptions{PortalRef: portal})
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
	views, err := s.maintenanceReader.List(ctx, domainmaint.ListOptions{PortalRef: portal})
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

func (s *Server) handlePortalAlertsResource(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	parts := portalPathParts(request.Params.URI)
	if len(parts) != 2 || parts[1] != "alerts" || !validResourceSegment(parts[0]) {
		return nil, missingResource(ctx)
	}
	portal := parts[0]
	if err := s.requirePortal(ctx, portal); err != nil {
		return nil, err
	}

	views, err := s.alertReader.List(ctx, domainalertmanager.AlertmanagerFilters{Portal: portal})
	if err != nil {
		return nil, fmt.Errorf("list alerts for portal %q: %w", portal, err)
	}
	results := alertmanagerResultsFromViews(views, func(a domainalertmanager.AlertView) bool {
		return a.State == "active"
	})

	body, err := collectionBody(results)
	if err != nil {
		return nil, err
	}
	return jsonResource(request.Params.URI, body), nil
}

func (s *Server) handlePortalFQDNResource(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	parts := portalPathParts(request.Params.URI)
	if len(parts) != 3 || parts[1] != "fqdn" || !validResourceSegment(parts[0]) || !validResourceSegment(parts[2]) {
		return nil, missingResource(ctx)
	}
	portal := parts[0]
	fqdn := strings.ToLower(strings.TrimSuffix(parts[2], "."))
	if err := s.requirePortal(ctx, portal); err != nil {
		return nil, err
	}

	views, err := s.fqdnReader.List(ctx, domaindns.FQDNFilters{Portal: portal, Search: fqdn})
	if err != nil {
		return nil, fmt.Errorf("list FQDNs for portal %q: %w", portal, err)
	}

	match := firstFQDNMatch(views, fqdn)
	if match == nil {
		return nil, missingResource(ctx)
	}

	body, err := marshalResource(fqdnDetailsFromView(*match, portal))
	if err != nil {
		return nil, err
	}
	return jsonResource(request.Params.URI, body), nil
}

func (s *Server) handlePortalImagesResource(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	parts := portalPathParts(request.Params.URI)
	if len(parts) != 2 || parts[1] != "images" || !validResourceSegment(parts[0]) {
		return nil, missingResource(ctx)
	}
	portal := parts[0]
	if err := s.requirePortal(ctx, portal); err != nil {
		return nil, err
	}

	views, err := s.imageReader.List(ctx, domainimage.ImageFilters{Portal: portal})
	if err != nil {
		return nil, fmt.Errorf("list images for portal %q: %w", portal, err)
	}

	body, err := collectionBody(hostSummariesFromViews(views))
	if err != nil {
		return nil, err
	}
	return jsonResource(request.Params.URI, body), nil
}

func (s *Server) handlePortalScalersResource(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	parts := portalPathParts(request.Params.URI)
	if len(parts) != 2 || parts[1] != "scalers" || !validResourceSegment(parts[0]) {
		return nil, missingResource(ctx)
	}
	portal := parts[0]
	if err := s.requirePortal(ctx, portal); err != nil {
		return nil, err
	}

	enabled, err := s.cloudScalerEnabled(ctx, portal)
	if err != nil {
		return nil, fmt.Errorf("read cloudScaler feature for portal %q: %w", portal, err)
	}
	if !enabled {
		body, marshalErr := marshalResource(map[string]string{
			"message": fmt.Sprintf("The cloudScaler feature is disabled on portal %q.", portal),
		})
		if marshalErr != nil {
			return nil, marshalErr
		}
		return jsonResource(request.Params.URI, body), nil
	}

	views, err := s.scalerReader.List(ctx, portal)
	if err != nil {
		return nil, fmt.Errorf("list scalers for portal %q: %w", portal, err)
	}
	state, err := s.scalerReader.SyncState(ctx, portal)
	if err != nil {
		return nil, fmt.Errorf("read scaler sync state for portal %q: %w", portal, err)
	}

	out := make([]ScalerResult, 0, len(views))
	for _, v := range views {
		out = append(out, toScalerResult(v))
	}
	sortScalerResults(out)

	body, err := marshalResource(portalScalersResource{
		Portal:             portal,
		LastSynced:         formatLastSynced(state),
		SyncError:          state.Error,
		resourceCollection: newResourceCollection(out),
	})
	if err != nil {
		return nil, err
	}
	return jsonResource(request.Params.URI, body), nil
}
