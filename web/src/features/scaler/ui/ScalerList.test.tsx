import { cleanup, render, screen } from "@testing-library/react";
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
  readyMessage: "",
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
    expect(screen.getByText(/07:00/)).toBeInTheDocument();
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
    expect(screen.getByText(/19:00/)).toBeInTheDocument();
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
    expect(screen.getByText(/07:00/)).toBeInTheDocument();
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

    expect(screen.getByText(/Thu/)).toBeInTheDocument();
    expect(screen.getByText(/07:00/)).toBeInTheDocument();
    expect(screen.getByText(/17 Dec/)).toBeInTheDocument();
  });
});
