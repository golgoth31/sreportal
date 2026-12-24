import { CheckIcon, CopyIcon, PlugIcon } from "lucide-react";
import { useCallback } from "react";

import { PageRefreshButton } from "@/components/PageRefreshButton";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useCopyToClipboard } from "@/hooks/useCopyToClipboard";

interface McpTool {
  name: string;
  description: string;
  filters: string[];
}

interface McpResource {
  uri: string;
  description: string;
}

interface McpPrompt {
  name: string;
  description: string;
}

const MCP_ALIAS_PATHS = [
  "/mcp/dns",
  "/mcp/alerts",
  "/mcp/metrics",
  "/mcp/releases",
  "/mcp/netpol",
  "/mcp/status",
  "/mcp/image",
  "/mcp/scalers",
] as const;

const MCP_TOOLS: McpTool[] = [
  {
    name: "list_portals",
    description:
      "List all available portals in the SRE Portal. Portals are entry points that group DNS entries together. For remote portals, includes remoteSync when status is available.",
    filters: ["limit", "cursor"],
  },
  {
    name: "search_fqdns",
    description:
      "Search for FQDNs (Fully Qualified Domain Names) in the SRE Portal. Returns a list of DNS entries matching the search criteria, one per name and record type.",
    filters: ["query", "source", "group", "portal", "namespace", "limit", "cursor"],
  },
  {
    name: "get_fqdn_details",
    description:
      "Get detailed information about a specific FQDN. Returns the full DNS record details including targets, record type, and metadata. Unpaged detail tool.",
    filters: ["fqdn"],
  },
  {
    name: "list_alerts",
    description:
      "List Alertmanager resources with their alerts and silences. Returns alerts in every state unless state is set.",
    filters: ["portal", "namespace", "search", "state", "limit", "cursor"],
  },
  {
    name: "list_metrics",
    description:
      "List current values of SRE Portal Prometheus metrics (sreportal_* custom metrics with labels and types).",
    filters: ["subsystem", "search", "limit", "cursor"],
  },
  {
    name: "list_releases",
    description:
      "List release entries for a day with previous/next day hints for navigation. portal defaults to main.",
    filters: ["day", "portal", "limit", "cursor"],
  },
  {
    name: "list_network_flows",
    description:
      "List network flows between services, databases, crons, and external endpoints. Pages edges and returns the nodes those edges touch, so each page is a usable subgraph. total_nodes counts the current page only, and nodes without a matching edge are omitted.",
    filters: ["portal", "namespace", "search", "limit", "cursor"],
  },
  {
    name: "get_service_flows",
    description:
      "Get all incoming and outgoing flows for a specific service. Unpaged detail tool.",
    filters: ["service", "portal"],
  },
  {
    name: "list_components",
    description:
      "List platform components with their operational status from the SRE Portal status page.",
    filters: ["portal", "group", "limit", "cursor"],
  },
  {
    name: "list_maintenances",
    description:
      "List scheduled maintenance windows from the SRE Portal status page.",
    filters: ["portal", "phase", "limit", "cursor"],
  },
  {
    name: "list_incidents",
    description:
      "List declared incidents from the SRE Portal status page.",
    filters: ["portal", "phase", "limit", "cursor"],
  },
  {
    name: "get_platform_status",
    description:
      "Get the overall platform status (aggregated from all components) for a portal. Unpaged detail tool.",
    filters: ["portal"],
  },
  {
    name: "list_images",
    description:
      "List container images discovered by ImageInventory resources. Returns images with their tag type (semver, commit, digest, latest, other), registry, repository, and the workloads using them.",
    filters: ["portal", "search", "registry", "tag_type", "limit", "cursor"],
  },
  {
    name: "list_upgrades",
    description:
      "List images for which a newer semver version is available on the origin registry.",
    filters: ["portal", "host", "limit", "cursor"],
  },
  {
    name: "list_mutations",
    description:
      "List images whose runtime form differs from the workload template, either rewritten by a MutatingWebhook or injected as a sidecar.",
    filters: ["portal", "host", "change_type", "limit", "cursor"],
  },
  {
    name: "image_summary",
    description:
      "Aggregated counts (images, upgrades, mutated, injected) per registry host for a portal.",
    filters: ["portal", "limit", "cursor"],
  },
  {
    name: "summary",
    description:
      "Compatibility name for image_summary. Same handler, filters, and pagination.",
    filters: ["portal", "limit", "cursor"],
  },
  {
    name: "list_scalers",
    description:
      "List kubecloudscaler resources projected for a portal. Returns K8s, Gcp, and Flow cards with current period, ready status, success and failure rows, and Flow steps. portal defaults to main. Returns a disabled-feature message when the portal has cloudScaler off.",
    filters: ["portal", "search", "kind", "failing_only", "limit", "cursor"],
  },
];

const MCP_RESOURCES: McpResource[] = [
  {
    uri: "sreportal://portals",
    description: "Portal index. Returns a JSON array of portals. The list_portals tool returns a paged object with items, total, count, and has_more.",
  },
  {
    uri: "sreportal://portal/{portal}/status",
    description:
      "Status snapshot for one portal: global_status, status_counts, components, unresolved incidents, and upcoming or in-progress maintenances. Each collection is capped at 50, with totals when truncated.",
  },
  {
    uri: "sreportal://portal/{portal}/alerts",
    description: "Active alerts snapshot for one portal, capped at 50 Alertmanager resources.",
  },
  {
    uri: "sreportal://portal/{portal}/images",
    description: "Image registry host summary for one portal, capped at 50 hosts.",
  },
  {
    uri: "sreportal://portal/{portal}/scalers",
    description:
      "Scaler cards for one portal, capped at 50 cards, with last_synced and sync_error, or a message when cloudScaler is off.",
  },
  {
    uri: "sreportal://portal/{portal}/fqdn/{+fqdn}",
    description:
      "FQDN details for one name on one portal. Missing when that name is absent from the named portal.",
  },
];

const MCP_PROMPTS: McpPrompt[] = [
  {
    name: "portal_overview",
    description: "Status, firing alerts, and failing DNS for one portal.",
  },
  {
    name: "firing_alerts",
    description: "Active alerts for one portal.",
  },
  {
    name: "dns_failures",
    description:
      "FQDNs for one portal whose sync_status is notsync or notavailable.",
  },
  {
    name: "image_upgrades",
    description: "Images with a newer semver for one portal.",
  },
  {
    name: "failing_scalers",
    description: "Scalers with failures for one portal.",
  },
];

function CopyableCode({
  id,
  value,
  label,
}: {
  id: string;
  value: string;
  label: string;
}) {
  const { copied, copy } = useCopyToClipboard(value);

  return (
    <div className="relative rounded-md bg-muted border">
      <Button
        variant="ghost"
        size="icon"
        className="absolute right-2 top-2 size-7 z-10"
        onClick={copy}
        aria-label={`Copy ${label}`}
      >
        {copied ? (
          <CheckIcon className="size-4 text-green-600" />
        ) : (
          <CopyIcon className="size-4" />
        )}
      </Button>
      <pre
        id={id}
        className="overflow-x-auto p-4 pr-10 text-xs font-mono leading-relaxed"
      >
        <code>{value}</code>
      </pre>
    </div>
  );
}

function McpToolsTable({ tools }: { tools: McpTool[] }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead className="w-48">Tool</TableHead>
          <TableHead>Description &amp; Filters</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {tools.map((tool) => (
          <TableRow key={tool.name}>
            <TableCell className="align-top">
              <code className="font-mono text-xs font-semibold text-primary">
                {tool.name}
              </code>
            </TableCell>
            <TableCell className="space-y-2">
              <p className="text-muted-foreground text-sm leading-relaxed">
                {tool.description}
              </p>
              {tool.filters.length > 0 && (
                <div className="flex flex-wrap gap-1">
                  {tool.filters.map((f) => (
                    <Badge
                      key={f}
                      variant="outline"
                      className="font-mono text-xs"
                    >
                      {f}
                    </Badge>
                  ))}
                </div>
              )}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function McpResourcesTable({ resources }: { resources: McpResource[] }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead className="w-72">Resource</TableHead>
          <TableHead>Description</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {resources.map((resource) => (
          <TableRow key={resource.uri}>
            <TableCell className="align-top">
              <code className="font-mono text-xs font-semibold text-primary">
                {resource.uri}
              </code>
            </TableCell>
            <TableCell>
              <p className="text-muted-foreground text-sm leading-relaxed">
                {resource.description}
              </p>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function McpPromptsTable({ prompts }: { prompts: McpPrompt[] }) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead className="w-48">Prompt</TableHead>
          <TableHead>Description</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {prompts.map((prompt) => (
          <TableRow key={prompt.name}>
            <TableCell className="align-top">
              <code className="font-mono text-xs font-semibold text-primary">
                {prompt.name}
              </code>
            </TableCell>
            <TableCell>
              <p className="text-muted-foreground text-sm leading-relaxed">
                {prompt.description}
              </p>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function sectionUrl(baseUrl: string, path: string): string {
  return `${baseUrl}${path}`;
}

export function McpPage() {
  const handleRefresh = useCallback(() => {
    window.location.reload();
  }, []);

  const baseUrl = window.location.origin;
  const mcpUrl = sectionUrl(baseUrl, "/mcp");

  const claudeDesktopConfig = JSON.stringify(
    {
      mcpServers: {
        sreportal: {
          type: "http",
          url: mcpUrl,
        },
      },
    },
    null,
    2,
  );

  const claudeCodeCommand = `claude mcp add sreportal --transport http ${mcpUrl}`;

  const cursorConfig = JSON.stringify(
    {
      mcpServers: {
        sreportal: {
          type: "http",
          url: mcpUrl,
        },
      },
    },
    null,
    2,
  );

  return (
    <div className="max-w-3xl mx-auto py-8 px-4 space-y-8">
      {/* Header */}
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div className="flex items-center gap-3 min-w-0">
          <PlugIcon className="size-6 text-primary shrink-0" />
          <div>
            <h1 className="text-2xl font-bold tracking-tight">
              MCP Server Integration
            </h1>
            <p className="text-muted-foreground text-sm mt-1">
              Connect AI assistants directly to your SRE Portal via the Model
              Context Protocol (Streamable HTTP). Requires the operator to be
              started with <code className="font-mono text-xs">--enable-mcp</code>
              . The server speaks MCP 2026-07-28 and still accepts legacy
              initialize clients.
            </p>
          </div>
        </div>
        <PageRefreshButton
          className="shrink-0"
          onRefresh={handleRefresh}
          label="Reload page"
        />
      </div>

      <Separator />

      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Setup URL</h2>
        <p className="text-muted-foreground text-sm">
          Connect to one server named{" "}
          <code className="font-mono text-xs bg-muted border rounded px-1 py-0.5">
            sreportal
          </code>
          :
        </p>
        <CopyableCode id="mcp-setup-url" value={mcpUrl} label="MCP setup URL" />
      </section>

      <section className="space-y-4">
        <div>
          <h2 className="text-lg font-semibold">Tools</h2>
          <p className="text-muted-foreground text-xs mt-1">
            List tools take limit (default 50, max 200) and cursor. Detail tools
            stay unpaged: get_fqdn_details, get_service_flows, and
            get_platform_status. list_network_flows pages edges and returns the
            nodes those edges touch.
          </p>
        </div>
        <McpToolsTable tools={MCP_TOOLS} />
      </section>

      <section className="space-y-4">
        <div>
          <h2 className="text-lg font-semibold">Resources</h2>
          <p className="text-muted-foreground text-xs mt-1">
            resources/list returns sreportal://portals. Templates are discovered
            through resources/templates/list. Portal snapshots cap each collection at 50 entries; the portal
            index is not capped.
          </p>
        </div>
        <McpResourcesTable resources={MCP_RESOURCES} />
      </section>

      <section className="space-y-4">
        <div>
          <h2 className="text-lg font-semibold">Prompts</h2>
          <p className="text-muted-foreground text-xs mt-1">
            Each prompt is user-launched. Optional portal defaults to main.
          </p>
        </div>
        <McpPromptsTable prompts={MCP_PROMPTS} />
      </section>

      <Separator />

      {/* Claude Desktop */}
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Claude Desktop</h2>
        <p className="text-muted-foreground text-sm">
          Add the following to your{" "}
          <code className="font-mono text-xs bg-muted border rounded px-1 py-0.5">
            claude_desktop_config.json
          </code>
          :
        </p>
        <CopyableCode
          id="claude-desktop-config"
          value={claudeDesktopConfig}
          label="Claude Desktop config"
        />
      </section>

      {/* Claude Code */}
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Claude Code</h2>
        <p className="text-muted-foreground text-sm">
          Run this command to register the sreportal MCP server:
        </p>
        <CopyableCode
          id="claude-code-command"
          value={claudeCodeCommand}
          label="Claude Code command"
        />
      </section>

      {/* Cursor */}
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Cursor</h2>
        <p className="text-muted-foreground text-sm">
          In Cursor settings, add one MCP server named{" "}
          <code className="font-mono text-xs bg-muted border rounded px-1 py-0.5">
            sreportal
          </code>{" "}
          with type{" "}
          <code className="font-mono text-xs bg-muted border rounded px-1 py-0.5">
            http
          </code>
          :
        </p>
        <CopyableCode
          id="cursor-config"
          value={cursorConfig}
          label="Cursor MCP config"
        />
      </section>

      <Separator />

      {/* Alias paths */}
      <section className="space-y-2">
        <p className="text-muted-foreground text-xs">
          Compatibility URLs that serve the same server:
        </p>
        {MCP_ALIAS_PATHS.map((path) => (
          <p key={path} className="text-muted-foreground text-xs">
            <code className="font-mono text-xs bg-muted border rounded px-1 py-0.5">
              {sectionUrl(baseUrl, path)}
            </code>
          </p>
        ))}
      </section>
    </div>
  );
}
