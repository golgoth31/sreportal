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
	domainrelease "github.com/golgoth31/sreportal/internal/domain/release"
)

func sortPortalResults(results []PortalResult) {
	slices.SortFunc(results, func(a, b PortalResult) int {
		if c := cmp.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Namespace, b.Namespace); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Title, b.Title); c != 0 {
			return c
		}
		if c := cmp.Compare(a.SubPath, b.SubPath); c != 0 {
			return c
		}
		return cmp.Compare(a.RemoteURL, b.RemoteURL)
	})
}

func sortComponentResults(results []ComponentResult) {
	slices.SortFunc(results, func(a, b ComponentResult) int {
		if c := cmp.Compare(a.PortalRef, b.PortalRef); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Group, b.Group); c != 0 {
			return c
		}
		if c := cmp.Compare(a.DisplayName, b.DisplayName); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Link, b.Link); c != 0 {
			return c
		}
		if c := cmp.Compare(a.DeclaredStatus, b.DeclaredStatus); c != 0 {
			return c
		}
		if c := cmp.Compare(a.ComputedStatus, b.ComputedStatus); c != 0 {
			return c
		}
		return cmp.Compare(a.Description, b.Description)
	})
}

func sortIncidentResults(results []IncidentResult) {
	slices.SortFunc(results, func(a, b IncidentResult) int {
		if c := cmp.Compare(a.PortalRef, b.PortalRef); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Title, b.Title); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Severity, b.Severity); c != 0 {
			return c
		}
		if c := cmp.Compare(a.CurrentPhase, b.CurrentPhase); c != 0 {
			return c
		}
		if c := cmp.Compare(a.StartedAt, b.StartedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.ResolvedAt, b.ResolvedAt)
	})
}

func sortMaintenanceResults(results []MaintenanceResult) {
	slices.SortFunc(results, func(a, b MaintenanceResult) int {
		if c := cmp.Compare(a.PortalRef, b.PortalRef); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Title, b.Title); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Phase, b.Phase); c != 0 {
			return c
		}
		if c := cmp.Compare(a.ScheduledStart, b.ScheduledStart); c != 0 {
			return c
		}
		if c := cmp.Compare(a.ScheduledEnd, b.ScheduledEnd); c != 0 {
			return c
		}
		return cmp.Compare(a.AffectedStatus, b.AffectedStatus)
	})
}

func sortScalerResults(results []ScalerResult) {
	slices.SortFunc(results, func(a, b ScalerResult) int {
		if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		if c := cmp.Compare(a.UID, b.UID); c != 0 {
			return c
		}
		return cmp.Compare(a.Portal, b.Portal)
	})
}

func sortImageResults(results []ImageResult) {
	slices.SortFunc(results, func(a, b ImageResult) int {
		if c := cmp.Compare(a.portal, b.portal); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Registry, b.Registry); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Repository, b.Repository); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Tag, b.Tag); c != 0 {
			return c
		}
		if c := cmp.Compare(a.TagType, b.TagType); c != 0 {
			return c
		}
		if c := cmp.Compare(a.OriginalImage, b.OriginalImage); c != 0 {
			return c
		}
		if c := cmp.Compare(a.MutatedImage, b.MutatedImage); c != 0 {
			return c
		}
		return cmp.Compare(a.ChangeType, b.ChangeType)
	})
}

func sortReleaseEntries(entries []domainrelease.EntryView) {
	slices.SortFunc(entries, func(a, b domainrelease.EntryView) int {
		if c := a.Date.Compare(b.Date); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Origin, b.Origin); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Type, b.Type); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Version, b.Version); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Author, b.Author); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Message, b.Message); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Link, b.Link); c != 0 {
			return c
		}
		return cmp.Compare(a.PortalRef, b.PortalRef)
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
