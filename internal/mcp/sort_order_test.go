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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	domaincomponent "github.com/golgoth31/sreportal/internal/domain/component"
	domainimage "github.com/golgoth31/sreportal/internal/domain/image"
	domainincident "github.com/golgoth31/sreportal/internal/domain/incident"
	domainmaint "github.com/golgoth31/sreportal/internal/domain/maintenance"
	domainnetpol "github.com/golgoth31/sreportal/internal/domain/netpol"
	domainportal "github.com/golgoth31/sreportal/internal/domain/portal"
	domainrelease "github.com/golgoth31/sreportal/internal/domain/release"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	componentstore "github.com/golgoth31/sreportal/internal/readstore/component"
	imagestore "github.com/golgoth31/sreportal/internal/readstore/image"
	incidentstore "github.com/golgoth31/sreportal/internal/readstore/incident"
	maintenancestore "github.com/golgoth31/sreportal/internal/readstore/maintenance"
	netpolstore "github.com/golgoth31/sreportal/internal/readstore/netpol"
	portalstore "github.com/golgoth31/sreportal/internal/readstore/portal"
	releasestore "github.com/golgoth31/sreportal/internal/readstore/release"
	"github.com/mark3labs/mcp-go/mcp"
)

const (
	tiedCore     = "tied-core"
	tiedWeb      = "tied-web"
	tiedAPIRepo  = "myorg/tied-api"
	tiedImageTag = "v9.9.9"
	tiedSvcA     = "tied-svc-a"
	tiedSvcB     = "tied-svc-b"
)

func collectPagedKeys(
	call func(cursor string) (*mcp.CallToolResult, error),
	keyOf func(raw json.RawMessage) string,
) []string {
	var keys []string
	cursor := ""
	for {
		result, err := call(cursor)
		Expect(err).NotTo(HaveOccurred())
		Expect(isErrorResult(result)).To(BeFalse(), extractTextContent(result))
		page := decodeListPage(extractTextContent(result))
		Expect(page.Items).To(HaveLen(1))
		keys = append(keys, keyOf(page.Items[0]))
		if !page.HasMore {
			Expect(page.NextCursor).To(BeEmpty())
			break
		}
		Expect(page.NextCursor).NotTo(BeEmpty())
		cursor = page.NextCursor
		Expect(len(keys)).To(BeNumerically("<", 20), "pagination did not terminate")
	}
	return keys
}

type unsortedScalerReader struct {
	views []domainscaler.View
}

func (r unsortedScalerReader) List(_ context.Context, portal string) ([]domainscaler.View, error) {
	out := make([]domainscaler.View, 0, len(r.views))
	for _, view := range r.views {
		if view.Portal == portal {
			out = append(out, view)
		}
	}
	return out, nil
}

func (r unsortedScalerReader) SyncState(_ context.Context, _ string) (domainscaler.SyncState, error) {
	return domainscaler.SyncState{}, nil
}

func jsonField(raw json.RawMessage, field string) string {
	var item map[string]any
	Expect(json.Unmarshal(raw, &item)).To(Succeed())
	value, _ := item[field].(string)
	return value
}

var _ = Describe("tied sort keys", func() {
	It("pages list_components in a total order when names collide", func() {
		ctx := context.Background()
		store := componentstore.NewComponentStore()
		Expect(store.Replace(ctx, "ns-b/status", []domaincomponent.ComponentView{
			{Name: keyAPI, DisplayName: "API B", Group: tiedCore, PortalRef: portalProd},
		})).To(Succeed())
		Expect(store.Replace(ctx, "ns-a/status", []domaincomponent.ComponentView{
			{Name: keyAPI, DisplayName: "API A", Group: tiedCore, PortalRef: portalMain},
		})).To(Succeed())
		portals := portalstore.NewPortalStore()
		Expect(portals.Replace(ctx, "ns/main", domainportal.PortalView{Name: portalMain})).To(Succeed())
		server := newTestServer(Readers{Portal: portals, Components: store})

		want := []string{portalMain + "/" + keyAPI, portalProd + "/" + keyAPI}
		var first []string
		for range 12 {
			got := collectPagedKeys(func(cursor string) (*mcp.CallToolResult, error) {
				args := map[string]any{keyLimit: 1}
				if cursor != "" {
					args[keyCursor] = cursor
				}
				return server.handleListComponents(ctx, newCallToolRequest(toolListComponents, args))
			}, func(raw json.RawMessage) string {
				return jsonField(raw, "portal_ref") + "/" + jsonField(raw, "name")
			})
			Expect(got).To(Equal(want))
			if first == nil {
				first = got
			}
			Expect(got).To(Equal(first))
		}

		contents, err := server.readResource(ctx, "sreportal://portal/main/status")
		Expect(err).NotTo(HaveOccurred())
		var snapshot struct {
			Components []ComponentResult `json:"components"`
		}
		Expect(json.Unmarshal([]byte(contents), &snapshot)).To(Succeed())
		Expect(snapshot.Components).To(HaveLen(1))
		Expect(snapshot.Components[0].PortalRef).To(Equal(portalMain))
	})

	It("pages list_incidents in a total order when names collide", func() {
		ctx := context.Background()
		store := incidentstore.NewIncidentStore()
		Expect(store.Replace(ctx, "ns-b/status", []domainincident.IncidentView{
			{Name: keyAPI, Title: "Prod API", PortalRef: portalProd, CurrentPhase: domainincident.PhaseInvestigating},
		})).To(Succeed())
		Expect(store.Replace(ctx, "ns-a/status", []domainincident.IncidentView{
			{Name: keyAPI, Title: "Main API", PortalRef: portalMain, CurrentPhase: domainincident.PhaseInvestigating},
		})).To(Succeed())
		server := newTestServer(Readers{Incidents: store})

		want := []string{portalMain + "/" + keyAPI, portalProd + "/" + keyAPI}
		for range 12 {
			got := collectPagedKeys(func(cursor string) (*mcp.CallToolResult, error) {
				args := map[string]any{keyLimit: 1}
				if cursor != "" {
					args[keyCursor] = cursor
				}
				return server.handleListIncidents(ctx, newCallToolRequest(toolListIncidents, args))
			}, func(raw json.RawMessage) string {
				return jsonField(raw, "portal_ref") + "/" + jsonField(raw, "name")
			})
			Expect(got).To(Equal(want))
		}
	})

	It("pages list_maintenances in a total order when names collide", func() {
		ctx := context.Background()
		store := maintenancestore.NewMaintenanceStore()
		now := time.Now().UTC()
		Expect(store.Replace(ctx, "ns-b/status", []domainmaint.MaintenanceView{
			{
				Name: keyAPI, Title: "Prod window", PortalRef: portalProd,
				ScheduledStart: now, ScheduledEnd: now.Add(time.Hour),
				Phase: domainmaint.PhaseUpcoming,
			},
		})).To(Succeed())
		Expect(store.Replace(ctx, "ns-a/status", []domainmaint.MaintenanceView{
			{
				Name: keyAPI, Title: "Main window", PortalRef: portalMain,
				ScheduledStart: now, ScheduledEnd: now.Add(time.Hour),
				Phase: domainmaint.PhaseUpcoming,
			},
		})).To(Succeed())
		server := newTestServer(Readers{Maintenances: store})

		want := []string{portalMain + "/" + keyAPI, portalProd + "/" + keyAPI}
		for range 12 {
			got := collectPagedKeys(func(cursor string) (*mcp.CallToolResult, error) {
				args := map[string]any{keyLimit: 1}
				if cursor != "" {
					args[keyCursor] = cursor
				}
				return server.handleListMaintenances(ctx, newCallToolRequest(toolListMaintenances, args))
			}, func(raw json.RawMessage) string {
				return jsonField(raw, "portal_ref") + "/" + jsonField(raw, "name")
			})
			Expect(got).To(Equal(want))
		}
	})

	It("pages list_scalers by kind then name when names collide", func() {
		ctx := context.Background()
		pStore := portalstore.NewPortalStore()
		Expect(pStore.Replace(ctx, "sreportal-system/main", domainportal.PortalView{
			Name: portalMain, Namespace: nsSystem, Title: "Tied Main", Main: true, Ready: true,
			Features: domainportal.PortalFeatures{CloudScaler: true},
		})).To(Succeed())
		store := unsortedScalerReader{views: []domainscaler.View{
			{Portal: portalMain, Kind: kindK8s, Name: tiedWeb, UID: "uid-k8s"},
			{Portal: portalMain, Kind: "Gcp", Name: tiedWeb, UID: "uid-gcp"},
		}}
		server := newTestServer(Readers{Portal: pStore, Scalers: store})

		want := []string{"Gcp/tied-web", kindK8s + "/tied-web"}
		for range 12 {
			got := collectPagedKeys(func(cursor string) (*mcp.CallToolResult, error) {
				args := map[string]any{keyLimit: 1, keyPortal: portalMain}
				if cursor != "" {
					args[keyCursor] = cursor
				}
				return server.handleListScalers(ctx, newCallToolRequest(toolListScalers, args))
			}, func(raw json.RawMessage) string {
				return jsonField(raw, "kind") + "/" + jsonField(raw, "name")
			})
			Expect(got).To(Equal(want))
		}

		contents, err := server.readResource(ctx, "sreportal://portal/main/scalers")
		Expect(err).NotTo(HaveOccurred())
		var snapshot struct {
			Items []ScalerResult `json:"items"`
		}
		Expect(json.Unmarshal([]byte(contents), &snapshot)).To(Succeed())
		Expect(snapshot.Items).To(HaveLen(2))
		Expect(snapshot.Items[0].Kind).To(Equal("Gcp"))
		Expect(snapshot.Items[1].Kind).To(Equal(kindK8s))
	})

	It("pages list_images by portal when registry repository and tag collide", func() {
		ctx := context.Background()
		store := imagestore.NewStore()
		Expect(store.ReplaceForNamespace(ctx, portalProd, registryDocker, nsDefault, []domainimage.ImageView{
			{
				PortalRef: portalProd, Registry: registryDocker, Repository: tiedAPIRepo,
				Tag: tiedImageTag, TagType: domainimage.TagTypeSemver, OriginalImage: "prod.example/api:v9.9.9",
			},
		})).To(Succeed())
		Expect(store.ReplaceForNamespace(ctx, portalMain, registryDocker, nsDefault, []domainimage.ImageView{
			{
				PortalRef: portalMain, Registry: registryDocker, Repository: tiedAPIRepo,
				Tag: tiedImageTag, TagType: domainimage.TagTypeSemver, OriginalImage: "main.example/api:v9.9.9",
			},
		})).To(Succeed())
		server := newTestServer(Readers{Images: store})

		want := []string{"main.example/api:v9.9.9", "prod.example/api:v9.9.9"}
		for range 12 {
			got := collectPagedKeys(func(cursor string) (*mcp.CallToolResult, error) {
				args := map[string]any{keyLimit: 1}
				if cursor != "" {
					args[keyCursor] = cursor
				}
				return server.handleListImages(ctx, newCallToolRequest(toolListImages, args))
			}, func(raw json.RawMessage) string {
				return jsonField(raw, "original_image")
			})
			Expect(got).To(Equal(want))
		}
	})

	It("pages list_network_flows by edge type when from and to collide", func() {
		ctx := context.Background()
		store := netpolstore.NewFlowGraphStore()
		Expect(store.ReplaceNodes(ctx, "nfd-tie", portalMain, []domainnetpol.FlowNode{
			{ID: tiedSvcA, Label: tiedSvcA, Namespace: nsDefault, NodeType: "tied-service", Group: nsDefault},
			{ID: tiedSvcB, Label: tiedSvcB, Namespace: nsDefault, NodeType: "tied-service", Group: nsDefault},
		})).To(Succeed())
		Expect(store.ReplaceEdges(ctx, "nfd-tie", portalMain, []domainnetpol.FlowEdge{
			{From: tiedSvcA, To: tiedSvcB, EdgeType: "observed"},
			{From: tiedSvcA, To: tiedSvcB, EdgeType: "allowed"},
		})).To(Succeed())
		server := newTestServer(Readers{Flows: store})

		want := []string{"allowed", "observed"}
		for range 12 {
			var got []string
			cursor := ""
			for {
				args := map[string]any{keyLimit: 1}
				if cursor != "" {
					args[keyCursor] = cursor
				}
				result, err := server.handleListFlows(ctx, newCallToolRequest("list_network_flows", args))
				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())
				page := decodeFlowPage(extractTextContent(result))
				Expect(page.Edges).To(HaveLen(1))
				got = append(got, page.Edges[0].EdgeType)
				if !page.HasMore {
					break
				}
				cursor = page.NextCursor
			}
			Expect(got).To(Equal(want))
		}
	})

	It("pages list_portals by namespace when names collide", func() {
		ctx := context.Background()
		store := portalstore.NewPortalStore()
		Expect(store.Replace(ctx, "ns-b/main", domainportal.PortalView{
			Name: portalMain, Namespace: "ns-b", Title: "Main B", Ready: true,
		})).To(Succeed())
		Expect(store.Replace(ctx, "ns-a/main", domainportal.PortalView{
			Name: portalMain, Namespace: "ns-a", Title: "Main A", Ready: true,
		})).To(Succeed())
		server := newTestServer(Readers{Portal: store})

		want := []string{"ns-a", "ns-b"}
		for range 12 {
			got := collectPagedKeys(func(cursor string) (*mcp.CallToolResult, error) {
				args := map[string]any{keyLimit: 1}
				if cursor != "" {
					args[keyCursor] = cursor
				}
				return server.handleListPortals(ctx, newCallToolRequest(toolListPortals, args))
			}, func(raw json.RawMessage) string {
				return jsonField(raw, "namespace")
			})
			Expect(got).To(Equal(want))
		}

		contents, err := server.readResource(ctx, "sreportal://portals")
		Expect(err).NotTo(HaveOccurred())
		var portals []PortalResult
		Expect(json.Unmarshal([]byte(contents), &portals)).To(Succeed())
		Expect(portals).To(HaveLen(2))
		Expect(portals[0].Namespace).To(Equal("ns-a"))
		Expect(portals[1].Namespace).To(Equal("ns-b"))
	})

	It("pages list_releases when date and origin collide", func() {
		ctx := context.Background()
		store := releasestore.NewReleaseStore()
		same := time.Date(2026, 3, 21, 10, 0, 0, 0, time.UTC)
		Expect(store.Replace(ctx, "default/release-b", []domainrelease.EntryView{
			{
				PortalRef: portalMain, Day: day20260321, Type: "rollback", Version: "v0.9.0",
				Origin: "tied-ci", Date: same,
			},
		})).To(Succeed())
		Expect(store.Replace(ctx, "default/release-a", []domainrelease.EntryView{
			{
				PortalRef: portalMain, Day: day20260321, Type: "tied-deploy", Version: "v1.0.0",
				Origin: "tied-ci", Date: same,
			},
		})).To(Succeed())
		server := newTestServer(Readers{Releases: store})

		want := []string{"rollback/v0.9.0", "tied-deploy/v1.0.0"}
		for range 12 {
			got := collectPagedKeys(func(cursor string) (*mcp.CallToolResult, error) {
				args := map[string]any{keyLimit: 1, keyPortal: portalMain, keyDay: day20260321}
				if cursor != "" {
					args[keyCursor] = cursor
				}
				return server.handleListReleases(ctx, newCallToolRequest(toolListReleases, args))
			}, func(raw json.RawMessage) string {
				return jsonField(raw, "type") + "/" + jsonField(raw, "version")
			})
			Expect(got).To(Equal(want))
		}
	})

	It("keeps status snapshot component order aligned with list_components", func() {
		ctx := context.Background()
		pStore := portalstore.NewPortalStore()
		Expect(pStore.Replace(ctx, "sreportal-system/main", domainportal.PortalView{
			Name: portalMain, Namespace: nsSystem, Title: "Tied Main", Main: true, Ready: true,
		})).To(Succeed())
		store := componentstore.NewComponentStore()
		Expect(store.Replace(ctx, "ns-b/status", []domaincomponent.ComponentView{
			{Name: tiedWeb, DisplayName: "Web", Group: groupEdge, PortalRef: portalMain},
		})).To(Succeed())
		Expect(store.Replace(ctx, "ns-a/status", []domaincomponent.ComponentView{
			{Name: keyAPI, DisplayName: "Tied API", Group: tiedCore, PortalRef: portalMain},
		})).To(Succeed())
		server := newTestServer(Readers{Portal: pStore, Components: store})

		result, err := server.handleListComponents(ctx, newCallToolRequest(toolListComponents, map[string]any{
			keyPortal: portalMain, keyLimit: 50,
		}))
		Expect(err).NotTo(HaveOccurred())
		page := decodeListPage(extractTextContent(result))
		toolNames := itemNames(page)

		contents, err := server.readResource(ctx, "sreportal://portal/main/status")
		Expect(err).NotTo(HaveOccurred())
		var snapshot struct {
			Components []ComponentResult `json:"components"`
		}
		Expect(json.Unmarshal([]byte(contents), &snapshot)).To(Succeed())
		resourceNames := make([]string, 0, len(snapshot.Components))
		for _, component := range snapshot.Components {
			resourceNames = append(resourceNames, component.Name)
		}
		Expect(resourceNames).To(Equal(toolNames))
		Expect(resourceNames).To(Equal([]string{keyAPI, tiedWeb}))
	})
})
