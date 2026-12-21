export type UiMode = "classic" | "restyle";

declare global {
  interface Window {
    __SREPORTAL_UI__?: string;
  }
}

function normalizeUiMode(raw: string | undefined): UiMode {
  return raw?.trim().toLowerCase() === "restyle" ? "restyle" : "classic";
}

export function resolveUiMode(): UiMode {
  if (typeof window !== "undefined" && window.__SREPORTAL_UI__) {
    return normalizeUiMode(window.__SREPORTAL_UI__);
  }
  return normalizeUiMode(import.meta.env.VITE_SREPORTAL_UI);
}

/** Reports whether the restyle skin was applied to the document at bootstrap. */
export function isRestyleActive(): boolean {
  return document.documentElement.dataset.ui === "restyle";
}

export function applyUiMode(mode: UiMode): void {
  document.documentElement.dataset.ui = mode;
  if (mode === "restyle") {
    document.documentElement.classList.add("dark");
  }
}
