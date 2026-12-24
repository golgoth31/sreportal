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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"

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
	"github.com/golgoth31/sreportal/internal/metrics"
	alertstore "github.com/golgoth31/sreportal/internal/readstore/alertmanager"
	componentstore "github.com/golgoth31/sreportal/internal/readstore/component"
	dnsstore "github.com/golgoth31/sreportal/internal/readstore/dns"
	imagestore "github.com/golgoth31/sreportal/internal/readstore/image"
	incidentstore "github.com/golgoth31/sreportal/internal/readstore/incident"
	maintenancestore "github.com/golgoth31/sreportal/internal/readstore/maintenance"
	netpolstore "github.com/golgoth31/sreportal/internal/readstore/netpol"
	portalstore "github.com/golgoth31/sreportal/internal/readstore/portal"
	releasestore "github.com/golgoth31/sreportal/internal/readstore/release"
	scalerstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
	"github.com/golgoth31/sreportal/internal/webserver"
)

// seededReaders holds one distinguishable object per domain on main, and a
// second one on prod to detect a dropped portal filter.
func seededReaders(t *testing.T) Readers {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 3, 21, 10, 0, 0, 0, time.UTC)

	fqdns := dnsstore.NewFQDNStore()
	require.NoError(t, fqdns.Replace(ctx, "default/dns", portalMain, []domaindns.FQDNView{
		{Name: fqdnAPI, RecordType: "A", SyncStatus: syncStatusSync, Portals: []string{portalMain}, Namespace: nsDefault},
		{Name: fqdnAPI, RecordType: "AAAA", SyncStatus: "notsync", Portals: []string{portalMain}, Namespace: nsDefault},
		{Name: "*.wild.example.com", RecordType: "A", Portals: []string{portalMain}, Namespace: nsDefault},
	}))

	portals := portalstore.NewPortalStore()
	for _, name := range []string{portalMain, portalProd} {
		require.NoError(t, portals.Replace(ctx, "ns/"+name, domainportal.PortalView{
			Name: name, Title: "title-" + name, Main: name == portalMain,
			Features:   domainportal.PortalFeatures{CloudScaler: true},
			RemoteSync: &domainportal.RemoteSyncView{RemoteTitle: "remote-" + name},
		}))
	}

	alerts := alertstore.NewAlertmanagerStore()
	for _, name := range []string{portalMain, portalProd} {
		require.NoError(t, alerts.Replace(ctx, name+"/am", domainalertmanager.AlertmanagerView{
			Name: "am-" + name, Namespace: "ns-" + name, PortalRef: name, LastReconcileTime: &now,
			Alerts: []domainalertmanager.AlertView{
				{
					State: stateActive, StartsAt: now, UpdatedAt: now, EndsAt: &now,
					Labels:      map[string]string{keyAlertname: "Firing-" + name},
					Annotations: map[string]string{"description": "Disk FULL"},
				},
				{State: "suppressed", Labels: map[string]string{keyAlertname: "Muted-" + name}},
			},
			Silences: []domainalertmanager.SilenceView{{
				ID: "silence-" + name, Matchers: []domainalertmanager.MatcherView{{Name: keyAlertname, Value: "Muted"}},
			}},
		}))
	}

	registry := prometheus.NewRegistry()
	for _, name := range []string{"zeta_total", "alpha_total"} {
		gauge := prometheus.NewGauge(prometheus.GaugeOpts{Namespace: mNsSreport, Subsystem: mSubDNS, Name: name, Help: name})
		registry.MustRegister(gauge)
	}

	releases := releasestore.NewReleaseStore()
	entries := make([]domainrelease.EntryView, 0, 3)
	for _, day := range []string{"2026-03-20", day20260321, day20260322} {
		date, err := time.Parse(time.DateOnly, day)
		require.NoError(t, err)
		entries = append(entries, domainrelease.EntryView{
			PortalRef: portalMain, Day: day, Type: "deploy", Version: "v-" + day, Origin: "ci", Date: date,
		})
	}
	require.NoError(t, releases.Replace(ctx, "default/releases", entries))

	flows := netpolstore.NewFlowGraphStore()
	require.NoError(t, flows.ReplaceNodes(ctx, "nfd", portalMain, []domainnetpol.FlowNode{
		{ID: nodeCaller, Label: nodeCaller, Namespace: nsDefault, NodeType: keyService},
		{ID: nodePayment, Label: nodePayment, Namespace: nsDefault, NodeType: keyService},
		{ID: nodeDatabase, Label: nodeDatabase, Namespace: nsDefault, NodeType: nodeDatabase},
	}))
	require.NoError(t, flows.ReplaceEdges(ctx, "nfd", portalMain, []domainnetpol.FlowEdge{
		{From: nodeCaller, To: nodePayment, EdgeType: groupInternal},
		{From: nodePayment, To: nodeDatabase, EdgeType: nodeDatabase},
	}))

	components := componentstore.NewComponentStore()
	require.NoError(t, components.Replace(ctx, "default/components", []domaincomponent.ComponentView{
		{Name: compOK, Group: groupCore, PortalRef: portalMain, ComputedStatus: statusOperational},
		{Name: "comp-down", Group: groupEdge, PortalRef: portalMain, ComputedStatus: "major_outage",
			DailyWorstStatus: []domaincomponent.DailyStatus{{Date: day20260321, WorstStatus: "major_outage"}}},
		{Name: "comp-declared", Group: groupEdge, PortalRef: portalMain, DeclaredStatus: "degraded"},
		{Name: "comp-prod", Group: groupCore, PortalRef: portalProd, ComputedStatus: statusOperational},
	}))

	incidents := incidentstore.NewIncidentStore()
	maintenances := maintenancestore.NewMaintenanceStore()
	images := imagestore.NewStore()
	scalers := scalerstore.NewStore()
	for _, name := range []string{portalMain, portalProd} {
		require.NoError(t, incidents.Replace(ctx, "default/"+name, []domainincident.IncidentView{{
			Name: "inc-" + name, PortalRef: name, CurrentPhase: domainincident.PhaseInvestigating, StartedAt: now, ResolvedAt: now,
			Updates: []domainincident.UpdateView{{Timestamp: now, Phase: domainincident.PhaseInvestigating, Message: "looking"}},
		}}))
		require.NoError(t, maintenances.Replace(ctx, "default/"+name, []domainmaint.MaintenanceView{{
			Name: "maint-" + name, PortalRef: name, Phase: domainmaint.PhaseUpcoming, ScheduledStart: now, ScheduledEnd: now,
		}}))
		host := name + ".registry.io"
		require.NoError(t, images.ReplaceForNamespace(ctx, name, host, nsDefault, []domainimage.ImageView{
			{PortalRef: name, Registry: host, Repository: "plain-" + name, Tag: "1", LatestCheckedAt: &now},
			{PortalRef: name, Registry: host, Repository: "old-" + name, Tag: "1", UpgradeAvailable: true,
				Workloads: []domainimage.WorkloadRef{{Kind: kindDeploy, Name: nameWorker}}},
			{PortalRef: name, Registry: host, Repository: "older-" + name, Tag: "1", UpgradeAvailable: true},
			{PortalRef: name, Registry: host, Repository: "mutated-" + name, Tag: "1", ChangeType: "mutated"},
			{PortalRef: name, Registry: host, Repository: "injected-" + name, Tag: "1", ChangeType: changeInjected},
		}))
		require.NoError(t, scalers.Upsert(ctx, domainscaler.View{Portal: name, Kind: kindK8s, Name: "scaler-" + name}))
	}

	return Readers{
		FQDN: fqdns, Portal: portals, Alerts: alerts, Metrics: registry, Releases: releases, Flows: flows,
		Components: components, Maintenances: maintenances, Incidents: incidents, Images: images, Scalers: scalers,
	}
}

// callTool goes through tools/call, so it covers the registered name, the
// argument decoding, and the metrics wrapper.
func callTool(t *testing.T, s *Server, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		keyJSONRPC: jsonrpc20, "id": 1, keyMethod: "tools/call",
		keyParams: map[string]any{keyName: name, "arguments": args},
	})
	require.NoError(t, err)
	switch resp := s.mcpServer.HandleMessage(context.Background(), payload).(type) {
	case mcp.JSONRPCResponse:
		switch result := resp.Result.(type) {
		case mcp.CallToolResult:
			return &result
		case *mcp.CallToolResult:
			return result
		default:
			require.FailNow(t, "unexpected tools/call result", "%T", resp.Result)
		}
	default:
		require.FailNow(t, "unexpected tools/call response", "%+v", resp)
	}
	return nil
}

func TestToolsCall(t *testing.T) {
	s := newTestServer(seededReaders(t))
	main := map[string]any{keyPortal: portalMain}

	tests := []struct {
		tool    string
		args    map[string]any
		want    []string
		notWant []string
	}{
		{toolSearchFQDNs, main, []string{"Found 3 FQDN(s)", `"AAAA"`, `"notsync"`}, nil},
		{"get_fqdn_details", map[string]any{keyFqdn: fqdnAPI}, []string{"FQDN details for", `"A"`}, nil},
		{toolListPortals, nil, []string{"Found 2 portal(s)", "title-main", "remote-prod"}, nil},
		{toolListAlerts, main, []string{alertFiringMain, "Muted-main", "silence-main"}, []string{"am-prod"}},
		{toolListAlerts, map[string]any{"state": stateActive}, []string{alertFiringMain, "Firing-prod"}, []string{"Muted-"}},
		{toolListAlerts, map[string]any{argSearch: "disk full"}, []string{alertFiringMain}, []string{"Muted-"}},
		{toolListAlerts, map[string]any{argSearch: "MUTED-prod"}, []string{"Muted-prod"}, []string{"Firing-"}},
		{toolListAlerts, map[string]any{"namespace": "ns-prod"}, []string{"am-prod"}, []string{"am-main"}},
		{toolListMetrics, map[string]any{argSearch: "alpha"}, []string{"sreportal_dns_alpha_total"}, []string{"zeta"}},
		{toolListReleases, map[string]any{keyDay: day20260321},
			[]string{"v-2026-03-21", `"previous_day": "2026-03-20"`, `"next_day": "2026-03-22"`}, []string{"v-2026-03-20"}},
		{"list_network_flows", main, []string{`"total_edges": 2`, nodePayment}, nil},
		{"get_service_flows", map[string]any{keyService: "nope"}, []string{`Service "nope" not found.`}, nil},
		{toolListComponents, main, []string{compOK, "daily_worst_status"}, []string{"comp-prod"}},
		{toolListComponents, map[string]any{"group": groupEdge}, []string{"comp-down"}, []string{compOK}},
		{toolListMaintenances, main, []string{"maint-main"}, []string{"maint-prod"}},
		{toolListIncidents, main, []string{"inc-main", "looking"}, []string{"inc-prod"}},
		{toolGetPlatformStatus, main, []string{`"global_status": "major_outage"`, `"degraded": 1`, `"total_components": 3`}, nil},
		{toolGetPlatformStatus, map[string]any{keyPortal: portalProd}, []string{`"global_status": "operational"`}, nil},
		{toolGetPlatformStatus, map[string]any{keyPortal: "ghost"}, []string{"Platform status unknown"}, nil},
		{toolListImages, main, []string{"Found 5 image(s)", "plain-main"}, []string{suffixProd}},
		{toolListUpgrades, main, []string{"Found 2 upgrade(s)", "old-main", nameWorker}, []string{"plain-", suffixProd}},
		{toolListUpgrades, map[string]any{"host": registryProd}, []string{"old-prod"}, []string{"-main"}},
		{toolListMutations, main, []string{"mutated-main", "injected-main"}, []string{"plain-", suffixProd}},
		{toolListMutations, map[string]any{keyChangeType: changeInjected}, []string{"injected-main"}, []string{`"mutated-`}},
		{toolImageSummary, main, []string{"Found 1 registry host(s)", `"images": 5`, `"upgrades": 2`, `"mutated": 1`, `"injected": 1`}, []string{registryProd}},
		{toolSummary, main, []string{"main.registry.io", `"images": 5`}, []string{registryProd}},
		{toolListScalers, nil, []string{"scaler-main"}, []string{"scaler-prod"}},
	}

	covered := map[string]bool{}
	for _, tc := range tests {
		covered[tc.tool] = true
		t.Run(fmt.Sprintf("%s %v", tc.tool, tc.args), func(t *testing.T) {
			result := callTool(t, s, tc.tool, tc.args)
			text := extractTextContent(result)
			require.False(t, result.IsError, text)
			for _, want := range tc.want {
				require.Contains(t, text, want)
			}
			for _, notWant := range tc.notWant {
				require.NotContains(t, text, notWant)
			}
		})
	}
	for name := range s.mcpServer.ListTools() {
		require.True(t, covered[name], "tool %s has no tools/call case", name)
	}
}

func TestToolsCallEmptyStores(t *testing.T) {
	s := newTestServer(Readers{})
	for tool, want := range map[string]string{
		toolListComponents:   "No components found.",
		toolListMaintenances: "No maintenances found.",
		toolListIncidents:    "No incidents found.",
		toolListUpgrades:     "No upgrades available.",
		toolListMutations:    "No mutations found.",
		toolListAlerts:       "No Alertmanager resources or alerts found matching the criteria.",
	} {
		require.Equal(t, want, extractTextContent(callTool(t, s, tool, nil)))
	}
	invalid := callTool(t, s, toolListMutations, map[string]any{keyChangeType: "none"})
	require.True(t, invalid.IsError)
}

func TestGetServiceFlowsDirections(t *testing.T) {
	s := newTestServer(seededReaders(t))
	var flows ServiceFlows
	text := extractTextContent(callTool(t, s, "get_service_flows", map[string]any{keyService: "PAYMENT"}))
	require.NoError(t, json.Unmarshal([]byte(text), &flows))
	require.Len(t, flows.CallsTo, 1)
	require.Equal(t, nodeDatabase, flows.CallsTo[0].Node.ID)
	require.Len(t, flows.CalledBy, 1)
	require.Equal(t, nodeCaller, flows.CalledBy[0].Node.ID)
}

func TestListMetricsSortedByName(t *testing.T) {
	s := newTestServer(seededReaders(t))
	page := decodeListPageT(t, callTool(t, s, toolListMetrics, nil))
	require.Len(t, page.Items, 2)
	require.Contains(t, string(page.Items[0]), "alpha_total")
}

func TestListMetricsWithHistogram(t *testing.T) {
	registry := prometheus.NewRegistry()
	histogram := prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace: mNsSreport, Subsystem: mSubDNS, Name: "lookup_seconds", Buckets: []float64{0.5},
	})
	histogram.Observe(2)
	registry.MustRegister(histogram)

	page := decodeListPageT(t, callTool(t, newTestServer(Readers{Metrics: registry}), toolListMetrics, nil))
	require.Len(t, page.Items, 1)
	require.Contains(t, string(page.Items[0]), `"upper_bound": "+Inf"`)
}

func decodeListPageT(t *testing.T, result *mcp.CallToolResult) decodedListPage {
	t.Helper()
	text := extractTextContent(result)
	require.False(t, result.IsError, text)
	start := strings.Index(text, "{")
	require.GreaterOrEqual(t, start, 0, text)
	var page decodedListPage
	require.NoError(t, json.Unmarshal([]byte(text[start:]), &page))
	return page
}

func TestHeaderReportsTotalNotPageSize(t *testing.T) {
	s := newTestServer(seededReaders(t))
	for tool, want := range map[string]string{
		toolSearchFQDNs:    "Found 3 FQDN(s), showing 1:",
		toolListPortals:    "Found 2 portal(s), showing 1:",
		toolListAlerts:     "Found 2 Alertmanager resource(s), showing 1:",
		toolListMetrics:    "Found 2 metric family(ies), showing 1:",
		toolListComponents: "Found 4 component(s), showing 1:",
		toolListImages:     "Found 10 image(s), showing 1:",
		toolImageSummary:   "Found 2 registry host(s), showing 1:",
	} {
		text := extractTextContent(callTool(t, s, tool, map[string]any{keyLimit: 1}))
		require.True(t, strings.HasPrefix(text, want), "%s: %s", tool, text)
	}
}

// A cursor must be rejected when any filter of its tool changes.
func TestCursorBoundToEveryFilter(t *testing.T) {
	tools := newTestServer(Readers{}).mcpServer.ListTools()
	// failing_only is a boolean; change_type accepts fixed values.
	values := map[string]any{"failing_only": true, keyChangeType: changeInjected}
	resolved := map[string]map[string]string{
		toolListReleases: {keyPortal: portalMain, keyDay: day20260321},
		toolListScalers:  {keyPortal: portalMain, "failing_only": "false"},
	}

	releases := releasestore.NewReleaseStore()
	require.NoError(t, releases.Replace(context.Background(), "ns/r", []domainrelease.EntryView{
		{PortalRef: portalMain, Day: day20260321, Date: time.Now()},
	}))
	s := newTestServer(Readers{Releases: releases})

	for name, tool := range tools {
		props := tool.Tool.InputSchema.Properties
		if _, paged := props[keyCursor]; !paged {
			continue
		}
		filters := map[string]string{}
		for prop := range props {
			if prop != keyCursor && prop != keyLimit {
				filters[prop] = resolved[name][prop]
			}
		}
		cursor := encodeListCursor(0, listFingerprint(name, filters))

		same := callTool(t, s, name, map[string]any{keyCursor: cursor})
		require.False(t, same.IsError, "%s: %s", name, extractTextContent(same))

		for prop := range filters {
			value, ok := values[prop]
			if !ok {
				value = "changed"
			}
			args := map[string]any{keyCursor: cursor}
			if name == toolListReleases {
				// Pinned, so that an unknown portal reaches the cursor check.
				args[keyDay] = day20260321
			}
			args[prop] = value
			changed := callTool(t, s, name, args)
			require.True(t, changed.IsError, "%s accepted a cursor after %s changed", name, prop)
			require.Contains(t, extractTextContent(changed), errCursorMismatch.Error())
		}
	}
}

func TestListReleasesCursorAfterNewDay(t *testing.T) {
	ctx := context.Background()
	store := releasestore.NewReleaseStore()
	require.NoError(t, store.Replace(ctx, "ns/first", []domainrelease.EntryView{
		{PortalRef: portalMain, Day: day20260321, Version: "v1", Date: time.Now()},
		{PortalRef: portalMain, Day: day20260321, Version: "v2", Date: time.Now()},
	}))
	s := newTestServer(Readers{Releases: store})
	first := decodeListPageT(t, callTool(t, s, toolListReleases, map[string]any{keyLimit: 1}))
	require.True(t, first.HasMore)
	next := map[string]any{keyLimit: 1, keyCursor: first.NextCursor}
	require.Equal(t, 1, decodeListPageT(t, callTool(t, s, toolListReleases, next)).Count)

	require.NoError(t, store.Replace(ctx, "ns/second", []domainrelease.EntryView{
		{PortalRef: portalMain, Day: day20260322, Version: "v3", Date: time.Now()},
	}))
	stale := callTool(t, s, toolListReleases, next)
	require.True(t, stale.IsError)
	require.Contains(t, extractTextContent(stale), "pass the day returned with the first page")

	next[keyDay] = day20260321
	require.Equal(t, 1, decodeListPageT(t, callTool(t, s, toolListReleases, next)).Count)
}

func TestNewServerRejectsMissingReaders(t *testing.T) {
	_, err := NewServer(Readers{})
	require.ErrorContains(t, err, "FQDN, Portal, Alerts")

	readers := seededReaders(t)
	readers.Images = nil
	_, err = NewServer(readers)
	require.EqualError(t, err, "missing MCP readers: Images")
}

func TestMountServesCatalogOnEveryPath(t *testing.T) {
	web := webserver.New(webserver.Config{}, nil, nil, nil)
	newTestServer(Readers{}).Mount(web.MountHandler)
	httpServer := httptest.NewServer(web.Handler())
	defer httpServer.Close()

	// Written out on purpose: existing client configurations use these paths.
	for _, path := range []string{
		"/mcp", "/mcp/dns", "/mcp/alerts", "/mcp/metrics", "/mcp/releases",
		"/mcp/netpol", "/mcp/status", "/mcp/image", "/mcp/scalers",
	} {
		body, err := json.Marshal(map[string]any{
			keyJSONRPC: jsonrpc20, "id": 1, keyMethod: methodToolsList,
			keyParams: map[string]any{keyMeta: map[string]any{
				metaProtocolVersion:    protoModern,
				metaClientInfo:         map[string]any{keyName: clientModern, keyVersion: clientVersion},
				metaClientCapabilities: map[string]any{},
			}},
		})
		require.NoError(t, err)
		req, err := http.NewRequest(http.MethodPost, httpServer.URL+path, strings.NewReader(string(body)))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set(headerProtocolVersion, protoModern)
		req.Header.Set(headerMcpMethod, methodToolsList)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		var message struct {
			Result struct {
				Tools []struct {
					Name string `json:"name"`
				} `json:"tools"`
			} `json:"result"`
		}
		err = json.NewDecoder(resp.Body).Decode(&message)
		require.NoError(t, resp.Body.Close())
		require.NoError(t, err, path)
		names := make([]string, 0, len(message.Result.Tools))
		for _, tool := range message.Result.Tools {
			names = append(names, tool.Name)
		}
		require.Equal(t, catalogToolNames, names, path)
	}
}

func readResourceT(t *testing.T, s *Server, uri string) (string, *mcp.JSONRPCError) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		keyJSONRPC: jsonrpc20, "id": 1, keyMethod: methodResourcesRead, keyParams: map[string]any{keyURI: uri},
	})
	require.NoError(t, err)
	switch resp := s.mcpServer.HandleMessage(context.Background(), payload).(type) {
	case mcp.JSONRPCError:
		return "", &resp
	case mcp.JSONRPCResponse:
		return resp.Result.(mcp.ReadResourceResult).Contents[0].(mcp.TextResourceContents).Text, nil
	default:
		require.FailNow(t, "unexpected resources/read response", "%T", resp)
		return "", nil
	}
}

func TestResourceURIDecoding(t *testing.T) {
	s := newTestServer(seededReaders(t))
	for _, uri := range []string{
		"sreportal://portal/main/fqdn/*.wild.example.com",
		"sreportal://portal/main/fqdn/%2A.wild.example.com",
		"sreportal://portal/ma%69n/fqdn/%2A.WILD.example.com.",
	} {
		text, rpcErr := readResourceT(t, s, uri)
		require.Nil(t, rpcErr, uri)
		require.Contains(t, text, `"name": "*.wild.example.com"`)
	}
	for _, uri := range []string{
		"sreportal://portal/main/fqdn/api%2Fexample.com",
		"sreportal://portal/main/fqdn/a/b",
		"sreportal://portal/ghost/status",
		"sreportal://portal/ghost/alerts",
	} {
		_, rpcErr := readResourceT(t, s, uri)
		require.NotNil(t, rpcErr, uri)
		require.Equal(t, mcp.RESOURCE_NOT_FOUND, rpcErr.Error.Code, uri)
	}
}

func TestResourcesStayOnTheirPortal(t *testing.T) {
	s := newTestServer(seededReaders(t))
	for _, kind := range []string{"status", "alerts", "images", "scalers"} {
		text, rpcErr := readResourceT(t, s, "sreportal://portal/main/"+kind)
		require.Nil(t, rpcErr, kind)
		require.Contains(t, text, "main")
		require.NotContains(t, text, "prod", kind)
	}
	status, _ := readResourceT(t, s, "sreportal://portal/main/status")
	require.Contains(t, status, `"global_status": "major_outage"`)
}

func TestStatusResourceReportsTruncation(t *testing.T) {
	readers := seededReaders(t)
	views := make([]domaincomponent.ComponentView, 0, 51)
	for i := range 51 {
		views = append(views, domaincomponent.ComponentView{Name: fmt.Sprintf("c-%02d", i), PortalRef: portalMain})
	}
	components := componentstore.NewComponentStore()
	require.NoError(t, components.Replace(context.Background(), "ns/c", views))
	readers.Components = components

	text, rpcErr := readResourceT(t, newTestServer(readers), "sreportal://portal/main/status")
	require.Nil(t, rpcErr)
	var snapshot portalStatusResource
	require.NoError(t, json.Unmarshal([]byte(text), &snapshot))
	require.Len(t, snapshot.Components, 50)
	require.True(t, snapshot.Truncated)
	require.Equal(t, map[string]int{"components": 51, "incidents": 1, "maintenances": 1}, snapshot.Totals)
}

func TestScalersResourceReportsSyncState(t *testing.T) {
	ctx := context.Background()
	readers := seededReaders(t)
	store := scalerstore.NewStore()
	require.NoError(t, store.RecordSync(ctx, portalMain, domainscaler.SyncState{
		LastSynced: time.Date(2026, 3, 21, 10, 0, 0, 0, time.UTC), Error: "remote unreachable",
	}))
	readers.Scalers = store

	text, rpcErr := readResourceT(t, newTestServer(readers), "sreportal://portal/main/scalers")
	require.Nil(t, rpcErr)
	require.JSONEq(t, `{
		"portal": "main", "last_synced": "2026-03-21T10:00:00Z",
		"sync_error": "remote unreachable", "items": []
	}`, text)
}

var errReader = errors.New("reader down")

type failingScalers struct{ domainscaler.Reader }

func (failingScalers) List(context.Context, string) ([]domainscaler.View, error) {
	return nil, errReader
}

type failingComponents struct {
	domaincomponent.ComponentReader
}

func (failingComponents) List(context.Context, domaincomponent.ListOptions) ([]domaincomponent.ComponentView, error) {
	return nil, errReader
}

type failingImages struct{ domainimage.ImageReader }

func (failingImages) List(context.Context, domainimage.ImageFilters) ([]domainimage.ImageView, error) {
	return nil, errReader
}

type failingAlerts struct {
	domainalertmanager.AlertmanagerReader
}

func (failingAlerts) List(context.Context, domainalertmanager.AlertmanagerFilters) ([]domainalertmanager.AlertmanagerView, error) {
	return nil, errReader
}

func TestReaderErrorsAreReportedAndCounted(t *testing.T) {
	readers := seededReaders(t)
	readers.Scalers = failingScalers{}
	readers.Components = failingComponents{}
	readers.Images = failingImages{}
	readers.Alerts = failingAlerts{}
	s := newTestServer(readers)

	for _, tool := range []string{
		toolListScalers, toolListComponents, toolGetPlatformStatus, toolListAlerts,
		toolListImages, toolListUpgrades, toolListMutations, toolImageSummary,
	} {
		calls := metrics.MCPToolCallsTotal.WithLabelValues("sreportal", tool)
		failures := metrics.MCPToolCallErrorsTotal.WithLabelValues("sreportal", tool)
		callsBefore, failuresBefore := testutil.ToFloat64(calls), testutil.ToFloat64(failures)
		result := callTool(t, s, tool, nil)
		require.True(t, result.IsError, tool)
		require.Contains(t, extractTextContent(result), errReader.Error())
		require.InDelta(t, callsBefore+1, testutil.ToFloat64(calls), 0)
		require.InDelta(t, failuresBefore+1, testutil.ToFloat64(failures), 0)
	}

	for _, kind := range []string{"status", "alerts", "images", "scalers"} {
		reads := metrics.MCPResourceReadsTotal.WithLabelValues("sreportal", "portal-"+kind)
		failures := metrics.MCPResourceReadErrorsTotal.WithLabelValues("sreportal", "portal-"+kind)
		readsBefore, failuresBefore := testutil.ToFloat64(reads), testutil.ToFloat64(failures)
		_, rpcErr := readResourceT(t, s, "sreportal://portal/main/"+kind)
		require.NotNil(t, rpcErr, kind)
		require.NotEqual(t, mcp.RESOURCE_NOT_FOUND, rpcErr.Error.Code, kind)
		require.InDelta(t, readsBefore+1, testutil.ToFloat64(reads), 0)
		require.InDelta(t, failuresBefore+1, testutil.ToFloat64(failures), 0)
	}
}

func TestPromptErrorsAreCounted(t *testing.T) {
	s := newTestServer(Readers{})
	failures := metrics.MCPPromptGetErrorsTotal.WithLabelValues("sreportal", "firing_alerts")
	before := testutil.ToFloat64(failures)
	_, err := s.promptResult(context.Background(), "firing_alerts", map[string]string{keyRegion: "eu"})
	require.Error(t, err)
	require.InDelta(t, before+1, testutil.ToFloat64(failures), 0)
}
