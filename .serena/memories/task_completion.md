# Task completion

After code changes, from repo root:

1. If API types or kubebuilder markers changed: `make helm` then `make doc`
2. If proto changed: `make proto`, then `go build ./...`, then `cd web && npx tsc -b`
3. `make build-web` if UI sources changed or before Go tests that embed/serve the UI
4. `make test`
5. `make lint`
6. If web changed: `cd web && npm test` and `cd web && npm run lint`

Default full sequence used by this repo: `make helm` → `make test` → `make lint` → `make doc`.

`make test` runs `manifests generate fmt vet setup-envtest` then envtest `go test`.
`make lint` uses `bin/golangci-lint` v2.15.0.
