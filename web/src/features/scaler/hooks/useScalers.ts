import { useQuery } from "@tanstack/react-query";
import { useCallback, useMemo, useState } from "react";

import {
  filterScalers,
  type Scaler,
  type ScalerStateLabel,
} from "../domain/scaler.types";
import { listScalers } from "../infrastructure/scalerApi";

const EMPTY: Scaler[] = [];
const NO_SYNC_ERROR = "";

export function useScalers(portal: string) {
  const [search, setSearch] = useState("");
  const [kindFilter, setKindFilter] = useState("");
  const [stateFilter, setStateFilter] = useState<ScalerStateLabel | "">("");
  const [failingOnly, setFailingOnly] = useState(false);

  // search and failingOnly are sent to the server (and are part of the query
  // key); kind and state are client-only because the kind dropdown must list
  // every kind and state is derived from the period type. search/failingOnly
  // are re-applied in filterScalers as cheap, idempotent defence: the list is
  // then correct for the current inputs even if a response (e.g. an older
  // server) ignores them. failingOnly uses the server-computed `failing` flag.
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

  const scalers = query.data?.scalers ?? EMPTY;
  const syncError = query.data?.syncError ?? NO_SYNC_ERROR;
  const lastSynced = query.data?.lastSynced ?? "";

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
    syncError,
    lastSynced,
    hasData: query.data !== undefined,
    totalCount: scalers.length,
    filteredCount: filtered.length,
    isLoading: query.isLoading,
    isFetching: query.isFetching,
    error: query.error,
    /** Epoch ms of the last successful fetch; 0 before the first one. */
    dataUpdatedAt: query.dataUpdatedAt,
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
