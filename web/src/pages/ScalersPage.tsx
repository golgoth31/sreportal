import { useMemo } from "react";
import { useParams } from "react-router";

import { AlertTriangleIcon } from "lucide-react";

import { ErrorAlert } from "@/components/ErrorAlert";
import { FilterBar, type ActiveFilter } from "@/components/FilterBar";
import { PageRefreshButton } from "@/components/PageRefreshButton";
import { Badge } from "@/components/ui/badge";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useScalers } from "@/features/scaler/hooks/useScalers";
import type { ScalerStateLabel } from "@/features/scaler/domain/scaler.types";
import { ScalerList } from "@/features/scaler/ui/ScalerList";
import { cn } from "@/lib/utils";

const ALL_VALUE = "__all__";

export function ScalersPage() {
  const { portalName = "main" } = useParams<{ portalName: string }>();
  const {
    scalers,
    kinds,
    isLoading,
    isFetching,
    error,
    search,
    setSearch,
    kindFilter,
    setKindFilter,
    stateFilter,
    setStateFilter,
    failingOnly,
    setFailingOnly,
    filteredCount,
    totalCount,
    hasFilters,
    clearAllFilters,
    refetch,
    syncError,
    lastSynced,
    hasData,
    dataUpdatedAt,
  } = useScalers(portalName);

  const activeFilters = useMemo((): ActiveFilter[] => {
    const filters: ActiveFilter[] = [];
    if (search) filters.push({ label: "search", value: search, onRemove: () => setSearch("") });
    if (kindFilter)
      filters.push({ label: "kind", value: kindFilter, onRemove: () => setKindFilter("") });
    if (stateFilter)
      filters.push({ label: "state", value: stateFilter, onRemove: () => setStateFilter("") });
    if (failingOnly)
      filters.push({
        label: "status",
        value: "failing only",
        onRemove: () => setFailingOnly(false),
      });
    return filters;
  }, [
    search,
    kindFilter,
    stateFilter,
    failingOnly,
    setSearch,
    setKindFilter,
    setStateFilter,
    setFailingOnly,
  ]);

  return (
    <div className="max-w-screen-xl mx-auto px-4 py-6 space-y-6">
      <div className="flex items-center justify-between gap-4 flex-wrap">
        <h1 className="font-display text-3xl tracking-tight">
          Scaler <span className="italic text-primary">schedules</span>
        </h1>
        <div className="flex items-center gap-2 ml-auto flex-wrap justify-end">
          <PageRefreshButton onRefresh={() => void refetch()} isFetching={isFetching} />
          {!isLoading && hasData && (
            <span className="text-muted-foreground text-sm font-mono">
              {hasFilters
                ? `${filteredCount} / ${totalCount} scalers`
                : `${totalCount} scalers`}
            </span>
          )}
        </div>
      </div>

      <FilterBar
        searchValue={search}
        searchPlaceholder="Search scalers…"
        searchAriaLabel="Search scalers"
        onSearchChange={setSearch}
        hasFilters={hasFilters}
        onClearFilters={clearAllFilters}
        activeFilters={activeFilters}
      >
        <Select
          value={kindFilter || ALL_VALUE}
          onValueChange={(v) => setKindFilter(v === ALL_VALUE ? "" : v)}
        >
          <SelectTrigger className="w-36" aria-label="Filter by kind">
            <SelectValue placeholder="Kind" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL_VALUE}>All kinds</SelectItem>
            {kinds.map((kind) => (
              <SelectItem key={kind} value={kind}>
                {kind}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Select
          value={stateFilter || ALL_VALUE}
          onValueChange={(v) => setStateFilter(v === ALL_VALUE ? "" : (v as ScalerStateLabel))}
        >
          <SelectTrigger className="w-36" aria-label="Filter by state">
            <SelectValue placeholder="State" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL_VALUE}>All states</SelectItem>
            <SelectItem value="DOWN">DOWN</SelectItem>
            <SelectItem value="UP">UP</SelectItem>
            <SelectItem value="IDLE">IDLE</SelectItem>
          </SelectContent>
        </Select>
        <Badge
          variant="outline"
          role="button"
          aria-pressed={failingOnly}
          tabIndex={0}
          className={cn(
            "cursor-pointer transition-colors",
            failingOnly
              ? "border-destructive/50 bg-destructive/10 text-destructive"
              : "border-border text-muted-foreground",
          )}
          onClick={() => setFailingOnly(!failingOnly)}
          onKeyDown={(e) => {
            if (e.key === "Enter" || e.key === " ") setFailingOnly(!failingOnly);
          }}
        >
          failing only
        </Badge>
      </FilterBar>

      {/* A failed poll keeps the cached list visible below the alert. */}
      {error && (
        <ErrorAlert
          title={
            hasData
              ? `Refresh failed: showing scalers from ${formatTime(dataUpdatedAt)}`
              : "Failed to load scalers"
          }
          error={error}
        />
      )}

      {syncError && (
        <div
          role="alert"
          className="flex items-start gap-3 rounded-lg border border-amber-500/40 bg-amber-500/5 px-4 py-3 text-amber-700 dark:text-amber-400"
        >
          <AlertTriangleIcon className="size-5 shrink-0 mt-0.5" />
          <div className="min-w-0">
            <p className="font-medium text-sm">Scaler data may be incomplete</p>
            <p className="text-xs mt-0.5 opacity-80 font-mono break-words">
              {syncError}
            </p>
            <p className="text-xs mt-0.5 opacity-80">
              {lastSyncedLabel(lastSynced)}
            </p>
          </div>
        </div>
      )}

      {(!error || hasData) && (
        <ScalerList
          scalers={scalers}
          isLoading={isLoading}
          hasFilters={hasFilters}
          onClearFilters={clearAllFilters}
          syncError={syncError}
        />
      )}
    </div>
  );
}

function formatTime(epochMs: number): string {
  return epochMs > 0 ? new Date(epochMs).toLocaleString() : "an earlier fetch";
}

function lastSyncedLabel(iso: string): string {
  const date = iso ? new Date(iso) : undefined;
  if (!date || Number.isNaN(date.getTime())) return "Last sync time unavailable";
  return `Last synced ${date.toLocaleString()}`;
}
