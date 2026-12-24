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
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

const (
	defaultListLimit = 50
	maxListLimit     = 200
)

type listCursor struct {
	Offset      int    `json:"o"`
	Fingerprint string `json:"f"`
}

// listPage is one bounded page of list-tool results.
type listPage[T any] struct {
	Items      []T    `json:"items"`
	Total      int    `json:"total"`
	Count      int    `json:"count"`
	HasMore    bool   `json:"has_more"`
	NextCursor string `json:"next_cursor,omitempty"`
}

func parseListPage(request mcp.CallToolRequest) (limit int, cursor string, err error) {
	limit = request.GetInt("limit", defaultListLimit)
	if limit < 1 || limit > maxListLimit {
		return 0, "", fmt.Errorf("limit must be between 1 and %d", maxListLimit)
	}
	return limit, request.GetString("cursor", ""), nil
}

func listFingerprint(tool string, filters map[string]string) string {
	keys := make([]string, 0, len(filters))
	for key := range filters {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString(tool)
	b.WriteByte('\n')
	for i, key := range keys {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(filters[key])
	}

	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func encodeListCursor(offset int, fingerprint string) string {
	payload, err := json.Marshal(listCursor{Offset: offset, Fingerprint: fingerprint})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeListCursor(cursor, fingerprint string) (offset int, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, fmt.Errorf("invalid cursor")
	}

	var payload listCursor
	if err := json.Unmarshal(raw, &payload); err != nil {
		return 0, fmt.Errorf("invalid cursor")
	}
	if payload.Fingerprint != fingerprint {
		return 0, fmt.Errorf("cursor does not match this query")
	}
	if payload.Offset < 0 {
		return 0, fmt.Errorf("invalid cursor offset")
	}
	return payload.Offset, nil
}

func pageWindow(total, offset, limit int) (start, end int, hasMore bool) {
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		return total, total, false
	}
	start = offset
	end = min(offset+limit, total)
	return start, end, end < total
}

func resolveListPage(request mcp.CallToolRequest, tool string, filters map[string]string) (limit, offset int, fingerprint string, err error) {
	limit, cursor, err := parseListPage(request)
	if err != nil {
		return 0, 0, "", err
	}
	fingerprint = listFingerprint(tool, filters)
	if cursor == "" {
		return limit, 0, fingerprint, nil
	}
	offset, err = decodeListCursor(cursor, fingerprint)
	if err != nil {
		return 0, 0, "", err
	}
	return limit, offset, fingerprint, nil
}

func applyListPage[T any](items []T, limit, offset int, fingerprint string) listPage[T] {
	start, end, hasMore := pageWindow(len(items), offset, limit)
	pageItems := make([]T, end-start)
	copy(pageItems, items[start:end])
	page := listPage[T]{
		Items:   pageItems,
		Total:   len(items),
		Count:   end - start,
		HasMore: hasMore,
	}
	if hasMore {
		page.NextCursor = encodeListCursor(end, fingerprint)
	}
	return page
}
