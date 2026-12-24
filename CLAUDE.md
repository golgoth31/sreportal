# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

SRE Portal is a Kubernetes operator with a web dashboard for managing DNS discovery, service status pages, network flows, image inventories, and release tracking across multiple clusters.

### Current Implementation Status

**Implemented:**
- **DNS discovery**: CRDs DNS/DNSRecord (v1alpha2), Portal, Alertmanager; Chain-of-Responsibility reconciliation; external-dns integration
- **Portal routing**: `sreportal.io/portal` annotation on K8s resources; remote portal federation
- **Alertmanager**: CRD linked to Portal (portalRef), URL (local/remote), controller fetches active alerts from Alertmanager API
- **Status pages**: Component, Incident, Maintenance CRDs with aggregated platform status per portal
- **Release tracker**: Release CRD; per-portal, per-date release entries
- **Network flow discovery**: FlowObserver, NetworkFlowDiscovery, FlowNodeSet, FlowEdgeSet CRDs; service topology graph
- **Image inventory**: ImageInventory, ImageRegistry CRDs; upgrade detection and mutation tracking
- **Web UI**: React 19 app (Vite + shadcn/ui) with DNS/Links, Alerts, Status, Image, Netpol, Release, Metrics pages; sidebar navigation
- **Connect gRPC API**: DNSService, PortalService, AlertmanagerService, StatusService, ReleaseService, ImageService, MetricsService, NetpolService
- **MCP server** (one, named `sreportal`, enabled with `--enable-mcp`): mounted at `/mcp`, with alias paths `/mcp/dns` `/mcp/alerts` `/mcp/metrics` `/mcp/releases` `/mcp/netpol` `/mcp/status` `/mcp/image` `/mcp/scalers` serving the same catalog
- **ConfigMap-driven operator configuration**
- **Slack client**: notification integration (`internal/slackclient`)
- **Auth**: authentication layer (`internal/auth`)

## Architecture Principles

- **DDD (Domain-Driven Design)**: Separate domain logic from infrastructure
- **Clean Architecture**: Dependencies point inward (domain has no external dependencies)
- **Chain of Responsibility**: All controllers use this pattern for reconciliation steps
- **Idempotent reconciliation**: Controllers safe to run multiple times
- **Owner references**: Enable garbage collection with `SetControllerReference`

## Key Technologies

- **Operator**: Go 1.26, Kubebuilder, controller-runtime v0.23
- **API**: Connect protocol (connectrpc.com/connect v1.19), Buf for codegen
- **Web server**: Echo v5 with h2c (HTTP/2 without TLS), port `:8090`
- **Web UI**: React 19, Vite, Tailwind CSS v4, shadcn/ui, TanStack Query v5, React Router v7
- **External DNS**: sigs.k8s.io/external-dns v0.20
- **Testing**: Ginkgo v2 + Gomega with envtest (Go), Vitest (Web)
- **MCP**: Model Context Protocol (mark3labs/mcp-go), one server named `sreportal` mounted at `/mcp` with alias paths, flag `--enable-mcp`
- **Metrics**: Custom Prometheus metrics (prometheus/client_golang) registered on controller-runtime registry
- **Notifications**: Slack client (`internal/slackclient`)
- **Auth**: Authentication layer (`internal/auth`)
- **Deployment**: Single container (controller + gRPC + web UI + MCP)

## Critical Rules

**Never edit (auto-generated):**
- `config/crd/bases/*.yaml`
- `config/rbac/role.yaml`
- `config/webhook/manifests.yaml`
- `**/zz_generated.*.go`
- `PROJECT`
- `internal/grpc/gen/*` (Buf generated)
- `web/src/gen/*` (Buf generated)

**Never remove scaffold markers:**
```go
// +kubebuilder:scaffold:*
```

**After editing `*_types.go` or markers:**
```bash
make helm
make doc
```

**Always use kubebuilder CLI to create new APIs and webhooks. Never create these files manually.**

```bash
kubebuilder create api --group sreportal --version v1alpha1 --kind <Kind>
kubebuilder create webhook --group sreportal --version v1alpha1 --kind <Kind> \
  --defaulting --programmatic-validation
```

## External Dependencies

- `sigs.k8s.io/external-dns` - DNSEndpoint CRD and source interfaces
- `connectrpc.com/connect` - gRPC-compatible Connect protocol
- `github.com/labstack/echo/v5` - HTTP server with h2c support
- `github.com/mark3labs/mcp-go` - Model Context Protocol server
- `sigs.k8s.io/controller-runtime` - Kubernetes operator framework
- `golang.org/x/net` - HTTP/2 cleartext support

## Workflow

- Conventional commits: `feat:`, `fix:`, `chore:`, `docs:`, `refactor:`, `test:`
- PRs require: constitutional compliance, tests, 80%+ coverage, lint pass, generated code up to date
- After changes: `make helm` -> `make test` -> `make lint` -> `make doc`

## Default Workflow for Feature Development

For any non-trivial feature, follow this 3-phase workflow:

### Phase 1 — Interactive explore + plan
- Use `superpowers:brainstorming` and/or `feature-dev:code-explorer` to map the existing code.
- Use `superpowers:writing-plans` to produce a written plan in `plans/<feature>.md`.
- Validate the plan interactively with the user before any implementation.

### Phase 2 — Proto implementation (main agent)
- The main agent itself implements the proto layer (`proto/sreportal/v1/*.proto`).
- Run `make proto` to regenerate Go (`internal/grpc/gen/`) and TypeScript (`web/src/gen/`) bindings.
- Verify build (`go build ./...`) and types (`npx tsc -b` in `web/`) before delegating.
- Rationale: proto is the contract shared by Go + Web subagents — it must be stable before fan-out.

### Phase 3 — Parallel implementation via subagents
- Spawn one Go subagent (Go layer: domain, controllers, adapters, readstore, tests).
- Spawn one Web subagent (UI extension: `web/src/features/...`).
- Pick the cheapest model that fits each subtask (Haiku / Sonnet / Opus per `~/.claude/CLAUDE.md` Subagents v1.0).
- Run them in parallel (single message, multiple Agent tool calls).
- Main agent owns final synthesis, cross-cutting verification (`make helm`, `make test`, `make lint`, `make doc`), and reporting.
