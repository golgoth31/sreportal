// Pure UI mode parsing shared by the browser bundle (uiMode.ts) and the Vite
// dev plugin (vite.config.ts). Mirrors ParseUIMode in internal/webserver/ui_mode.go.
// No DOM or Vite APIs here: this file is type-checked by both tsconfig projects.

export type UiMode = "classic" | "restyle";

export interface ParsedUiMode {
  mode: UiMode;
  /** False only for a non-empty value that is neither classic nor restyle. */
  known: boolean;
}

/** Case-insensitive, whitespace-trimmed; empty and unknown values mean classic. */
export function parseUiMode(raw: string | undefined): ParsedUiMode {
  const value = raw?.trim().toLowerCase() ?? "";
  if (value === "restyle") return { mode: "restyle", known: true };
  return { mode: "classic", known: value === "" || value === "classic" };
}

export interface EnvUiMode extends ParsedUiMode {
  /** Variable the value came from, or undefined when neither is set. */
  source?: "SREPORTAL_UI" | "VITE_SREPORTAL_UI";
  raw: string;
}

/**
 * Picks the dev UI mode from an environment map: SREPORTAL_UI wins over
 * VITE_SREPORTAL_UI; values that are empty after trimming are skipped.
 */
export function resolveUiModeFromEnv(env: Record<string, string | undefined>): EnvUiMode {
  for (const source of ["SREPORTAL_UI", "VITE_SREPORTAL_UI"] as const) {
    const raw = env[source]?.trim() ?? "";
    if (raw !== "") return { ...parseUiMode(raw), source, raw };
  }
  return { mode: "classic", known: true, raw: "" };
}
