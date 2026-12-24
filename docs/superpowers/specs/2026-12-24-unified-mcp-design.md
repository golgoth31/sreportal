# Unified SRE Portal MCP server

- **Date**: 2026-12-24
- **Status**: Design — approved 2026-12-24
- **Scope**: one MCP server for SRE Portal, legacy path aliases, protocol `2026-07-28` with legacy clients, tool annotations, list-tool pagination, resources, prompts, docs and help page
- **Out of scope**: MCP authentication, write tools, resource subscriptions, a newer unpublished protocol draft

## 1. Intent

An operator connects an AI assistant to SRE Portal once and can ask about DNS, portals, alerts, metrics, releases, network flows, status, images, and scalers. Today that requires up to eight MCP server entries, one per controller domain. The documented entry becomes a single URL. Existing client configs that already point at a domain path keep working.

The same server also pages large list results, exposes portal snapshots as resources, and offers prompts the operator can launch for the recurring checks.

## 2. Goals

- One MCP server exposes every current read tool.
- Streamable HTTP is mounted at `/mcp`. These paths serve the same handler and the same tool catalog: `/mcp/dns`, `/mcp/alerts`, `/mcp/metrics`, `/mcp/releases`, `/mcp/netpol`, `/mcp/status`, `/mcp/image`, `/mcp/scalers`.
- `stdio` serves that same server. Today `stdio` serves only the DNS tools.
- The server speaks MCP `2026-07-28` and still accepts legacy `initialize` clients (`2025-11-25` and earlier). `mcp-go` stays at the current `v1.10.0`, which already implements both eras. The transport keeps its default of advertising every version the SDK supports.
- Every tool sets `readOnlyHint: true`, `destructiveHint: false`, `idempotentHint: true`, and `openWorldHint: false`.
- The server publishes short instructions that tell the model how the tools, resources, and prompts fit together, without repeating each tool description.
- `tools/list` returns tools in the stable order the SDK already uses: sorted by tool name.
- List tools accept `limit` and `cursor` and return a bounded page.
- The server declares resources and prompts, and serves the catalog in sections 10 and 11.
- The help page, README, and Hugo docs describe one server, list every tool, resource, and prompt, and mention the alias paths.
- `--enable-mcp` stays the on/off switch. Default remains off.

## 3. Non-goals

- Removing the alias paths.
- Serving only `2026-07-28` and rejecting `initialize`.
- Adding write tools.
- Authenticating MCP. Reads, the web UI, and MCP stay on the current auth behavior.
- Hiding a tool from `tools/list` because one portal has that feature disabled. Feature checks stay inside the tool call, as `list_scalers` already does for `cloudScaler`.
- Resource subscriptions and `listChanged` notifications. Portal data changes often; a client re-reads the resource or calls the matching tool.
- Enumerating every FQDN, alert, image, or scaler as its own entry in `resources/list`.
- Changing filters or default portal behavior, other than the list-page envelope in section 9.

## 4. Anti-goals

- A client that still uses an alias URL loses the tool it already calls.
- A modern client cannot complete `server/discover` or a `tools/list` on `2026-07-28`.
- A legacy client that sends `initialize` can no longer list or call tools.
- The help page still asks the operator to add one MCP server per domain.
- A list tool returns an unbounded dump when the caller omits `limit`.
- `resources/list` grows with every discovered FQDN.

## 5. Constraints

- Handlers keep reading ReadStores. They do not query the Kubernetes API for projected data.
- Current tool names stay callable. No current name collides across the eight servers. Renaming them would break clients that already call `list_alerts` and the other existing names through an alias URL.
- `summary` is the one name that is too generic once every domain shares a catalog. Its callable name becomes `image_summary`. The previous name `summary` stays registered as a second tool with the same handler, so an existing image client keeps working. The help page and docs list `image_summary` and mention `summary` as the compatibility name.
- `list_scalers` keeps its portal `cloudScaler` gate and its `portal` default of `main`.
- Generated files listed in the repository conventions stay untouched.
- MCP remains disabled unless `--enable-mcp` is set.
- Resource URIs use the `sreportal` scheme. A missing resource follows the SDK error for the request era: `-32602` on `2026-07-28`, and `-32002` on legacy revisions.

## 6. Approaches

1. **Unified server, aliases serve the full catalog, dual-era protocol.** `/mcp` and every current domain path expose the same tools. `stdio` serves the same server. `2026-07-28` and legacy `initialize` both work. This is the chosen approach: one URL to paste, old configs keep working, and current clients can use the latest stable protocol.
2. **`/mcp` unified, aliases frozen on the old subset.** Old URLs keep their original tools only. Existing configs see no new tools, and eight catalogs remain.
3. **`2026-07-28` only.** The `initialize` handshake is refused. Clients that have not migrated stop connecting.

Approach 1 was chosen. Approach 2 leaves the operator configuring domain-specific servers. Approach 3 drops clients that still negotiate through `initialize`.

Pagination, resources, and prompts were added after that choice. The chosen shape for those three is in sections 9 to 11: bounded list pages, resource templates rather than one resource per object, and a small set of operator prompts.

## 7. Server shape

`internal/mcp` constructs one `server.MCPServer`:

- name `sreportal`
- version from `internal/version.Version`
- tool capabilities enabled
- resource capabilities enabled, with subscribe and listChanged off
- prompt capabilities enabled, with listChanged off
- instructions set with `server.WithInstructions`
- protocol list pagination enabled with `server.WithPaginationLimit` for `resources/list`, `resources/templates/list`, `prompts/list`, and `tools/list`. The page size is a builder choice. The tool catalog itself fits on one page.

Domain registration stays in the existing files (`server.go`, `alerts_server.go`, `metrics_server.go`, `releases_server.go`, `netpol_server.go`, `status_server.go`, `image_server.go`, `scaler_server.go`). Each file registers its tools onto the shared server. Resources and prompts are registered on that same server. The per-domain `New*Server` constructors, duplicated session hooks, and per-domain `Handler` methods go away. Tests that today construct `NewDNSServer` and call a handler directly keep calling the same handler functions.

`cmd/main.go` builds that one server when `--enable-mcp` is set, mounts one Streamable HTTP handler on `/mcp` and on each alias path, and uses the same server for `stdio`.

Streamable HTTP stays `server.NewStreamableHTTPServer` with the SDK defaults. Those defaults already advertise `2026-07-28` together with the earlier revisions. The deployment does not call `WithStreamableHTTPProtocolVersions` to drop legacy versions.

## 8. Protocol behavior

On `2026-07-28`:

- `server/discover` reports the supported versions, capabilities, identity, and instructions.
- Requests carry protocol version and client capabilities in `_meta`.
- The transport does not mint or require `Mcp-Session-Id`.
- `tools/list`, `resources/list`, `resources/templates/list`, and `prompts/list` are cacheable through the SDK (`ttlMs`, `cacheScope`). `tools/list` returns tools sorted by name.
- Protocol list methods use an opaque `cursor` and omit `nextCursor` on the last page. An invalid protocol cursor returns `-32602`.

On legacy revisions, `initialize` still works, including `Mcp-Session-Id` as the SDK implements it.

Session hooks that increment `sreportal_mcp_sessions_active` are not a reliable signal for modern clients, because those clients have no protocol session. The gauge stays for legacy sessions and is documented as legacy-only. Tool-call counters and durations stay, labeled by tool name. The `server` label becomes `sreportal` for every tool. Dashboards and `docs/content/docs/observability.md` follow that label change.

Initialize logging moves off the per-domain `AddAfterInitialize` hooks. A single hook may log client name, client version, and protocol version when a legacy client initializes. Modern requests are identified from request metadata when the SDK exposes it; otherwise the existing tool-call metrics are enough.

## 9. Tools and list pagination

Callable names. `tools/list` returns them sorted by name, not in this grouping:

1. `list_portals`
2. `search_fqdns`
3. `get_fqdn_details`
4. `list_alerts`
5. `list_metrics`
6. `list_releases`
7. `list_network_flows`
8. `get_service_flows`
9. `list_components`
10. `list_maintenances`
11. `list_incidents`
12. `get_platform_status`
13. `list_images`
14. `list_upgrades`
15. `list_mutations`
16. `image_summary` (compatibility alias: `summary`)
17. `list_scalers`

Each tool keeps its current description text, filters, required flags, and read behavior. Each tool also gets a short title and the four annotations in section 2.

Detail tools stay unpaged: `get_fqdn_details`, `get_service_flows`, and `get_platform_status`.

Every other tool in the list above is a list tool. Each list tool gains:

- `limit`: integer, default 50, maximum 200. A value below 1 or above 200 is a tool error.
- `cursor`: opaque string returned by the previous page. Omitted or empty means the first page.

Omitting `limit` returns 50 items, not the full list. A client that needs more follows `next_cursor`. This changes callers that omitted every bound and expected the complete dump.

A non-empty list result is a JSON object:

- `items`: the page. For tools whose current payload is a bare array, `items` is that array’s page. For `list_releases`, `items` is the page of release entries, and `day`, `previous_day`, and `next_day` stay beside the pagination fields. For `list_scalers`, `items` is the page of scaler cards, and `portal`, `last_synced`, and `sync_error` stay beside the pagination fields. For `image_summary` and `summary`, `items` is the page of registry-host rows.
- `total`: matching items before paging
- `count`: items in this page
- `has_more`: true when another page exists
- `next_cursor`: present only when `has_more` is true

`list_network_flows` keeps `nodes` and `edges` instead of `items`. The page is a page of edges, sorted by the handler’s current edge order. `edges` is that page. `nodes` contains every node touched by an edge on the page, so the page is a usable subgraph. `total` is the matching edge count. `total_edges` stays equal to `total`. `total_nodes` is the number of nodes returned on this page. `count`, `has_more`, and `next_cursor` follow the edge page. A node with no edge is absent from a paged flow list; `get_service_flows` remains the way to inspect one service.

An empty match keeps today’s empty text, for example `No FQDNs found matching the search criteria.`

The cursor encodes the offset and a fingerprint of the tool name plus the resolved filter values. Resolved means the defaults the handler already applies: an omitted `portal` on `list_releases` or `list_scalers` is `main`, and an omitted `day` on `list_releases` is the day the handler selects. A first page with `portal` omitted and a later page with `portal=main` therefore share a cursor. A cursor from another tool, or from the same tool with different resolved filters, is a tool error. The cursor is not an authorization token.

Page membership uses a stable sort already used by the handler, or name order when the handler has none. `list_alerts` pages Alertmanager resources after the current alert filters. `list_metrics` pages metric families. `list_releases` pages the entries of the selected day.

Server instructions, in substance:

- Call `list_portals` when the portal name is unknown. Several tools treat an empty portal as every portal; `list_releases` and `list_scalers` default to `main`.
- Prefer the filtered list tool for the domain in question, then the detail tool (`get_fqdn_details`, `get_service_flows`, `get_platform_status`) when one object needs a closer look.
- List tools return at most 50 items unless `limit` is set, and at most 200. Follow `next_cursor` while `has_more` is true.
- Read `sreportal://portal/{portal}/status` when a portal snapshot is enough; use tools when the question needs a filter.
- `list_scalers` returns no rows when `cloudScaler` is disabled on that portal.
- All tools are read-only.

The exact instruction string can be tightened by the builder as long as it stays short, factual, and free of repeated tool descriptions.

## 10. Resources

The server registers one direct resource and these templates. MIME type is `application/json`. Reads use the same ReadStores as the tools. A resource read is a bounded snapshot, not an unbounded dump. When a collection inside a snapshot has more than 50 entries, the resource returns the first 50 in the same stable order as the matching list tool, plus `truncated: true` and the matching `total`. The client then uses the paged list tool for the rest.

Direct resource:

- `sreportal://portals` — the same JSON array `list_portals` returns today.

Templates:

- `sreportal://portal/{portal}/status` — one object with `global_status` and `status_counts` as `get_platform_status` computes them for that portal, plus `components`, `incidents`, and `maintenances` arrays using the same element JSON as `list_components`, `list_incidents`, and `list_maintenances`. Incidents are those that are not resolved. Maintenances are those whose phase is `upcoming` or `in_progress`. Each of those three arrays is capped at 50.
- `sreportal://portal/{portal}/alerts` — active alerts for that portal, using the same element JSON as `list_alerts` with `state=active`, capped at 50 Alertmanager resources.
- `sreportal://portal/{portal}/fqdn/{+fqdn}` — the same JSON `get_fqdn_details` returns today, only when that FQDN is present on the portal named in the URI. The `portal` field in the body is the URI portal. If the name exists only on another portal, the read fails as a missing resource. If several record types share the name on that portal, the body is the first match `get_fqdn_details` would return for that name.
- `sreportal://portal/{portal}/images` — the same host rows `image_summary` returns today for that portal, capped at 50 hosts.
- `sreportal://portal/{portal}/scalers` — scaler cards for that portal, using the same element JSON as `list_scalers`, capped at 50 cards, with `portal`, `last_synced`, and `sync_error` beside them, or the same disabled-feature text `list_scalers` returns when `cloudScaler` is off.

`{portal}` and `{+fqdn}` are path segments, percent-decoded before lookup. The handler rejects an empty segment, a slash inside a segment, and an unknown portal or FQDN as a missing resource. `resources/list` returns only `sreportal://portals`. Templates are discovered through `resources/templates/list`.

## 11. Prompts

Each prompt is user-launched. `portal` is optional and defaults to `main`. The prompt text tells the model which tools to call and which resources to read. The prompt handler does not call those tools itself.

- `portal_overview` — status, firing alerts, and failing DNS for one portal
- `firing_alerts` — active alerts for one portal
- `dns_failures` — FQDNs for one portal whose `sync_status` is `notsync` or `notavailable`
- `image_upgrades` — images with a newer semver for one portal
- `failing_scalers` — scalers with failures for one portal

A missing portal name is accepted and becomes `main`. An unknown argument is rejected. Prompt names stay stable; the help page lists them.

## 12. User-facing surfaces

The help page at `/help` shows one MCP URL, `…/mcp`, one setup snippet per client, and tables of every tool, resource template, and prompt. Alias paths are listed as compatibility URLs that serve the same server. The page currently omits network-flow, status, and part of the image tools; the unified tables include them. List tools document `limit` and `cursor`.

README, `docs/content/docs/mcp.md`, architecture, web UI, status page, network-flow, and observability docs stop describing eight servers as the setup path. They describe the single server, the alias paths, dual-era protocol support, the `image_summary` name, pagination, resources, and prompts.

`.mcp.json.template` keeps a single `sreportal` HTTP entry pointing at `http://localhost:8090/mcp`.

## 13. Tests

Go tests in `internal/mcp` cover:

- `tools/list` on the unified server returns the names in section 9, including both `image_summary` and `summary`, sorted by name.
- Each current tool handler still applies the same filters and feature gates.
- A list call with no `limit` returns at most 50 items and sets `has_more` when more match.
- A second call with `next_cursor` returns the following page, and the two pages do not overlap.
- A cursor reused with different filters is an error.
- `limit` above 200 is an error.
- `list_scalers` still reports a disabled `cloudScaler` portal.
- Every tool definition carries the read-only annotations.
- `resources/list` returns `sreportal://portals`, and each template in section 10 reads the matching portal data.
- An unknown resource URI returns an error. A FQDN that exists only on another portal is a missing resource for `sreportal://portal/{portal}/fqdn/{+fqdn}`.
- `prompts/list` returns the five prompts, and `prompts/get` for `firing_alerts` mentions the portal and the alerts tool.
- A legacy `initialize` followed by `tools/list` succeeds.
- A `2026-07-28` `server/discover` and `tools/list` succeed on the Streamable HTTP handler.
- The same Streamable HTTP handler is what `/mcp` and an alias path would serve: one catalog, not a domain subset.

Existing tests that assert an unpaged full dump are updated to the page envelope.

Web tests are not required for the help page unless a test already covers `McpPage`. If one exists, it follows the single-server copy.

Verification: `make build-web`, `make test`, `make lint`, and the web unit tests if `McpPage` changes. `make doc` is not required unless CRD docs change; Hugo source under `docs/content` is edited directly.

## 14. Left to the builder

- File split inside `internal/mcp`, as long as domain handlers stay readable and the shared server is constructed in one place.
- The final wording of titles, annotations usage, server instructions, resource descriptions, and prompt text, within sections 9 to 11.
- The SDK page size used by `WithPaginationLimit`.
- The cursor encoding, as long as it is opaque and bound to the tool and filters.
- Whether legacy session metrics stay wired through SDK hooks or are dropped if modern traffic makes the gauge misleading. If dropped, observability docs say so.
- Exact help-page layout, as long as setup is one URL and every tool, resource, and prompt is listed.

## 15. Calls made in this design

- Existing tool names stay, because alias URLs are kept so current clients keep working. Only `summary` gains the clearer name `image_summary`, and `summary` remains callable.
- Protocol support is dual-era. `2026-07-28` is the latest stable revision; the unpublished draft is not a target. `mcp-go` `v1.10.0` is already the current library release.
- Feature-disabled portals are handled inside the tool call. `tools/list` stays the same for every client.
- Omitting `limit` returns 50 items. The previous unbounded dump is the behavior this pagination replaces.
- Resources are one portal index plus templates. Individual objects are not all listed in `resources/list`.
- Resource subscriptions stay off.
- Auth stays out of this change.
- Resource bodies reuse the current tool element JSON, capped at 50 entries per collection. Status is the one new assembly, specified in section 10.
- A FQDN resource is missing when that name is absent from the portal in the URI.
- `list_network_flows` pages edges and returns the nodes those edges touch, so a page stays a usable subgraph.
- `tools/list` keeps the SDK name order.
- A missing resource uses the SDK error code for the request era.
- Cursor fingerprints use resolved defaults, so an omitted `portal` matches `main`.
