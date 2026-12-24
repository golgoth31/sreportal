import { useQuery } from "@tanstack/react-query";

import { iconNeedsLightInk } from "../domain/dns.types";
import { fetchBookmarkIconSvg } from "../infrastructure/bookmarkIconApi";
import { rasterizeSvg } from "../infrastructure/svgRaster";

/**
 * Whether a bookmark icon needs its light variant on the dark theme.
 * Best effort: on error, callers keep the standard icon.
 */
export function useIconNeedsLightInk(icon: string, enabled: boolean) {
  return useQuery<boolean>({
    queryKey: ["bookmarkIconNeedsLightInk", icon],
    queryFn: async ({ signal }) =>
      iconNeedsLightInk(
        await rasterizeSvg(await fetchBookmarkIconSvg(icon, signal)),
      ),
    enabled,
    staleTime: Infinity,
    // The tile stays blank while pending: fail fast, never poll or pause.
    retry: false,
    refetchInterval: false,
    refetchOnWindowFocus: false,
    networkMode: "always",
  });
}
