import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useTheme } from "./useTheme";

type Listener = () => void;

function mockSystemDark(initial: boolean) {
  const listeners = new Set<Listener>();
  const mq = {
    matches: initial,
    addEventListener: vi.fn((_: string, l: Listener) => listeners.add(l)),
    removeEventListener: vi.fn((_: string, l: Listener) => listeners.delete(l)),
  };
  vi.spyOn(window, "matchMedia").mockImplementation(
    () => mq as unknown as MediaQueryList,
  );
  return {
    mq,
    listeners,
    set(dark: boolean) {
      mq.matches = dark;
      listeners.forEach((l) => l());
    },
  };
}

describe("useTheme", () => {
  afterEach(() => {
    cleanup();
    document.documentElement.classList.remove("dark");
    localStorage.clear();
    vi.restoreAllMocks();
  });

  it("honours a stored light preference", () => {
    document.documentElement.classList.add("dark");
    localStorage.setItem("sreportal-theme", "light");

    renderHook(() => useTheme());

    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });

  it("removes the dark class when toggled to light", () => {
    localStorage.setItem("sreportal-theme", "dark");
    const { result } = renderHook(() => useTheme());
    expect(document.documentElement.classList.contains("dark")).toBe(true);

    act(() => result.current.toggle()); // dark -> system
    act(() => result.current.toggle()); // system -> light

    expect(result.current.mode).toBe("light");
    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });

  it("adds the dark class when toggled from light to dark", () => {
    localStorage.setItem("sreportal-theme", "light");
    const { result } = renderHook(() => useTheme());

    act(() => result.current.toggle());

    expect(result.current.mode).toBe("dark");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    expect(localStorage.getItem("sreportal-theme")).toBe("dark");
  });

  it("follows a dark system preference in system mode", () => {
    mockSystemDark(true);
    localStorage.setItem("sreportal-theme", "system");

    renderHook(() => useTheme());

    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("falls back to system mode for an invalid stored value", () => {
    mockSystemDark(true);
    localStorage.setItem("sreportal-theme", "purple");

    const { result } = renderHook(() => useTheme());

    expect(result.current.mode).toBe("system");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("updates the class when the system preference changes", () => {
    const system = mockSystemDark(false);
    localStorage.setItem("sreportal-theme", "system");
    renderHook(() => useTheme());
    expect(document.documentElement.classList.contains("dark")).toBe(false);

    act(() => system.set(true));

    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("stops following the system once the user picks a theme", () => {
    const system = mockSystemDark(false);
    localStorage.setItem("sreportal-theme", "system");
    const { result } = renderHook(() => useTheme());
    expect(system.listeners.size).toBe(1);

    act(() => result.current.toggle()); // system -> light
    expect(system.listeners.size).toBe(0);

    act(() => system.set(true));
    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });
});
