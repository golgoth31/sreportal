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

	domainnetpol "github.com/golgoth31/sreportal/internal/domain/netpol"
	netpolstore "github.com/golgoth31/sreportal/internal/readstore/netpol"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestParseListPageDefaultsAndRejects(t *testing.T) {
	limit, cursor, err := parseListPage(newCallToolRequest(toolSearchFQDNs, map[string]any{}))
	if err != nil || limit != 50 || cursor != "" {
		t.Fatalf("default page = %d %q %v", limit, cursor, err)
	}
	_, _, err = parseListPage(newCallToolRequest(toolSearchFQDNs, map[string]any{keyLimit: 0}))
	if err == nil {
		t.Fatal("limit 0 must fail")
	}
	_, _, err = parseListPage(newCallToolRequest(toolSearchFQDNs, map[string]any{keyLimit: 201}))
	if err == nil {
		t.Fatal("limit 201 must fail")
	}
}

func TestListCursorBindsToolAndFilters(t *testing.T) {
	fp := listFingerprint(toolSearchFQDNs, map[string]string{keyQuery: keyAPI})
	cursor := encodeListCursor(50, fp)
	offset, err := decodeListCursor(cursor, fp)
	if err != nil || offset != 50 {
		t.Fatalf("decode = %d %v", offset, err)
	}
	other := listFingerprint(toolListAlerts, map[string]string{keyQuery: keyAPI})
	if _, err := decodeListCursor(cursor, other); err == nil {
		t.Fatal("cursor from another tool must fail")
	}
	changed := listFingerprint(toolSearchFQDNs, map[string]string{keyQuery: "web"})
	if _, err := decodeListCursor(cursor, changed); err == nil {
		t.Fatal("cursor with different filters must fail")
	}
}

func TestOmittedPortalSharesCursorWithMain(t *testing.T) {
	s := newTestServer(seededReaders(t))
	cursor := encodeListCursor(0, listFingerprint(toolListReleases, map[string]string{
		keyPortal: portalMain, keyDay: day20260322,
	}))
	for _, args := range []map[string]any{
		{keyCursor: cursor},
		{keyCursor: cursor, keyPortal: portalMain},
	} {
		if result := callTool(t, s, toolListReleases, args); result.IsError {
			t.Fatalf("args %v: %s", args, extractTextContent(result))
		}
	}
}

func TestParseListPageRejectsWrongTypes(t *testing.T) {
	for _, args := range []map[string]any{
		{keyLimit: textABC}, {keyLimit: true}, {keyLimit: 10.7}, {keyLimit: 1e300},
		{keyCursor: 50}, {keyCursor: 50.0}, {keyCursor: true},
	} {
		if _, _, err := parseListPage(newCallToolRequest(toolSearchFQDNs, args)); err == nil {
			t.Fatalf("args %v must fail", args)
		}
	}
	for _, args := range []map[string]any{{keyLimit: 10.0}, {keyLimit: "10"}} {
		if limit, _, err := parseListPage(newCallToolRequest(toolSearchFQDNs, args)); err != nil || limit != 10 {
			t.Fatalf("args %v = %d %v", args, limit, err)
		}
	}
	limit, cursor, err := parseListPage(newCallToolRequest(toolSearchFQDNs, map[string]any{keyLimit: nil, keyCursor: nil}))
	if err != nil || limit != 50 || cursor != "" {
		t.Fatalf("null arguments = %d %q %v", limit, cursor, err)
	}
}

func TestParseListPageAcceptsBoundsAndCursor(t *testing.T) {
	limit, cursor, err := parseListPage(newCallToolRequest(toolSearchFQDNs, map[string]any{keyLimit: 1, keyCursor: textABC}))
	if err != nil || limit != 1 || cursor != textABC {
		t.Fatalf("page = %d %q %v", limit, cursor, err)
	}
	limit, _, err = parseListPage(newCallToolRequest(toolSearchFQDNs, map[string]any{keyLimit: 200}))
	if err != nil || limit != 200 {
		t.Fatalf("max limit = %d %v", limit, err)
	}
	_, _, err = parseListPage(newCallToolRequest(toolSearchFQDNs, map[string]any{keyLimit: -1}))
	if err == nil {
		t.Fatal("negative limit must fail")
	}
}

func TestDecodeListCursorRejectsMalformedAndNegative(t *testing.T) {
	fp := listFingerprint(toolSearchFQDNs, map[string]string{keyQuery: keyAPI})
	if _, err := decodeListCursor("not-a-cursor", fp); err == nil {
		t.Fatal("malformed cursor must fail")
	}
	neg := encodeListCursor(-1, fp)
	if _, err := decodeListCursor(neg, fp); err == nil {
		t.Fatal("negative offset must fail")
	}
}

func TestPageWindowClampsAndHasMore(t *testing.T) {
	start, end, hasMore := pageWindow(100, 0, 50)
	if start != 0 || end != 50 || !hasMore {
		t.Fatalf("first page = %d %d %v", start, end, hasMore)
	}
	start, end, hasMore = pageWindow(100, 50, 50)
	if start != 50 || end != 100 || hasMore {
		t.Fatalf("last page = %d %d %v", start, end, hasMore)
	}
	start, end, hasMore = pageWindow(10, 20, 50)
	if start != 10 || end != 10 || hasMore {
		t.Fatalf("offset past total = %d %d %v", start, end, hasMore)
	}
}

type decodedFlowPage struct {
	Nodes      []netpolNodeResult `json:"nodes"`
	Edges      []netpolEdgeResult `json:"edges"`
	Total      int                `json:"total"`
	TotalEdges int                `json:"total_edges"`
	TotalNodes int                `json:"total_nodes"`
	Count      int                `json:"count"`
	HasMore    bool               `json:"has_more"`
	NextCursor string             `json:"next_cursor"`
}

func decodeFlowPage(text string) decodedFlowPage {
	jsonStart := strings.Index(text, "{")
	Expect(jsonStart).To(BeNumerically(">=", 0), "flow page JSON missing in %q", text)
	var page decodedFlowPage
	Expect(json.Unmarshal([]byte(text[jsonStart:]), &page)).To(Succeed())
	return page
}

func flowEdgeKey(edge netpolEdgeResult) string {
	return edge.From + "|" + edge.To + "|" + edge.EdgeType
}

var _ = Describe("network flow pagination", func() {
	It("pages network flow edges", func() {
		ctx := context.Background()
		store := netpolstore.NewFlowGraphStore()

		nodes := make([]domainnetpol.FlowNode, 0, 53)
		for i := 0; i <= 51; i++ {
			id := fmt.Sprintf("svc-%02d", i)
			nodes = append(nodes, domainnetpol.FlowNode{
				ID: id, Label: id, Namespace: nsDefault, NodeType: keyService, Group: nsDefault,
			})
		}
		nodes = append(nodes, domainnetpol.FlowNode{
			ID: "isolated", Label: "isolated", Namespace: nsDefault, NodeType: keyService, Group: nsDefault,
		})

		seededEdges := make([]domainnetpol.FlowEdge, 0, 51)
		edgeMap := make(map[string]netpolEdgeResult, 51)
		for i := 1; i <= 51; i++ {
			edge := domainnetpol.FlowEdge{
				From: "svc-00", To: fmt.Sprintf("svc-%02d", i), EdgeType: groupInternal,
			}
			seededEdges = append(seededEdges, edge)
			key := edge.From + "|" + edge.To + "|" + edge.EdgeType
			edgeMap[key] = flowEdgeToMCPResult(edge)
		}
		sortedEdges := mcpSortedEdges(edgeMap)
		Expect(sortedEdges).To(HaveLen(51))

		Expect(store.ReplaceNodes(ctx, "nfd-page", "main", nodes)).To(Succeed())
		Expect(store.ReplaceEdges(ctx, "nfd-page", "main", seededEdges)).To(Succeed())

		server := newTestServer(Readers{Flows: store})
		first, err := server.handleListFlows(ctx, newCallToolRequest("list_network_flows", map[string]any{}))
		Expect(err).NotTo(HaveOccurred())
		Expect(isErrorResult(first)).To(BeFalse())
		page := decodeFlowPage(extractTextContent(first))
		Expect(page.Count).To(Equal(50))
		Expect(page.HasMore).To(BeTrue())
		Expect(page.Total).To(Equal(51))
		Expect(page.TotalEdges).To(Equal(51))
		Expect(page.Edges).To(HaveLen(50))
		Expect(page.Edges).To(Equal(sortedEdges[:50]))
		Expect(page.NextCursor).NotTo(BeEmpty())

		endpointIDs := make([]string, 0, 51)
		seen := make(map[string]struct{})
		for _, edge := range page.Edges {
			for _, id := range []string{edge.From, edge.To} {
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				endpointIDs = append(endpointIDs, id)
			}
		}
		nodeIDs := make([]string, 0, len(page.Nodes))
		for _, node := range page.Nodes {
			nodeIDs = append(nodeIDs, node.ID)
		}
		Expect(nodeIDs).To(ConsistOf(endpointIDs))
		Expect(nodeIDs).NotTo(ContainElement("isolated"))
		Expect(page.TotalNodes).To(Equal(len(page.Nodes)))

		second, err := server.handleListFlows(ctx, newCallToolRequest("list_network_flows", map[string]any{
			keyCursor: page.NextCursor,
		}))
		Expect(err).NotTo(HaveOccurred())
		Expect(isErrorResult(second)).To(BeFalse())
		next := decodeFlowPage(extractTextContent(second))
		Expect(next.Edges).To(HaveLen(1))
		Expect(next.Edges[0]).To(Equal(sortedEdges[50]))
		Expect(next.HasMore).To(BeFalse())
		Expect(next.Count).To(Equal(1))
		Expect(next.Total).To(Equal(51))
		Expect(next.TotalEdges).To(Equal(51))

		firstKeys := make([]string, 0, len(page.Edges))
		for _, edge := range page.Edges {
			firstKeys = append(firstKeys, flowEdgeKey(edge))
		}
		Expect(firstKeys).NotTo(ContainElement(flowEdgeKey(next.Edges[0])))
	})
})
