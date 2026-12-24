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

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const defaultPromptPortal = "main"

func (s *Server) registerPrompts() {
	portalArg := mcp.WithArgument(argPortal, mcp.ArgumentDescription("Portal name. Defaults to main."))

	s.mcpServer.AddPrompt(
		mcp.NewPrompt("portal_overview",
			mcp.WithPromptDescription("Status, firing alerts, and failing DNS for one portal."),
			portalArg,
		),
		withPromptMetrics("portal_overview", s.handlePortalOverviewPrompt),
	)
	s.mcpServer.AddPrompt(
		mcp.NewPrompt("firing_alerts",
			mcp.WithPromptDescription("Active alerts for one portal."),
			portalArg,
		),
		withPromptMetrics("firing_alerts", s.handleFiringAlertsPrompt),
	)
	s.mcpServer.AddPrompt(
		mcp.NewPrompt("dns_failures",
			mcp.WithPromptDescription("FQDNs for one portal whose sync_status is notsync or notavailable."),
			portalArg,
		),
		withPromptMetrics("dns_failures", s.handleDNSFailuresPrompt),
	)
	s.mcpServer.AddPrompt(
		mcp.NewPrompt("image_upgrades",
			mcp.WithPromptDescription("Images with a newer semver for one portal."),
			portalArg,
		),
		withPromptMetrics("image_upgrades", s.handleImageUpgradesPrompt),
	)
	s.mcpServer.AddPrompt(
		mcp.NewPrompt("failing_scalers",
			mcp.WithPromptDescription("Scalers with failures for one portal."),
			portalArg,
		),
		withPromptMetrics("failing_scalers", s.handleFailingScalersPrompt),
	)
}

func (s *Server) handlePortalOverviewPrompt(_ context.Context, request mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	portal, err := resolvePromptPortal(request.Params.Arguments)
	if err != nil {
		return nil, err
	}
	return promptUserMessage(fmt.Sprintf(
		"Show status, firing alerts, and failing DNS for portal %s. Read sreportal://portal/%s/status, or call get_platform_status with portal=%s. Call list_alerts with portal=%s and state=active, and follow next_cursor while has_more is true. You may also read sreportal://portal/%s/alerts. Call search_fqdns with portal=%s, and follow next_cursor while has_more is true. Keep FQDNs whose sync_status is notsync or notavailable.",
		portal, portal, portal, portal, portal, portal,
	)), nil
}

func (s *Server) handleFiringAlertsPrompt(_ context.Context, request mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	portal, err := resolvePromptPortal(request.Params.Arguments)
	if err != nil {
		return nil, err
	}
	return promptUserMessage(fmt.Sprintf(
		"Show active alerts for portal %s. Call list_alerts with portal=%s and state=active, and follow next_cursor while has_more is true. You may also read sreportal://portal/%s/alerts.",
		portal, portal, portal,
	)), nil
}

func (s *Server) handleDNSFailuresPrompt(_ context.Context, request mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	portal, err := resolvePromptPortal(request.Params.Arguments)
	if err != nil {
		return nil, err
	}
	return promptUserMessage(fmt.Sprintf(
		"Show FQDNs for portal %s whose sync_status is notsync or notavailable. Call search_fqdns with portal=%s, and follow next_cursor while has_more is true. You may also read sreportal://portal/%s/fqdn/{fqdn} for one name.",
		portal, portal, portal,
	)), nil
}

func (s *Server) handleImageUpgradesPrompt(_ context.Context, request mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	portal, err := resolvePromptPortal(request.Params.Arguments)
	if err != nil {
		return nil, err
	}
	return promptUserMessage(fmt.Sprintf(
		"Show images with a newer semver for portal %s. Call list_upgrades with portal=%s, and follow next_cursor while has_more is true. You may also read sreportal://portal/%s/images.",
		portal, portal, portal,
	)), nil
}

func (s *Server) handleFailingScalersPrompt(_ context.Context, request mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	portal, err := resolvePromptPortal(request.Params.Arguments)
	if err != nil {
		return nil, err
	}
	return promptUserMessage(fmt.Sprintf(
		"Show scalers with failures for portal %s. Call list_scalers with portal=%s and failing_only=true, and follow next_cursor while has_more is true. You may also read sreportal://portal/%s/scalers. If sync_error is set, report that the scaler data may be stale or missing.",
		portal, portal, portal,
	)), nil
}

func resolvePromptPortal(args map[string]string) (string, error) {
	for name := range args {
		if name != argPortal {
			return "", server.NewHandlerError(unknownPromptArgumentError{name: name})
		}
	}
	portal := args[argPortal]
	if portal == "" {
		return defaultPromptPortal, nil
	}
	return portal, nil
}

type unknownPromptArgumentError struct {
	name string
}

func (e unknownPromptArgumentError) Error() string {
	return fmt.Sprintf("unknown prompt argument %q", e.name)
}

func (e unknownPromptArgumentError) JSONRPCError() mcp.JSONRPCError {
	return mcp.JSONRPCError{
		JSONRPC: mcp.JSONRPC_VERSION,
		Error: mcp.JSONRPCErrorDetails{
			Code:    mcp.INVALID_PARAMS,
			Message: e.Error(),
		},
	}
}

func promptUserMessage(text string) *mcp.GetPromptResult {
	return &mcp.GetPromptResult{
		Messages: []mcp.PromptMessage{{
			Role:    mcp.RoleUser,
			Content: mcp.NewTextContent(text),
		}},
	}
}
