import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { useTheme } from "./useTheme";

describe("useTheme restyle", () => {
  afterEach(() => {
    cleanup();
    document.documentElement.removeAttribute("data-ui");
    document.documentElement.classList.remove("dark");
    localStorage.clear();
  });

  it("keeps the dark class when the restyle UI is active", () => {
    document.documentElement.dataset.ui = "restyle";
    localStorage.setItem("sreportal-theme", "light");

    renderHook(() => useTheme());

    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("keeps the dark class when the theme is toggled under restyle", () => {
    document.documentElement.dataset.ui = "restyle";
    localStorage.setItem("sreportal-theme", "dark");
    const { result } = renderHook(() => useTheme());

    act(() => result.current.toggle()); // dark -> system
    act(() => result.current.toggle()); // system -> light

    expect(result.current.mode).toBe("light");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("honours a stored light preference in classic mode", () => {
    document.documentElement.dataset.ui = "classic";
    document.documentElement.classList.add("dark");
    localStorage.setItem("sreportal-theme", "light");

    renderHook(() => useTheme());

    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });

  it("removes the dark class when toggled to light in classic mode", () => {
    document.documentElement.dataset.ui = "classic";
    localStorage.setItem("sreportal-theme", "dark");
    const { result } = renderHook(() => useTheme());
    expect(document.documentElement.classList.contains("dark")).toBe(true);

    act(() => result.current.toggle()); // dark -> system
    act(() => result.current.toggle()); // system -> light

    expect(result.current.mode).toBe("light");
    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });
});
