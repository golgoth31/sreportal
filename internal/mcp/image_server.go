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
	"fmt"

	domainimage "github.com/golgoth31/sreportal/internal/domain/image"
	domainimageregistry "github.com/golgoth31/sreportal/internal/domain/imageregistry"
	"github.com/mark3labs/mcp-go/mcp"
)

func (s *Server) registerImageTools() {
	s.mcpServer.AddTool(
		readOnlyTool("list_images", "List images",
			"List container images discovered by ImageInventory resources in the SRE Portal. "+
				"Returns images with their tag type (semver, commit, digest, latest, other), registry, repository, "+
				"latest available version (if registry lookup ran), change type (none/mutated/injected), and the workloads using them. "+
				"Each workload entry has a `source` field: \"spec\" when the container is declared in the workload template, "+
				"or \"pod\" when it was only observed in the running pod (e.g. injected/mutated by a MutatingWebhook).",
			mcp.WithString("portal",
				mcp.Description("Filter by portal name (portalRef)"),
			),
			mcp.WithString("search",
				mcp.Description("Search in repository name (substring match)"),
			),
			mcp.WithString("registry",
				mcp.Description("Filter by registry hostname (e.g. docker.io, ghcr.io)"),
			),
			mcp.WithString("tag_type",
				mcp.Description("Filter by tag type: semver, commit, digest, latest, or other"),
			),
			withLimit(),
			withCursor(),
		),
		withToolMetrics("list_images", s.handleListImages),
	)

	s.mcpServer.AddTool(
		readOnlyTool("list_upgrades", "List image upgrades",
			"List images for which a newer semver version is available on the origin registry. "+
				"Each result has upgrade_available=true and a non-empty latest_version that is strictly greater than the current tag.",
			mcp.WithString("portal",
				mcp.Description("Filter by portal name (portalRef)"),
			),
			mcp.WithString("host",
				mcp.Description("Filter by registry hostname (e.g. docker.io, ghcr.io)"),
			),
			withLimit(),
			withCursor(),
		),
		withToolMetrics("list_upgrades", s.handleListUpgrades),
	)

	s.mcpServer.AddTool(
		readOnlyTool("list_mutations", "List image mutations",
			"List images whose runtime form differs from the workload template — either rewritten by a "+
				"MutatingWebhook (change_type=mutated) or injected as a sidecar (change_type=injected).",
			mcp.WithString("portal",
				mcp.Description("Filter by portal name (portalRef)"),
			),
			mcp.WithString("host",
				mcp.Description("Filter by registry hostname"),
			),
			mcp.WithString("change_type",
				mcp.Description("Filter by change_type: mutated or injected (default: both)"),
			),
			withLimit(),
			withCursor(),
		),
		withToolMetrics("list_mutations", s.handleListMutations),
	)

	summaryDescription := "Aggregated counts (images, upgrades, mutated, injected) per registry host for a portal — " +
		"the JSON equivalent of the group-by-host UI view."
	s.mcpServer.AddTool(
		readOnlyTool("image_summary", "Image summary", summaryDescription,
			mcp.WithString("portal",
				mcp.Description("Portal name (portalRef) to summarize"),
			),
			withLimit(),
			withCursor(),
		),
		withToolMetrics("image_summary", s.handleSummary),
	)
	s.mcpServer.AddTool(
		readOnlyTool("summary", "Image summary", summaryDescription,
			mcp.WithString("portal",
				mcp.Description("Portal name (portalRef) to summarize"),
			),
			withLimit(),
			withCursor(),
		),
		withToolMetrics("summary", s.handleSummary),
	)
}

// ImageWorkloadResult represents a workload that uses an image.
type ImageWorkloadResult struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Container string `json:"container"`
	// Source is "spec" when the container is declared in the workload template,
	// or "pod" when it was only observed in the running pod (typically because
	// a MutatingWebhook injected or mutated it).
	Source string `json:"source"`
}

// ImageResult represents a single image entry in the list results.
type ImageResult struct {
	Registry         string                `json:"registry"`
	Repository       string                `json:"repository"`
	Tag              string                `json:"tag"`
	TagType          string                `json:"tag_type"`
	OriginalImage    string                `json:"original_image,omitempty"`
	MutatedImage     string                `json:"mutated_image,omitempty"`
	ChangeType       string                `json:"change_type,omitempty"`
	LatestVersion    string                `json:"latest_version,omitempty"`
	LatestCheckedAt  string                `json:"latest_checked_at,omitempty"`
	LatestError      string                `json:"latest_error,omitempty"`
	UpgradeAvailable bool                  `json:"upgrade_available,omitempty"`
	Workloads        []ImageWorkloadResult `json:"workloads"`
}

func (s *Server) handleListImages(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	portal := request.GetString("portal", "")
	search := request.GetString("search", "")
	registry := request.GetString("registry", "")
	tagType := request.GetString("tag_type", "")
	pageReq, err := resolveListPage(request, "list_images", map[string]string{
		argPortal:  portal,
		argSearch:  search,
		"registry": registry,
		"tag_type": tagType,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	views, err := s.readers.Images.List(ctx, domainimage.ImageFilters{
		Portal:   portal,
		Search:   search,
		Registry: registry,
		TagType:  tagType,
	})
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list images: %v", err)), nil
	}

	if len(views) == 0 {
		return mcp.NewToolResultText("No images found matching the criteria."), nil
	}

	return pagedImages(views, pageReq, "image(s)"), nil
}

// pagedImages sorts views, and maps only the requested page to results.
func pagedImages(views []domainimage.ImageView, req pageRequest, noun string) *mcp.CallToolResult {
	sortImageViews(views)
	page := applyListPage(views, req)
	items := make([]ImageResult, 0, len(page.Items))
	for _, v := range page.Items {
		items = append(items, toImageResult(v))
	}
	return pageResult(listPage[ImageResult]{
		Items: items, Total: page.Total, Count: page.Count, HasMore: page.HasMore, NextCursor: page.NextCursor,
	}, noun)
}

// toImageResult lifts an ImageView into the JSON-friendly
// MCP result, including the registry-version-lookup fields.
func toImageResult(v domainimage.ImageView) ImageResult {
	r := ImageResult{
		Registry:         v.Registry,
		Repository:       v.Repository,
		Tag:              v.Tag,
		TagType:          string(v.TagType),
		OriginalImage:    v.OriginalImage,
		MutatedImage:     v.MutatedImage,
		ChangeType:       v.ChangeType,
		LatestVersion:    v.LatestVersion,
		LatestError:      v.LatestError,
		UpgradeAvailable: v.UpgradeAvailable,
		Workloads:        mcpWorkloads(v.Workloads),
	}
	if v.LatestCheckedAt != nil {
		r.LatestCheckedAt = v.LatestCheckedAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	return r
}

func (s *Server) handleListUpgrades(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	portal := request.GetString("portal", "")
	host := request.GetString("host", "")
	pageReq, err := resolveListPage(request, "list_upgrades", map[string]string{
		argPortal: portal,
		"host":    host,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	views, err := s.readers.Images.List(ctx, domainimage.ImageFilters{
		Portal:   portal,
		Registry: host,
	})
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list images: %v", err)), nil
	}

	results := make([]domainimage.ImageView, 0)
	for _, v := range views {
		if !v.UpgradeAvailable {
			continue
		}
		results = append(results, v)
	}

	if len(results) == 0 {
		return mcp.NewToolResultText("No upgrades available."), nil
	}

	return pagedImages(results, pageReq, "upgrade(s)"), nil
}

func (s *Server) handleListMutations(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	wantedType := request.GetString("change_type", "")
	mutated := string(domainimageregistry.ChangeTypeMutated)
	injected := string(domainimageregistry.ChangeTypeInjected)
	if wantedType != "" && wantedType != mutated && wantedType != injected {
		return mcp.NewToolResultError(
			fmt.Sprintf("invalid change_type %q: must be %q or %q", wantedType, mutated, injected),
		), nil
	}

	portal := request.GetString("portal", "")
	host := request.GetString("host", "")
	pageReq, err := resolveListPage(request, "list_mutations", map[string]string{
		argPortal:     portal,
		"host":        host,
		"change_type": wantedType,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	views, err := s.readers.Images.List(ctx, domainimage.ImageFilters{
		Portal:   portal,
		Registry: host,
	})
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list images: %v", err)), nil
	}

	results := make([]domainimage.ImageView, 0)
	for _, v := range views {
		if v.ChangeType != mutated && v.ChangeType != injected {
			continue
		}
		if wantedType != "" && v.ChangeType != wantedType {
			continue
		}
		results = append(results, v)
	}

	if len(results) == 0 {
		return mcp.NewToolResultText("No mutations found."), nil
	}

	return pagedImages(results, pageReq, "mutation(s)"), nil
}

// HostSummary aggregates per-host counts for the summary tool.
type HostSummary struct {
	Host     string `json:"host"`
	Images   int    `json:"images"`
	Upgrades int    `json:"upgrades"`
	Mutated  int    `json:"mutated"`
	Injected int    `json:"injected"`
}

func (s *Server) handleSummary(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	portal := request.GetString("portal", "")
	tool := request.Params.Name
	if tool == "" {
		tool = "image_summary"
	}
	pageReq, err := resolveListPage(request, tool, map[string]string{
		argPortal: portal,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	views, err := s.readers.Images.List(ctx, domainimage.ImageFilters{
		Portal: portal,
	})
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list images: %v", err)), nil
	}

	return pagedResult(hostSummariesFromViews(views), pageReq, "registry host(s)"), nil
}

// mcpWorkloads converts a domain WorkloadRef slice into the MCP wire format.
func mcpWorkloads(refs []domainimage.WorkloadRef) []ImageWorkloadResult {
	out := make([]ImageWorkloadResult, 0, len(refs))
	for _, w := range refs {
		out = append(out, ImageWorkloadResult{
			Kind:      w.Kind,
			Namespace: w.Namespace,
			Name:      w.Name,
			Container: w.Container,
			Source:    string(w.Source),
		})
	}
	return out
}
