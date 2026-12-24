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
	"time"

	portalctrl "github.com/golgoth31/sreportal/internal/controller/portal/chain"
	"github.com/mark3labs/mcp-go/mcp"
)

// ReleaseEntryResult represents a release entry in MCP responses.
type ReleaseEntryResult struct {
	Type    string `json:"type"`
	Version string `json:"version,omitempty"`
	Origin  string `json:"origin"`
	Date    string `json:"date"`
	Author  string `json:"author,omitempty"`
	Message string `json:"message,omitempty"`
	Link    string `json:"link,omitempty"`
}

// ListReleasesResult represents the list_releases response.
type ListReleasesResult struct {
	Day         string               `json:"day"`
	Items       []ReleaseEntryResult `json:"items"`
	PreviousDay string               `json:"previous_day,omitempty"`
	NextDay     string               `json:"next_day,omitempty"`
	Total       int                  `json:"total"`
	Count       int                  `json:"count"`
	HasMore     bool                 `json:"has_more"`
	NextCursor  string               `json:"next_cursor,omitempty"`
}

func (s *Server) registerReleasesTools() {
	s.mcpServer.AddTool(
		readOnlyTool("list_releases", "List releases",
			"List release entries from the SRE Portal release tracker. "+
				"Returns entries for a specific day with navigation to adjacent days. "+
				"When following next_cursor, pass the day returned with the first page.",
			mcp.WithString("day",
				mcp.Description("Day to list releases for (YYYY-MM-DD format, defaults to latest)"),
			),
			mcp.WithString("portal",
				mcp.Description("Portal metadata.name (defaults to main)"),
			),
			withLimit(),
			withCursor(),
		),
		withToolMetrics("list_releases", s.handleListReleases),
	)
}

func (s *Server) handleListReleases(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	day := request.GetString("day", "")
	dayOmitted := day == ""
	portal := request.GetString("portal", "")
	if portal == "" {
		portal = portalctrl.MainPortalName
	}

	limit, _, err := parseListPage(request)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	// If no day specified, use the latest
	if dayOmitted {
		days, err := s.releaseReader.ListDays(ctx, portal)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("failed to list days: %v", err)), nil
		}
		if len(days) == 0 {
			return mcp.NewToolResultText("No releases found."), nil
		}
		day = days[len(days)-1]
	}

	_, offset, fingerprint, err := resolveListPage(request, "list_releases", map[string]string{
		argPortal: portal,
		"day":     day,
	})
	if dayOmitted && errors.Is(err, errCursorMismatch) {
		return mcp.NewToolResultError(fmt.Sprintf(
			"%v: day was omitted and resolved to %s; pass the day returned with the first page", err, day,
		)), nil
	}
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	entries, err := s.releaseReader.ListEntries(ctx, day, portal)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list releases for day %s: %v", day, err)), nil
	}
	sortReleaseEntries(entries)

	// Get day navigation
	days, err := s.releaseReader.ListDays(ctx, portal)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list days: %v", err)), nil
	}

	var prevDay, nextDay string
	for i, d := range days {
		if d == day {
			if i > 0 {
				prevDay = days[i-1]
			}
			if i < len(days)-1 {
				nextDay = days[i+1]
			}
			break
		}
	}

	results := make([]ReleaseEntryResult, 0, len(entries))
	for _, e := range entries {
		results = append(results, ReleaseEntryResult{
			Type:    e.Type,
			Version: e.Version,
			Origin:  e.Origin,
			Date:    e.Date.Format(time.RFC3339),
			Author:  e.Author,
			Message: e.Message,
			Link:    e.Link,
		})
	}

	page := applyListPage(results, limit, offset, fingerprint)
	resp := ListReleasesResult{
		Day:         day,
		Items:       page.Items,
		PreviousDay: prevDay,
		NextDay:     nextDay,
		Total:       page.Total,
		Count:       page.Count,
		HasMore:     page.HasMore,
		NextCursor:  page.NextCursor,
	}

	jsonBytes, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal results: %v", err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Releases for %s. %s", day, foundText("release(s)", page.Count, page.Total, jsonBytes))), nil
}
