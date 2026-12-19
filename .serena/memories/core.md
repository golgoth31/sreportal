# Core

SRE Portal: Kubernetes operator + dashboard. Single process serves controllers, Connect API, React UI, optional MCP.

## Source map
- `cmd/main.go` — manager, web `:8090`, MCP mounts, ReadStore wiring
- `api/v1alpha1` — Portal, Alertmanager, Component, Incident, Maintenance, Release, Flow*, Image*
- `api/v1alpha2` — DNS, DNSRecord hub; v1alpha1 DNS types remain for conversion
- `internal/controller/<feature>/` + `chain/` — reconcilers
- `internal/reconciler/` — generic Chain-of-Responsibility (`Handler`, `Chain`, `ErrShortCircuit`)
- `internal/readstore/<ctx>/` — in-memory CQRS projections
- `internal/domain/<ctx>/` — reader/writer interfaces
- `internal/grpc/` — Connect services; generated `internal/grpc/gen/`
- `internal/mcp/` — MCP servers
- `internal/webhook/` — admission
- `proto/sreportal/v1/` — API contract
- `web/` — React UI; embed source `web/dist/web/browser` via `ui_embed.go`
- `helm/` — chart produced by `make helm` (`hack/helmify`)
- `docs/` — Hugo site; CRD docs `docs/content/docs/api/crds.md`
- `config/` — kustomize, CRDs, samples; operator config file default from `config.DefaultConfigPath`

## Invariants
- Controllers write ReadStores; gRPC/MCP read them. Do not query the K8s API from Connect/MCP handlers for projected data.
- New CRDs/webhooks: `kubebuilder create api|webhook` only. Keep `// +kubebuilder:scaffold:*`.
- Never hand-edit generated files listed in `mem:conventions`.
- `.serena/cache` and `.serena/project.local.yml` stay local; project config and memories under `.serena/` can be tracked.
- Current implementation plans live in `plans/`. Specs live in `docs/superpowers/specs/`. `docs/superpowers/plans/` is gitignored.

## Graph
- Operator layout, CRDs, chains, ReadStores, DNS contract: `mem:backend/core`
- React UI, routing, tests, mocks: `mem:web/core`
- Proto contract and codegen outputs: `mem:proto/core`
- Language/framework pins: `mem:tech_stack`
- Dev/test/lint/run commands: `mem:suggested_commands`
- Code and generation rules: `mem:conventions`
- Done-check commands: `mem:task_completion`
- Serena LSP coverage on this worktree: `mem:serena/core`
