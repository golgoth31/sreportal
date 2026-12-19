# Proto core

- Definitions: `proto/sreportal/v1/*.proto`
- Codegen: `make proto` (`cd proto && buf generate`)
- Lint: `make proto-lint`
- Hubble vendored protos: `make proto-hubble`
- Outputs (never edit): Go `internal/grpc/gen/`, TS `web/src/gen/`
- Services include DNS, Portal, Alertmanager, Status, Release, Image, Metrics, Netpol, Emoji, Version
- After proto changes: `make proto`, `go build ./...`, `cd web && npx tsc -b`
