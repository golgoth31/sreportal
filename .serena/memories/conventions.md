# Conventions

## Architecture
- DDD + Clean Architecture: domain packages have no infra imports
- Controllers: Chain-of-Responsibility in `internal/controller/<feature>/chain/`; shared types in `internal/reconciler/`
- Reconciliation must be idempotent; owned objects use `SetControllerReference`
- Feature flags: optional `*bool` on `PortalFeatures` + nil-safe `Is*Enabled`; same flag in domain, proto, `internal/grpc/feature_gate.go`, portal view, sidebar, `CleanupDisabledFeaturesHandler`

## Generated — never edit
- `config/crd/bases/*.yaml`
- `config/rbac/role.yaml`
- `config/webhook/manifests.yaml`
- `**/zz_generated.*.go`
- `PROJECT`
- `internal/grpc/gen/*`
- `web/src/gen/*`
- `web/src/features/emoji/ui/shortcode-map.json` (build-time)

## Go
- Tests: Ginkgo BDD (`Describe`/`Context`/`It`) + Gomega; envtest suites in `suite_test.go`
- golangci-lint v2: `.golangci.yml`; `lll` excluded on `api/*`
- Webhooks off only with `ENABLE_WEBHOOKS=false`

## Web
- Feature folders: `web/src/features/<feature>/{domain,hooks,infrastructure,ui}`
- Pages in `web/src/pages/`; routes in `web/src/router.tsx` under `/:portalName/...`
- Tests: `src/**/*.test.{ts,tsx}`; setup `web/src/test/setup.ts`
- Browser MSW only when `VITE_MOCK=1`

## API workflow
- Proto is the Go+Web contract; change `proto/sreportal/v1/*.proto` then `make proto` before fan-out
- After `*_types.go` or kubebuilder markers: `make helm` then `make doc`
