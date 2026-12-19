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
	"strings"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	"github.com/golgoth31/sreportal/internal/log"
	"github.com/golgoth31/sreportal/internal/metrics"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// ScalerServer wraps the MCP server for kubecloudscaler projections.
// Mount at /mcp/scalers for Streamable HTTP.
type ScalerServer struct {
	mcpServer *server.MCPServer
	reader    domainscaler.Reader
}

// NewScalerServer creates a new MCP server instance for scalers.
func NewScalerServer(reader domainscaler.Reader) *ScalerServer {
	s := &ScalerServer{reader: reader}

	hooks := &server.Hooks{}
	hooks.AddOnRegisterSession(func(ctx context.Context, session server.ClientSession) {
		logger := log.FromContext(ctx).WithName("mcp-scalers")
		logger.Info("client session registered", "sessionID", session.SessionID())
		metrics.MCPSessionsActive.WithLabelValues("scalers").Inc()
	})
	hooks.AddOnUnregisterSession(func(ctx context.Context, session server.ClientSession) {
		logger := log.FromContext(ctx).WithName("mcp-scalers")
		logger.Info("client session unregistered", "sessionID", session.SessionID())
		metrics.MCPSessionsActive.WithLabelValues("scalers").Dec()
	})
	hooks.AddAfterInitialize(func(ctx context.Context, _ any, message *mcp.InitializeRequest, _ *mcp.InitializeResult) {
		logger := log.FromContext(ctx).WithName("mcp-scalers")
		logger.Info("client initialized",
			"clientName", message.Params.ClientInfo.Name,
			"clientVersion", message.Params.ClientInfo.Version,
			"protocolVersion", message.Params.ProtocolVersion,
		)
	})

	s.mcpServer = server.NewMCPServer(
		"sreportal-scalers",
		"1.0.0",
		server.WithToolCapabilities(true),
		server.WithHooks(hooks),
	)

	s.registerScalerTools()

	return s
}

func (s *ScalerServer) registerScalerTools() {
	s.mcpServer.AddTool(
		mcp.NewTool("list_scalers",
			mcp.WithDescription("List kubecloudscaler resources projected for a portal. "+
				"Returns K8s, Gcp, and Flow cards with current period, ready status, "+
				"success and failure rows, and Flow steps."),
			mcp.WithString("portal",
				mcp.Description("Filter by portal name"),
			),
			mcp.WithString("search",
				mcp.Description("Search in scaler name (substring match)"),
			),
			mcp.WithString("kind",
				mcp.Description("Filter by kind: K8s, Gcp, or Flow"),
			),
			mcp.WithBoolean("failing_only",
				mcp.Description("When true, keep only scalers with a non-empty failed list"),
			),
		),
		withToolMetrics("scalers", "list_scalers", s.handleListScalers),
	)
}

// ScalerResourceResult is one success or failure row in MCP output.
type ScalerResourceResult struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
	Detail    string `json:"detail,omitempty"`
}

// ScalerPeriodResult is one scheduling window in MCP output.
type ScalerPeriodResult struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Timezone    string   `json:"timezone,omitempty"`
	Recurring   bool     `json:"recurring,omitempty"`
	Days        []string `json:"days,omitempty"`
	Start       string   `json:"start,omitempty"`
	End         string   `json:"end,omitempty"`
	Once        bool     `json:"once,omitempty"`
	Reverse     bool     `json:"reverse,omitempty"`
	GracePeriod string   `json:"grace_period,omitempty"`
	Approximate bool     `json:"approximate,omitempty"`
}

// ScalerStepResult is one Flow step in MCP output.
type ScalerStepResult struct {
	Name         string                 `json:"name"`
	Kind         string                 `json:"kind"`
	PeriodType   string                 `json:"period_type,omitempty"`
	PeriodName   string                 `json:"period_name,omitempty"`
	Ready        string                 `json:"ready,omitempty"`
	SuccessCount int32                  `json:"success_count"`
	FailedCount  int32                  `json:"failed_count"`
	Failed       []ScalerResourceResult `json:"failed,omitempty"`
}

// ScalerResult is one projected scaler card in MCP output.
type ScalerResult struct {
	Portal             string                 `json:"portal"`
	Kind               string                 `json:"kind"`
	Name               string                 `json:"name"`
	UID                string                 `json:"uid,omitempty"`
	DryRun             bool                   `json:"dry_run,omitempty"`
	Stale              bool                   `json:"stale,omitempty"`
	Approximate        bool                   `json:"approximate,omitempty"`
	Generation         int64                  `json:"generation,omitempty"`
	ObservedGeneration int64                  `json:"observed_generation,omitempty"`
	Ready              string                 `json:"ready,omitempty"`
	ReadyReason        string                 `json:"ready_reason,omitempty"`
	ReadyMessage       string                 `json:"ready_message,omitempty"`
	PeriodType         string                 `json:"period_type,omitempty"`
	PeriodName         string                 `json:"period_name,omitempty"`
	LastTransition     string                 `json:"last_transition,omitempty"`
	NextTransition     string                 `json:"next_transition,omitempty"`
	InWindow           bool                   `json:"in_window,omitempty"`
	ResourceTypes      []string               `json:"resource_types,omitempty"`
	Namespaces         []string               `json:"namespaces,omitempty"`
	ExcludeNamespaces  []string               `json:"exclude_namespaces,omitempty"`
	ProjectID          string                 `json:"project_id,omitempty"`
	Region             string                 `json:"region,omitempty"`
	Periods            []ScalerPeriodResult   `json:"periods,omitempty"`
	Success            []ScalerResourceResult `json:"success,omitempty"`
	Failed             []ScalerResourceResult `json:"failed,omitempty"`
	Steps              []ScalerStepResult     `json:"steps,omitempty"`
	SuccessCount       int32                  `json:"success_count"`
	FailedCount        int32                  `json:"failed_count"`
}

func (s *ScalerServer) handleListScalers(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	views, err := s.reader.List(ctx, request.GetString("portal", ""))
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list scalers: %v", err)), nil
	}

	search := request.GetString("search", "")
	kind := request.GetString("kind", "")
	failingOnly := request.GetBool("failing_only", false)

	results := make([]ScalerResult, 0, len(views))
	for _, v := range views {
		if !matchesScalerView(v, search, kind, failingOnly) {
			continue
		}
		results = append(results, toScalerResult(v))
	}

	if len(results) == 0 {
		return mcp.NewToolResultText("No scalers found matching the criteria."), nil
	}

	jsonBytes, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal results: %v", err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Found %d scaler(s):\n\n%s", len(results), string(jsonBytes))), nil
}

func matchesScalerView(v domainscaler.View, search, kind string, failingOnly bool) bool {
	if kind != "" && v.Kind != kind {
		return false
	}
	if search != "" && !strings.Contains(strings.ToLower(v.Name), strings.ToLower(search)) {
		return false
	}
	if failingOnly && !scalerViewHasFailures(v) {
		return false
	}
	return true
}

func scalerViewHasFailures(v domainscaler.View) bool {
	if len(v.Failed) > 0 {
		return true
	}
	for _, step := range v.Steps {
		if step.FailedCount > 0 || len(step.Failed) > 0 {
			return true
		}
	}
	return false
}

func toScalerResult(v domainscaler.View) ScalerResult {
	r := ScalerResult{
		Portal:             v.Portal,
		Kind:               v.Kind,
		Name:               v.Name,
		UID:                v.UID,
		DryRun:             v.DryRun,
		Stale:              v.Stale,
		Approximate:        v.Approximate,
		Generation:         v.Generation,
		ObservedGeneration: v.ObservedGeneration,
		Ready:              v.Ready.Status,
		ReadyReason:        v.Ready.Reason,
		ReadyMessage:       v.Ready.Message,
		PeriodType:         v.PeriodType,
		PeriodName:         v.PeriodName,
		InWindow:           v.InWindow,
		ResourceTypes:      v.ResourceTypes,
		Namespaces:         v.Namespaces,
		ExcludeNamespaces:  v.ExcludeNamespaces,
		ProjectID:          v.ProjectID,
		Region:             v.Region,
		Periods:            toScalerPeriods(v.Periods),
		Success:            toScalerResources(v.Success),
		Failed:             toScalerResources(v.Failed),
		Steps:              toScalerSteps(v.Steps),
		SuccessCount:       int32(len(v.Success)),
		FailedCount:        int32(len(v.Failed)),
	}
	if !v.LastTransition.IsZero() {
		r.LastTransition = v.LastTransition.UTC().Format("2006-01-02T15:04:05Z")
	}
	if !v.NextTransition.IsZero() {
		r.NextTransition = v.NextTransition.UTC().Format("2006-01-02T15:04:05Z")
	}
	return r
}

func toScalerPeriods(in []domainscaler.PeriodWindow) []ScalerPeriodResult {
	if len(in) == 0 {
		return nil
	}
	out := make([]ScalerPeriodResult, 0, len(in))
	for _, p := range in {
		out = append(out, ScalerPeriodResult{
			Name:        p.Name,
			Type:        p.Type,
			Timezone:    p.Timezone,
			Recurring:   p.Recurring,
			Days:        p.Days,
			Start:       p.Start,
			End:         p.End,
			Once:        p.Once,
			Reverse:     p.Reverse,
			GracePeriod: p.GracePeriod,
			Approximate: p.Approximate,
		})
	}
	return out
}

func toScalerResources(in []domainscaler.ResourceResult) []ScalerResourceResult {
	if len(in) == 0 {
		return nil
	}
	out := make([]ScalerResourceResult, 0, len(in))
	for _, r := range in {
		out = append(out, ScalerResourceResult{
			Kind:      r.Kind,
			Namespace: r.Namespace,
			Name:      r.Name,
			Detail:    r.Detail,
		})
	}
	return out
}

func toScalerSteps(in []domainscaler.Step) []ScalerStepResult {
	if len(in) == 0 {
		return nil
	}
	out := make([]ScalerStepResult, 0, len(in))
	for _, s := range in {
		out = append(out, ScalerStepResult{
			Name:         s.Name,
			Kind:         s.Kind,
			PeriodType:   s.PeriodType,
			PeriodName:   s.PeriodName,
			Ready:        s.Ready,
			SuccessCount: s.SuccessCount,
			FailedCount:  s.FailedCount,
			Failed:       toScalerResources(s.Failed),
		})
	}
	return out
}

// Handler returns an http.Handler for the MCP Streamable HTTP transport.
// Mount at /mcp/scalers.
func (s *ScalerServer) Handler() http.Handler {
	return server.NewStreamableHTTPServer(s.mcpServer)
}
