import { useCallback, useMemo } from "react";
import { useParams } from "react-router";

import { PageRefreshButton } from "@/components/PageRefreshButton";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { ErrorAlert } from "@/components/ErrorAlert";
import { FilterBar, type ActiveFilter } from "@/components/FilterBar";
import { useDns } from "@/features/dns/hooks/useDns";
import { BookmarkGrid } from "@/features/dns/ui/BookmarkGrid";
import { FqdnGroupList } from "@/features/dns/ui/FqdnGroupList";
import { usePortals } from "@/features/portal/hooks/usePortals";

const ALL_GROUPS_VALUE = "__all__";

export function LinksPage() {
  const { portalName = "main" } = useParams<{ portalName: string }>();
  const {
    groupedByGroup,
    bookmarks,
    groups,
    totalCount,
    filteredCount,
    isLoading,
    isFetching,
    error,
    searchTerm,
    groupFilter,
    setSearchTerm,
    setGroupFilter,
    clearFilters,
    refetch: refetchDns,
  } = useDns(portalName);

  const {
    refetch: refetchPortals,
    isFetching: portalsFetching,
  } = usePortals();

  const handleRefresh = useCallback(() => {
    void Promise.all([refetchDns(), refetchPortals()]);
  }, [refetchDns, refetchPortals]);
  const hasFilters = searchTerm !== "" || groupFilter !== "";

  const activeFilters = useMemo((): ActiveFilter[] => {
    const filters: ActiveFilter[] = [];
    if (searchTerm) {
      filters.push({
        label: "search",
        value: searchTerm,
        onRemove: () => setSearchTerm(""),
      });
    }
    if (groupFilter) {
      filters.push({
        label: "group",
        value: groupFilter,
        onRemove: () => setGroupFilter(""),
      });
    }
    return filters;
  }, [searchTerm, groupFilter, setSearchTerm, setGroupFilter]);

  return (
    <div className="max-w-screen-xl mx-auto px-4 py-6 space-y-6">
      {/* Page header */}
      <div className="flex items-center justify-between gap-4 flex-wrap">
        <h1 className="font-display text-3xl tracking-tight">
          DNS <span className="text-primary">Links</span>
        </h1>

        <div className="flex items-center gap-2 ml-auto flex-wrap justify-end">
          <PageRefreshButton
            onRefresh={handleRefresh}
            isFetching={isFetching || portalsFetching}
          />
          {/* Stats */}
          {!isLoading && !error && (
            <span className="text-muted-foreground text-sm">
              {hasFilters
                ? `${filteredCount} of ${totalCount} FQDNs`
                : `${totalCount} FQDNs`}
            </span>
          )}
        </div>
      </div>

      {/* Filters */}
      <FilterBar
        searchValue={searchTerm}
        searchPlaceholder="Search FQDNs…"
        searchAriaLabel="Search FQDNs"
        onSearchChange={setSearchTerm}
        hasFilters={hasFilters}
        onClearFilters={clearFilters}
        activeFilters={activeFilters}
      >
        <Select
          value={groupFilter || ALL_GROUPS_VALUE}
          onValueChange={(v) =>
            setGroupFilter(v === ALL_GROUPS_VALUE ? "" : v)
          }
        >
          <SelectTrigger className="w-48" aria-label="Filter by group">
            <SelectValue placeholder="All groups" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL_GROUPS_VALUE}>All groups</SelectItem>
            {groups.map((g) => (
              <SelectItem key={g} value={g}>
                {g}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </FilterBar>

      {/* Error state */}
      {error && <ErrorAlert title="Failed to load FQDNs" error={error} />}

      {!error && !isLoading && <BookmarkGrid fqdns={bookmarks} />}

      {/* FQDN groups */}
      {!error && (
        <FqdnGroupList
          groups={groupedByGroup}
          isLoading={isLoading}
          hasFilters={hasFilters}
          onClearFilters={clearFilters}
        />
      )}
    </div>
  );
}
