import { renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { useTheme } from "./useTheme";

describe("useTheme restyle", () => {
  afterEach(() => {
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
});
