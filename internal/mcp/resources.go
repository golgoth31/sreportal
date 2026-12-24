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
	"strings"

	domainalertmanager "github.com/golgoth31/sreportal/internal/domain/alertmanagerreadmodel"
	domaincomponent "github.com/golgoth31/sreportal/internal/domain/component"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
	domainimage "github.com/golgoth31/sreportal/internal/domain/image"
	domainimageregistry "github.com/golgoth31/sreportal/internal/domain/imageregistry"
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

func (s *Server) registerResources() {
	s.mcpServer.AddResource(
		mcp.NewResource(portalsResourceURI, "portals",
			mcp.WithResourceDescription("Portal index for SRE Portal."),
			mcp.WithMIMEType(resourceMIMEJSON),
		),
		s.handlePortalsResource,
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/status", "portal-status",
			mcp.WithTemplateDescription("Status snapshot for one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		s.handlePortalStatusResource,
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/alerts", "portal-alerts",
			mcp.WithTemplateDescription("Active alerts snapshot for one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		s.handlePortalAlertsResource,
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/fqdn/{fqdn}", "portal-fqdn",
			mcp.WithTemplateDescription("FQDN details for one name on one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		s.handlePortalFQDNResource,
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/images", "portal-images",
			mcp.WithTemplateDescription("Image registry host summary for one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		s.handlePortalImagesResource,
	)
	s.mcpServer.AddResourceTemplate(
		mcp.NewResourceTemplate("sreportal://portal/{portal}/scalers", "portal-scalers",
			mcp.WithTemplateDescription("Scaler cards for one portal."),
			mcp.WithTemplateMIMEType(resourceMIMEJSON),
		),
		s.handlePortalScalersResource,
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
	if s.portalReader == nil {
		return nil
	}
	views, err := s.portalReader.List(ctx, domainportal.PortalFilters{})
	if err != nil {
		return err
	}
	for _, view := range views {
		if view.Name == portal {
			return nil
		}
	}
	return missingResource(ctx)
}

func portalPathParts(uri string) []string {
	if !strings.HasPrefix(uri, portalResourcePrefix) {
		return nil
	}
	return strings.Split(strings.TrimPrefix(uri, portalResourcePrefix), "/")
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

func collectionBody[T any](items []T) (string, error) {
	capped, truncated, total := capItems(items)
	snapshot := resourceCollection[T]{Items: capped}
	if truncated {
		snapshot.Truncated = true
		snapshot.Total = total
	}
	return marshalResource(snapshot)
}

func (s *Server) handlePortalsResource(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
	if s.portalReader == nil {
		body, err := marshalResource([]PortalResult{})
		if err != nil {
			return nil, err
		}
		return jsonResource(request.Params.URI, body), nil
	}

	views, err := s.portalReader.List(ctx, domainportal.PortalFilters{})
	if err != nil {
		return nil, err
	}

	results := make([]PortalResult, 0, len(views))
	for _, v := range views {
		result := PortalResult{
			Name:      v.Name,
			Namespace: v.Namespace,
			Title:     v.Title,
			Main:      v.Main,
			SubPath:   v.SubPath,
			Ready:     v.Ready,
			RemoteURL: v.URL,
		}
		if v.RemoteSync != nil {
			result.RemoteSync = &RemoteSyncResult{
				LastSyncTime:  v.RemoteSync.LastSyncTime,
				LastSyncError: v.RemoteSync.LastSyncError,
				RemoteTitle:   v.RemoteSync.RemoteTitle,
				FQDNCount:     v.RemoteSync.FQDNCount,
			}
		}
		results = append(results, result)
	}
	sortPortalResults(results)

	body, err := marshalResource(results)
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

	var componentViews []domaincomponent.ComponentView
	if s.componentReader != nil {
		views, err := s.componentReader.List(ctx, domaincomponent.ListOptions{PortalRef: portal})
		if err != nil {
			return nil, err
		}
		componentViews = views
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

func summarizeComponentStatus(views []domaincomponent.ComponentView, emptyUnknown bool) (map[string]int, string) {
	statusCounts := make(map[string]int)
	for _, v := range views {
		status := string(v.ComputedStatus)
		if status == "" {
			status = string(v.DeclaredStatus)
		}
		statusCounts[status]++
	}

	global := statusOperational
	if emptyUnknown && len(views) == 0 {
		global = statusUnknown
	}
	severityOrder := map[string]int{
		"major_outage":    6,
		"partial_outage":  5,
		"degraded":        4,
		"maintenance":     3,
		statusUnknown:     2,
		statusOperational: 1,
	}
	for status := range statusCounts {
		if severityOrder[status] > severityOrder[global] {
			global = status
		}
	}
	return statusCounts, global
}

func componentResultsFromViews(views []domaincomponent.ComponentView) []ComponentResult {
	components := make([]ComponentResult, 0, len(views))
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
		components = append(components, cr)
	}
	sortComponentResults(components)
	return components
}

func (s *Server) portalIncidentResults(ctx context.Context, portal string) ([]IncidentResult, error) {
	incidents := make([]IncidentResult, 0)
	if s.incidentReader == nil {
		return incidents, nil
	}
	views, err := s.incidentReader.List(ctx, domainincident.ListOptions{PortalRef: portal})
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if v.CurrentPhase == domainincident.PhaseResolved {
			continue
		}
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
		incidents = append(incidents, IncidentResult{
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
	sortIncidentResults(incidents)
	return incidents, nil
}

func (s *Server) portalMaintenanceResults(ctx context.Context, portal string) ([]MaintenanceResult, error) {
	maintenances := make([]MaintenanceResult, 0)
	if s.maintenanceReader == nil {
		return maintenances, nil
	}
	views, err := s.maintenanceReader.List(ctx, domainmaint.ListOptions{PortalRef: portal})
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if v.Phase != domainmaint.PhaseUpcoming && v.Phase != domainmaint.PhaseInProgress {
			continue
		}
		maintenances = append(maintenances, MaintenanceResult{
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
	sortMaintenanceResults(maintenances)
	return maintenances, nil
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

	results := make([]AlertmanagerResult, 0)
	if s.alertReader != nil {
		views, err := s.alertReader.List(ctx, domainalertmanager.AlertmanagerFilters{Portal: portal})
		if err != nil {
			return nil, err
		}
		for _, v := range views {
			alerts := make([]AlertResult, 0, len(v.Alerts))
			for _, a := range v.Alerts {
				if a.State != "active" {
					continue
				}
				startsAt := ""
				if !a.StartsAt.IsZero() {
					startsAt = a.StartsAt.Format(timeFormat)
				}
				endsAt := ""
				if a.EndsAt != nil && !a.EndsAt.IsZero() {
					endsAt = a.EndsAt.Format(timeFormat)
				}
				updatedAt := ""
				if !a.UpdatedAt.IsZero() {
					updatedAt = a.UpdatedAt.Format(timeFormat)
				}
				alerts = append(alerts, AlertResult{
					Fingerprint: a.Fingerprint,
					Labels:      a.Labels,
					Annotations: a.Annotations,
					State:       a.State,
					StartsAt:    startsAt,
					EndsAt:      endsAt,
					UpdatedAt:   updatedAt,
					AlertName:   a.Labels["alertname"],
					Receivers:   a.Receivers,
					SilencedBy:  a.SilencedBy,
				})
			}

			lastReconcile := ""
			if v.LastReconcileTime != nil && !v.LastReconcileTime.IsZero() {
				lastReconcile = v.LastReconcileTime.Format(timeFormat)
			}

			silences := make([]SilenceResult, 0, len(v.Silences))
			for _, sil := range v.Silences {
				matchers := make([]MatcherResult, 0, len(sil.Matchers))
				for _, m := range sil.Matchers {
					matchers = append(matchers, MatcherResult{
						Name:    m.Name,
						Value:   m.Value,
						IsRegex: m.IsRegex,
					})
				}
				silences = append(silences, SilenceResult{
					ID:        sil.ID,
					Matchers:  matchers,
					StartsAt:  sil.StartsAt.Format(timeFormat),
					EndsAt:    sil.EndsAt.Format(timeFormat),
					Status:    sil.Status,
					CreatedBy: sil.CreatedBy,
					Comment:   sil.Comment,
					UpdatedAt: sil.UpdatedAt.Format(timeFormat),
				})
			}

			results = append(results, AlertmanagerResult{
				Name:              v.Name,
				Namespace:         v.Namespace,
				PortalRef:         v.PortalRef,
				LocalURL:          v.LocalURL,
				RemoteURL:         v.RemoteURL,
				Ready:             v.Ready,
				LastReconcileTime: lastReconcile,
				Alerts:            alerts,
				Silences:          silences,
			})
		}
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].Namespace != results[j].Namespace {
			return results[i].Namespace < results[j].Namespace
		}
		return results[i].Name < results[j].Name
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
	if s.fqdnReader == nil {
		return nil, missingResource(ctx)
	}

	views, err := s.fqdnReader.List(ctx, domaindns.FQDNFilters{Portal: portal, Search: fqdn})
	if err != nil {
		return nil, err
	}

	match := firstFQDNMatch(views, fqdn)
	if match == nil {
		return nil, missingResource(ctx)
	}

	groupName := ""
	if len(match.Groups) > 0 {
		groupName = match.Groups[0]
	}
	details := FQDNDetails{
		Name:        match.Name,
		Source:      string(match.Source),
		Group:       groupName,
		Description: match.Description,
		RecordType:  match.RecordType,
		Targets:     match.Targets,
		SyncStatus:  match.SyncStatus,
		Portal:      portal,
		Namespace:   match.Namespace,
		DNSResource: fmt.Sprintf("%s/%s", match.Namespace, portal),
	}
	if !match.LastSeen.IsZero() {
		details.LastSeen = match.LastSeen.Format("2006-01-02T15:04:05Z07:00")
	}

	body, err := marshalResource(details)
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

	byHost := make(map[string]*HostSummary)
	if s.imageReader != nil {
		views, err := s.imageReader.List(ctx, domainimage.ImageFilters{Portal: portal})
		if err != nil {
			return nil, err
		}
		for _, v := range views {
			h := byHost[v.Registry]
			if h == nil {
				h = &HostSummary{Host: v.Registry}
				byHost[v.Registry] = h
			}
			h.Images++
			if v.UpgradeAvailable {
				h.Upgrades++
			}
			switch v.ChangeType {
			case string(domainimageregistry.ChangeTypeMutated):
				h.Mutated++
			case string(domainimageregistry.ChangeTypeInjected):
				h.Injected++
			}
		}
	}

	out := make([]HostSummary, 0, len(byHost))
	for _, h := range byHost {
		out = append(out, *h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Host < out[j].Host })

	body, err := collectionBody(out)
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
		return nil, err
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

	out := make([]ScalerResult, 0)
	if s.scalerReader != nil {
		views, err := s.scalerReader.List(ctx, portal)
		if err != nil {
			return nil, err
		}
		for _, v := range views {
			out = append(out, toScalerResult(v))
		}
	}
	sortScalerResults(out)

	body, err := collectionBody(out)
	if err != nil {
		return nil, err
	}
	return jsonResource(request.Params.URI, body), nil
}
