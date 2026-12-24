---
title: MCP Server
weight: 6
---

SRE Portal includes one built-in [Model Context Protocol](https://modelcontextprotocol.io/) (MCP) server named `sreportal`. AI assistants use it to query DNS, portals, alerts, metrics, releases, network flows, status, images, and scalers.

## Endpoint

The server is mounted on the same port as the web UI (8090 by default) and uses **Streamable HTTP** transport. MCP must be enabled with `--enable-mcp` (disabled by default). `stdio` serves the same server.

Setup URL: `http://<sreportal-host>:8090/mcp`.

The server speaks MCP `2026-07-28` and still accepts legacy `initialize` clients.

These alias paths serve the same server and the same catalog. They exist so existing client configs keep working:

| Alias | Role |
|-------|------|
| `/mcp/dns` | Compatibility URL for the same `sreportal` server |
| `/mcp/alerts` | Compatibility URL for the same `sreportal` server |
| `/mcp/metrics` | Compatibility URL for the same `sreportal` server |
| `/mcp/releases` | Compatibility URL for the same `sreportal` server |
| `/mcp/netpol` | Compatibility URL for the same `sreportal` server |
| `/mcp/status` | Compatibility URL for the same `sreportal` server |
| `/mcp/image` | Compatibility URL for the same `sreportal` server |
| `/mcp/scalers` | Compatibility URL for the same `sreportal` server |

## Available Tools

List tools take `limit` (integer, default 50, max 200) and `cursor` (opaque string from the previous page). Omitting `limit` returns 50 items. Follow `next_cursor` while `has_more` is true. Detail tools stay unpaged: `get_fqdn_details`, `get_service_flows`, and `get_platform_status`.

`list_network_flows` pages edges and returns the nodes those edges touch, so each page is a usable subgraph.

| Tool | Description | Parameters |
|------|-------------|------------|
| `list_portals` | List all available portals | `limit`, `cursor` |
| `search_fqdns` | Search for FQDNs matching criteria | `query`, `source`, `group`, `portal`, `namespace`, `limit`, `cursor` |
| `get_fqdn_details` | Get detailed info about a specific FQDN | `fqdn` (required) |
| `list_alerts` | List Alertmanager resources and their active alerts | `portal`, `namespace`, `search`, `state`, `limit`, `cursor` |
| `list_metrics` | List Prometheus metrics from the operator's metrics registry | `subsystem`, `search`, `limit`, `cursor` |
| `list_releases` | List release entries for a day. Response includes `previous_day` and `next_day` | `day` (optional, YYYY-MM-DD; defaults to the latest day with data), `portal` (defaults to `main`), `limit`, `cursor` |
| `list_network_flows` | List network flows (nodes and directional edges) between services, databases, crons, and external endpoints | `portal`, `namespace`, `search`, `limit`, `cursor` |
| `get_service_flows` | Get incoming and outgoing flows for a specific service | `service` (required), `portal` (optional) |
| `list_components` | List platform components with operational status | `portal`, `group`, `limit`, `cursor` |
| `list_maintenances` | List maintenance windows | `portal`, `phase`, `limit`, `cursor` |
| `list_incidents` | List incidents | `portal`, `phase`, `limit`, `cursor` |
| `get_platform_status` | Aggregated platform health summary with status counts | `portal` (optional) |
| `list_images` | List container images discovered by ImageInventory resources | `portal`, `search`, `registry`, `tag_type`, `limit`, `cursor` |
| `list_upgrades` | List images with a newer semver available on the origin registry | `portal`, `host`, `limit`, `cursor` |
| `list_mutations` | List images whose runtime form differs from the workload template | `portal`, `host`, `change_type`, `limit`, `cursor` |
| `image_summary` | Aggregated counts per registry host for a portal | `portal`, `limit`, `cursor` |
| `summary` | Compatibility name for `image_summary`. Same handler and pagination | `portal`, `limit`, `cursor` |
| `list_scalers` | List KubeCloudScaler `K8s`, `Gcp`, and `Flow` cards for a portal. Returns nothing when `cloudScaler` is disabled | `portal` (defaults to `main`), `search`, `kind`, `failing_only`, `limit`, `cursor` |

## Resources

`resources/list` returns `sreportal://portals`. Templates are discovered through `resources/templates/list`. MIME type is `application/json`. A resource read is a bounded snapshot: collections inside a snapshot return the first 50 entries, plus `truncated: true` and the matching `total` when more exist.

| URI | Description |
|-----|-------------|
| `sreportal://portals` | Portal index. Returns a JSON array of portals. The `list_portals` tool returns a paged object with `items`, `total`, `count`, and `has_more` |
| `sreportal://portal/{portal}/status` | Status snapshot: `global_status`, `status_counts`, components, unresolved incidents, and upcoming or in-progress maintenances |
| `sreportal://portal/{portal}/alerts` | Active alerts for one portal |
| `sreportal://portal/{portal}/images` | Image registry host summary for one portal |
| `sreportal://portal/{portal}/scalers` | Scaler cards for one portal, or the disabled-feature text when `cloudScaler` is off |
| `sreportal://portal/{portal}/fqdn/{fqdn}` | FQDN details for one name on one portal. Missing when that name is absent from the named portal |

## Prompts

Each prompt is user-launched. `portal` is optional and defaults to `main`.

| Prompt | Description |
|--------|-------------|
| `portal_overview` | Status, firing alerts, and failing DNS for one portal |
| `firing_alerts` | Active alerts for one portal |
| `dns_failures` | FQDNs for one portal whose `sync_status` is `not_sync` or `not_available` |
| `image_upgrades` | Images with a newer semver for one portal |
| `failing_scalers` | Scalers with failures for one portal |

## Setup

### Claude Code

```bash
claude mcp add sreportal --transport http http://localhost:8090/mcp
```

### Claude Desktop

Add to your `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "sreportal": {
      "type": "http",
      "url": "http://localhost:8090/mcp"
    }
  }
}
```

### Cursor

Add one MCP server named `sreportal` with type URL and URL `http://localhost:8090/mcp`.

## Example Queries

Once connected, you can ask:

- "List all available portals"
- "Search for FQDNs containing `api`"
- "Get details for `api.example.com`"
- "List active alerts for the main portal"
- "Show me all SRE Portal metrics"
- "List today's releases"
- "Which services call the payment service?"
- "Show the platform status for the main portal"
- "List images with a newer semver"
- "Show failing scalers in the production portal"

## In-App Help

The web UI includes a Help page at `/help` with the same setup instructions, the alias paths, and tables of tools, resources, and prompts.
