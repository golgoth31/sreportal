import { useQuery } from "@tanstack/react-query";
import { useCallback, useMemo, useState } from "react";

import {
  filterScalers,
  type Scaler,
} from "../domain/scaler.types";
import { listScalers } from "../infrastructure/scalerApi";

const EMPTY: Scaler[] = [];

export function useScalers(portal: string) {
  const [search, setSearch] = useState("");
  const [kindFilter, setKindFilter] = useState("");
  const [stateFilter, setStateFilter] = useState("");
  const [failingOnly, setFailingOnly] = useState(false);

  const query = useQuery({
    queryKey: ["scalers", portal, search, failingOnly],
    queryFn: () =>
      listScalers(portal, {
        search,
        failingOnly,
      }),
    staleTime: 30_000,
    refetchInterval: 30_000,
  });

  const scalers = query.data ?? EMPTY;

  const filtered = useMemo(
    () =>
      filterScalers(scalers, {
        search,
        kind: kindFilter,
        state: stateFilter,
        failingOnly,
      }),
    [scalers, search, kindFilter, stateFilter, failingOnly],
  );

  const kinds = useMemo(
    () => [...new Set(scalers.map((s) => s.kind).filter(Boolean))].sort(),
    [scalers],
  );

  const clearAllFilters = useCallback(() => {
    setSearch("");
    setKindFilter("");
    setStateFilter("");
    setFailingOnly(false);
  }, []);

  const hasFilters =
    search !== "" || kindFilter !== "" || stateFilter !== "" || failingOnly;

  return {
    scalers: filtered,
    kinds,
    totalCount: scalers.length,
    filteredCount: filtered.length,
    isLoading: query.isLoading,
    isFetching: query.isFetching,
    error: query.error,
    search,
    kindFilter,
    stateFilter,
    failingOnly,
    hasFilters,
    setSearch,
    setKindFilter,
    setStateFilter,
    setFailingOnly,
    clearAllFilters,
    refetch: query.refetch,
  };
}
