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
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/golgoth31/sreportal/internal/metrics"
	"github.com/golgoth31/sreportal/internal/webserver"
)

// catalogToolNames is the tools/list result, in order.
var catalogToolNames = []string{
	"get_fqdn_details", toolGetPlatformStatus, "get_service_flows",
	toolImageSummary, toolListAlerts, toolListComponents, toolListImages,
	toolListIncidents, toolListMaintenances, toolListMetrics,
	toolListMutations, "list_network_flows", toolListPortals,
	toolListReleases, toolListScalers, toolListUpgrades,
	toolSearchFQDNs, toolSummary,
}

var _ = Describe("unified catalog", func() {
	It("marks every tool read-only", func() {
		s := newTestServer(Readers{})
		tools := s.mcpServer.ListTools()
		Expect(tools).To(HaveLen(len(catalogToolNames)))
		for _, tool := range tools {
			Expect(tool.Tool.Annotations.ReadOnlyHint).To(HaveValue(BeTrue()))
			Expect(tool.Tool.Annotations.DestructiveHint).To(HaveValue(BeFalse()))
			Expect(tool.Tool.Annotations.IdempotentHint).To(HaveValue(BeTrue()))
			Expect(tool.Tool.Annotations.OpenWorldHint).To(HaveValue(BeFalse()))
		}
	})
})

var _ = Describe("protocol eras", func() {
	var httpServer *httptest.Server

	BeforeEach(func() {
		httpServer = httptest.NewServer(newTestServer(Readers{}).Handler())
	})

	AfterEach(func() {
		httpServer.Close()
	})

	It("serves a legacy initialize handshake and the full catalog", func() {
		headers := initLegacy(httpServer.URL)

		listResp, listBody := postJSONRPC(httpServer.URL, map[string]any{
			keyJSONRPC: jsonrpc20,
			"id":       2,
			keyMethod:  methodToolsList,
		}, headers)
		defer closeHTTPBody(listResp)
		Expect(listResp.StatusCode).To(Equal(http.StatusOK))
		Expect(toolNames(decodeJSONRPC(listBody))).To(Equal(catalogToolNames))
	})

	It("serves modern discover and tools/list without a session", func() {
		discoverResp, discoverBody := postModern(httpServer.URL, "server/discover", nil)
		defer closeHTTPBody(discoverResp)
		Expect(discoverResp.StatusCode).To(Equal(http.StatusOK))
		Expect(discoverResp.Header.Get("Mcp-Session-Id")).To(BeEmpty())
		discover := decodeJSONRPC(discoverBody)
		Expect(discover).To(HaveKey("result"))
		result := discover["result"].(map[string]any)
		Expect(result["supportedVersions"]).To(ContainElement(protoModern))
		Expect(result["instructions"]).To(Equal(serverInstructions))

		listResp, listBody := postModern(httpServer.URL, methodToolsList, nil)
		defer closeHTTPBody(listResp)
		Expect(listResp.StatusCode).To(Equal(http.StatusOK))
		Expect(listResp.Header.Get("Mcp-Session-Id")).To(BeEmpty())
		Expect(toolNames(decodeJSONRPC(listBody))).To(Equal(catalogToolNames))
	})

	It("rejects an invalid modern tools/list cursor", func() {
		listResp, listBody := postModern(httpServer.URL, methodToolsList, map[string]any{
			keyCursor: "not-a-cursor",
		})
		defer closeHTTPBody(listResp)
		message := decodeJSONRPC(listBody)
		Expect(message).To(HaveKey("error"))
		errObj := message["error"].(map[string]any)
		Expect(errObj["code"]).To(BeEquivalentTo(-32602))
	})
})

var _ = Describe("legacy session gauge", func() {
	var httpServer *httptest.Server

	BeforeEach(func() {
		metrics.MCPSessionsActive.Reset()
		httpServer = httptest.NewServer(newTestServer(Readers{}).Handler())
	})

	AfterEach(func() {
		httpServer.Close()
	})

	It("labels sreportal after a legacy initialize", func() {
		initLegacy(httpServer.URL)

		// The count comes first: WithLabelValues creates its series.
		Expect(testutil.CollectAndCount(metrics.MCPSessionsActive)).To(Equal(1))
		Expect(testutil.ToFloat64(metrics.MCPSessionsActive.WithLabelValues("sreportal"))).To(BeEquivalentTo(1))
	})
})

var _ = Describe("mounted paths", func() {
	It("serves the catalog on /mcp and every alias", func() {
		web := webserver.New(webserver.Config{}, nil, nil, nil)
		newTestServer(Readers{}).Mount(web.MountHandler)
		httpServer := httptest.NewServer(web.Handler())
		defer httpServer.Close()

		// Written out on purpose: existing client configurations use these paths.
		for _, path := range []string{
			"/mcp", "/mcp/dns", "/mcp/alerts", "/mcp/metrics", "/mcp/releases",
			"/mcp/netpol", "/mcp/status", "/mcp/image", "/mcp/scalers",
		} {
			resp, body := postModern(httpServer.URL+path, methodToolsList, nil)
			closeHTTPBody(resp)
			Expect(toolNames(decodeJSONRPC(body))).To(Equal(catalogToolNames), path)
		}
	})
})

func closeHTTPBody(resp *http.Response) {
	Expect(resp.Body.Close()).To(Succeed())
}

func postJSONRPC(url string, payload map[string]any, extraHeaders map[string]string) (*http.Response, []byte) {
	body, err := json.Marshal(payload)
	Expect(err).NotTo(HaveOccurred())

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	Expect(err).NotTo(HaveOccurred())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for key, value := range extraHeaders {
		req.Header.Set(key, value)
	}

	resp, err := http.DefaultClient.Do(req)
	Expect(err).NotTo(HaveOccurred())
	raw, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	return resp, raw
}

// initLegacy runs the legacy handshake and returns the session headers.
func initLegacy(url string) map[string]string {
	resp, body := postJSONRPC(url, map[string]any{
		keyJSONRPC: jsonrpc20,
		"id":       1,
		keyMethod:  methodInitialize,
		keyParams: map[string]any{
			keyProtocolVersion: protoLegacy,
			keyClientInfo:      map[string]any{keyName: clientLegacy, keyVersion: clientVersion},
			keyCapabilities:    map[string]any{},
		},
	}, nil)
	defer closeHTTPBody(resp)
	Expect(resp.StatusCode).To(Equal(http.StatusOK))
	Expect(decodeJSONRPC(body)).To(HaveKey("result"))

	headers := map[string]string{}
	if sessionID := resp.Header.Get("Mcp-Session-Id"); sessionID != "" {
		headers["Mcp-Session-Id"] = sessionID
	}
	return headers
}

func postModern(url, method string, params map[string]any) (*http.Response, []byte) {
	if params == nil {
		params = map[string]any{}
	}
	params[keyMeta] = map[string]any{
		metaProtocolVersion:    protoModern,
		metaClientInfo:         map[string]any{keyName: clientModern, keyVersion: clientVersion},
		metaClientCapabilities: map[string]any{},
	}
	headers := map[string]string{
		headerProtocolVersion: protoModern,
		headerMcpMethod:       method,
	}
	for _, key := range []string{keyName, keyURI} {
		if name, ok := params[key].(string); ok && name != "" {
			headers["Mcp-Name"] = name
		}
	}
	return postJSONRPC(url, map[string]any{
		keyJSONRPC: jsonrpc20,
		"id":       1,
		keyMethod:  method,
		keyParams:  params,
	}, headers)
}

func decodeJSONRPC(raw []byte) map[string]any {
	var message map[string]any
	Expect(json.Unmarshal(raw, &message)).To(Succeed())
	return message
}

func toolNames(message map[string]any) []string {
	Expect(message).To(HaveKey("result"))
	result := message["result"].(map[string]any)
	tools, ok := result["tools"].([]any)
	Expect(ok).To(BeTrue())
	names := make([]string, 0, len(tools))
	for _, item := range tools {
		tool := item.(map[string]any)
		names = append(names, tool[keyName].(string))
	}
	return names
}
