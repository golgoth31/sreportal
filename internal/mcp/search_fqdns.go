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
	"slices"
	"sort"

	"github.com/mark3labs/mcp-go/mcp"

	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
)

// FQDNResult represents a single FQDN in the search results
type FQDNResult struct {
	Name        string          `json:"name"`
	Source      string          `json:"source"`
	Group       string          `json:"group"`
	Description string          `json:"description,omitempty"`
	RecordType  string          `json:"record_type"`
	Targets     []string        `json:"targets"`
	SyncStatus  string          `json:"sync_status,omitempty"`
	Portal      string          `json:"portal,omitempty"`
	Namespace   string          `json:"namespace,omitempty"`
	Bookmark    *BookmarkResult `json:"bookmark,omitempty"`
}

// BookmarkResult is the MCP projection of an FQDN bookmark.
type BookmarkResult struct {
	Scheme string `json:"scheme"`
	Port   int    `json:"port,omitempty"`
	Path   string `json:"path"`
	Icon   string `json:"icon,omitempty"`
	URL    string `json:"url"`
}

// handleSearchFQDNs handles the search_fqdns tool call
func (s *Server) handleSearchFQDNs(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	query := request.GetString("query", "")
	source := request.GetString("source", "")
	portal := request.GetString("portal", "")
	namespace := request.GetString("namespace", "")
	group := request.GetString("group", "")

	limit, offset, fingerprint, err := resolveListPage(request, "search_fqdns", map[string]string{
		"query":      query,
		"source":     source,
		"group":      group,
		argPortal:    portal,
		argNamespace: namespace,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	filters := domaindns.FQDNFilters{
		Search:    query,
		Source:    source,
		Portal:    portal,
		Namespace: namespace,
	}

	views, err := s.fqdnReader.List(ctx, filters)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list FQDNs: %v", err)), nil
	}

	// Apply group filter (not part of FQDNFilters since it's MCP-specific post-filter)
	var results []FQDNResult
	// A name keeps one row per record type: an A record in sync must not hide an
	// AAAA record that is not.
	type recordKey struct{ name, recordType string }
	seen := make(map[recordKey]bool)

	for _, v := range views {
		key := recordKey{v.Name, v.RecordType}
		if seen[key] {
			continue
		}

		if group != "" && !slices.Contains(v.Groups, group) {
			continue
		}

		seen[key] = true

		groupName := ""
		if len(v.Groups) > 0 {
			groupName = v.Groups[0]
		}

		result := FQDNResult{
			Name:        v.Name,
			Source:      string(v.Source),
			Group:       groupName,
			Description: v.Description,
			RecordType:  v.RecordType,
			Targets:     v.Targets,
			SyncStatus:  v.SyncStatus,
			Portal:      v.FirstPortal(),
			Namespace:   v.Namespace,
		}
		if v.Bookmark != nil {
			result.Bookmark = &BookmarkResult{
				Scheme: v.Bookmark.Scheme,
				Port:   v.Bookmark.Port,
				Path:   v.Bookmark.Path,
				Icon:   v.Bookmark.Icon,
				URL:    v.Bookmark.URL(v.Name),
			}
		}
		results = append(results, result)
	}

	if len(results) == 0 {
		return mcp.NewToolResultText("No FQDNs found matching the search criteria."), nil
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Name != results[j].Name {
			return results[i].Name < results[j].Name
		}
		return results[i].RecordType < results[j].RecordType
	})
	page := applyListPage(results, limit, offset, fingerprint)

	jsonBytes, err := json.MarshalIndent(page, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal results: %v", err)), nil
	}

	return mcp.NewToolResultText(foundText("FQDN(s)", page.Count, page.Total, jsonBytes)), nil
}
