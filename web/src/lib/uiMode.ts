export type UiMode = "classic" | "restyle";

declare global {
  interface Window {
    __SREPORTAL_UI__?: string;
  }
}

/** Maps a raw value to a UI mode; empty means classic, unknown warns and means classic. */
export function normalizeUiMode(raw: string | undefined): UiMode {
  const value = raw?.trim().toLowerCase() ?? "";
  if (value === "restyle") return "restyle";
  if (value !== "" && value !== "classic") {
    console.warn(`[sreportal] unknown UI mode "${raw}", falling back to classic`);
  }
  return "classic";
}

/**
 * Resolves the UI mode: the server-injected window.__SREPORTAL_UI__ wins,
 * then the build-time VITE_SREPORTAL_UI.
 */
export function resolveUiMode(): UiMode {
  if (typeof window !== "undefined" && window.__SREPORTAL_UI__) {
    return normalizeUiMode(window.__SREPORTAL_UI__);
  }
  return normalizeUiMode(import.meta.env.VITE_SREPORTAL_UI);
}

/**
 * Reports whether the restyle skin is active on the document, i.e. whether
 * html[data-ui="restyle"] is set (by the server-injected script or applyUiMode()).
 */
export function isRestyleActive(): boolean {
  return document.documentElement.dataset.ui === "restyle";
}

export function applyUiMode(mode: UiMode): void {
  document.documentElement.dataset.ui = mode;
  if (mode === "restyle") {
    document.documentElement.classList.add("dark");
  }
}
