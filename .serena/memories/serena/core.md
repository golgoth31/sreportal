# Serena on this worktree

- Project name: `sreportal`
- Language servers: Go (`gopls`) and TypeScript
- Project config: `.serena/project.yml`; memories in `.serena/memories/`
- `.serena/.gitignore` ignores `/cache` and `/project.local.yml`
- Onboarding memories live under `.serena/memories/`
- `web` is an additional LSP workspace folder so tsserver can use `web/node_modules`
- Generated code is ignored: `internal/grpc/gen/**`, `web/src/gen/**`, `**/zz_generated*.go`, CRD/RBAC/webhook manifests
- `activation_command` runs `npm ci --prefix web` when `web/node_modules/.bin/tsc` is missing
- Global `trusted_project_path_patterns` must include this worktree; otherwise Serena pins tsserver to its bundled TypeScript 5.9.3 and skips `ls_specific_settings`
