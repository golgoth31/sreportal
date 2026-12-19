# Tech stack

Pins from manifests; docs/content/docs/development.md still says Go 1.25+ and is stale.

## Operator
- Module `github.com/golgoth31/sreportal`, `go 1.27.3`
- Kubebuilder + controller-runtime v0.25.3, k8s.io/* v0.37.4
- Do not bump k8s.io/* to v0.38 or kube-openapi past 2026-07 until controller-runtime v0.26; those pulls structured-merge-diff v7 and break the v0.25 fake client
- Connect: `connectrpc.com/connect/v2`, Buf codegen
- HTTP: Echo v5, h2c, web bind `:8090`
- MCP: mark3labs/mcp-go; enabled with `--enable-mcp`
- Tests: Ginkgo v2 + Gomega + envtest
- Lint: golangci-lint v2.15.0 via `bin/golangci-lint`
- DNS sources: sigs.k8s.io/external-dns; Istio + Gateway API clients

## Web
- React 19, Vite 8, TypeScript 6, Tailwind CSS v4, shadcn/ui, TanStack Query v5, React Router
- Connect-web + Buf TS
- Vitest + happy-dom + MSW; Playwright used by `make screenshots`
- Package manager: npm (`web/package.json`, `web/package-lock.json`)
- Path alias `@` → `web/src`

## Other
- Helm chart in `helm/`; helmify v0.4.19
- Docs: Hugo under `docs/`
- Image default `ghcr.io/golgoth31/sreportal:latest`
