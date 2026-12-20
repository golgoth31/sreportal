import { describe, expect, it } from "vitest";

import {
  filterScalers,
  formatClock,
  formatNextChange,
  formatScalerContext,
  formatScalerNextChange,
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

describe("formatScalerNextChange", () => {
  it("labels a DOWN next change as back with today's clock", () => {
    const view = scaler("night", [period("night", "Europe/Paris")]);
    expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe(
      "back 07:00",
    );
  });

  it("labels an UP next change as down", () => {
    const view: Scaler = {
      ...scaler("day", [
        {
          ...period("day", "Europe/Paris"),
          type: "up",
          start: "08:00",
          end: "19:00",
        },
      ]),
      periodType: "up",
      periodName: "day",
      nextTransition: "2026-12-17T19:00:00+01:00",
    };
    expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe(
      "down 19:00",
    );
  });

  it("labels an IDLE next change as next down when the clock matches a down start", () => {
    const view: Scaler = {
      ...scaler("noaction", [
        {
          ...period("evening", "Europe/Paris"),
          name: "evening",
          start: "19:00",
          end: "21:00",
        },
      ]),
      periodType: "noaction",
      periodName: "noaction",
      inWindow: false,
      nextTransition: "2026-12-17T19:00:00+01:00",
    };
    expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe(
      "next down 19:00",
    );
  });

  it("picks the idle verb from the period running on the transition weekday", () => {
    const view: Scaler = {
      ...scaler("noaction", [
        {
          ...period("weekday-down", "Europe/Paris"),
          days: ["mon", "tue", "wed", "thu", "fri"],
        },
        {
          ...period("weekend-up", "Europe/Paris"),
          type: "up",
          days: ["Saturday", "Sunday"],
        },
      ]),
      periodType: "noaction",
      periodName: "noaction",
      inWindow: false,
      nextTransition: "2026-12-19T19:00:00+01:00",
    };
    expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe(
      "next up Sat 19 Dec 19:00",
    );
  });

  it("drops the idle verb when several periods start at the next transition", () => {
    const view: Scaler = {
      ...scaler("noaction", [
        period("night", "Europe/Paris"),
        { ...period("evening-up", "Europe/Paris"), type: "up" },
      ]),
      periodType: "noaction",
      periodName: "noaction",
      inWindow: false,
      nextTransition: "2026-12-17T19:00:00+01:00",
    };
    expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe(
      "19:00",
    );
  });

  it("enters a reversed recurring period at its end clock", () => {
    const reversed: ScalerPeriod = {
      ...period("office", "Europe/Paris"),
      start: "08:00",
      end: "18:00",
      reverse: true,
    };
    const atStart: Scaler = {
      ...scaler("noaction", [reversed]),
      periodType: "noaction",
      periodName: "noaction",
      inWindow: false,
      nextTransition: "2026-12-17T08:00:00+01:00",
    };
    expect(
      formatScalerNextChange(atStart, new Date("2026-12-17T06:00:00Z")),
    ).toBe("08:00");
    const atEnd: Scaler = {
      ...atStart,
      nextTransition: "2026-12-17T18:00:00+01:00",
    };
    expect(formatScalerNextChange(atEnd, new Date("2026-12-17T12:00:00Z"))).toBe(
      "next down 18:00",
    );
  });

  it("keeps the clock with no verb when the idle next start cannot be derived", () => {
    const view: Scaler = {
      ...scaler("noaction", [period("night", "Europe/Paris")]),
      periodType: "noaction",
      periodName: "noaction",
      inWindow: false,
      nextTransition: "2026-12-17T15:00:00+01:00",
    };
    expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe(
      "15:00",
    );
  });

  it("prefixes approx on the next-change label", () => {
    const view = {
      ...scaler("night", [period("night", "Europe/Paris")]),
      approximate: true,
    };
    expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe(
      "approx · back 07:00",
    );
  });

  it("includes weekday and date when the next change is not today", () => {
    const view = scaler("night", [period("night", "Europe/Paris")]);
    expect(formatScalerNextChange(view, new Date("2026-12-16T12:00:00Z"))).toBe(
      "back Thu 17 Dec 07:00",
    );
  });
});

describe("formatScalerContext", () => {
  it("builds the closed-card context line from the active window", () => {
    const view: Scaler = {
      ...scaler("night", [period("night", "Europe/Paris")]),
      resourceTypes: ["deployments"],
      namespaces: ["staging"],
    };
    expect(formatScalerContext(view)).toBe(
      "K8s · deployments · staging · every day 19:00–07:00 · Europe/Paris",
    );
  });

  it("uses the upcoming window on the idle context line", () => {
    const view: Scaler = {
      ...scaler("noaction", [
        {
          ...period("evening", "Europe/Paris"),
          name: "evening",
          start: "19:00",
          end: "21:00",
        },
      ]),
      periodType: "noaction",
      periodName: "noaction",
      inWindow: false,
      nextTransition: "2026-12-17T19:00:00+01:00",
      resourceTypes: ["deployments"],
      namespaces: ["kcs-demo"],
    };
    expect(formatScalerContext(view)).toBe(
      "K8s · deployments · kcs-demo · every day 19:00–21:00 · Europe/Paris",
    );
  });
});
