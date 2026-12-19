# Web core

## Layout
- App entry `web/src/main.tsx`; router `web/src/router.tsx`
- Index `/` redirects to `/main/links`
- Portal-scoped routes: `/:portalName/{links,dashboard,alerts,releases,netpol,status,images}` plus MCP page
- Features under `web/src/features/<name>/` with domain / hooks / infrastructure / ui
- Generated Connect clients: `web/src/gen/sreportal/v1/` — do not edit

## Build / embed
- Vite `outDir`: `dist/web/browser` (relative to `web/`)
- Go embed path: `web/dist/web/browser` (`ui_embed.go`)
- Operator `--dev-mode` serves `--web-root` (default `web/dist/web/browser`) instead of embed

## Tests
- `npm test` in `web/`: Vitest via `node --no-experimental-webstorage ./node_modules/vitest/vitest.mjs run`
- Environment happy-dom; setup `web/src/test/setup.ts` stubs ResizeObserver and layout sizes for Recharts
- Unit MSW: `web/src/test/msw/`
- Browser mock mode: `VITE_MOCK=1`; StatusService is unimplemented in `web/src/dev/mockHandlers.ts`

## Related
- Commands: `mem:suggested_commands`
- Proto clients: `mem:proto/core`
