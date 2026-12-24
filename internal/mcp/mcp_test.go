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
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/apimachinery/pkg/runtime"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
	domainimage "github.com/golgoth31/sreportal/internal/domain/image"
	domainmetrics "github.com/golgoth31/sreportal/internal/domain/metrics"
	domainportal "github.com/golgoth31/sreportal/internal/domain/portal"
	domainrelease "github.com/golgoth31/sreportal/internal/domain/release"
	dnsstore "github.com/golgoth31/sreportal/internal/readstore/dns"
	imagestore "github.com/golgoth31/sreportal/internal/readstore/image"
	portalstore "github.com/golgoth31/sreportal/internal/readstore/portal"
	releasestore "github.com/golgoth31/sreportal/internal/readstore/release"
)

func TestMCP(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "MCP Suite")
}

// newCallToolRequest creates a CallToolRequest with the given arguments
func newCallToolRequest(name string, args map[string]any) mcp.CallToolRequest {
	return mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      name,
			Arguments: args,
		},
	}
}

// extractTextContent extracts text from a CallToolResult
func extractTextContent(result *mcp.CallToolResult) string {
	if result == nil || len(result.Content) == 0 {
		return ""
	}
	for _, content := range result.Content {
		if textContent, ok := content.(mcp.TextContent); ok {
			return textContent.Text
		}
	}
	return ""
}

// isErrorResult checks if the result is an error
func isErrorResult(result *mcp.CallToolResult) bool {
	return result != nil && result.IsError
}

// seedDNSStore creates and populates an FQDNStore with test data equivalent
// to the old CRD-based setup (dns1 in default/test-dns-1, dns2 in production/test-dns-2).
func seedDNSStore() *dnsstore.FQDNStore {
	store := dnsstore.NewFQDNStore()
	ctx := context.Background()
	now := time.Now()

	// dns1: default/test-dns-1 with portalRef portalMain
	_ = store.Replace(ctx, "default/test-dns-1", portalMain, []domaindns.FQDNView{
		{
			Name: fqdnAPI, Source: domaindns.SourceExternalDNS,
			Groups: []string{fqdnWeb}, Description: "Main API",
			RecordType: "A", Targets: []string{ip192dot1},
			LastSeen: now, Portals: []string{portalMain}, Namespace: nsDefault,
		},
		{
			Name: "web.example.com", Source: domaindns.SourceExternalDNS,
			Groups: []string{fqdnWeb}, RecordType: "A",
			Targets: []string{ip192dot2}, LastSeen: now,
			Portals: []string{portalMain}, Namespace: nsDefault,
		},
		{
			Name: "internal.example.com", Source: domaindns.SourceManual,
			Groups: []string{groupInternal}, RecordType: "A",
			Targets: []string{ip10dot1},
			Portals: []string{portalMain}, Namespace: nsDefault,
		},
	})

	// dns2: production/test-dns-2 with portalRef "prod"
	_ = store.Replace(ctx, "production/test-dns-2", portalProd, []domaindns.FQDNView{
		{
			Name: "prod-api.example.com", Source: domaindns.SourceExternalDNS,
			Groups: []string{groupServices}, RecordType: "A",
			Targets: []string{"10.10.10.1"},
			Portals: []string{portalProd}, Namespace: portalProduction,
		},
	})

	return store
}

// emptyPortalStore returns an empty PortalStore for tests that don't need portal data.
func emptyPortalStore() *portalstore.PortalStore {
	return portalstore.NewPortalStore()
}

type decodedListPage struct {
	Items      []json.RawMessage `json:"items"`
	Total      int               `json:"total"`
	Count      int               `json:"count"`
	HasMore    bool              `json:"has_more"`
	NextCursor string            `json:"next_cursor"`
}

func decodeListPage(text string) decodedListPage {
	jsonStart := strings.Index(text, "{")
	Expect(jsonStart).To(BeNumerically(">=", 0), "page JSON missing in %q", text)
	var page decodedListPage
	Expect(json.Unmarshal([]byte(text[jsonStart:]), &page)).To(Succeed())
	return page
}

func itemNames(page decodedListPage) []string {
	names := make([]string, 0, len(page.Items))
	for _, raw := range page.Items {
		var item struct {
			Name string `json:"name"`
		}
		Expect(json.Unmarshal(raw, &item)).To(Succeed())
		names = append(names, item.Name)
	}
	return names
}

var _ = Describe("MCP Server", func() {
	var (
		scheme *runtime.Scheme
		ctx    context.Context
	)

	BeforeEach(func() {
		ctx = context.Background()
		scheme = runtime.NewScheme()
		Expect(sreportalv1alpha1.AddToScheme(scheme)).To(Succeed())
	})

	Describe("DNSServer creation", func() {
		It("should create server with all tools registered", func() {
			store := dnsstore.NewFQDNStore()
			pStore := emptyPortalStore()

			dnsServer := newTestServer(Readers{FQDN: store, Portal: pStore})
			Expect(dnsServer).NotTo(BeNil())
			Expect(dnsServer.mcpServer).NotTo(BeNil())
			Expect(dnsServer.fqdnReader).NotTo(BeNil())
			Expect(dnsServer.portalReader).NotTo(BeNil())
		})
	})

	Describe("handleSearchFQDNs", func() {
		Context("without filters", func() {
			It("should return all FQDNs when no filters are applied", func() {
				store := seedDNSStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())

				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("Found 4 FQDN(s)"))
				Expect(text).To(ContainSubstring(fqdnAPI))
				Expect(text).To(ContainSubstring("web.example.com"))
				Expect(text).To(ContainSubstring("internal.example.com"))
				Expect(text).To(ContainSubstring("prod-api.example.com"))
			})
		})

		Context("with query filter", func() {
			It("should filter FQDNs by name substring", func() {
				store := seedDNSStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{
					keyQuery: keyAPI,
				})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())

				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("Found 2 FQDN(s)"))
				Expect(text).To(ContainSubstring(fqdnAPI))
				Expect(text).To(ContainSubstring("prod-api.example.com"))
				Expect(text).NotTo(ContainSubstring("web.example.com"))
				Expect(text).NotTo(ContainSubstring("internal.example.com"))
			})

			It("should be case-insensitive", func() {
				store := seedDNSStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{
					keyQuery: "API",
				})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring(fqdnAPI))
			})
		})

		Context("with source filter", func() {
			It("should filter by manual source", func() {
				store := seedDNSStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{
					keySource: "manual",
				})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("Found 1 FQDN(s)"))
				Expect(text).To(ContainSubstring("internal.example.com"))
				Expect(text).NotTo(ContainSubstring(fqdnAPI))
			})

			It("should filter by external-dns source", func() {
				store := seedDNSStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{
					keySource: "external-dns",
				})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				// 3 external-dns FQDNs: api, web (from dns1) + prod-api (from dns2)
				Expect(text).To(ContainSubstring("Found 3 FQDN(s)"))
				Expect(text).To(ContainSubstring(fqdnAPI))
				Expect(text).To(ContainSubstring("web.example.com"))
				Expect(text).NotTo(ContainSubstring("internal.example.com"))
			})
		})

		Context("with group filter", func() {
			It("should filter by exact group name", func() {
				store := seedDNSStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{
					"group": fqdnWeb,
				})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("Found 2 FQDN(s)"))
				Expect(text).To(ContainSubstring(fqdnAPI))
				Expect(text).To(ContainSubstring("web.example.com"))
			})
		})

		Context("with namespace filter", func() {
			It("should filter by namespace", func() {
				store := seedDNSStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{
					argNamespace: portalProduction,
				})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("Found 1 FQDN(s)"))
				Expect(text).To(ContainSubstring("prod-api.example.com"))
			})
		})

		Context("with multiple filters", func() {
			It("should combine query and source filters", func() {
				store := seedDNSStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{
					keyQuery:  "example",
					keySource: "manual",
				})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("Found 1 FQDN(s)"))
				Expect(text).To(ContainSubstring("internal.example.com"))
			})
		})

		Context("with no results", func() {
			It("should return appropriate message when no FQDNs match", func() {
				store := seedDNSStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{
					keyQuery: "nonexistent",
				})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(Equal("No FQDNs found matching the search criteria."))
			})

			It("should return appropriate message when store is empty", func() {
				store := dnsstore.NewFQDNStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(Equal("No FQDNs found matching the search criteria."))
			})
		})

		Context("with sync status", func() {
			It("should include sync_status in results", func() {
				store := dnsstore.NewFQDNStore()
				_ = store.Replace(ctx, "default/test-dns-sync", portalMain, []domaindns.FQDNView{
					{
						Name: "synced.example.com", Source: domaindns.SourceExternalDNS,
						Groups: []string{fqdnWeb}, RecordType: "A",
						Targets: []string{ip10dot1}, SyncStatus: syncStatusSync,
						Portals: []string{portalMain}, Namespace: nsDefault,
					},
					{
						Name: "drifted.example.com", Source: domaindns.SourceExternalDNS,
						Groups: []string{fqdnWeb}, RecordType: "A",
						Targets: []string{"10.0.0.2"}, SyncStatus: "notsync",
						Portals: []string{portalMain}, Namespace: nsDefault,
					},
				})

				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)

				page := decodeListPage(text)
				results := make([]FQDNResult, 0, len(page.Items))
				for _, raw := range page.Items {
					var item FQDNResult
					Expect(json.Unmarshal(raw, &item)).To(Succeed())
					results = append(results, item)
				}

				Expect(results).To(HaveLen(2))
				// Sorted by name: drifted < synced
				Expect(results[0].SyncStatus).To(Equal("notsync"))
				Expect(results[1].SyncStatus).To(Equal(syncStatusSync))
			})
		})

		Context("with duplicate FQDNs across resources", func() {
			It("should deduplicate FQDNs by name", func() {
				store := dnsstore.NewFQDNStore()
				views := []domaindns.FQDNView{
					{
						Name: fqdnAPI, Source: domaindns.SourceExternalDNS,
						Groups: []string{fqdnWeb}, RecordType: "A",
						Targets: []string{ip192dot1},
						Portals: []string{portalMain}, Namespace: nsDefault,
					},
					{
						Name: "web.example.com", Source: domaindns.SourceExternalDNS,
						Groups: []string{fqdnWeb}, RecordType: "A",
						Targets: []string{ip192dot2},
						Portals: []string{portalMain}, Namespace: nsDefault,
					},
					{
						Name: "internal.example.com", Source: domaindns.SourceManual,
						Groups: []string{groupInternal}, RecordType: "A",
						Targets: []string{ip10dot1},
						Portals: []string{portalMain}, Namespace: nsDefault,
					},
				}
				// Same FQDNs in two different resources
				_ = store.Replace(ctx, "default/test-dns-1", portalMain, views)
				_ = store.Replace(ctx, "default/test-dns-copy", portalMain, views)

				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolSearchFQDNs, map[string]any{})

				result, err := server.handleSearchFQDNs(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				// handleSearchFQDNs deduplicates by name and record type, so only 3 unique FQDNs
				Expect(text).To(ContainSubstring("Found 3 FQDN(s)"))
			})
		})
	})

	Describe("handleListPortals", func() {
		Context("with existing portals", func() {
			It("should list all portals with their details", func() {
				pStore := portalstore.NewPortalStore()
				_ = pStore.Replace(ctx, "sreportal-system/main", domainportal.PortalView{
					Name: portalMain, Namespace: nsSystem,
					Title: "Main Portal", Main: true, Ready: true,
				})
				_ = pStore.Replace(ctx, "sreportal-system/dev", domainportal.PortalView{
					Name: nsDev, Namespace: nsSystem,
					Title: "Dev Portal", SubPath: nsDev, Ready: false,
				})

				store := dnsstore.NewFQDNStore()
				server := newTestServer(Readers{FQDN: store, Portal: pStore})
				request := newCallToolRequest(toolListPortals, map[string]any{})

				result, err := server.handleListPortals(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())

				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("Found 2 portal(s)"))
				Expect(text).To(ContainSubstring("Main Portal"))
				Expect(text).To(ContainSubstring("Dev Portal"))
				Expect(text).To(ContainSubstring(`"main": true`))
				Expect(text).To(ContainSubstring(`"subPath": "dev"`))
			})

			It("should include remote URL when configured", func() {
				pStore := portalstore.NewPortalStore()
				_ = pStore.Replace(ctx, "sreportal-system/remote", domainportal.PortalView{
					Name: "remote", Namespace: nsSystem,
					Title: "Remote Portal", IsRemote: true, Ready: true,
					URL: "https://remote.example.com",
				})

				store := dnsstore.NewFQDNStore()
				server := newTestServer(Readers{FQDN: store, Portal: pStore})
				request := newCallToolRequest(toolListPortals, map[string]any{})

				result, err := server.handleListPortals(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("https://remote.example.com"))
			})

			It("should include remoteSync with lastSyncError when remote sync failed", func() {
				pStore := portalstore.NewPortalStore()
				_ = pStore.Replace(ctx, "sreportal-system/remote", domainportal.PortalView{
					Name: "remote", Namespace: nsSystem,
					Title: "Remote Portal", IsRemote: true, Ready: true,
					URL: "https://remote.example.com",
					RemoteSync: &domainportal.RemoteSyncView{
						LastSyncError: "remote unreachable: dial tcp: connection refused",
					},
				})

				store := dnsstore.NewFQDNStore()
				server := newTestServer(Readers{FQDN: store, Portal: pStore})
				request := newCallToolRequest(toolListPortals, map[string]any{})

				result, err := server.handleListPortals(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring(`"lastSyncError": "remote unreachable: dial tcp: connection refused"`))
				Expect(text).To(ContainSubstring(`"remoteSync"`))
			})
		})

		Context("with no portals", func() {
			It("should return appropriate message", func() {
				store := dnsstore.NewFQDNStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest(toolListPortals, map[string]any{})

				result, err := server.handleListPortals(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(Equal("No portals found."))
			})
		})
	})

	Describe("handleGetFQDNDetails", func() {
		Context("with existing FQDN", func() {
			It("should return full details for the FQDN", func() {
				store := dnsstore.NewFQDNStore()
				_ = store.Replace(ctx, "default/test-dns", portalMain, []domaindns.FQDNView{
					{
						Name: fqdnAPI, Source: domaindns.SourceExternalDNS,
						Groups: []string{keyAPI}, Description: "Main API endpoint",
						RecordType: "A", Targets: []string{ip192dot1, ip192dot2},
						LastSeen: time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC),
						Portals:  []string{portalMain}, Namespace: nsDefault,
					},
					{
						Name: "api-v2.example.com", Source: domaindns.SourceExternalDNS,
						Groups: []string{keyAPI}, RecordType: "CNAME",
						Targets: []string{fqdnAPI},
						Portals: []string{portalMain}, Namespace: nsDefault,
					},
				})

				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest("get_fqdn_details", map[string]any{
					keyFqdn: fqdnAPI,
				})

				result, err := server.handleGetFQDNDetails(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())

				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("FQDN details for 'api.example.com'"))
				Expect(text).To(ContainSubstring(`"name": "api.example.com"`))
				Expect(text).To(ContainSubstring(`"source": "external-dns"`))
				Expect(text).To(ContainSubstring(`"group": "api"`))
				Expect(text).To(ContainSubstring(`"description": "Main API endpoint"`))
				Expect(text).To(ContainSubstring(`"record_type": "A"`))
				Expect(text).To(ContainSubstring(ip192dot1))
				Expect(text).To(ContainSubstring(ip192dot2))
				Expect(text).To(ContainSubstring(`"portal": "main"`))
				Expect(text).To(ContainSubstring(`"dns_resource": "default/main"`))
				Expect(text).To(ContainSubstring("2026-01-15"))
			})

			It("should be case-insensitive", func() {
				store := dnsstore.NewFQDNStore()
				_ = store.Replace(ctx, "default/test-dns", portalMain, []domaindns.FQDNView{
					{
						Name: fqdnAPI, Source: domaindns.SourceExternalDNS,
						Groups: []string{keyAPI}, RecordType: "A",
						Targets: []string{ip192dot1},
						Portals: []string{portalMain}, Namespace: nsDefault,
					},
				})

				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest("get_fqdn_details", map[string]any{
					keyFqdn: "API.EXAMPLE.COM",
				})

				result, err := server.handleGetFQDNDetails(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring(fqdnAPI))
			})

			It("should handle trailing dot in FQDN", func() {
				store := dnsstore.NewFQDNStore()
				_ = store.Replace(ctx, "default/test-dns", portalMain, []domaindns.FQDNView{
					{
						Name: fqdnAPI, Source: domaindns.SourceExternalDNS,
						Groups: []string{keyAPI}, RecordType: "A",
						Targets: []string{ip192dot1},
						Portals: []string{portalMain}, Namespace: nsDefault,
					},
				})

				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest("get_fqdn_details", map[string]any{
					keyFqdn: "api.example.com.",
				})

				result, err := server.handleGetFQDNDetails(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring(fqdnAPI))
			})
		})

		Context("with sync status", func() {
			It("should include sync_status in details", func() {
				store := dnsstore.NewFQDNStore()
				_ = store.Replace(ctx, "default/test-dns", portalMain, []domaindns.FQDNView{
					{
						Name: fqdnAPI, Source: domaindns.SourceExternalDNS,
						Groups: []string{keyAPI}, RecordType: "A",
						Targets: []string{ip192dot1}, SyncStatus: syncStatusSync,
						Portals: []string{portalMain}, Namespace: nsDefault,
					},
				})

				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest("get_fqdn_details", map[string]any{
					keyFqdn: fqdnAPI,
				})

				result, err := server.handleGetFQDNDetails(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())

				text := extractTextContent(result)
				jsonStart := strings.Index(text, "{")
				Expect(jsonStart).To(BeNumerically(">", 0))
				var details FQDNDetails
				Expect(json.Unmarshal([]byte(text[jsonStart:]), &details)).To(Succeed())
				Expect(details.SyncStatus).To(Equal(syncStatusSync))
			})
		})

		Context("with non-existing FQDN", func() {
			It("should return not found message", func() {
				store := seedDNSStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest("get_fqdn_details", map[string]any{
					keyFqdn: "nonexistent.example.com",
				})

				result, err := server.handleGetFQDNDetails(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())
				text := extractTextContent(result)
				Expect(text).To(Equal("FQDN 'nonexistent.example.com' not found."))
			})
		})

		Context("with missing required parameter", func() {
			It("should return error when fqdn is not provided", func() {
				store := dnsstore.NewFQDNStore()
				server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
				request := newCallToolRequest("get_fqdn_details", map[string]any{})

				result, err := server.handleGetFQDNDetails(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeTrue())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("fqdn parameter is required"))
			})
		})
	})

	Describe("JSON output format", func() {
		It("should produce valid JSON in search results", func() {
			store := dnsstore.NewFQDNStore()
			_ = store.Replace(ctx, "default/test-dns", portalMain, []domaindns.FQDNView{
				{
					Name: fqdnAPI, Source: domaindns.SourceExternalDNS,
					Groups: []string{fqdnWeb}, RecordType: "A",
					Targets: []string{ip192dot1},
					Portals: []string{portalMain}, Namespace: nsDefault,
				},
			})

			server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
			request := newCallToolRequest(toolSearchFQDNs, map[string]any{})

			result, err := server.handleSearchFQDNs(ctx, request)

			Expect(err).NotTo(HaveOccurred())
			text := extractTextContent(result)

			page := decodeListPage(text)
			results := make([]FQDNResult, 0, len(page.Items))
			for _, raw := range page.Items {
				var item FQDNResult
				Expect(json.Unmarshal(raw, &item)).To(Succeed())
				results = append(results, item)
			}
			Expect(results).To(HaveLen(1))
			Expect(results[0].Name).To(Equal(fqdnAPI))
		})

		It("should produce valid JSON in portal list results", func() {
			pStore := portalstore.NewPortalStore()
			_ = pStore.Replace(ctx, "sreportal-system/main", domainportal.PortalView{
				Name: portalMain, Namespace: nsSystem,
				Title: "Main Portal", Main: true, Ready: true,
			})

			store := dnsstore.NewFQDNStore()
			server := newTestServer(Readers{FQDN: store, Portal: pStore})
			request := newCallToolRequest(toolListPortals, map[string]any{})

			result, err := server.handleListPortals(ctx, request)

			Expect(err).NotTo(HaveOccurred())
			text := extractTextContent(result)

			page := decodeListPage(text)
			results := make([]PortalResult, 0, len(page.Items))
			for _, raw := range page.Items {
				var item PortalResult
				Expect(json.Unmarshal(raw, &item)).To(Succeed())
				results = append(results, item)
			}
			Expect(results).To(HaveLen(1))
			Expect(results[0].Title).To(Equal("Main Portal"))
			Expect(results[0].Main).To(BeTrue())
		})

		It("should produce valid JSON in FQDN details results", func() {
			store := dnsstore.NewFQDNStore()
			_ = store.Replace(ctx, "default/test-dns", portalMain, []domaindns.FQDNView{
				{
					Name: fqdnAPI, Source: domaindns.SourceExternalDNS,
					Groups: []string{keyAPI}, RecordType: "A",
					Targets: []string{ip192dot1},
					Portals: []string{portalMain}, Namespace: nsDefault,
				},
			})

			server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
			request := newCallToolRequest("get_fqdn_details", map[string]any{
				keyFqdn: fqdnAPI,
			})

			result, err := server.handleGetFQDNDetails(ctx, request)

			Expect(err).NotTo(HaveOccurred())
			text := extractTextContent(result)

			jsonStart := strings.Index(text, "{")
			Expect(jsonStart).To(BeNumerically(">", 0))
			jsonStr := text[jsonStart:]

			var details FQDNDetails
			err = json.Unmarshal([]byte(jsonStr), &details)
			Expect(err).NotTo(HaveOccurred())
			Expect(details.Name).To(Equal(fqdnAPI))
			Expect(details.RecordType).To(Equal("A"))
		})
	})

	Describe("MetricsServer", func() {
		Describe("creation", func() {
			It("should create server with list_metrics tool registered", func() {
				reg := prometheus.NewRegistry()
				server := newTestServer(Readers{Metrics: reg})
				Expect(server).NotTo(BeNil())
				Expect(server.mcpServer).NotTo(BeNil())
				Expect(server.metricsGatherer).NotTo(BeNil())
			})
		})

		Describe("handleListMetrics", func() {
			It("should return all sreportal metrics", func() {
				reg := prometheus.NewRegistry()
				gauge := prometheus.NewGauge(prometheus.GaugeOpts{
					Namespace: mNsSreport,
					Subsystem: mSubDNS,
					Name:      mFqdnTotal,
					Help:      mFqdnHelp,
				})
				reg.MustRegister(gauge)
				gauge.Set(42)

				server := newTestServer(Readers{Metrics: reg})
				request := newCallToolRequest(toolListMetrics, map[string]any{})

				result, err := server.handleListMetrics(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("1 metric family"))

				page := decodeListPage(text)
				families := make([]domainmetrics.MetricFamily, 0, len(page.Items))
				for _, raw := range page.Items {
					var family domainmetrics.MetricFamily
					Expect(json.Unmarshal(raw, &family)).To(Succeed())
					families = append(families, family)
				}
				Expect(families).To(HaveLen(1))
				Expect(families[0].Name).To(Equal("sreportal_dns_fqdns_total"))
				Expect(families[0].Metrics[0].Value).To(Equal(42.0))
			})

			It("should filter by subsystem", func() {
				reg := prometheus.NewRegistry()
				dnsGauge := prometheus.NewGauge(prometheus.GaugeOpts{
					Namespace: mNsSreport,
					Subsystem: mSubDNS,
					Name:      mFqdnTotal,
					Help:      mFqdnHelp,
				})
				httpCounter := prometheus.NewCounter(prometheus.CounterOpts{
					Namespace: mNsSreport,
					Subsystem: "http",
					Name:      "requests_total",
					Help:      "Total HTTP requests",
				})
				reg.MustRegister(dnsGauge, httpCounter)

				server := newTestServer(Readers{Metrics: reg})
				request := newCallToolRequest(toolListMetrics, map[string]any{
					"subsystem": mSubDNS,
				})

				result, err := server.handleListMetrics(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("sreportal_dns_fqdns_total"))
				Expect(text).NotTo(ContainSubstring("sreportal_http_requests_total"))
			})

			It("should filter by search", func() {
				reg := prometheus.NewRegistry()
				fqdnGauge := prometheus.NewGauge(prometheus.GaugeOpts{
					Namespace: mNsSreport,
					Subsystem: mSubDNS,
					Name:      mFqdnTotal,
					Help:      mFqdnHelp,
				})
				groupGauge := prometheus.NewGauge(prometheus.GaugeOpts{
					Namespace: mNsSreport,
					Subsystem: mSubDNS,
					Name:      "groups_total",
					Help:      "Total groups",
				})
				reg.MustRegister(fqdnGauge, groupGauge)

				server := newTestServer(Readers{Metrics: reg})
				request := newCallToolRequest(toolListMetrics, map[string]any{
					keySearch: keyFqdn,
				})

				result, err := server.handleListMetrics(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("sreportal_dns_fqdns_total"))
				Expect(text).NotTo(ContainSubstring("sreportal_dns_groups_total"))
			})

			It("should return message when no metrics match", func() {
				reg := prometheus.NewRegistry()
				server := newTestServer(Readers{Metrics: reg})
				request := newCallToolRequest(toolListMetrics, map[string]any{})

				result, err := server.handleListMetrics(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("No metrics found"))
			})
		})
	})

	Describe("ReleasesServer", func() {
		var store *releasestore.ReleaseStore

		BeforeEach(func() {
			store = releasestore.NewReleaseStore()
		})

		Describe("creation", func() {
			It("should create server with tools registered", func() {
				server := newTestServer(Readers{Releases: store})
				Expect(server).NotTo(BeNil())
				Expect(server.mcpServer).NotTo(BeNil())
				Expect(server.releaseReader).NotTo(BeNil())
			})
		})

		Describe("handleListReleases", func() {
			It("should list releases for a day", func() {
				_ = store.Replace(ctx, "default/release-2026-03-21", []domainrelease.EntryView{
					{
						PortalRef: portalMain,
						Day:       day20260321,
						Type:      "deployment",
						Version:   "v1.0.0",
						Origin:    "ci/cd",
						Date:      time.Date(2026, 3, 21, 10, 0, 0, 0, time.UTC),
						Author:    "alice",
						Message:   "ship",
						Link:      "https://example.com/release",
					},
				})
				server := newTestServer(Readers{Releases: store})

				listReq := newCallToolRequest(toolListReleases, map[string]any{
					keyDay: day20260321,
				})
				result, err := server.handleListReleases(ctx, listReq)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring(day20260321))
				Expect(text).To(ContainSubstring("deployment"))
				Expect(text).To(ContainSubstring("v1.0.0"))
			})

			It("should return no releases message when empty", func() {
				server := newTestServer(Readers{Releases: store})
				request := newCallToolRequest(toolListReleases, map[string]any{})

				result, err := server.handleListReleases(ctx, request)

				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeFalse())
				text := extractTextContent(result)
				Expect(text).To(ContainSubstring("No releases found"))
			})
		})
	})

	Describe("ImageServer", func() {
		var store *imagestore.Store

		BeforeEach(func() {
			store = imagestore.NewStore()
		})

		Describe("creation", func() {
			It("should create server with list_images tool registered", func() {
				s := newTestServer(Readers{Images: store})
				Expect(s).NotTo(BeNil())
				Expect(s.mcpServer).NotTo(BeNil())
				Expect(s.imageReader).NotTo(BeNil())
			})
		})

		Describe("handleListImages", func() {
			Context("with images in the store", func() {
				BeforeEach(func() {
					_ = store.ReplaceForNamespace(ctx, portalMain, registryDocker, nsDefault, []domainimage.ImageView{
						{
							PortalRef:  portalMain,
							Registry:   registryDocker,
							Repository: "myorg/api",
							Tag:        "v1.2.3",
							TagType:    domainimage.TagTypeSemver,
							Workloads: []domainimage.WorkloadRef{
								{Kind: kindDeploy, Namespace: nsDefault, Name: keyAPI, Container: keyAPI},
							},
						},
					})
					_ = store.ReplaceForNamespace(ctx, portalMain, "ghcr.io", nsDefault, []domainimage.ImageView{
						{
							PortalRef:  portalMain,
							Registry:   "ghcr.io",
							Repository: "myorg/worker",
							Tag:        "abc1234",
							TagType:    domainimage.TagTypeCommit,
							Workloads: []domainimage.WorkloadRef{
								{Kind: kindDeploy, Namespace: nsDefault, Name: nameWorker, Container: nameWorker},
							},
						},
					})
				})

				It("should return all images when no filters", func() {
					s := newTestServer(Readers{Images: store})
					req := newCallToolRequest(toolListImages, map[string]any{})

					result, err := s.handleListImages(ctx, req)

					Expect(err).NotTo(HaveOccurred())
					Expect(isErrorResult(result)).To(BeFalse())
					text := extractTextContent(result)
					Expect(text).To(ContainSubstring("Found 2 image(s)"))
					Expect(text).To(ContainSubstring("myorg/api"))
					Expect(text).To(ContainSubstring("myorg/worker"))
				})

				It("should filter by portal", func() {
					_ = store.ReplaceForNamespace(ctx, nsDev, registryDocker, nsDev, []domainimage.ImageView{
						{
							PortalRef:  nsDev,
							Registry:   registryDocker,
							Repository: "myorg/svc",
							Tag:        "latest",
							TagType:    domainimage.TagTypeLatest,
							Workloads:  []domainimage.WorkloadRef{{Kind: kindDeploy, Namespace: nsDev, Name: nameSvc, Container: nameSvc}},
						},
					})
					s := newTestServer(Readers{Images: store})
					req := newCallToolRequest(toolListImages, map[string]any{keyPortal: nsDev})

					result, err := s.handleListImages(ctx, req)

					Expect(err).NotTo(HaveOccurred())
					text := extractTextContent(result)
					Expect(text).To(ContainSubstring("Found 1 image(s)"))
					Expect(text).To(ContainSubstring("myorg/svc"))
					Expect(text).NotTo(ContainSubstring("myorg/api"))
				})

				It("should filter by registry", func() {
					s := newTestServer(Readers{Images: store})
					req := newCallToolRequest(toolListImages, map[string]any{"registry": "ghcr.io"})

					result, err := s.handleListImages(ctx, req)

					Expect(err).NotTo(HaveOccurred())
					text := extractTextContent(result)
					Expect(text).To(ContainSubstring("Found 1 image(s)"))
					Expect(text).To(ContainSubstring("myorg/worker"))
					Expect(text).NotTo(ContainSubstring("myorg/api"))
				})

				It("should filter by tag_type", func() {
					s := newTestServer(Readers{Images: store})
					req := newCallToolRequest(toolListImages, map[string]any{"tag_type": "semver"})

					result, err := s.handleListImages(ctx, req)

					Expect(err).NotTo(HaveOccurred())
					text := extractTextContent(result)
					Expect(text).To(ContainSubstring("Found 1 image(s)"))
					Expect(text).To(ContainSubstring("myorg/api"))
				})

				It("should filter by search substring", func() {
					s := newTestServer(Readers{Images: store})
					req := newCallToolRequest(toolListImages, map[string]any{keySearch: nameWorker})

					result, err := s.handleListImages(ctx, req)

					Expect(err).NotTo(HaveOccurred())
					text := extractTextContent(result)
					Expect(text).To(ContainSubstring("Found 1 image(s)"))
					Expect(text).To(ContainSubstring("myorg/worker"))
				})
			})

			Context("with empty store", func() {
				It("should return no images message", func() {
					s := newTestServer(Readers{Images: store})
					req := newCallToolRequest(toolListImages, map[string]any{})

					result, err := s.handleListImages(ctx, req)

					Expect(err).NotTo(HaveOccurred())
					text := extractTextContent(result)
					Expect(text).To(Equal("No images found matching the criteria."))
				})
			})
		})
	})

	Describe("list pagination", func() {
		var store *dnsstore.FQDNStore

		BeforeEach(func() {
			store = dnsstore.NewFQDNStore()
			views := make([]domaindns.FQDNView, 0, 51)
			for i := 0; i <= 50; i++ {
				views = append(views, domaindns.FQDNView{
					Name: fmt.Sprintf("host-%02d.example.com", i), Source: domaindns.SourceExternalDNS,
					Groups: []string{fqdnWeb}, RecordType: "A",
					Targets: []string{ip192dot1}, LastSeen: time.Now(),
					Portals: []string{portalMain}, Namespace: nsDefault,
				})
			}
			Expect(store.Replace(ctx, "default/page-dns", portalMain, views)).To(Succeed())
		})

		It("pages search_fqdns and rejects a reused cursor", func() {
			server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
			first, err := server.handleSearchFQDNs(ctx, newCallToolRequest(toolSearchFQDNs, map[string]any{}))
			Expect(err).NotTo(HaveOccurred())
			page := decodeListPage(extractTextContent(first))
			Expect(page.Count).To(Equal(50))
			Expect(page.Total).To(Equal(51))
			Expect(page.HasMore).To(BeTrue())
			Expect(page.NextCursor).NotTo(BeEmpty())

			second, err := server.handleSearchFQDNs(ctx, newCallToolRequest(toolSearchFQDNs, map[string]any{
				keyCursor: page.NextCursor,
			}))
			Expect(err).NotTo(HaveOccurred())
			next := decodeListPage(extractTextContent(second))
			Expect(next.Count).To(Equal(1))
			Expect(next.HasMore).To(BeFalse())
			Expect(itemNames(page)).NotTo(ContainElement(itemNames(next)[0]))

			reused, err := server.handleListAlerts(ctx, newCallToolRequest(toolListAlerts, map[string]any{
				keyCursor: page.NextCursor,
			}))
			Expect(err).NotTo(HaveOccurred())
			Expect(isErrorResult(reused)).To(BeTrue())

			filtered, err := server.handleSearchFQDNs(ctx, newCallToolRequest(toolSearchFQDNs, map[string]any{
				keyQuery: "host-00", keyCursor: page.NextCursor,
			}))
			Expect(err).NotTo(HaveOccurred())
			Expect(isErrorResult(filtered)).To(BeTrue())
		})

		It("rejects limit 0 and limit 201", func() {
			server := newTestServer(Readers{FQDN: seedDNSStore(), Portal: emptyPortalStore()})
			for _, limit := range []int{0, 201} {
				result, err := server.handleSearchFQDNs(ctx, newCallToolRequest(toolSearchFQDNs, map[string]any{keyLimit: limit}))
				Expect(err).NotTo(HaveOccurred())
				Expect(isErrorResult(result)).To(BeTrue())
			}
		})

		It("pages list_releases with resolved portal and day", func() {
			releaseStore := releasestore.NewReleaseStore()
			entries := make([]domainrelease.EntryView, 0, 51)
			for i := range 51 {
				entries = append(entries, domainrelease.EntryView{
					PortalRef: portalMain,
					Day:       day20260321,
					Type:      "deployment",
					Version:   fmt.Sprintf("v1.0.%d", i),
					Origin:    "ci/cd",
					Date:      time.Date(2026, 3, 21, 10, i, 0, 0, time.UTC),
				})
			}
			Expect(releaseStore.Replace(ctx, "default/release-2026-03-21", entries)).To(Succeed())
			server := newTestServer(Readers{Releases: releaseStore})

			first, err := server.handleListReleases(ctx, newCallToolRequest(toolListReleases, map[string]any{}))
			Expect(err).NotTo(HaveOccurred())
			Expect(isErrorResult(first)).To(BeFalse())
			firstText := extractTextContent(first)
			page := decodeListPage(firstText)
			Expect(page.Count).To(Equal(50))
			Expect(page.Total).To(Equal(51))
			Expect(page.HasMore).To(BeTrue())
			Expect(page.NextCursor).NotTo(BeEmpty())

			var selected struct {
				Day string `json:"day"`
			}
			Expect(json.Unmarshal([]byte(firstText[strings.Index(firstText, "{"):]), &selected)).To(Succeed())
			Expect(selected.Day).To(Equal(day20260321))

			second, err := server.handleListReleases(ctx, newCallToolRequest(toolListReleases, map[string]any{
				keyPortal: portalMain,
				keyDay:    selected.Day,
				keyCursor: page.NextCursor,
			}))
			Expect(err).NotTo(HaveOccurred())
			Expect(isErrorResult(second)).To(BeFalse())
			next := decodeListPage(extractTextContent(second))
			Expect(next.Count).To(Equal(1))
			Expect(next.HasMore).To(BeFalse())
		})
	})
})
