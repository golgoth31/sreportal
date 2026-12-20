import { describe, expect, it } from "vitest";

import {
  filterScalers,
  formatClock,
  formatNextChange,
  scalerClockTimeZone,
  type Scaler,
  type ScalerPeriod,
} from "./scaler.types";

function period(name: string, timezone: string): ScalerPeriod {
  return {
    name,
    type: "down",
    timezone,
    recurring: true,
    days: ["all"],
    start: "19:00",
    end: "07:00",
    once: false,
    reverse: false,
    gracePeriod: "",
    approximate: false,
  };
}

function scaler(periodName: string, periods: ScalerPeriod[]): Scaler {
  return {
    portal: "main",
    kind: "K8s",
    name: "nightly-downscale",
    uid: "uid-nightly",
    dryRun: false,
    stale: false,
    approximate: false,
    generation: 1,
    observedGeneration: 1,
    ready: "True",
    readyReason: "PeriodApplied",
    readyMessage: "",
    periodType: "down",
    periodName,
    lastTransition: "",
    nextTransition: "2026-12-17T07:00:00+01:00",
    inWindow: true,
    resourceTypes: [],
    namespaces: [],
    excludeNamespaces: [],
    projectId: "",
    region: "",
    periods,
    success: [],
    failed: [],
    steps: [],
    successCount: 0,
    failedCount: 0,
    scheduleError: "",
    failing: false,
    nextTransitionTimezone: "Europe/Paris",
  };
}

describe("scalerClockTimeZone", () => {
  it("uses the current period timezone when it is set", () => {
    expect(
      scalerClockTimeZone(
        scaler("night", [period("night", "Europe/Paris"), period("day", "UTC")]),
      ),
    ).toBe("Europe/Paris");
  });

  it("treats an empty current-period timezone as UTC", () => {
    const view = scaler("night", [
      period("night", ""),
      period("weekend", "Europe/Paris"),
    ]);
    expect(scalerClockTimeZone(view)).toBe("UTC");
    expect(formatClock(view.nextTransition, scalerClockTimeZone(view))).toBe(
      "06:00",
    );
  });

  it("uses the server nextTransitionTimezone when idle as noaction", () => {
    const view: Scaler = {
      ...scaler("noaction", [period("night", "Asia/Tokyo")]),
      periodType: "noaction",
      periodName: "noaction",
      inWindow: false,
      nextTransition: "2026-12-17T19:00:00+01:00",
      nextTransitionTimezone: "Europe/Paris",
    };
    expect(scalerClockTimeZone(view)).toBe("Europe/Paris");
    expect(formatClock(view.nextTransition, scalerClockTimeZone(view))).toBe(
      "19:00",
    );
  });

  it("falls back to UTC when idle and nextTransitionTimezone is empty", () => {
    const view: Scaler = {
      ...scaler("noaction", [period("night", "Europe/Paris")]),
      periodName: "noaction",
      nextTransitionTimezone: "",
    };
    expect(scalerClockTimeZone(view)).toBe("UTC");
  });
});

describe("invalid IANA zone", () => {
  it("formatClock falls back to UTC", () => {
    expect(formatClock("2026-12-17T07:00:00Z", "Not/AZone")).toBe("07:00");
  });

  it("formatNextChange falls back to UTC", () => {
    expect(
      formatNextChange(
        "2026-12-18T20:00:00Z",
        "Not/AZone",
        new Date("2026-12-18T12:00:00Z"),
      ),
    ).toBe("Fri 20:00");
  });
});

describe("filterScalers", () => {
  it("failingOnly uses the server failing flag", () => {
    const ok = scaler("night", []);
    const bad = { ...scaler("night", []), name: "bad", failing: true };
    const filters = { search: "", kind: "", state: "" as const, failingOnly: true };
    expect(filterScalers([ok, bad], filters).map((s) => s.name)).toEqual(["bad"]);
  });
});

describe("formatNextChange", () => {
  it("includes the weekday in the scaler period timezone", () => {
    expect(
      formatNextChange(
        "2026-12-18T20:00:00+01:00",
        "Europe/Paris",
        new Date("2026-12-18T12:00:00Z"),
      ),
    ).toBe("Fri 20:00");
  });

  it("includes the date when the next change is not today", () => {
    expect(
      formatNextChange(
        "2026-12-18T20:00:00+01:00",
        "Europe/Paris",
        new Date("2026-12-17T12:00:00Z"),
      ),
    ).toBe("Fri 18 Dec 20:00");
  });

  it("formats in the period timezone across a DST date", () => {
    // 2026-07-01 07:00 Paris is CEST (UTC+2) -> 05:00Z.
    expect(
      formatNextChange(
        "2026-07-01T05:00:00Z",
        "Europe/Paris",
        new Date("2026-07-01T00:00:00Z"),
      ),
    ).toBe("Wed 07:00");
    // Winter: same Paris wall clock is 06:00Z.
    expect(
      formatNextChange(
        "2026-12-16T06:00:00Z",
        "Europe/Paris",
        new Date("2026-12-16T00:00:00Z"),
      ),
    ).toBe("Wed 07:00");
  });
});
