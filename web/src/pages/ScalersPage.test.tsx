import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Scaler } from "@/features/scaler/domain/scaler.types";

const { useScalersMock } = vi.hoisted(() => ({ useScalersMock: vi.fn() }));
vi.mock("@/features/scaler/hooks/useScalers", () => ({
  useScalers: useScalersMock,
}));

import { ScalersPage } from "./ScalersPage";

const card = { name: "nightly", kind: "K8s", periodType: "down", periodName: "night", periods: [], steps: [], success: [], failed: [], resourceTypes: [], namespaces: [], excludeNamespaces: [], ready: "True", scheduleError: "", nextTransition: "", nextTransitionTimezone: "", successCount: 0, failedCount: 0, dryRun: false, stale: false, approximate: false } as unknown as Scaler;

function state(over: Record<string, unknown> = {}) {
  return {
    scalers: [],
    kinds: [],
    isLoading: false,
    isFetching: false,
    error: null,
    search: "",
    kindFilter: "",
    stateFilter: "",
    failingOnly: false,
    hasFilters: false,
    setSearch: vi.fn(),
    setKindFilter: vi.fn(),
    setStateFilter: vi.fn(),
    setFailingOnly: vi.fn(),
    clearAllFilters: vi.fn(),
    refetch: vi.fn(),
    syncError: "",
    lastSynced: "",
    hasData: true,
    dataUpdatedAt: 0,
    totalCount: 0,
    filteredCount: 0,
    ...over,
  };
}

function renderPage(over: Record<string, unknown>) {
  useScalersMock.mockReturnValue(state(over));
  return render(
    <MemoryRouter>
      <ScalersPage />
    </MemoryRouter>,
  );
}

afterEach(cleanup);

describe("ScalersPage", () => {
  it("shows the loading skeleton", () => {
    renderPage({ isLoading: true, hasData: false });
    expect(screen.getByLabelText("Loading scalers")).toBeInTheDocument();
  });

  it("shows an error with no cached data", () => {
    renderPage({ error: new Error("boom"), hasData: false });
    expect(screen.getByText("Failed to load scalers")).toBeInTheDocument();
    expect(screen.getByText("boom")).toBeInTheDocument();
    expect(screen.queryByText(/No scalers are routed/)).not.toBeInTheDocument();
  });

  it("shows the empty state", () => {
    renderPage({});
    expect(
      screen.getByText("No scalers are routed to this portal."),
    ).toBeInTheDocument();
  });

  it("shows the sync-error banner and unavailable empty state", () => {
    renderPage({
      syncError: "CRDs not installed",
      lastSynced: "2026-12-17T10:00:00.000Z",
    });
    expect(screen.getByText("CRDs not installed")).toBeInTheDocument();
    expect(screen.getByText(/Last synced/)).toBeInTheDocument();
    expect(
      screen.getByText("Scaler data unavailable: CRDs not installed"),
    ).toBeInTheDocument();
  });

  it("keeps the cached list above a refetch error", () => {
    renderPage({
      error: new Error("poll failed"),
      scalers: [card],
      totalCount: 1,
      filteredCount: 1,
    });
    expect(screen.getByText("poll failed")).toBeInTheDocument();
    expect(screen.getByText("nightly")).toBeInTheDocument();
  });

  it("marks the cached list as stale when a refresh fails", () => {
    const at = Date.parse("2026-12-17T10:00:00Z");
    renderPage({
      error: new Error("poll failed"),
      scalers: [card],
      dataUpdatedAt: at,
    });
    expect(
      screen.getByText(
        `Refresh failed: showing scalers from ${new Date(at).toLocaleString()}`,
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText("Failed to load scalers")).not.toBeInTheDocument();
  });

  it("does not print Invalid Date for a bad sync time", () => {
    renderPage({ syncError: "CRDs not installed", lastSynced: "garbage" });
    expect(screen.getByText("Last sync time unavailable")).toBeInTheDocument();
    expect(screen.queryByText(/Invalid Date/)).not.toBeInTheDocument();
  });

  it("toggles failing only on click, Enter and Space", () => {
    const setFailingOnly = vi.fn();
    renderPage({ setFailingOnly });
    const failing = screen.getByRole("button", { name: "failing only" });
    expect(failing).toHaveAttribute("aria-pressed", "false");
    fireEvent.click(failing);
    fireEvent.keyDown(failing, { key: "Enter" });
    fireEvent.keyDown(failing, { key: " " });
    expect(setFailingOnly).toHaveBeenCalledTimes(3);
    expect(setFailingOnly).toHaveBeenNthCalledWith(1, true);
  });

  it("shows failing only as pressed when it is on", () => {
    renderPage({ failingOnly: true, setFailingOnly: vi.fn() });
    expect(
      screen.getByRole("button", { name: "failing only" }),
    ).toHaveAttribute("aria-pressed", "true");
  });

  it("puts failing only on the same filter row as search", () => {
    renderPage({});
    const search = screen.getByLabelText("Search scalers");
    const failing = screen.getByRole("button", { name: "failing only" });
    expect(
      search.compareDocumentPosition(failing) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(failing.closest("div")?.contains(search)).toBe(true);
  });
});
