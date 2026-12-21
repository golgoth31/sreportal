import { afterEach, beforeAll, describe, expect, it } from "vitest";

import "../index.css";

function token(name: string): string {
  return getComputedStyle(document.documentElement)
    .getPropertyValue(name)
    .trim();
}

describe("restyle tokens", () => {
  beforeAll(() => {
    document.documentElement.classList.remove("dark");
  });

  afterEach(() => {
    document.documentElement.classList.remove("dark");
  });

  it("uses a light canvas by default without the dark class", () => {
    expect(token("--background").toLowerCase()).toBe("#f4f5f7");
    expect(token("--card").toLowerCase()).toBe("#ffffff");
    expect(token("--radius")).toBe("0px");
    expect(token("--row-height")).toBe("1.875rem");
    expect(token("--sidebar-width")).toBe("11rem");
    expect(token("--elevation-1")).toBe("none");
  });

  it("uses the Night Watch canvas when the dark class is set", () => {
    document.documentElement.classList.add("dark");

    expect(token("--background").toLowerCase()).toBe("#0b0c0e");
    expect(token("--card").toLowerCase()).toBe("#141619");
    expect(token("--radius")).toBe("0px");
    expect(token("--row-height")).toBe("1.875rem");
  });

  it("keeps the collapsed sidebar width token", () => {
    expect(token("--sidebar-width-collapsed")).toBe("3.5rem");
  });
});
