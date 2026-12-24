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
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

const (
	defaultListLimit = 50
	maxListLimit     = 200
)

// errCursorMismatch reports a cursor issued for another tool or other filters.
var errCursorMismatch = errors.New("cursor does not match this query")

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

func withLimit() mcp.ToolOption {
	return mcp.WithInteger("limit",
		mcp.Description("Page size, default 50, max 200"),
		mcp.DefaultNumber(defaultListLimit),
		mcp.Min(1),
		mcp.Max(maxListLimit),
	)
}

func withCursor() mcp.ToolOption {
	return mcp.WithString("cursor", mcp.Description("Opaque cursor from the previous page"))
}

// foundText renders the text of a list result. It leads with the number of
// matches, and adds the page size when the page does not hold all of them.
func foundText(noun string, count, total int, body []byte) string {
	showing := ""
	if count != total {
		showing = fmt.Sprintf(", showing %d", count)
	}
	return fmt.Sprintf("Found %d %s%s:\n\n%s", total, noun, showing, body)
}

// parseListPage reads limit and cursor. The SDK getters return the default for
// a value of the wrong type, which would restart paging without an error, so
// present values are checked here.
func parseListPage(request mcp.CallToolRequest) (limit int, cursor string, err error) {
	args := request.GetArguments()

	limit = defaultListLimit
	if raw, ok := args["limit"]; ok && raw != nil {
		if limit, ok = integerArgument(raw); !ok {
			return 0, "", fmt.Errorf("limit must be an integer")
		}
	}
	if limit < 1 || limit > maxListLimit {
		return 0, "", fmt.Errorf("limit must be between 1 and %d", maxListLimit)
	}

	if raw, ok := args["cursor"]; ok && raw != nil {
		if cursor, ok = raw.(string); !ok {
			return 0, "", fmt.Errorf("cursor must be the next_cursor string from the previous page")
		}
	}
	return limit, cursor, nil
}

// integerArgument accepts JSON integers and their decimal string form.
func integerArgument(raw any) (int, bool) {
	switch v := raw.(type) {
	case int:
		return v, true
	case float64:
		if v != math.Trunc(v) || math.Abs(v) > math.MaxInt32 {
			return 0, false
		}
		return int(v), true
	case string:
		n, err := strconv.Atoi(v)
		return n, err == nil
	default:
		return 0, false
	}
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
		return 0, errCursorMismatch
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

// pageRequest is a validated page position for one tool and its filters.
type pageRequest struct {
	limit       int
	offset      int
	fingerprint string
}

func resolveListPage(request mcp.CallToolRequest, tool string, filters map[string]string) (pageRequest, error) {
	limit, cursor, err := parseListPage(request)
	if err != nil {
		return pageRequest{}, err
	}
	page := pageRequest{limit: limit, fingerprint: listFingerprint(tool, filters)}
	if cursor == "" {
		return page, nil
	}
	page.offset, err = decodeListCursor(cursor, page.fingerprint)
	if err != nil {
		return pageRequest{}, err
	}
	return page, nil
}

func applyListPage[T any](items []T, req pageRequest) listPage[T] {
	start, end, hasMore := pageWindow(len(items), req.offset, req.limit)
	pageItems := make([]T, end-start)
	copy(pageItems, items[start:end])
	page := listPage[T]{
		Items:   pageItems,
		Total:   len(items),
		Count:   end - start,
		HasMore: hasMore,
	}
	if hasMore {
		page.NextCursor = encodeListCursor(end, req.fingerprint)
	}
	return page
}

// pagedResult renders the requested page of items as a list tool result.
func pagedResult[T any](items []T, req pageRequest, noun string) *mcp.CallToolResult {
	return pageResult(applyListPage(items, req), noun)
}

func pageResult[T any](page listPage[T], noun string) *mcp.CallToolResult {
	jsonBytes, err := json.MarshalIndent(page, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal results: %v", err))
	}
	return mcp.NewToolResultText(foundText(noun, page.Count, page.Total, jsonBytes))
}
