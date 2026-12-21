import { afterEach, describe, expect, it, vi } from "vitest";

import { applyUiMode, resolveUiMode } from "./uiMode";

describe("resolveUiMode", () => {
  afterEach(() => {
    delete window.__SREPORTAL_UI__;
    vi.unstubAllEnvs();
  });

  it("prefers the injected window value over the Vite env", () => {
    window.__SREPORTAL_UI__ = "restyle";
    vi.stubEnv("VITE_SREPORTAL_UI", "classic");

    expect(resolveUiMode()).toBe("restyle");
  });

  it("uses VITE_SREPORTAL_UI when the window value is absent", () => {
    vi.stubEnv("VITE_SREPORTAL_UI", "restyle");

    expect(resolveUiMode()).toBe("restyle");
  });

  it("defaults to classic when nothing is configured", () => {
    expect(resolveUiMode()).toBe("classic");
  });

  it("falls back to classic for an unknown value", () => {
    window.__SREPORTAL_UI__ = "atlas";

    expect(resolveUiMode()).toBe("classic");
  });
});

describe("applyUiMode", () => {
  afterEach(() => {
    document.documentElement.removeAttribute("data-ui");
    document.documentElement.classList.remove("dark");
  });

  it("sets data-ui to classic without forcing dark", () => {
    applyUiMode("classic");

    expect(document.documentElement.dataset.ui).toBe("classic");
    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });

  it("sets data-ui to restyle and forces the dark class", () => {
    applyUiMode("restyle");

    expect(document.documentElement.dataset.ui).toBe("restyle");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });
});
