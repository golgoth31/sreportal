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
    document.documentElement.removeAttribute("data-ui");
  });

  afterEach(() => {
    document.documentElement.classList.remove("dark");
    document.documentElement.removeAttribute("data-ui");
  });

  it("keeps Soft Material radius when data-ui is classic", () => {
    document.documentElement.dataset.ui = "classic";

    expect(token("--radius")).toBe("0.25rem");
  });

  it("uses the Night Watch canvas when data-ui is restyle", () => {
    document.documentElement.dataset.ui = "restyle";
    document.documentElement.classList.add("dark");

    expect(token("--background").toLowerCase()).toBe("#0b0c0e");
    expect(token("--card").toLowerCase()).toBe("#141619");
    expect(token("--radius")).toBe("0px");
    expect(token("--row-height")).toBe("1.875rem");
  });
});
