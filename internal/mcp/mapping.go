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
	"fmt"
	"math"
	"sort"

	domainalertmanager "github.com/golgoth31/sreportal/internal/domain/alertmanagerreadmodel"
	domaincomponent "github.com/golgoth31/sreportal/internal/domain/component"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
	domainimage "github.com/golgoth31/sreportal/internal/domain/image"
	domainimageregistry "github.com/golgoth31/sreportal/internal/domain/imageregistry"
	domainincident "github.com/golgoth31/sreportal/internal/domain/incident"
	domainmaint "github.com/golgoth31/sreportal/internal/domain/maintenance"
	domainmetrics "github.com/golgoth31/sreportal/internal/domain/metrics"
	domainportal "github.com/golgoth31/sreportal/internal/domain/portal"
)

// The mappers in this file are shared by the tools and the resources, so both
// return the same element JSON in the same order.

func portalResultsFromViews(views []domainportal.PortalView) []PortalResult {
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
	return results
}

// alertmanagerResultsFromViews keeps the alerts accepted by keep. An
// Alertmanager without a kept alert stays in the result.
func alertmanagerResultsFromViews(
	views []domainalertmanager.AlertmanagerView,
	keep func(domainalertmanager.AlertView) bool,
) []AlertmanagerResult {
	results := make([]AlertmanagerResult, 0, len(views))
	for _, v := range views {
		alerts := make([]AlertResult, 0, len(v.Alerts))
		for _, a := range v.Alerts {
			if !keep(a) {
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

	sort.Slice(results, func(i, j int) bool {
		if results[i].Namespace != results[j].Namespace {
			return results[i].Namespace < results[j].Namespace
		}
		return results[i].Name < results[j].Name
	})
	return results
}

func componentStatusCounts(views []domaincomponent.ComponentView) map[string]int {
	counts := make(map[string]int)
	for _, v := range views {
		counts[string(cmp.Or(v.ComputedStatus, v.DeclaredStatus))]++
	}
	return counts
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

func maintenanceResultsFromViews(views []domainmaint.MaintenanceView) []MaintenanceResult {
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
	return results
}

func incidentResultsFromViews(views []domainincident.IncidentView) []IncidentResult {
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
	return results
}

func hostSummariesFromViews(views []domainimage.ImageView) []HostSummary {
	byHost := make(map[string]*HostSummary)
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

	out := make([]HostSummary, 0, len(byHost))
	for _, h := range byHost {
		out = append(out, *h)
	}
	// Deterministic order for diff-friendly tool output.
	sort.Slice(out, func(i, j int) bool { return out[i].Host < out[j].Host })
	return out
}

// fqdnDetailsFromView maps view as seen from portal.
func fqdnDetailsFromView(view domaindns.FQDNView, portal string) FQDNDetails {
	groupName := ""
	if len(view.Groups) > 0 {
		groupName = view.Groups[0]
	}

	details := FQDNDetails{
		Name:        view.Name,
		Source:      string(view.Source),
		Group:       groupName,
		Description: view.Description,
		RecordType:  view.RecordType,
		Targets:     view.Targets,
		SyncStatus:  view.SyncStatus,
		Portal:      portal,
		Namespace:   view.Namespace,
		DNSResource: fmt.Sprintf("%s/%s", view.Namespace, portal),
	}
	if !view.LastSeen.IsZero() {
		details.LastSeen = view.LastSeen.Format("2006-01-02T15:04:05Z07:00")
	}
	return details
}

// The metric results keep the JSON contract out of the domain types.

// MetricFamilyResult is the MCP JSON representation of a metric family.
type MetricFamilyResult struct {
	Name    string         `json:"name"`
	Help    string         `json:"help"`
	Type    string         `json:"type"`
	Metrics []MetricResult `json:"metrics"`
}

// MetricResult is the MCP JSON representation of one metric.
type MetricResult struct {
	Labels    map[string]string `json:"labels,omitempty"`
	Value     float64           `json:"value"`
	Histogram *HistogramResult  `json:"histogram,omitempty"`
}

// HistogramResult is the MCP JSON representation of a histogram value.
type HistogramResult struct {
	SampleCount uint64                  `json:"sample_count"`
	SampleSum   float64                 `json:"sample_sum"`
	Buckets     []HistogramBucketResult `json:"buckets"`
}

// HistogramBucketResult is the MCP JSON representation of a histogram bucket.
type HistogramBucketResult struct {
	CumulativeCount uint64 `json:"cumulative_count"`
	// UpperBound is a number, or the string "+Inf" because JSON numbers cannot
	// represent infinity.
	UpperBound any `json:"upper_bound"`
}

func metricFamilyResults(families []domainmetrics.MetricFamily) []MetricFamilyResult {
	results := make([]MetricFamilyResult, 0, len(families))
	for _, f := range families {
		result := MetricFamilyResult{
			Name: f.Name, Help: f.Help, Type: f.Type, Metrics: make([]MetricResult, 0, len(f.Metrics)),
		}
		for _, m := range f.Metrics {
			result.Metrics = append(result.Metrics, MetricResult{
				Labels: m.Labels, Value: m.Value, Histogram: histogramResult(m.Histogram),
			})
		}
		results = append(results, result)
	}
	return results
}

func histogramResult(h *domainmetrics.HistogramValue) *HistogramResult {
	if h == nil {
		return nil
	}
	result := &HistogramResult{
		SampleCount: h.SampleCount, SampleSum: h.SampleSum, Buckets: make([]HistogramBucketResult, 0, len(h.Buckets)),
	}
	for _, b := range h.Buckets {
		var upperBound any = b.UpperBound
		if math.IsInf(b.UpperBound, 1) {
			upperBound = "+Inf"
		}
		result.Buckets = append(result.Buckets, HistogramBucketResult{
			CumulativeCount: b.CumulativeCount, UpperBound: upperBound,
		})
	}
	return result
}
