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

	"github.com/mark3labs/mcp-go/mcp"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type promptResultView struct {
	Messages []promptMessageView
}

type promptMessageView struct {
	Role    mcp.Role
	Content string
}

func (s *Server) promptResult(ctx context.Context, name string, args map[string]string) (*promptResultView, error) {
	params := map[string]any{keyName: name}
	if args != nil {
		params["arguments"] = args
	}
	payload, err := json.Marshal(map[string]any{
		keyJSONRPC: jsonrpc20,
		"id":       1,
		keyMethod:  "prompts/get",
		keyParams:  params,
	})
	Expect(err).NotTo(HaveOccurred())

	switch resp := s.mcpServer.HandleMessage(ctx, payload).(type) {
	case mcp.JSONRPCError:
		return nil, fmt.Errorf("%s", resp.Error.Message)
	case mcp.JSONRPCResponse:
		result, ok := resp.Result.(mcp.GetPromptResult)
		Expect(ok).To(BeTrue(), "expected GetPromptResult, got %T", resp.Result)
		Expect(result.Messages).NotTo(BeEmpty())
		text, ok := result.Messages[0].Content.(mcp.TextContent)
		Expect(ok).To(BeTrue(), "expected TextContent, got %T", result.Messages[0].Content)
		return &promptResultView{
			Messages: []promptMessageView{{
				Role:    result.Messages[0].Role,
				Content: text.Text,
			}},
		}, nil
	default:
		return nil, fmt.Errorf("unexpected prompts/get response %T", resp)
	}
}

var _ = Describe("operator prompts", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	It("lists five prompts and renders firing_alerts for the default portal", func() {
		s := NewServer(Readers{})
		Expect(s.mcpServer.ListPrompts()).To(HaveLen(5))
		result, err := s.promptResult(ctx, "firing_alerts", map[string]string{})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Messages[0].Content).To(ContainSubstring("main"))
		Expect(result.Messages[0].Content).To(ContainSubstring("list_alerts"))
		Expect(result.Messages[0].Content).To(Equal(
			"Show active alerts for portal main. Call list_alerts with portal=main and state=active, and follow next_cursor while has_more is true. You may also read sreportal://portal/main/alerts.",
		))
		Expect(result.Messages[0].Role).To(Equal(mcp.RoleUser))
	})

	It("rejects an unknown prompt argument", func() {
		s := NewServer(Readers{})
		_, err := s.promptResult(ctx, "firing_alerts", map[string]string{"region": "eu"})
		Expect(err).To(HaveOccurred())
	})

	It("rejects an unknown prompt argument with invalid params", func() {
		s := NewServer(Readers{})
		payload, err := json.Marshal(map[string]any{
			keyJSONRPC: jsonrpc20,
			"id":       1,
			keyMethod:  "prompts/get",
			keyParams: map[string]any{
				keyName:     "firing_alerts",
				"arguments": map[string]string{"region": "eu"},
			},
		})
		Expect(err).NotTo(HaveOccurred())

		resp, ok := s.mcpServer.HandleMessage(ctx, payload).(mcp.JSONRPCError)
		Expect(ok).To(BeTrue(), "expected JSONRPCError, got %T", s.mcpServer.HandleMessage(ctx, payload))
		Expect(resp.Error.Code).To(Equal(mcp.INVALID_PARAMS))
		Expect(resp.Error.Message).To(ContainSubstring("region"))
	})

	It("renders portal_overview with status, alerts, and DNS", func() {
		s := NewServer(Readers{})
		result, err := s.promptResult(ctx, "portal_overview", map[string]string{})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Messages[0].Content).To(ContainSubstring("status"))
		Expect(result.Messages[0].Content).To(ContainSubstring("alerts"))
		Expect(result.Messages[0].Content).To(ContainSubstring("DNS"))
	})

	It("renders dns_failures with not_sync and not_available", func() {
		s := NewServer(Readers{})
		result, err := s.promptResult(ctx, "dns_failures", map[string]string{})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Messages[0].Content).To(ContainSubstring("not_sync"))
		Expect(result.Messages[0].Content).To(ContainSubstring("not_available"))
	})

	It("renders image_upgrades with list_upgrades", func() {
		s := NewServer(Readers{})
		result, err := s.promptResult(ctx, "image_upgrades", map[string]string{})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Messages[0].Content).To(ContainSubstring("list_upgrades"))
	})

	It("renders failing_scalers with failing_only", func() {
		s := NewServer(Readers{})
		result, err := s.promptResult(ctx, "failing_scalers", map[string]string{})
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Messages[0].Content).To(ContainSubstring("failing_only"))
	})

	It("substitutes a custom portal and treats an empty portal as main", func() {
		s := NewServer(Readers{})
		custom, err := s.promptResult(ctx, "firing_alerts", map[string]string{keyPortal: portalProd})
		Expect(err).NotTo(HaveOccurred())
		Expect(custom.Messages[0].Content).To(Equal(
			"Show active alerts for portal prod. Call list_alerts with portal=prod and state=active, and follow next_cursor while has_more is true. You may also read sreportal://portal/prod/alerts.",
		))

		empty, err := s.promptResult(ctx, "firing_alerts", map[string]string{keyPortal: ""})
		Expect(err).NotTo(HaveOccurred())
		Expect(empty.Messages[0].Content).To(ContainSubstring("portal main"))
	})

	It("registers the five prompt names with an optional portal argument", func() {
		s := NewServer(Readers{})
		listed := s.mcpServer.ListPrompts()
		Expect(listed).To(HaveKey("portal_overview"))
		Expect(listed).To(HaveKey("firing_alerts"))
		Expect(listed).To(HaveKey("dns_failures"))
		Expect(listed).To(HaveKey("image_upgrades"))
		Expect(listed).To(HaveKey("failing_scalers"))
		for _, prompt := range listed {
			Expect(prompt.Prompt.Arguments).To(HaveLen(1))
			Expect(prompt.Prompt.Arguments[0].Name).To(Equal("portal"))
			Expect(prompt.Prompt.Arguments[0].Required).To(BeFalse())
		}
	})
})
