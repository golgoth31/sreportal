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
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	domainnetpol "github.com/golgoth31/sreportal/internal/domain/netpol"
	"github.com/mark3labs/mcp-go/mcp"
)

// registerNetpolTools registers network-policy-related MCP tools.
func (s *Server) registerNetpolTools() {
	s.mcpServer.AddTool(
		readOnlyTool("list_network_flows", "List network flows",
			"List all network flows between services, databases, crons, and external endpoints "+
				"derived from Kubernetes NetworkPolicies and FQDNNetworkPolicies. "+
				"Returns edges (directional flows) and the nodes (services, databases, crons, externals) they connect. "+
				"limit and cursor page the edges: total and total_edges count every matching edge, "+
				"while nodes and total_nodes cover only the current page. "+
				"Nodes without a matching edge are omitted, so an empty result does not mean the service is unknown; "+
				"use get_service_flows to inspect one service.",
			mcp.WithString("portal",
				mcp.Description("Filter by portal name (empty for all)"),
			),
			mcp.WithString("namespace",
				mcp.Description("Filter nodes by Kubernetes namespace. Flows to other namespaces are omitted"),
			),
			mcp.WithString("search",
				mcp.Description("Search by service name, group, or namespace (substring match). "+
					"Also includes direct neighbors (1 hop) of matching nodes."),
			),
			withLimit(),
			withCursor(),
		),
		withToolMetrics("list_network_flows", s.handleListFlows),
	)

	s.mcpServer.AddTool(
		readOnlyTool("get_service_flows", "Get service flows",
			"Get all incoming and outgoing flows for a specific service. "+
				"Shows which services call it and which services/databases/externals it calls.",
			mcp.WithString("service",
				mcp.Required(),
				mcp.Description("Service name to look up"),
			),
			mcp.WithString("portal",
				mcp.Description("Filter by portal name (empty for all)"),
			),
		),
		withToolMetrics("get_service_flows", s.handleGetServiceFlows),
	)
}

// netpolResult types for JSON serialization.
type netpolNodeResult struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Namespace string `json:"namespace"`
	NodeType  string `json:"node_type"`
	Group     string `json:"group"`
}

type netpolEdgeResult struct {
	From      string `json:"from"`
	To        string `json:"to"`
	EdgeType  string `json:"edge_type"`
	Used      bool   `json:"used"`
	Evaluated bool   `json:"evaluated"`
}

func flowNodeToMCPResult(n domainnetpol.FlowNode) netpolNodeResult {
	return netpolNodeResult{
		ID: n.ID, Label: n.Label, Namespace: n.Namespace, NodeType: n.NodeType, Group: n.Group,
	}
}

func flowEdgeToMCPResult(e domainnetpol.FlowEdge) netpolEdgeResult {
	return netpolEdgeResult{From: e.From, To: e.To, EdgeType: e.EdgeType, Used: e.Used, Evaluated: e.Evaluated}
}

// loadGraph reads the full graph from the store for the given portal, returning maps for local processing.
func (s *Server) loadGraph(ctx context.Context, portal string) (map[string]netpolNodeResult, map[string]netpolEdgeResult, error) {
	filters := domainnetpol.FlowGraphFilters{Portal: portal}

	nodes, err := s.flowReader.ListNodes(ctx, filters)
	if err != nil {
		return nil, nil, fmt.Errorf("list nodes: %w", err)
	}

	edges, err := s.flowReader.ListEdges(ctx, filters)
	if err != nil {
		return nil, nil, fmt.Errorf("list edges: %w", err)
	}

	nodeMap := make(map[string]netpolNodeResult, len(nodes))
	for _, n := range nodes {
		nodeMap[n.ID] = flowNodeToMCPResult(n)
	}

	edgeMap := make(map[string]netpolEdgeResult, len(edges))
	for _, e := range edges {
		key := e.From + "|" + e.To + "|" + e.EdgeType
		edgeMap[key] = flowEdgeToMCPResult(e)
	}

	return nodeMap, edgeMap, nil
}

func mcpSortedNodes(nodeMap map[string]netpolNodeResult) []netpolNodeResult {
	nodes := make([]netpolNodeResult, 0, len(nodeMap))
	for _, n := range nodeMap {
		nodes = append(nodes, n)
	}

	slices.SortFunc(nodes, func(a, b netpolNodeResult) int {
		if c := cmp.Compare(a.Group, b.Group); c != 0 {
			return c
		}

		return cmp.Compare(a.Label, b.Label)
	})

	return nodes
}

func mcpSortedEdges(edgeMap map[string]netpolEdgeResult) []netpolEdgeResult {
	edges := make([]netpolEdgeResult, 0, len(edgeMap))
	for _, e := range edgeMap {
		edges = append(edges, e)
	}

	slices.SortFunc(edges, func(a, b netpolEdgeResult) int {
		if c := cmp.Compare(a.From, b.From); c != 0 {
			return c
		}

		if c := cmp.Compare(a.To, b.To); c != 0 {
			return c
		}

		return cmp.Compare(a.EdgeType, b.EdgeType)
	})

	return edges
}

func (s *Server) handleListFlows(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	portal := request.GetString("portal", "")
	namespace := request.GetString("namespace", "")
	search := request.GetString("search", "")

	limit, offset, fingerprint, err := resolveListPage(request, "list_network_flows", map[string]string{
		argPortal:    portal,
		argNamespace: namespace,
		argSearch:    search,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	filters := domainnetpol.FlowGraphFilters{
		Portal:    portal,
		Namespace: namespace,
		Search:    search,
	}

	nodes, err := s.flowReader.ListNodes(ctx, filters)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	edges, err := s.flowReader.ListEdges(ctx, filters)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	nodeMap := make(map[string]netpolNodeResult, len(nodes))
	for _, n := range nodes {
		nodeMap[n.ID] = flowNodeToMCPResult(n)
	}

	edgeMap := make(map[string]netpolEdgeResult, len(edges))
	for _, e := range edges {
		key := e.From + "|" + e.To + "|" + e.EdgeType
		edgeMap[key] = flowEdgeToMCPResult(e)
	}

	sortedEdges := mcpSortedEdges(edgeMap)
	page := applyListPage(sortedEdges, limit, offset, fingerprint)

	touched := make(map[string]netpolNodeResult)
	for _, edge := range page.Items {
		if node, ok := nodeMap[edge.From]; ok {
			touched[edge.From] = node
		}
		if node, ok := nodeMap[edge.To]; ok {
			touched[edge.To] = node
		}
	}
	pageNodes := mcpSortedNodes(touched)

	result := map[string]any{
		"total":       page.Total,
		"total_edges": page.Total,
		"total_nodes": len(pageNodes),
		"count":       page.Count,
		"has_more":    page.HasMore,
		"nodes":       pageNodes,
		"edges":       page.Items,
	}
	if page.HasMore {
		result["next_cursor"] = page.NextCursor
	}

	jsonBytes, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal: %v", err)), nil
	}

	return mcp.NewToolResultText(string(jsonBytes)), nil
}

// FlowTarget is a target/source in a service flow.
type FlowTarget struct {
	Node      netpolNodeResult `json:"node"`
	EdgeType  string           `json:"edge_type"`
	Used      bool             `json:"used"`
	Evaluated bool             `json:"evaluated"`
}

// ServiceFlows represents the incoming and outgoing flows for a service.
type ServiceFlows struct {
	Service  netpolNodeResult `json:"service"`
	CallsTo  []FlowTarget     `json:"calls_to"`
	CalledBy []FlowTarget     `json:"called_from"`
}

func (s *Server) handleGetServiceFlows(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	svcName := request.GetString("service", "")
	portal := request.GetString("portal", "")

	nodeMap, edgeMap, err := s.loadGraph(ctx, portal)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var found *netpolNodeResult
	for _, n := range nodeMap {
		if strings.EqualFold(n.Label, svcName) {
			n := n
			found = &n

			break
		}
	}

	if found == nil {
		return mcp.NewToolResultText(fmt.Sprintf("Service %q not found.", svcName)), nil
	}

	flows := ServiceFlows{Service: *found}
	for _, e := range edgeMap {
		if e.From == found.ID {
			if tgt, ok := nodeMap[e.To]; ok {
				flows.CallsTo = append(flows.CallsTo, FlowTarget{Node: tgt, EdgeType: e.EdgeType, Used: e.Used, Evaluated: e.Evaluated})
			}
		}

		if e.To == found.ID {
			if src, ok := nodeMap[e.From]; ok {
				flows.CalledBy = append(flows.CalledBy, FlowTarget{Node: src, EdgeType: e.EdgeType, Used: e.Used, Evaluated: e.Evaluated})
			}
		}
	}

	slices.SortFunc(flows.CallsTo, func(a, b FlowTarget) int { return cmp.Compare(a.Node.Label, b.Node.Label) })
	slices.SortFunc(flows.CalledBy, func(a, b FlowTarget) int { return cmp.Compare(a.Node.Label, b.Node.Label) })

	jsonBytes, err := json.MarshalIndent(flows, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal: %v", err)), nil
	}

	return mcp.NewToolResultText(string(jsonBytes)), nil
}
