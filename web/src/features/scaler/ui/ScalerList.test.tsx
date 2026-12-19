import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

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

afterEach(() => {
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
    expect(screen.getByText("07:00")).toBeInTheDocument();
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
});
