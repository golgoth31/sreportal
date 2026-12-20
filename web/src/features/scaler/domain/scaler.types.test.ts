import { describe, expect, it, vi } from "vitest";

import {
  filterScalers,
  formatClock,
  formatNextChange,
  formatPeriodWindow,
  formatScalerContext,
  formatScalerCounts,
  formatScalerNextChange,
  INVALID_NEXT_CHANGE,
  isValidTimeZone,
  normalizePeriodType,
  scalerClockTimeZone,
  type ScalerStep,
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

const NOW = new Date("2026-12-17T12:00:00Z"); // Thursday

function idle(
  periods: ScalerPeriod[],
  nextTransition: string,
  over: Partial<Scaler> = {},
): Scaler {
  return {
    ...scaler("noaction", periods),
    periodType: "noaction",
    periodName: "noaction",
    inWindow: false,
    nextTransition,
    ...over,
  };
}

function step(name: string, over: Partial<ScalerStep> = {}): ScalerStep {
  return {
    name,
    kind: "K8s",
    periodType: "down",
    periodName: "night",
    ready: "True",
    successCount: 1,
    failedCount: 0,
    failed: [],
    ...over,
  };
}

const failedRow = { kind: "deployments", namespace: "a", name: "api", detail: "" };

describe("normalizePeriodType", () => {
  it("trims and lowercases up and down", () => {
    expect(normalizePeriodType(" Down ")).toBe("down");
    expect(normalizePeriodType("UP")).toBe("up");
  });

  it("returns empty for any other type", () => {
    expect(normalizePeriodType("noaction")).toBe("");
  });
});

describe("isValidTimeZone", () => {
  it("accepts an empty zone as UTC", () => {
    expect(isValidTimeZone("")).toBe(true);
  });

  it("rejects an unknown zone and warns once", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    expect(isValidTimeZone("Bad/OnceZone")).toBe(false);
    expect(isValidTimeZone("Bad/OnceZone")).toBe(false);
    expect(warn).toHaveBeenCalledTimes(1);
    warn.mockRestore();
  });
});

describe("formatClock", () => {
  it("shows midnight as 00:00, not 24:00", () => {
    expect(formatClock("2026-12-17T23:00:00Z", "Europe/Paris")).toBe("00:00");
  });

  it("returns empty for an unparseable instant", () => {
    expect(formatClock("garbage")).toBe("");
  });
});

describe("formatScalerCounts", () => {
  it("uses the server row counts for a non-Flow scaler", () => {
    const view = { ...scaler("night", []), successCount: 7, failedCount: 3 };
    expect(formatScalerCounts(view)).toBe("7 ok · 3 failed");
  });

  it("counts the steps of a Flow with no failing step", () => {
    const flow = {
      ...scaler("night", []),
      kind: "Flow",
      successCount: 9,
      failedCount: 4,
      steps: [step("a"), step("b"), step("c")],
    };
    expect(formatScalerCounts(flow)).toBe("3 steps");
    expect(formatScalerCounts({ ...flow, steps: [step("a")] })).toBe("1 step");
  });

  it("counts failing steps by failedCount or by failed rows", () => {
    const flow = {
      ...scaler("night", []),
      kind: "Flow",
      steps: [
        step("a", { failedCount: 2 }),
        step("b", { failed: [failedRow] }),
        step("c"),
      ],
    };
    expect(formatScalerCounts(flow)).toBe("2 steps failing");
    expect(
      formatScalerCounts({ ...flow, steps: [step("a", { failedCount: 1 })] }),
    ).toBe("1 step failing");
  });

  it("treats any scaler with steps as a Flow, and an empty Flow as 0 steps", () => {
    const k8s = { ...scaler("night", []), steps: [step("a")] };
    expect(formatScalerCounts(k8s)).toBe("1 step");
    const empty = { ...scaler("night", []), kind: "Flow" };
    expect(formatScalerCounts(empty)).toBe("0 steps");
  });
});

describe("formatScalerContext targets and windows", () => {
  it("shows steps and not resource types for a Flow", () => {
    const flow: Scaler = {
      ...scaler("night", []),
      kind: "Flow",
      resourceTypes: ["deployments"],
      steps: [step("a"), step("b")],
    };
    expect(formatScalerContext(flow)).toBe("Flow · 2 steps");
  });

  it("shows project and region for a GCP scaler with no dangling separators", () => {
    const gcp: Scaler = {
      ...scaler("night", []),
      kind: "Gcp",
      resourceTypes: ["vm-instances"],
      projectId: "my-proj",
      region: "europe-west1",
    };
    expect(formatScalerContext(gcp)).toBe(
      "Gcp · vm-instances · my-proj · europe-west1",
    );
    expect(formatScalerContext({ ...gcp, region: "" })).toBe(
      "Gcp · vm-instances · my-proj",
    );
    expect(formatScalerContext({ ...gcp, projectId: "" })).toBe(
      "Gcp · vm-instances · europe-west1",
    );
    expect(formatScalerContext({ ...gcp, projectId: "", region: "" })).toBe(
      "Gcp · vm-instances",
    );
  });

  it("drops an empty clock range", () => {
    const view = scaler("night", [
      { ...period("night", "Europe/Paris"), start: "", end: "" },
    ]);
    expect(formatScalerContext(view)).toBe("K8s · every day · Europe/Paris");
  });

  it("lists days, reads all in any case, and says no days for an empty list", () => {
    const withDays = (days: string[]) =>
      formatScalerContext(
        scaler("night", [{ ...period("night", "Europe/Paris"), days }]),
      );
    expect(withDays(["mon", "tue"])).toBe(
      "K8s · mon, tue 19:00–07:00 · Europe/Paris",
    );
    expect(withDays(["All"])).toBe("K8s · every day 19:00–07:00 · Europe/Paris");
    expect(withDays([])).toBe("K8s · no days 19:00–07:00 · Europe/Paris");
  });

  it("shows UTC for an empty zone and flags an invalid zone", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    expect(formatScalerContext(scaler("night", [period("night", "")]))).toBe(
      "K8s · every day 19:00–07:00 · UTC",
    );
    expect(
      formatScalerContext(scaler("night", [period("night", "Not/AZone")])),
    ).toBe("K8s · every day 19:00–07:00 · UTC (invalid zone Not/AZone)");
    warn.mockRestore();
  });

  it("shows a fixed window without days", () => {
    const view = scaler("freeze", [
      {
        ...period("freeze", "Europe/Paris"),
        recurring: false,
        start: "2026-12-20 19:00:00",
        end: "2026-12-21 07:00:00",
      },
    ]);
    expect(formatScalerContext(view)).toBe(
      "K8s · 2026-12-20 19:00:00–2026-12-21 07:00:00 · Europe/Paris",
    );
  });

  it("falls back to the first period when the upcoming one is ambiguous", () => {
    const view = idle(
      [
        period("night", "Europe/Paris"),
        { ...period("evening", "Europe/Paris"), type: "up", end: "21:00" },
      ],
      "2026-12-17T19:00:00+01:00",
    );
    expect(formatScalerContext(view)).toBe(
      "K8s · every day 19:00–07:00 · Europe/Paris",
    );
  });
});

describe("formatScalerNextChange idle matching", () => {
  it("drops the verb when the period does not run on the transition weekday", () => {
    const view = idle(
      [{ ...period("weekday", "Europe/Paris"), days: ["mon", "fri"] }],
      "2026-12-19T19:00:00+01:00",
    );
    expect(formatScalerNextChange(view, NOW)).toBe("Sat 19 Dec 19:00");
  });

  it("reads the weekday in the period zone", () => {
    // 23:30Z on Thursday is 00:30 on Friday in Paris.
    const at = "2026-12-17T23:30:00Z";
    const on = (days: string[]) =>
      formatScalerNextChange(
        idle([{ ...period("late", "Europe/Paris"), days, start: "00:30" }], at),
        NOW,
      );
    expect(on(["fri"])).toBe("next down Fri 18 Dec 00:30");
    expect(on(["thu"])).toBe("Fri 18 Dec 00:30");
  });

  it("reads an empty period zone as UTC", () => {
    const view = idle(
      [{ ...period("late", ""), days: ["thu"], start: "23:30", end: "00:00" }],
      "2026-12-17T23:30:00Z",
      { nextTransitionTimezone: "" },
    );
    expect(formatScalerNextChange(view, NOW)).toBe("next down 23:30");
  });

  it("never matches a period with an empty day list", () => {
    const view = idle(
      [
        { ...period("none", "Europe/Paris"), days: [] },
        { ...period("thu-up", "Europe/Paris"), type: "up", days: ["thu"] },
      ],
      "2026-12-17T19:00:00+01:00",
    );
    expect(formatScalerNextChange(view, NOW)).toBe("next up 19:00");
  });

  it("matches a fixed window on its date and clock, ignoring reverse", () => {
    const fixed: ScalerPeriod = {
      ...period("freeze", "Europe/Paris"),
      recurring: false,
      reverse: true,
      days: [],
      start: "2026-12-20 19:00:00",
      end: "2026-12-21 07:00:00",
    };
    expect(
      formatScalerNextChange(idle([fixed], "2026-12-20T19:00:00+01:00"), NOW),
    ).toBe("next down Sun 20 Dec 19:00");
    expect(
      formatScalerNextChange(idle([fixed], "2026-12-17T19:00:00+01:00"), NOW),
    ).toBe("19:00");
  });

  it("checks the day of a reversed period at its end clock", () => {
    const reversed: ScalerPeriod = {
      ...period("office", "Europe/Paris"),
      days: ["fri"],
      start: "08:00",
      end: "18:00",
      reverse: true,
    };
    expect(
      formatScalerNextChange(idle([reversed], "2026-12-17T18:00:00+01:00"), NOW),
    ).toBe("18:00");
    expect(
      formatScalerNextChange(idle([reversed], "2026-12-18T18:00:00+01:00"), NOW),
    ).toBe("next down Fri 18 Dec 18:00");
  });

  it("enters a reversed period at midnight only after a day it does not run", () => {
    const reversed = (days: string[]): ScalerPeriod => ({
      ...period("office", "Europe/Paris"),
      days,
      start: "08:00",
      end: "18:00",
      reverse: true,
    });
    const at = "2026-12-18T00:00:00+01:00";
    expect(formatScalerNextChange(idle([reversed(["fri"])], at), NOW)).toBe(
      "next down Fri 18 Dec 00:00",
    );
    expect(
      formatScalerNextChange(idle([reversed(["thu", "fri"])], at), NOW),
    ).toBe("Fri 18 Dec 00:00");
  });

  it("reads a reversed end of 00:00 as the end of the day", () => {
    const view = idle(
      [{ ...period("day", "Europe/Paris"), start: "08:00", end: "00:00", reverse: true }],
      "2026-12-17T23:59:59+01:00",
    );
    expect(formatScalerNextChange(view, NOW)).toBe("next down 23:59");
  });

  it("drops the verb for an empty start clock or a non up/down type", () => {
    const at = "2026-12-17T19:00:00+01:00";
    expect(
      formatScalerNextChange(
        idle([{ ...period("x", "Europe/Paris"), start: "" }], at),
        NOW,
      ),
    ).toBe("19:00");
    expect(
      formatScalerNextChange(
        idle([{ ...period("x", "Europe/Paris"), type: "noaction" }], at),
        NOW,
      ),
    ).toBe("19:00");
  });

  it("never matches an invalid period zone and marks the clock as UTC", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const view = idle([period("night", "Not/AZone")], "2026-12-17T19:00:00Z", {
      nextTransitionTimezone: "Not/AZone",
    });
    expect(formatScalerNextChange(view, NOW)).toBe("19:00 UTC");
    warn.mockRestore();
  });
});

describe("formatScalerNextChange edges", () => {
  it("is empty when nothing is scheduled", () => {
    expect(
      formatScalerNextChange({ ...scaler("night", []), nextTransition: "" }, NOW),
    ).toBe("");
  });

  it("flags an unparseable next change", () => {
    expect(
      formatScalerNextChange(
        { ...scaler("night", []), nextTransition: "garbage" },
        NOW,
      ),
    ).toBe(INVALID_NEXT_CHANGE);
  });

  it("prefixes approx on an idle verb", () => {
    const view = idle([period("night", "Europe/Paris")], "2026-12-17T19:00:00+01:00", {
      approximate: true,
    });
    expect(formatScalerNextChange(view, NOW)).toBe("approx · next down 19:00");
  });

  it("adds the date to an UP change that is not today", () => {
    const view: Scaler = {
      ...scaler("day", [{ ...period("day", "Europe/Paris"), type: "up" }]),
      periodType: "up",
      nextTransition: "2026-12-18T19:00:00+01:00",
    };
    expect(formatScalerNextChange(view, NOW)).toBe("down Fri 18 Dec 19:00");
  });

  it("compares today in the clock zone near midnight", () => {
    // 23:30Z on the 16th is already the 17th in Paris.
    const view = scaler("night", [period("night", "Europe/Paris")]);
    expect(
      formatScalerNextChange(view, new Date("2026-12-16T23:30:00Z")),
    ).toBe("back 07:00");
  });
});

describe("scalerClockTimeZone edges", () => {
  it("uses nextTransitionTimezone when the current period is not listed", () => {
    expect(
      scalerClockTimeZone(scaler("ghost", [period("night", "Asia/Tokyo")])),
    ).toBe("Europe/Paris");
  });

  it("treats a padded, mixed-case NoAction as idle", () => {
    const view = scaler(" NoAction ", [period(" NoAction ", "Asia/Tokyo")]);
    expect(scalerClockTimeZone(view)).toBe("Europe/Paris");
  });
});

describe("formatPeriodWindow", () => {
  it("shows reverse only on a recurring period", () => {
    const reversed = { ...period("night", "Europe/Paris"), reverse: true };
    expect(formatPeriodWindow(reversed)).toContain("reverse");
    expect(
      formatPeriodWindow({
        ...reversed,
        recurring: false,
        start: "2026-12-20 19:00:00",
        end: "2026-12-21 07:00:00",
      }),
    ).not.toContain("reverse");
  });

  it("says no days for an empty recurring day list", () => {
    expect(
      formatPeriodWindow({ ...period("night", "Europe/Paris"), days: [] }),
    ).toBe("night · down · Europe/Paris · no days · 19:00–07:00");
  });
});

describe("filterScalers search, kind and state", () => {
  const nightly = scaler("night", []);
  const gcp = { ...scaler("night", []), name: "gcp-vms", kind: "Gcp", periodType: "up" };
  const none = { search: "", kind: "", state: "" as const, failingOnly: false };

  it("matches the name case-insensitively", () => {
    expect(
      filterScalers([nightly, gcp], { ...none, search: " GCP " }).map((s) => s.name),
    ).toEqual(["gcp-vms"]);
  });

  it("filters on kind and on state", () => {
    expect(
      filterScalers([nightly, gcp], { ...none, kind: "K8s" }).map((s) => s.name),
    ).toEqual(["nightly-downscale"]);
    expect(
      filterScalers([nightly, gcp], { ...none, state: "UP" }).map((s) => s.name),
    ).toEqual(["gcp-vms"]);
  });
});
