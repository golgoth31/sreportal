import { bookmarkIconUrl } from "../domain/dns.types";

const ICON_TIMEOUT_MS = 3_000;

/** Fetches the standard SVG of a selfh.st icon. Rejects on 404 or timeout. */
export async function fetchBookmarkIconSvg(
  icon: string,
  signal: AbortSignal,
): Promise<string> {
  const response = await fetch(bookmarkIconUrl(icon, "svg"), {
    signal: AbortSignal.any([signal, AbortSignal.timeout(ICON_TIMEOUT_MS)]),
  });
  if (!response.ok) {
    throw new Error(`icon ${icon}: HTTP ${response.status}`);
  }
  return response.text();
}
