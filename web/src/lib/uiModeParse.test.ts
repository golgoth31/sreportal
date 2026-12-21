import { describe, expect, it } from "vitest";

import { parseUiMode, resolveUiModeFromEnv } from "./uiModeParse";

describe("parseUiMode", () => {
  it.each([
    ["restyle", "restyle", true],
    [" Restyle ", "restyle", true],
    ["CLASSIC", "classic", true],
    ["", "classic", true],
    [undefined, "classic", true],
    ["restyel", "classic", false],
  ])("parses %j as %s (known=%s)", (raw, mode, known) => {
    expect(parseUiMode(raw)).toEqual({ mode, known });
  });
});

describe("resolveUiModeFromEnv", () => {
  it("prefers SREPORTAL_UI over VITE_SREPORTAL_UI", () => {
    expect(
      resolveUiModeFromEnv({ SREPORTAL_UI: "classic", VITE_SREPORTAL_UI: "restyle" }),
    ).toMatchObject({ mode: "classic", source: "SREPORTAL_UI" });
  });

  it("skips an empty or whitespace-only SREPORTAL_UI", () => {
    for (const empty of ["", "   "]) {
      expect(
        resolveUiModeFromEnv({ SREPORTAL_UI: empty, VITE_SREPORTAL_UI: "restyle" }),
      ).toMatchObject({ mode: "restyle", source: "VITE_SREPORTAL_UI" });
    }
  });

  it("reports the source variable of an unknown value", () => {
    expect(resolveUiModeFromEnv({ VITE_SREPORTAL_UI: "atlas" })).toEqual({
      mode: "classic",
      known: false,
      source: "VITE_SREPORTAL_UI",
      raw: "atlas",
    });
  });

  it("defaults to classic when nothing is set", () => {
    expect(resolveUiModeFromEnv({})).toEqual({ mode: "classic", known: true, raw: "" });
  });
});
