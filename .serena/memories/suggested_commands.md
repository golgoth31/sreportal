# Suggested commands

Run from repo root unless noted. Darwin: `make` recipes use bash; `ln -sf`/`realpath` in tool install.

## Generate
- `make manifests` — CRDs, RBAC, webhooks
- `make generate` — DeepCopy
- `make proto` — Buf Go + TS
- `make proto-lint`
- `make helm` — regenerate `helm/` after API/marker changes
- `make doc` — CRD markdown + screenshots; needs Playwright Chromium

## Build / run
- `make build` — `bin/manager`
- `make build-web` — `cd web && npm install && npm run build` → `web/dist/web/browser`
- `make build-all`
- `make run` — local controller, `--dev-mode --enable-mcp`, config `./config/samples/test_config.yaml`; requires `SREPORTAL_CONTROLLER_SA` when webhooks enabled
- `cd web && npm run dev` — Vite; CORS auto-adds `http://localhost:5173` in operator `--dev-mode`

## Test / lint
- `make test` — envtest Go tests; excludes `/e2e` and `/web/`. Needs built UI at `web/dist/web/browser` → run `make build-web` first
- `make test-web` — Vitest
- `cd web && npm test`
- `make lint` — golangci-lint
- `cd web && npm run lint` — ESLint
- `cd web && npx tsc -b`
- `go test ./path -run TestName -v` or Ginkgo focus as needed
- `make test-e2e` — Kind cluster `sreportal-test-e2e`

## Git
- Conventional Commits (`feat:`, `fix:`, `chore:`, `docs:`, `refactor:`, `test:`)
- Do not commit `.serena/cache` or `.serena/project.local.yml`
