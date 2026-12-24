export interface OriginRef {
  readonly kind: string;
  readonly namespace: string;
  readonly name: string;
}

export type SyncStatus = "sync" | "notavailable" | "notsync" | "";

export type BookmarkScheme = "http" | "https";

export interface Bookmark {
  readonly scheme: BookmarkScheme;
  readonly port: number;
  readonly path: string;
  readonly icon: string;
  readonly url: string;
}

export interface Fqdn {
  readonly name: string;
  readonly source: string;
  readonly groups: readonly string[];
  readonly description: string;
  readonly recordType: string;
  readonly targets: readonly string[];
  readonly dnsResourceName: string;
  readonly dnsResourceNamespace: string;
  readonly originRef?: OriginRef;
  readonly syncStatus: SyncStatus;
  readonly portals: readonly string[];
  readonly bookmark?: Bookmark;
}

/** Returns true only when DNS resolution is confirmed in sync. */
export function isSynced(syncStatus: SyncStatus): boolean {
  return syncStatus === "sync";
}

/** Returns true when a sync status is available to display. */
export function hasSyncStatus(syncStatus: SyncStatus): boolean {
  return syncStatus !== "";
}

export interface FqdnGroup {
  readonly name: string;
  readonly source: string;
  readonly fqdns: readonly Fqdn[];
}

/** Extract unique group names from a list of FQDNs, sorted alphabetically. */
export function extractGroupNames(fqdns: readonly Fqdn[]): string[] {
  return [...new Set(fqdns.flatMap((f) => [...f.groups]))].sort();
}

/** Filter FQDNs by search term and/or group name. */
export function filterFqdns(
  fqdns: readonly Fqdn[],
  searchTerm: string,
  groupFilter: string
): Fqdn[] {
  const lowerSearch = searchTerm.toLowerCase();
  return fqdns.filter((f) => {
    const matchesSearch =
      !lowerSearch ||
      f.name.toLowerCase().includes(lowerSearch) ||
      f.description.toLowerCase().includes(lowerSearch);

    const matchesGroup = !groupFilter || f.groups.includes(groupFilter);

    return matchesSearch && matchesGroup;
  });
}

/**
 * Group filtered FQDNs by group name.
 * Each FQDN may belong to multiple groups.
 * When a group filter is active, only the matching group is included.
 */
export function groupFqdnsByGroup(
  fqdns: readonly Fqdn[],
  groupFilter: string
): FqdnGroup[] {
  const groupMap = new Map<string, { source: string; fqdns: Fqdn[] }>();

  for (const f of fqdns) {
    const targetGroups = groupFilter
      ? f.groups.filter((g) => g === groupFilter)
      : f.groups;

    for (const groupName of targetGroups) {
      if (!groupMap.has(groupName)) {
        groupMap.set(groupName, { source: f.source, fqdns: [] });
      }
      groupMap.get(groupName)!.fqdns.push(f);
    }
  }

  return Array.from(groupMap.entries())
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([name, { source, fqdns: groupFqdns }]) => ({
      name,
      source,
      fqdns: [...groupFqdns].sort((a, b) => a.name.localeCompare(b.name)),
    }));
}

const SELFHST_ICON_CDN = "https://cdn.jsdelivr.net/gh/selfhst/icons@main";

/** Unique bookmarked FQDNs, sorted alphabetically by name. */
export function selectBookmarks(fqdns: readonly Fqdn[]): Fqdn[] {
  const seen = new Set<string>();
  const bookmarks: Fqdn[] = [];
  const withBookmark = fqdns.filter((f) => f.bookmark);
  for (const fqdn of withBookmark.sort((a, b) => a.name.localeCompare(b.name))) {
    if (seen.has(fqdn.name)) {
      continue;
    }
    seen.add(fqdn.name);
    bookmarks.push(fqdn);
  }
  return bookmarks;
}

/** True when url parses as an absolute http: or https: URL. */
export function isHttpUrl(url: string): boolean {
  try {
    const { protocol } = new URL(url);
    return protocol === "http:" || protocol === "https:";
  } catch {
    return false;
  }
}

/**
 * Bookmark URL when declared and http(s), otherwise the default HTTPS FQDN
 * link. The server already sanitizes bookmarks; this guard is defence in
 * depth so a non-http(s) URL (e.g. javascript:) never reaches an href.
 */
export function fqdnHref(fqdn: Fqdn): string {
  const url = fqdn.bookmark?.url;
  return url && isHttpUrl(url) ? url : `https://${fqdn.name}`;
}

/** Card title: description when set, otherwise the first DNS label. */
export function bookmarkTitle(fqdn: Fqdn): string {
  if (fqdn.description) {
    return fqdn.description;
  }
  return fqdn.name.split(".")[0] ?? fqdn.name;
}

/** selfh.st icon URL for a slug. `light` selects the pale ink variant. */
export function bookmarkIconUrl(
  icon: string,
  format: "svg" | "png",
  ink?: "light",
): string {
  const slug = ink === "light" ? `${icon}-light` : icon;
  return `${SELFHST_ICON_CDN}/${format}/${slug}.${format}`;
}

const DARK_INK_LUMINANCE = 0.15;

function channelLuminance(value: number): number {
  const c = value / 255;
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
}

function relativeLuminance(r: number, g: number, b: number): number {
  return (
    0.2126 * channelLuminance(r) +
    0.7152 * channelLuminance(g) +
    0.0722 * channelLuminance(b)
  );
}

function parseHexRgb(color: string): [number, number, number] | null {
  const hex = color.slice(1);
  if (hex.length === 3 || hex.length === 4) {
    const r = hex.charAt(0);
    const g = hex.charAt(1);
    const b = hex.charAt(2);
    return [
      Number.parseInt(r + r, 16),
      Number.parseInt(g + g, 16),
      Number.parseInt(b + b, 16),
    ];
  }
  if (hex.length === 6 || hex.length === 8) {
    return [
      Number.parseInt(hex.slice(0, 2), 16),
      Number.parseInt(hex.slice(2, 4), 16),
      Number.parseInt(hex.slice(4, 6), 16),
    ];
  }
  return null;
}

/** Relative luminance of a paint, or null when the paint should be ignored. */
function paintLuminance(paint: string): number | null {
  const value = paint.trim().toLowerCase();
  if (value === "none" || value === "transparent") {
    return null;
  }
  if (value.startsWith("url(") || value === "white") {
    return 1;
  }
  if (value === "black") {
    return 0;
  }
  if (value.startsWith("#")) {
    const rgb = parseHexRgb(value);
    return rgb ? relativeLuminance(...rgb) : 1;
  }
  const rgb = value.match(
    /^rgba?\(\s*([\d.]+)\s*,\s*([\d.]+)\s*,\s*([\d.]+)/,
  );
  if (rgb) {
    return relativeLuminance(Number(rgb[1]), Number(rgb[2]), Number(rgb[3]));
  }
  return 1;
}

/**
 * True when an SVG would disappear on the dark canvas: no paint (default
 * black) or every explicit fill/stroke is dark. Gradients count as visible.
 */
export function svgInkIsDark(svg: string): boolean {
  if (
    /<(?:linear|radial)Gradient\b/i.test(svg) ||
    /(?:fill|stroke)\s*=\s*["']url\(/i.test(svg)
  ) {
    return false;
  }
  const paints = [
    ...svg.matchAll(/(?:fill|stroke)\s*=\s*["']([^"']+)["']/gi),
  ].map((match) => match[1] ?? "");
  const luminances = paints
    .map(paintLuminance)
    .filter((value): value is number => value !== null);
  if (luminances.length === 0) {
    return true;
  }
  return luminances.every((value) => value < DARK_INK_LUMINANCE);
}
