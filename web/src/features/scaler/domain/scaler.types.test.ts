import { describe, expect, it } from "vitest";

import {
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

  it("uses the next-transition period timezone when idle as noaction", () => {
    const view: Scaler = {
      ...scaler("noaction", [period("night", "Europe/Paris")]),
      periodType: "noaction",
      periodName: "noaction",
      inWindow: false,
      nextTransition: "2026-12-17T19:00:00+01:00",
    };
    expect(scalerClockTimeZone(view)).toBe("Europe/Paris");
    expect(formatClock(view.nextTransition, scalerClockTimeZone(view))).toBe(
      "19:00",
    );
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
});
