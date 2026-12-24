import { useQuery, useQueryClient } from "@tanstack/react-query";

import { iconNeedsLightInk } from "../domain/dns.types";
import { fetchBookmarkIconSvg } from "../infrastructure/bookmarkIconApi";
import { rasterizeSvg } from "../infrastructure/svgRaster";

/**
 * Whether a bookmark icon needs its light variant on the dark theme.
 * Best effort: on error, callers keep the standard icon. Call
 * `markLightMissing` when the light variant fails to load: every tile sharing
 * the icon then keeps the standard one.
 */
export function useIconNeedsLightInk(icon: string, enabled: boolean) {
  const queryClient = useQueryClient();
  const queryKey = ["bookmarkIconNeedsLightInk", icon];
  const { data, isPending } = useQuery({
    queryKey,
    queryFn: async ({ signal }) =>
      iconNeedsLightInk(
        await rasterizeSvg(await fetchBookmarkIconSvg(icon, signal)),
      ),
    enabled,
    staleTime: Infinity,
    // The tile stays blank while pending: fail fast, never poll or pause.
    retry: false,
    retryOnMount: false,
    refetchInterval: false,
    refetchOnWindowFocus: false,
    networkMode: "always",
  });
  return {
    needsLightInk: data === true,
    isPending,
    markLightMissing: () => queryClient.setQueryData(queryKey, false),
  };
}
