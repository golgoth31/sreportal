import { afterEach, beforeAll, describe, expect, it } from "vitest";

import "../index.css";

function token(name: string): string {
  return getComputedStyle(document.documentElement)
    .getPropertyValue(name)
    .trim()
    .toLowerCase();
}

function tokens(names: string[]): Record<string, string> {
  return Object.fromEntries(names.map((n) => [n, token(n)]));
}

const PALETTE = ["--background", "--foreground", "--card", "--popover", "--primary"];

describe("theme tokens", () => {
  beforeAll(() => {
    document.documentElement.classList.remove("dark");
  });

  afterEach(() => {
    document.documentElement.classList.remove("dark");
  });

  it("defines every palette token in both modes", () => {
    for (const name of PALETTE) {
      expect(token(name), name).not.toBe("");
    }
    document.documentElement.classList.add("dark");
    for (const name of PALETTE) {
      expect(token(name), `dark ${name}`).not.toBe("");
    }
  });

  it("separates cards from the canvas in each mode", () => {
    expect(token("--card")).not.toBe(token("--background"));
    document.documentElement.classList.add("dark");
    expect(token("--card")).not.toBe(token("--background"));
  });

  it("keeps the dark card colour in step with the bookmark icon contrast", () => {
    document.documentElement.classList.add("dark");
    // Copied into MIN_READABLE_LUMINANCE (features/dns/domain/dns.types.ts).
    expect(token("--card")).toBe("#141619");
  });

  it("swaps the palette when the dark class is set", () => {
    const light = tokens(PALETTE);
    document.documentElement.classList.add("dark");
    const dark = tokens(PALETTE);

    for (const name of PALETTE) {
      expect(dark[name], name).not.toBe(light[name]);
    }
  });

  it("keeps the flat, square, dense shape in both modes", () => {
    const shape = ["--radius", "--elevation-1", "--elevation-2", "--row-height"];
    const light = tokens(shape);
    expect(light["--radius"]).toBe("0px");
    expect(light["--elevation-1"]).toBe("none");
    expect(light["--elevation-2"]).toBe("none");

    document.documentElement.classList.add("dark");
    expect(tokens(shape)).toEqual(light);
  });

  it("keeps the sidebar width tokens", () => {
    expect(token("--sidebar-width")).toBe("11rem");
    expect(token("--sidebar-width-collapsed")).toBe("3.5rem");
  });
});
