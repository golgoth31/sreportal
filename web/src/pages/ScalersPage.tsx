import { useMemo } from "react";
import { useParams } from "react-router";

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
          {!isLoading && !error && (
            <span className="text-muted-foreground text-sm font-mono">
              {hasFilters
                ? `${filteredCount} / ${totalCount} scalers`
                : `${totalCount} scalers`}
            </span>
          )}
        </div>
      </div>

      <div className="flex gap-2 flex-wrap items-center">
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
          onValueChange={(v) => setStateFilter(v === ALL_VALUE ? "" : v)}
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
      </FilterBar>

      {error && <ErrorAlert title="Failed to load scalers" error={error} />}

      {!error && (
        <ScalerList
          scalers={scalers}
          isLoading={isLoading}
          hasFilters={hasFilters}
          onClearFilters={clearAllFilters}
        />
      )}
    </div>
  );
}
