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

	domainportal "github.com/golgoth31/sreportal/internal/domain/portal"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// prompts holds the operator prompts. %[1]s in text is the portal name.
var prompts = []struct{ name, description, text string }{
	{
		name:        "portal_overview",
		description: "Status, firing alerts, and failing DNS for one portal.",
		text:        "Show status, firing alerts, and failing DNS for portal %[1]s. Read sreportal://portal/%[1]s/status, or call get_platform_status with portal=%[1]s. Call list_alerts with portal=%[1]s and state=active, and follow next_cursor while has_more is true. You may also read sreportal://portal/%[1]s/alerts. Call search_fqdns with portal=%[1]s, and follow next_cursor while has_more is true. Keep FQDNs whose sync_status is notsync or notavailable.",
	},
	{
		name:        "firing_alerts",
		description: "Active alerts for one portal.",
		text:        "Show active alerts for portal %[1]s. Call list_alerts with portal=%[1]s and state=active, and follow next_cursor while has_more is true. You may also read sreportal://portal/%[1]s/alerts.",
	},
	{
		name:        "dns_failures",
		description: "FQDNs for one portal whose sync_status is notsync or notavailable.",
		text:        "Show FQDNs for portal %[1]s whose sync_status is notsync or notavailable. Call search_fqdns with portal=%[1]s, and follow next_cursor while has_more is true. You may also read sreportal://portal/%[1]s/fqdn/{fqdn} for one name.",
	},
	{
		name:        "image_upgrades",
		description: "Images with a newer semver for one portal.",
		text:        "Show images with a newer semver for portal %[1]s. Call list_upgrades with portal=%[1]s, and follow next_cursor while has_more is true. You may also read sreportal://portal/%[1]s/images.",
	},
	{
		name:        "failing_scalers",
		description: "Scalers with failures for one portal.",
		text:        "Show scalers with failures for portal %[1]s. Call list_scalers with portal=%[1]s and failing_only=true, and follow next_cursor while has_more is true. You may also read sreportal://portal/%[1]s/scalers. If sync_error is set, report that the scaler data may be stale or missing.",
	},
}

func (s *Server) registerPrompts() {
	portalArg := mcp.WithArgument(argPortal, mcp.ArgumentDescription("Portal name. Defaults to main."))
	for _, p := range prompts {
		s.mcpServer.AddPrompt(
			mcp.NewPrompt(p.name, mcp.WithPromptDescription(p.description), portalArg),
			withPromptMetrics(p.name, portalPrompt(p.text)),
		)
	}
}

// portalPrompt renders text for the portal argument.
func portalPrompt(text string) server.PromptHandlerFunc {
	return func(_ context.Context, request mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		portal, err := resolvePromptPortal(request.Params.Arguments)
		if err != nil {
			return nil, err
		}
		return mcp.NewGetPromptResult("", []mcp.PromptMessage{
			mcp.NewPromptMessage(mcp.RoleUser, mcp.NewTextContent(fmt.Sprintf(text, portal))),
		}), nil
	}
}

func resolvePromptPortal(args map[string]string) (string, error) {
	for name := range args {
		if name != argPortal {
			return "", server.NewHandlerError(unknownPromptArgumentError{name: name})
		}
	}
	portal := args[argPortal]
	if portal == "" {
		return domainportal.MainPortalName, nil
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
	return mcp.NewJSONRPCError(mcp.RequestId{}, mcp.INVALID_PARAMS, e.Error(), nil)
}
