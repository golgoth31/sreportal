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
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	domainalertmanager "github.com/golgoth31/sreportal/internal/domain/alertmanagerreadmodel"
	domaincomponent "github.com/golgoth31/sreportal/internal/domain/component"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
	domainimage "github.com/golgoth31/sreportal/internal/domain/image"
	domainincident "github.com/golgoth31/sreportal/internal/domain/incident"
	domainmaint "github.com/golgoth31/sreportal/internal/domain/maintenance"
	domainportal "github.com/golgoth31/sreportal/internal/domain/portal"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	alertstore "github.com/golgoth31/sreportal/internal/readstore/alertmanager"
	componentstore "github.com/golgoth31/sreportal/internal/readstore/component"
	dnsstore "github.com/golgoth31/sreportal/internal/readstore/dns"
	imagestore "github.com/golgoth31/sreportal/internal/readstore/image"
	incidentstore "github.com/golgoth31/sreportal/internal/readstore/incident"
	maintenancestore "github.com/golgoth31/sreportal/internal/readstore/maintenance"
	portalstore "github.com/golgoth31/sreportal/internal/readstore/portal"
	scalerstore "github.com/golgoth31/sreportal/internal/readstore/scaler"
)

func (s *Server) readResourceContents(ctx context.Context, uri string) (mcp.TextResourceContents, error) {
	payload, err := json.Marshal(map[string]any{
		keyJSONRPC: jsonrpc20,
		"id":       1,
		keyMethod:  methodResourcesRead,
		keyParams:  map[string]any{keyURI: uri},
	})
	Expect(err).NotTo(HaveOccurred())

	switch resp := s.mcpServer.HandleMessage(ctx, payload).(type) {
	case mcp.JSONRPCError:
		if resp.Error.Code == mcp.RESOURCE_NOT_FOUND ||
			resp.Error.Code == mcp.INVALID_PARAMS ||
			strings.Contains(resp.Error.Message, server.ErrResourceNotFound.Error()) {
			return mcp.TextResourceContents{}, server.ErrResourceNotFound
		}
		return mcp.TextResourceContents{}, fmt.Errorf("%s", resp.Error.Message)
	case mcp.JSONRPCResponse:
		result, ok := resp.Result.(mcp.ReadResourceResult)
		Expect(ok).To(BeTrue(), "expected ReadResourceResult, got %T", resp.Result)
		Expect(result.Contents).NotTo(BeEmpty())
		text, ok := result.Contents[0].(mcp.TextResourceContents)
		Expect(ok).To(BeTrue(), "expected TextResourceContents, got %T", result.Contents[0])
		return text, nil
	default:
		return mcp.TextResourceContents{}, fmt.Errorf("unexpected resources/read response %T", resp)
	}
}

func (s *Server) readResource(ctx context.Context, uri string) (string, error) {
	text, err := s.readResourceContents(ctx, uri)
	if err != nil {
		return "", err
	}
	return text.Text, nil
}

func resourceTemplateURIs(s *Server, ctx context.Context) []string {
	payload, err := json.Marshal(map[string]any{
		keyJSONRPC: jsonrpc20,
		"id":       1,
		keyMethod:  "resources/templates/list",
	})
	Expect(err).NotTo(HaveOccurred())

	resp, ok := s.mcpServer.HandleMessage(ctx, payload).(mcp.JSONRPCResponse)
	Expect(ok).To(BeTrue())
	result, ok := resp.Result.(mcp.ListResourceTemplatesResult)
	Expect(ok).To(BeTrue(), "expected ListResourceTemplatesResult, got %T", resp.Result)

	uris := make([]string, 0, len(result.ResourceTemplates))
	for _, tmpl := range result.ResourceTemplates {
		uris = append(uris, tmpl.URITemplate.Raw())
	}
	return uris
}

func jsonRPCErrorCode(raw []byte) float64 {
	message := decodeJSONRPC(raw)
	Expect(message).To(HaveKey("error"))
	errObj := message["error"].(map[string]any)
	return errObj["code"].(float64)
}

var _ = Describe("portal resources", func() {
	var (
		ctx       context.Context
		store     *dnsstore.FQDNStore
		pStore    *portalstore.PortalStore
		alerts    *alertstore.AlertmanagerStore
		comps     *componentstore.ComponentStore
		incidents *incidentstore.IncidentStore
		maints    *maintenancestore.MaintenanceStore
		images    *imagestore.Store
		scalers   *scalerstore.Store
		s         *Server
	)

	BeforeEach(func() {
		ctx = context.Background()
		store = seedDNSStore()
		Expect(store.Replace(ctx, "production/test-dns-2", portalProd, []domaindns.FQDNView{
			{
				Name: "prod-api.example.com", Source: domaindns.SourceExternalDNS,
				Groups: []string{groupServices}, RecordType: "A",
				Targets: []string{"10.10.10.1"},
				Portals: []string{portalProd}, Namespace: portalProduction,
			},
			{
				Name: "only-on-prod.example.com", Source: domaindns.SourceExternalDNS,
				Groups: []string{groupServices}, RecordType: "A",
				Targets: []string{"10.10.10.2"},
				Portals: []string{portalProd}, Namespace: portalProduction,
			},
		})).To(Succeed())

		pStore = portalstore.NewPortalStore()
		Expect(pStore.Replace(ctx, "sreportal-system/main", domainportal.PortalView{
			Name: portalMain, Namespace: nsSystem, Title: "Main", Main: true, Ready: true,
			Features: domainportal.PortalFeatures{CloudScaler: true},
		})).To(Succeed())
		Expect(pStore.Replace(ctx, "sreportal-system/prod", domainportal.PortalView{
			Name: portalProd, Namespace: nsSystem, Title: "Prod", Ready: true,
			Features: domainportal.PortalFeatures{CloudScaler: true},
		})).To(Succeed())

		alerts = alertstore.NewAlertmanagerStore()
		Expect(alerts.Replace(ctx, "default/am-main", domainalertmanager.AlertmanagerView{
			Name: "am-main", Namespace: nsDefault, PortalRef: portalMain, Ready: true,
			Alerts: []domainalertmanager.AlertView{
				{Fingerprint: "fp-active", State: stateActive, Labels: map[string]string{keyAlertname: "APIDown"}},
				{Fingerprint: "fp-suppressed", State: "suppressed", Labels: map[string]string{keyAlertname: "Muted"}},
			},
		})).To(Succeed())

		comps = componentstore.NewComponentStore()
		Expect(comps.Replace(ctx, "default/status", []domaincomponent.ComponentView{
			{
				Name: keyAPI, DisplayName: "API", Group: groupCore, PortalRef: portalMain,
				DeclaredStatus: "operational", ComputedStatus: "degraded",
			},
		})).To(Succeed())

		incidents = incidentstore.NewIncidentStore()
		Expect(incidents.Replace(ctx, "default/status", []domainincident.IncidentView{
			{
				Name: "inc-open", Title: "API errors", PortalRef: portalMain,
				Severity: "major", CurrentPhase: domainincident.PhaseInvestigating,
			},
			{
				Name: "inc-done", Title: "Old outage", PortalRef: portalMain,
				Severity: "minor", CurrentPhase: domainincident.PhaseResolved,
			},
		})).To(Succeed())

		now := time.Now().UTC()
		maints = maintenancestore.NewMaintenanceStore()
		Expect(maints.Replace(ctx, "default/status", []domainmaint.MaintenanceView{
			{
				Name: "maint-soon", Title: "DB upgrade", PortalRef: portalMain,
				ScheduledStart: now.Add(time.Hour), ScheduledEnd: now.Add(2 * time.Hour),
				AffectedStatus: statusMaintenance, Phase: domainmaint.PhaseUpcoming,
			},
			{
				Name: "maint-now", Title: "Cache flush", PortalRef: portalMain,
				ScheduledStart: now.Add(-time.Hour), ScheduledEnd: now.Add(time.Hour),
				AffectedStatus: statusMaintenance, Phase: domainmaint.PhaseInProgress,
			},
			{
				Name: "maint-done", Title: "Old window", PortalRef: portalMain,
				ScheduledStart: now.Add(-4 * time.Hour), ScheduledEnd: now.Add(-3 * time.Hour),
				AffectedStatus: statusMaintenance, Phase: domainmaint.PhaseCompleted,
			},
		})).To(Succeed())

		images = imagestore.NewStore()
		Expect(images.ReplaceForNamespace(ctx, portalMain, registryDocker, nsDefault, []domainimage.ImageView{
			{
				PortalRef: portalMain, Registry: registryDocker, Repository: "myorg/api",
				Tag: "v1.2.3", TagType: domainimage.TagTypeSemver, UpgradeAvailable: true,
			},
		})).To(Succeed())

		scalers = scalerstore.NewStore()
		Expect(scalers.Upsert(ctx, domainscaler.View{
			Portal: portalMain, Kind: kindK8s, Name: scalerNightly,
		})).To(Succeed())

		s = newTestServer(Readers{
			FQDN: store, Portal: pStore, Alerts: alerts, Components: comps,
			Incidents: incidents, Maintenances: maints, Images: images, Scalers: scalers,
		})
	})

	It("lists only the portals resource and reads a portal FQDN", func() {
		listed := s.mcpServer.ListResources()
		Expect(listed).To(HaveKey("sreportal://portals"))
		Expect(listed).To(HaveLen(1))

		contents, err := s.readResource(ctx, "sreportal://portal/main/fqdn/api.example.com")
		Expect(err).NotTo(HaveOccurred())
		Expect(contents).To(ContainSubstring(`"name": "api.example.com"`))
		Expect(contents).To(ContainSubstring(`"portal": "main"`))
	})

	It("treats an FQDN from another portal as missing", func() {
		_, err := s.readResource(ctx, "sreportal://portal/main/fqdn/only-on-prod.example.com")
		Expect(err).To(MatchError(server.ErrResourceNotFound))
	})

	It("lists the five resource templates", func() {
		Expect(resourceTemplateURIs(s, ctx)).To(ConsistOf(
			"sreportal://portal/{portal}/status",
			"sreportal://portal/{portal}/alerts",
			"sreportal://portal/{portal}/fqdn/{+fqdn}",
			"sreportal://portal/{portal}/images",
			"sreportal://portal/{portal}/scalers",
		))
	})

	It("reads a status snapshot for a portal", func() {
		contents, err := s.readResource(ctx, "sreportal://portal/main/status")
		Expect(err).NotTo(HaveOccurred())
		Expect(contents).To(ContainSubstring(`"global_status"`))
		Expect(contents).To(ContainSubstring(`"status_counts"`))
		Expect(contents).To(ContainSubstring(`"components"`))
		Expect(contents).To(ContainSubstring(`"name": "api"`))
		Expect(contents).To(ContainSubstring(`"incidents"`))
		Expect(contents).To(ContainSubstring(`"name": "inc-open"`))
		Expect(contents).NotTo(ContainSubstring(`"name": "inc-done"`))
		Expect(contents).To(ContainSubstring(`"maintenances"`))
		Expect(contents).To(ContainSubstring(`"name": "maint-soon"`))
		Expect(contents).To(ContainSubstring(`"name": "maint-now"`))
		Expect(contents).NotTo(ContainSubstring(`"name": "maint-done"`))
	})

	It("reads an alerts snapshot with active list_alerts JSON", func() {
		contents, err := s.readResource(ctx, "sreportal://portal/main/alerts")
		Expect(err).NotTo(HaveOccurred())
		Expect(contents).To(ContainSubstring(`"portal_ref": "main"`))
		Expect(contents).To(ContainSubstring(`"alertname": "APIDown"`))
		Expect(contents).NotTo(ContainSubstring(`"alertname": "Muted"`))
	})

	It("reads an images snapshot with image_summary host rows", func() {
		contents, err := s.readResource(ctx, "sreportal://portal/main/images")
		Expect(err).NotTo(HaveOccurred())
		Expect(contents).To(ContainSubstring(`"host": "docker.io"`))
		Expect(contents).To(ContainSubstring(`"images": 1`))
		Expect(contents).To(ContainSubstring(`"upgrades": 1`))
	})

	It("reads a scalers snapshot with list_scalers cards", func() {
		contents, err := s.readResource(ctx, "sreportal://portal/main/scalers")
		Expect(err).NotTo(HaveOccurred())
		Expect(contents).To(ContainSubstring(`"name": "` + scalerNightly + `"`))
		Expect(contents).To(ContainSubstring(`"kind": "` + kindK8s + `"`))
	})

	It("returns the disabled-feature text when cloudScaler is off", func() {
		Expect(pStore.Replace(ctx, "sreportal-system/main", domainportal.PortalView{
			Name: portalMain, Namespace: nsSystem, Title: "Main", Main: true, Ready: true,
		})).To(Succeed())

		contents, err := s.readResourceContents(ctx, "sreportal://portal/main/scalers")
		Expect(err).NotTo(HaveOccurred())
		Expect(contents.MIMEType).To(Equal("application/json"))

		var body struct {
			Message string `json:"message"`
		}
		Expect(json.Unmarshal([]byte(contents.Text), &body)).To(Succeed())
		Expect(body.Message).To(Equal(`The cloudScaler feature is disabled on portal "main".`))
	})

	It("returns the same FQDN record type as get_fqdn_details when A and AAAA share a name", func() {
		Expect(store.Replace(ctx, "default/test-dns-aaaa", portalMain, []domaindns.FQDNView{
			{
				Name: fqdnAPI, Source: domaindns.SourceExternalDNS,
				Groups: []string{fqdnWeb}, RecordType: "AAAA",
				Targets: []string{"2001:db8::1"},
				Portals: []string{portalMain}, Namespace: nsDefault,
			},
		})).To(Succeed())

		contents, err := s.readResource(ctx, "sreportal://portal/main/fqdn/api.example.com")
		Expect(err).NotTo(HaveOccurred())
		var resourceDetails FQDNDetails
		Expect(json.Unmarshal([]byte(contents), &resourceDetails)).To(Succeed())

		var toolType string
		for range 40 {
			result, toolErr := s.handleGetFQDNDetails(ctx, newCallToolRequest("get_fqdn_details", map[string]any{
				keyFqdn: fqdnAPI,
			}))
			Expect(toolErr).NotTo(HaveOccurred())
			text := extractTextContent(result)
			var details FQDNDetails
			Expect(json.Unmarshal([]byte(text[strings.Index(text, "{"):]), &details)).To(Succeed())
			if toolType == "" {
				toolType = details.RecordType
			}
			Expect(details.RecordType).To(Equal(toolType))
		}

		Expect(resourceDetails.RecordType).To(Equal(toolType))
		Expect(resourceDetails.RecordType).To(Equal("A"))
	})

	It("caps a collection of 51 entries", func() {
		capped := alertstore.NewAlertmanagerStore()
		for i := range 51 {
			name := fmt.Sprintf("am-%02d", i)
			Expect(capped.Replace(ctx, "default/"+name, domainalertmanager.AlertmanagerView{
				Name: name, Namespace: nsDefault, PortalRef: portalMain, Ready: true,
				Alerts: []domainalertmanager.AlertView{
					{Fingerprint: name, State: stateActive, Labels: map[string]string{keyAlertname: name}},
				},
			})).To(Succeed())
		}
		cappedServer := newTestServer(Readers{Portal: pStore, Alerts: capped})

		contents, err := cappedServer.readResource(ctx, "sreportal://portal/main/alerts")
		Expect(err).NotTo(HaveOccurred())

		var snapshot struct {
			Items     []json.RawMessage `json:"items"`
			Truncated bool              `json:"truncated"`
			Total     int               `json:"total"`
		}
		Expect(json.Unmarshal([]byte(contents), &snapshot)).To(Succeed())
		Expect(snapshot.Items).To(HaveLen(50))
		Expect(snapshot.Truncated).To(BeTrue())
		Expect(snapshot.Total).To(Equal(51))
	})

	It("rejects unknown URIs, empty portal segments, and slashes inside a segment", func() {
		_, err := s.readResource(ctx, "sreportal://missing")
		Expect(err).To(MatchError(server.ErrResourceNotFound))

		_, err = s.readResource(ctx, "sreportal://portal//status")
		Expect(err).To(MatchError(server.ErrResourceNotFound))

		_, err = s.readResource(ctx, "sreportal://portal/main/fqdn/foo/bar")
		Expect(err).To(MatchError(server.ErrResourceNotFound))
	})

	It("returns era-specific codes for a missing matched FQDN resource", func() {
		httpServer := httptest.NewServer(s.Handler())
		defer httpServer.Close()

		missingURI := "sreportal://portal/main/fqdn/missing.example.com"
		modernResp, modernBody := postJSONRPC(httpServer.URL, map[string]any{
			keyJSONRPC: jsonrpc20,
			"id":       1,
			keyMethod:  methodResourcesRead,
			keyParams: map[string]any{
				keyURI: missingURI,
				keyMeta: map[string]any{
					metaProtocolVersion:    protoModern,
					metaClientInfo:         map[string]any{keyName: clientModern, keyVersion: clientVersion},
					metaClientCapabilities: map[string]any{},
				},
			},
		}, map[string]string{
			headerProtocolVersion: protoModern,
			headerMcpMethod:       methodResourcesRead,
			"Mcp-Name":            missingURI,
		})
		defer closeHTTPBody(modernResp)
		Expect(jsonRPCErrorCode(modernBody)).To(BeEquivalentTo(-32602))

		initResp, _ := postJSONRPC(httpServer.URL, map[string]any{
			keyJSONRPC: jsonrpc20,
			"id":       1,
			keyMethod:  methodInitialize,
			keyParams: map[string]any{
				keyProtocolVersion: protoLegacy,
				keyClientInfo:      map[string]any{keyName: clientLegacy, keyVersion: clientVersion},
				keyCapabilities:    map[string]any{},
			},
		}, nil)
		defer closeHTTPBody(initResp)
		Expect(initResp.StatusCode).To(Equal(http.StatusOK))

		headers := map[string]string{}
		if sessionID := initResp.Header.Get("Mcp-Session-Id"); sessionID != "" {
			headers["Mcp-Session-Id"] = sessionID
		}
		legacyResp, legacyBody := postJSONRPC(httpServer.URL, map[string]any{
			keyJSONRPC: jsonrpc20,
			"id":       2,
			keyMethod:  methodResourcesRead,
			keyParams:  map[string]any{keyURI: missingURI},
		}, headers)
		defer closeHTTPBody(legacyResp)
		Expect(jsonRPCErrorCode(legacyBody)).To(BeEquivalentTo(-32002))
	})

	It("returns era-specific codes for an unknown resource URI", func() {
		httpServer := httptest.NewServer(s.Handler())
		defer httpServer.Close()

		unknownURI := "sreportal://missing"
		modernResp, modernBody := postJSONRPC(httpServer.URL, map[string]any{
			keyJSONRPC: jsonrpc20,
			"id":       1,
			keyMethod:  methodResourcesRead,
			keyParams: map[string]any{
				keyURI: unknownURI,
				keyMeta: map[string]any{
					metaProtocolVersion:    protoModern,
					metaClientInfo:         map[string]any{keyName: clientModern, keyVersion: clientVersion},
					metaClientCapabilities: map[string]any{},
				},
			},
		}, map[string]string{
			headerProtocolVersion: protoModern,
			headerMcpMethod:       methodResourcesRead,
			"Mcp-Name":            unknownURI,
		})
		defer closeHTTPBody(modernResp)
		Expect(jsonRPCErrorCode(modernBody)).To(BeEquivalentTo(-32602))

		initResp, _ := postJSONRPC(httpServer.URL, map[string]any{
			keyJSONRPC: jsonrpc20,
			"id":       1,
			keyMethod:  methodInitialize,
			keyParams: map[string]any{
				keyProtocolVersion: protoLegacy,
				keyClientInfo:      map[string]any{keyName: clientLegacy, keyVersion: clientVersion},
				keyCapabilities:    map[string]any{},
			},
		}, nil)
		defer closeHTTPBody(initResp)
		Expect(initResp.StatusCode).To(Equal(http.StatusOK))

		headers := map[string]string{}
		if sessionID := initResp.Header.Get("Mcp-Session-Id"); sessionID != "" {
			headers["Mcp-Session-Id"] = sessionID
		}
		legacyResp, legacyBody := postJSONRPC(httpServer.URL, map[string]any{
			keyJSONRPC: jsonrpc20,
			"id":       2,
			keyMethod:  methodResourcesRead,
			keyParams:  map[string]any{keyURI: unknownURI},
		}, headers)
		defer closeHTTPBody(legacyResp)
		Expect(jsonRPCErrorCode(legacyBody)).To(BeEquivalentTo(-32002))
	})
})
