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
	"cmp"
	"slices"
	"strings"

	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
	domainimage "github.com/golgoth31/sreportal/internal/domain/image"
	domainrelease "github.com/golgoth31/sreportal/internal/domain/release"
)

func sortPortalResults(results []PortalResult) {
	slices.SortFunc(results, func(a, b PortalResult) int {
		return cmp.Or(
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Namespace, b.Namespace),
			cmp.Compare(a.Title, b.Title),
			cmp.Compare(a.SubPath, b.SubPath),
			cmp.Compare(a.RemoteURL, b.RemoteURL),
		)
	})
}

func sortComponentResults(results []ComponentResult) {
	slices.SortFunc(results, func(a, b ComponentResult) int {
		return cmp.Or(
			cmp.Compare(a.PortalRef, b.PortalRef),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Group, b.Group),
			cmp.Compare(a.DisplayName, b.DisplayName),
			cmp.Compare(a.Link, b.Link),
			cmp.Compare(a.DeclaredStatus, b.DeclaredStatus),
			cmp.Compare(a.ComputedStatus, b.ComputedStatus),
			cmp.Compare(a.Description, b.Description),
		)
	})
}

func sortIncidentResults(results []IncidentResult) {
	slices.SortFunc(results, func(a, b IncidentResult) int {
		return cmp.Or(
			cmp.Compare(a.PortalRef, b.PortalRef),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Title, b.Title),
			cmp.Compare(a.Severity, b.Severity),
			cmp.Compare(a.CurrentPhase, b.CurrentPhase),
			cmp.Compare(a.StartedAt, b.StartedAt),
			cmp.Compare(a.ResolvedAt, b.ResolvedAt),
		)
	})
}

func sortMaintenanceResults(results []MaintenanceResult) {
	slices.SortFunc(results, func(a, b MaintenanceResult) int {
		return cmp.Or(
			cmp.Compare(a.PortalRef, b.PortalRef),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Title, b.Title),
			cmp.Compare(a.Phase, b.Phase),
			cmp.Compare(a.ScheduledStart, b.ScheduledStart),
			cmp.Compare(a.ScheduledEnd, b.ScheduledEnd),
			cmp.Compare(a.AffectedStatus, b.AffectedStatus),
		)
	})
}

func sortScalerResults(results []ScalerResult) {
	slices.SortFunc(results, func(a, b ScalerResult) int {
		return cmp.Or(
			cmp.Compare(a.Kind, b.Kind),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.UID, b.UID),
			cmp.Compare(a.Portal, b.Portal),
		)
	})
}

// sortImageViews orders by the key of the image read store, portal first.
func sortImageViews(views []domainimage.ImageView) {
	slices.SortFunc(views, func(a, b domainimage.ImageView) int {
		return cmp.Or(
			cmp.Compare(a.PortalRef, b.PortalRef),
			cmp.Compare(a.Registry, b.Registry),
			cmp.Compare(a.Repository, b.Repository),
			cmp.Compare(a.Tag, b.Tag),
		)
	})
}

func sortReleaseEntries(entries []domainrelease.EntryView) {
	slices.SortFunc(entries, func(a, b domainrelease.EntryView) int {
		return cmp.Or(
			a.Date.Compare(b.Date),
			cmp.Compare(a.Origin, b.Origin),
			cmp.Compare(a.Type, b.Type),
			cmp.Compare(a.Version, b.Version),
			cmp.Compare(a.Author, b.Author),
			cmp.Compare(a.Message, b.Message),
			cmp.Compare(a.Link, b.Link),
			cmp.Compare(a.PortalRef, b.PortalRef),
		)
	})
}

func firstFQDNMatch(views []domaindns.FQDNView, name string) *domaindns.FQDNView {
	var match *domaindns.FQDNView
	for i := range views {
		if strings.ToLower(views[i].Name) != name {
			continue
		}
		if match == nil || views[i].RecordType < match.RecordType {
			match = &views[i]
		}
	}
	return match
}
