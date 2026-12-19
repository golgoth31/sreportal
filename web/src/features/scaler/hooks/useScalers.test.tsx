import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { Scaler } from "../domain/scaler.types";

const { listScalersMock } = vi.hoisted(() => ({ listScalersMock: vi.fn() }));
vi.mock("../infrastructure/scalerApi", () => ({ listScalers: listScalersMock }));

import { useScalers } from "./useScalers";

function make(name: string, kind: string, over: Partial<Scaler> = {}): Scaler {
  return {
    portal: "main",
    kind,
    name,
    uid: name,
    dryRun: false,
    stale: false,
    approximate: false,
    generation: 1,
    observedGeneration: 1,
    ready: "True",
    readyReason: "",
    readyMessage: "",
    periodType: "down",
    periodName: "night",
    lastTransition: "",
    nextTransition: "",
    inWindow: false,
    resourceTypes: [],
    namespaces: [],
    excludeNamespaces: [],
    projectId: "",
    region: "",
    periods: [],
    success: [],
    failed: [],
    steps: [],
    successCount: 0,
    failedCount: 0,
    scheduleError: "",
    failing: false,
    nextTransitionTimezone: "",
    ...over,
  };
}

function wrapper({ children }: { children: ReactNode }) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

beforeEach(() => {
  listScalersMock.mockReset();
  listScalersMock.mockResolvedValue({
    scalers: [
      make("b", "K8s"),
      make("a", "Gcp", { failing: true }),
      make("c", "K8s"),
    ],
    syncError: "stale remote",
    lastSynced: "2026-12-17T10:00:00.000Z",
  });
});

describe("useScalers", () => {
  it("dedupes and sorts kinds and exposes sync info", async () => {
    const { result } = renderHook(() => useScalers("main"), { wrapper });
    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.kinds).toEqual(["Gcp", "K8s"]);
    expect(result.current.totalCount).toBe(3);
    expect(result.current.syncError).toBe("stale remote");
    expect(result.current.lastSynced).toBe("2026-12-17T10:00:00.000Z");
  });

  it("filters failingOnly via the failing flag, with hasFilters/clearAllFilters", async () => {
    const { result } = renderHook(() => useScalers("main"), { wrapper });
    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.hasFilters).toBe(false);

    act(() => result.current.setFailingOnly(true));
    await waitFor(() => expect(result.current.isFetching).toBe(false));
    expect(result.current.hasFilters).toBe(true);
    expect(result.current.scalers.map((s) => s.name)).toEqual(["a"]);

    act(() => result.current.clearAllFilters());
    expect(result.current.hasFilters).toBe(false);
    expect(result.current.failingOnly).toBe(false);
    expect(result.current.kindFilter).toBe("");
    expect(result.current.stateFilter).toBe("");
    expect(result.current.search).toBe("");
  });

  it("applies kind and state filters client-side", async () => {
    const { result } = renderHook(() => useScalers("main"), { wrapper });
    await waitFor(() => expect(result.current.isLoading).toBe(false));
    act(() => result.current.setKindFilter("K8s"));
    expect(result.current.scalers.map((s) => s.name)).toEqual(["b", "c"]);
    act(() => result.current.setStateFilter("UP"));
    expect(result.current.scalers).toEqual([]);
    expect(result.current.hasFilters).toBe(true);
  });
});
