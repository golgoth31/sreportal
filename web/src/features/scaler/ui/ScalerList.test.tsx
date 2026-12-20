import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Scaler } from "../domain/scaler.types";
import { ScalerList } from "./ScalerList";

const nightlyDownscale: Scaler = {
  portal: "main",
  kind: "K8s",
  name: "nightly-downscale",
  uid: "uid-nightly",
  dryRun: true,
  stale: true,
  approximate: false,
  generation: 1,
  observedGeneration: 0,
  ready: "False",
  readyReason: "ScalingFailed",
  readyMessage: "deployments/api timed out",
  periodType: "down",
  periodName: "night",
  lastTransition: "",
  nextTransition: "2026-12-17T07:00:00+01:00",
  inWindow: true,
  resourceTypes: ["deployments"],
  namespaces: ["staging"],
  excludeNamespaces: [],
  projectId: "",
  region: "",
  periods: [
    {
      name: "night",
      type: "down",
      timezone: "Europe/Paris",
      recurring: true,
      days: ["all"],
      start: "19:00",
      end: "07:00",
      once: false,
      reverse: false,
      gracePeriod: "",
      approximate: false,
    },
  ],
  success: [],
  failed: [
    {
      kind: "deployments",
      namespace: "staging",
      name: "api",
      detail: "timeout",
    },
  ],
  steps: [],
  successCount: 0,
  failedCount: 1,
  scheduleError: "",
  failing: true,
  nextTransitionTimezone: "Europe/Paris",
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-12-17T12:00:00Z"));
});

afterEach(() => {
  vi.useRealTimers();
  cleanup();
});

describe("ScalerList", () => {
  it("shows state, badges, next transition, and failed rows", () => {
    render(
      <ScalerList
        scalers={[nightlyDownscale]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );

    expect(screen.getByText("DOWN")).toBeInTheDocument();
    expect(screen.getByText("Dry run")).toBeInTheDocument();
    expect(screen.getByText("Stale")).toBeInTheDocument();
    expect(screen.getByText(/back 07:00/)).toBeInTheDocument();
    expect(screen.getByText("staging/api")).toBeInTheDocument();
  });

  it("shows the empty-state copy when no scaler is routed", () => {
    render(
      <ScalerList
        scalers={[]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );

    expect(
      screen.getByText("No scalers are routed to this portal."),
    ).toBeInTheDocument();
  });

  it("shows an idle Paris window at the local evening hour", () => {
    const idle: Scaler = {
      ...nightlyDownscale,
      dryRun: false,
      stale: false,
      periodType: "noaction",
      periodName: "noaction",
      inWindow: false,
      nextTransition: "2026-12-17T19:00:00+01:00",
      failed: [],
      failedCount: 0,
    };
    render(
      <ScalerList
        scalers={[idle]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );

    expect(screen.getByText("IDLE")).toBeInTheDocument();
    expect(screen.getByText(/next down 19:00/)).toBeInTheDocument();
    expect(screen.queryByText(/18:00/)).not.toBeInTheDocument();
  });

  it("marks an approximate next change", () => {
    render(
      <ScalerList
        scalers={[{ ...nightlyDownscale, approximate: true }]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );

    expect(screen.getByText(/approx/i)).toBeInTheDocument();
    expect(screen.getByText(/back 07:00/)).toBeInTheDocument();
  });

  it("includes the weekday when the next change is not today", () => {
    vi.setSystemTime(new Date("2026-12-16T12:00:00Z"));
    render(
      <ScalerList
        scalers={[nightlyDownscale]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );

    expect(screen.getByText(/back Thu 17 Dec 07:00/)).toBeInTheDocument();
  });

  it("shows a Ready=False badge with the reason", () => {
    render(
      <ScalerList
        scalers={[nightlyDownscale]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );
    expect(screen.getByText("Not ready: ScalingFailed")).toBeInTheDocument();
  });

  it("shows a muted badge for Ready=Unknown and none for True", () => {
    const { rerender } = render(
      <ScalerList
        scalers={[{ ...nightlyDownscale, ready: "Unknown", readyReason: "" }]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );
    expect(screen.getByText("Ready unknown")).toBeInTheDocument();
    rerender(
      <ScalerList
        scalers={[{ ...nightlyDownscale, ready: "True" }]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );
    expect(screen.queryByText(/not ready|ready unknown/i)).not.toBeInTheDocument();
  });

  it("shows the schedule error", () => {
    render(
      <ScalerList
        scalers={[
          {
            ...nightlyDownscale,
            scheduleError: 'invalid timezone "Mars/Olympus"',
            nextTransition: "",
            periods: [],
          },
        ]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );
    expect(
      screen.getByText(/Schedule unparseable: invalid timezone "Mars\/Olympus"/),
    ).toBeInTheDocument();
  });

  it("displays the server counts", () => {
    render(
      <ScalerList
        scalers={[{ ...nightlyDownscale, successCount: 7, failedCount: 3 }]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );
    expect(screen.getByText(/7 ok · 3 failed/)).toBeInTheDocument();
  });

  it("shows a sync-error empty state", () => {
    render(
      <ScalerList
        scalers={[]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
        syncError="CRDs not installed"
      />,
    );
    expect(
      screen.getByText("Scaler data unavailable: CRDs not installed"),
    ).toBeInTheDocument();
  });

  it("shows the scan-first closed card copy", () => {
    render(
      <ScalerList
        scalers={[nightlyDownscale]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );

    expect(screen.getByText("back 07:00")).toBeInTheDocument();
    expect(
      screen.getByText(
        "K8s · deployments · staging · every day 19:00–07:00 · Europe/Paris",
      ),
    ).toBeInTheDocument();
  });

  it("colours the DOWN badge amber", () => {
    render(
      <ScalerList
        scalers={[nightlyDownscale]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );
    expect(screen.getByText("DOWN").className).toMatch(/amber/);
  });

  it("hides empty success and failed sections until they have rows", () => {
    render(
      <ScalerList
        scalers={[
          {
            ...nightlyDownscale,
            failed: [],
            failedCount: 0,
            success: [],
            failing: false,
            ready: "True",
          },
        ]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );
    fireEvent.click(screen.getByRole("button", { expanded: false }));
    expect(screen.queryAllByText("None.")).toHaveLength(0);
    expect(screen.getByText(/night · down · Europe\/Paris/)).toBeInTheDocument();
  });

  it("shows the dry-run and stale badges", () => {
    render(
      <ScalerList
        scalers={[nightlyDownscale]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );
    expect(screen.getByText("Dry run")).toBeInTheDocument();
    expect(screen.getByText("Stale")).toBeInTheDocument();
  });

  it("flags an unparseable next change", () => {
    render(
      <ScalerList
        scalers={[{ ...nightlyDownscale, nextTransition: "garbage" }]}
        isLoading={false}
        hasFilters={false}
        onClearFilters={() => {}}
      />,
    );
    expect(screen.getByText("next change: invalid time")).toBeInTheDocument();
  });

  describe("Flow card", () => {
    const flow: Scaler = {
      ...nightlyDownscale,
      kind: "Flow",
      name: "weekend-flow",
      resourceTypes: [],
      namespaces: [],
      success: [{ kind: "deployments", namespace: "a", name: "web", detail: "" }],
      failed: [],
      steps: [
        {
          name: "db",
          kind: "K8s",
          periodType: "down",
          periodName: "night",
          ready: "True",
          successCount: 2,
          failedCount: 0,
          failed: [],
        },
        {
          name: "vms",
          kind: "Gcp",
          periodType: "down",
          periodName: "night",
          ready: "False",
          successCount: 0,
          failedCount: 1,
          failed: [
            { kind: "instances", namespace: "", name: "vm-1", detail: "quota" },
          ],
        },
      ],
    };

    function renderFlow(scaler: Scaler = flow) {
      return render(
        <ScalerList
          scalers={[scaler]}
          isLoading={false}
          hasFilters={false}
          onClearFilters={() => {}}
        />,
      );
    }

    it("shows failing steps and the step context on the closed card", () => {
      renderFlow();
      expect(screen.getByText("1 step failing")).toBeInTheDocument();
      expect(
        screen.getByText("Flow · 2 steps · every day 19:00–07:00 · Europe/Paris"),
      ).toBeInTheDocument();
    });

    it("shows steps instead of the Success and Failed rows when open", () => {
      renderFlow();
      fireEvent.click(screen.getByRole("button", { name: /weekend-flow/ }));
      expect(screen.getByText("Steps")).toBeInTheDocument();
      expect(screen.queryByText("web")).not.toBeInTheDocument();
      expect(screen.queryByRole("heading", { name: "Success" })).not.toBeInTheDocument();
    });

    it("selects a step, shows its failed rows, and toggles it off", () => {
      renderFlow();
      fireEvent.click(screen.getByRole("button", { name: /weekend-flow/ }));
      const vms = screen.getByRole("button", { name: /^vms/ });
      fireEvent.click(vms);
      expect(vms).toHaveAttribute("aria-pressed", "true");
      expect(screen.getByText(/vm-1/)).toBeInTheDocument();
      fireEvent.click(screen.getByRole("button", { name: /^db/ }));
      expect(screen.queryByText(/vm-1/)).not.toBeInTheDocument();
      expect(screen.getByText("2 ok · 0 failed")).toBeInTheDocument();
      fireEvent.click(screen.getByRole("button", { name: /^db/ }));
      expect(screen.queryByText("2 ok · 0 failed")).not.toBeInTheDocument();
    });

    it("keeps working when the selected step disappears after a poll", () => {
      const { rerender } = renderFlow();
      fireEvent.click(screen.getByRole("button", { name: /weekend-flow/ }));
      fireEvent.click(screen.getByRole("button", { name: /^vms/ }));
      rerender(
        <ScalerList
          scalers={[{ ...flow, steps: flow.steps.slice(0, 1) }]}
          isLoading={false}
          hasFilters={false}
          onClearFilters={() => {}}
        />,
      );
      expect(screen.queryByText(/vm-1/)).not.toBeInTheDocument();
      expect(screen.getByRole("button", { name: /^db/ })).toBeInTheDocument();
    });
  });
});
