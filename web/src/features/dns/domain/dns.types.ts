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

/**
 * selfh.st icon URL for a slug. `light` selects the pale ink variant, which
 * does not exist for every icon: callers must handle a 404.
 */
export function bookmarkIconUrl(
  icon: string,
  format: "svg" | "png",
  ink?: "light",
): string {
  const slug = ink === "light" ? `${icon}-light` : icon;
  return `${SELFHST_ICON_CDN}/${format}/${slug}.${format}`;
}

/** WCAG 2.x minimum contrast for graphical objects. */
const MIN_ICON_CONTRAST = 3;
/** Below this share of readable pixels, an icon is considered lost on dark. */
const MIN_READABLE_SHARE = 0.35;
/** Pixels fainter than this are antialiasing or background, not ink. */
const MIN_INK_ALPHA = 128;

function channelLuminance(value: number): number {
  const c = value / 255;
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
}

/** WCAG relative luminance (0-1) of an sRGB colour. */
function relativeLuminance(r: number, g: number, b: number): number {
  return (
    0.2126 * channelLuminance(r) +
    0.7152 * channelLuminance(g) +
    0.0722 * channelLuminance(b)
  );
}

/** Luminance an ink needs on the dark `--card` colour (#141619, index.css). */
const MIN_READABLE_LUMINANCE =
  MIN_ICON_CONTRAST * (relativeLuminance(0x14, 0x16, 0x19) + 0.05) - 0.05;

/**
 * True when most of a rendered icon is too dark to read on the dark card.
 * Takes RGBA bytes, so it sees what the browser paints: default black shapes,
 * gradients and CSS colours included. A blank render returns false.
 */
export function iconNeedsLightInk(rgba: Uint8ClampedArray): boolean {
  let ink = 0;
  let readable = 0;
  for (let i = 0; i + 3 < rgba.length; i += 4) {
    if ((rgba[i + 3] ?? 0) < MIN_INK_ALPHA) {
      continue;
    }
    ink += 1;
    const luminance = relativeLuminance(
      rgba[i] ?? 0,
      rgba[i + 1] ?? 0,
      rgba[i + 2] ?? 0,
    );
    if (luminance >= MIN_READABLE_LUMINANCE) {
      readable += 1;
    }
  }
  return ink > 0 && readable / ink < MIN_READABLE_SHARE;
}
