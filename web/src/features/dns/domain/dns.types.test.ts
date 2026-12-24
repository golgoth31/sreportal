import { describe, expect, it } from "vitest";

import {
  bookmarkIconUrl,
  bookmarkTitle,
  extractGroupNames,
  filterFqdns,
  fqdnHref,
  iconNeedsLightInk,
  groupFqdnsByGroup,
  hasSyncStatus,
  isHttpUrl,
  isSynced,
  selectBookmarks,
  type Fqdn,
} from "./dns.types";

function fqdn(overrides: Partial<Fqdn> & Pick<Fqdn, "name">): Fqdn {
  return {
    name: overrides.name,
    source: overrides.source ?? "external-dns",
    groups: overrides.groups ?? [],
    description: overrides.description ?? "",
    recordType: overrides.recordType ?? "A",
    targets: overrides.targets ?? [],
    dnsResourceName: overrides.dnsResourceName ?? "dns",
    dnsResourceNamespace: overrides.dnsResourceNamespace ?? "default",
    originRef: overrides.originRef,
    syncStatus: overrides.syncStatus ?? "",
    portals: overrides.portals ?? [],
    bookmark: overrides.bookmark,
  };
}

describe("isSynced", () => {
  it("returns true only for sync status", () => {
    expect(isSynced("sync")).toBe(true);
    expect(isSynced("notsync")).toBe(false);
    expect(isSynced("notavailable")).toBe(false);
    expect(isSynced("")).toBe(false);
  });
});

describe("hasSyncStatus", () => {
  it("returns false for empty string and true otherwise", () => {
    expect(hasSyncStatus("")).toBe(false);
    expect(hasSyncStatus("sync")).toBe(true);
  });
});

describe("extractGroupNames", () => {
  it("returns unique group names sorted alphabetically", () => {
    const fqdns = [
      fqdn({ name: "a.example.com", groups: ["z", "a"] }),
      fqdn({ name: "b.example.com", groups: ["a", "m"] }),
    ];
    expect(extractGroupNames(fqdns)).toEqual(["a", "m", "z"]);
  });
});

describe("filterFqdns", () => {
  const items = [
    fqdn({
      name: "api.prod.example.com",
      description: "API",
      groups: ["prod"],
    }),
    fqdn({
      name: "cache.prod.example.com",
      description: "Redis",
      groups: ["prod"],
    }),
  ];

  it("matches search on name case-insensitively", () => {
    const out = filterFqdns(items, "API", "");
    expect(out.map((f) => f.name)).toEqual(["api.prod.example.com"]);
  });

  it("matches search on description", () => {
    const out = filterFqdns(items, "redis", "");
    expect(out.map((f) => f.name)).toEqual(["cache.prod.example.com"]);
  });

  it("filters by group when groupFilter is set", () => {
    const out = filterFqdns(items, "", "prod");
    expect(out).toHaveLength(2);
  });

  it("returns empty when group does not match", () => {
    const out = filterFqdns(items, "", "staging");
    expect(out).toHaveLength(0);
  });
});

describe("bookmarks", () => {
  it("selects unique bookmarked FQDNs sorted by name", () => {
    const items = [
      fqdn({
        name: "web.example.com",
        bookmark: {
          scheme: "https",
          port: 0,
          path: "/",
          icon: "",
          url: "https://web.example.com/",
        },
      }),
      fqdn({ name: "api.example.com" }),
      fqdn({
        name: "grafana.example.com",
        groups: ["obs", "infra"],
        bookmark: {
          scheme: "https",
          port: 0,
          path: "/",
          icon: "grafana",
          url: "https://grafana.example.com/",
        },
      }),
    ];
    expect(selectBookmarks(items).map((f) => f.name)).toEqual([
      "grafana.example.com",
      "web.example.com",
    ]);
  });

  it("keeps one card per FQDN name when A and AAAA both opt in", () => {
    const bm = {
      scheme: "https" as const,
      port: 0,
      path: "/",
      icon: "",
      url: "https://web.example.com/",
    };
    const items = [
      fqdn({ name: "web.example.com", recordType: "A", bookmark: bm }),
      fqdn({ name: "web.example.com", recordType: "AAAA", bookmark: bm }),
    ];
    expect(selectBookmarks(items)).toHaveLength(1);
  });

  it("falls back to https for non-http(s) bookmark URLs", () => {
    for (const url of ["javascript:alert(1)", "data:text/html,x", "not a url"]) {
      expect(
        fqdnHref(
          fqdn({
            name: "evil.example.com",
            bookmark: { scheme: "https", port: 0, path: "/", icon: "", url },
          }),
        ),
      ).toBe("https://evil.example.com");
    }
  });

  it("accepts only http and https URLs", () => {
    expect(isHttpUrl("https://a.example.com/")).toBe(true);
    expect(isHttpUrl("http://a.example.com:8080/x")).toBe(true);
    expect(isHttpUrl("javascript:alert(1)")).toBe(false);
    expect(isHttpUrl("")).toBe(false);
  });

  it("uses the bookmark URL when present", () => {
    expect(
      fqdnHref(
        fqdn({
          name: "prometheus.example.com",
          bookmark: {
            scheme: "http",
            port: 9090,
            path: "/",
            icon: "prometheus",
            url: "http://prometheus.example.com:9090/",
          },
        }),
      ),
    ).toBe("http://prometheus.example.com:9090/");
    expect(fqdnHref(fqdn({ name: "api.example.com" }))).toBe(
      "https://api.example.com",
    );
  });

  it("prefers description then the first DNS label as the card title", () => {
    expect(
      bookmarkTitle(fqdn({ name: "grafana.example.com", description: "Grafana" })),
    ).toBe("Grafana");
    expect(bookmarkTitle(fqdn({ name: "grafana.example.com" }))).toBe("grafana");
  });

  it("builds the selfh.st CDN URL from the icon slug", () => {
    expect(bookmarkIconUrl("grafana", "svg")).toBe(
      "https://cdn.jsdelivr.net/gh/selfhst/icons@main/svg/grafana.svg",
    );
  });

  it("builds the selfh.st light-ink URL used on dark backgrounds", () => {
    expect(bookmarkIconUrl("github", "svg", "light")).toBe(
      "https://cdn.jsdelivr.net/gh/selfhst/icons@main/svg/github-light.svg",
    );
  });
});

describe("iconNeedsLightInk", () => {
  /** RGBA bytes for `[count, r, g, b, a]` runs of pixels. */
  function pixels(...runs: [number, number, number, number, number][]) {
    return new Uint8ClampedArray(
      runs.flatMap(([count, ...rgba]) =>
        Array.from({ length: count }, () => rgba).flat(),
      ),
    );
  }

  it.each([
    ["black", pixels([10, 0, 0, 0, 255]), true],
    ["GitHub ink #1b1f23", pixels([10, 0x1b, 0x1f, 0x23, 255]), true],
    ["Debian red #a80030, under 3:1", pixels([10, 0xa8, 0, 0x30, 255]), true],
    ["Target red #cc0000, over 3:1", pixels([10, 0xcc, 0, 0, 255]), false],
    ["Rancher blue #2453ff", pixels([10, 0x24, 0x53, 0xff, 255]), false],
    ["white", pixels([10, 255, 255, 255, 255]), false],
    ["black with a small accent", pixels([9, 0, 0, 0, 255], [1, 240, 90, 40, 255]), true],
    ["dark detail on a bright logo", pixels([5, 0, 0, 0, 255], [5, 229, 160, 13, 255]), false],
    ["bright but transparent surroundings", pixels([5, 0, 0, 0, 255], [50, 255, 255, 255, 20]), true],
    ["blank render", pixels([10, 0, 0, 0, 0]), false],
    ["no pixels", new Uint8ClampedArray(), false],
  ])("%s", (_name, rgba, expected) => {
    expect(iconNeedsLightInk(rgba)).toBe(expected);
  });
});

describe("groupFqdnsByGroup", () => {
  it("places each FQDN under each of its groups and sorts groups and names", () => {
    const items = [
      fqdn({ name: "b.example.com", groups: ["g2", "g1"], source: "s" }),
      fqdn({ name: "a.example.com", groups: ["g1"], source: "s" }),
    ];
    const groups = groupFqdnsByGroup(items, "");
    expect(groups.map((g) => g.name)).toEqual(["g1", "g2"]);
    const g1 = groups.find((g) => g.name === "g1");
    expect(g1?.fqdns.map((f) => f.name)).toEqual([
      "a.example.com",
      "b.example.com",
    ]);
  });

  it("when group filter is active only includes that group", () => {
    const items = [
      fqdn({ name: "x.example.com", groups: ["a", "b"], source: "s" }),
    ];
    const groups = groupFqdnsByGroup(items, "b");
    expect(groups.map((g) => g.name)).toEqual(["b"]);
    expect(groups[0]?.fqdns).toHaveLength(1);
  });
});
