export type ScalerStateLabel = "DOWN" | "UP" | "IDLE";

/** Known scaler kinds; the API mapper keeps unknown kinds as raw strings. */
export type ScalerKind = "K8s" | "Gcp" | "Flow";

export interface ScalerResource {
  readonly kind: string;
  readonly namespace: string;
  readonly name: string;
  readonly detail: string;
}

export interface ScalerPeriod {
  readonly name: string;
  readonly type: string;
  readonly timezone: string;
  readonly recurring: boolean;
  readonly days: readonly string[];
  readonly start: string;
  readonly end: string;
  readonly once: boolean;
  readonly reverse: boolean;
  readonly gracePeriod: string;
  readonly approximate: boolean;
}

export interface ScalerStep {
  readonly name: string;
  readonly kind: string;
  readonly periodType: string;
  readonly periodName: string;
  readonly ready: string;
  readonly successCount: number;
  readonly failedCount: number;
  readonly failed: readonly ScalerResource[];
}

export interface Scaler {
  readonly portal: string;
  /** Known kinds are typed; an unknown server kind passes through as a string. */
  readonly kind: ScalerKind | (string & {});
  readonly name: string;
  readonly uid: string;
  readonly dryRun: boolean;
  readonly stale: boolean;
  readonly approximate: boolean;
  readonly generation: number;
  readonly observedGeneration: number;
  readonly ready: string;
  readonly readyReason: string;
  readonly readyMessage: string;
  readonly periodType: string;
  readonly periodName: string;
  readonly lastTransition: string;
  readonly nextTransition: string;
  readonly inWindow: boolean;
  readonly resourceTypes: readonly string[];
  readonly namespaces: readonly string[];
  readonly excludeNamespaces: readonly string[];
  readonly projectId: string;
  readonly region: string;
  readonly periods: readonly ScalerPeriod[];
  readonly success: readonly ScalerResource[];
  readonly failed: readonly ScalerResource[];
  readonly steps: readonly ScalerStep[];
  readonly successCount: number;
  readonly failedCount: number;
  /** Set when the periods could not be evaluated; schedule fields are empty. */
  readonly scheduleError: string;
  /** Server-side failure rule (failed rows, failing step, or Ready=False). */
  readonly failing: boolean;
  /** IANA zone of the period owning nextTransition; "" means UTC. */
  readonly nextTransitionTimezone: string;
}

export interface ScalerFilters {
  readonly search: string;
  readonly kind: string;
  readonly state: ScalerStateLabel | "";
  readonly failingOnly: boolean;
}

/** `down` / `up` (case-insensitive) from the current period type; anything else → IDLE. */
export function scalerStateLabel(periodType: string): ScalerStateLabel {
  const normalized = periodType.trim().toLowerCase();
  if (normalized === "down") return "DOWN";
  if (normalized === "up") return "UP";
  return "IDLE";
}

export function stepHasFailures(step: ScalerStep): boolean {
  return step.failedCount > 0 || step.failed.length > 0;
}

export function failingStepCount(scaler: Scaler): number {
  return scaler.steps.filter(stepHasFailures).length;
}

export function formatResourceRef(resource: ScalerResource): string {
  if (resource.namespace) return `${resource.namespace}/${resource.name}`;
  return resource.name;
}

function isIdlePeriodName(periodName: string): boolean {
  const name = periodName.trim().toLowerCase();
  return name === "" || name === "noaction";
}

function localDateKey(date: Date, timeZone: string): string {
  try {
    return date.toLocaleDateString("en-CA", { timeZone });
  } catch {
    return date.toLocaleDateString("en-CA", { timeZone: "UTC" });
  }
}

/**
 * IANA zone used to display the scaler clock. Resolution order:
 * 1. the current (non-idle) period's timezone;
 * 2. the server's `nextTransitionTimezone` (zone of the period owning the next change);
 * 3. UTC.
 * An empty zone always means UTC. Invalid IANA names are handled by the
 * formatters, which fall back to UTC.
 */
export function scalerClockTimeZone(scaler: Scaler): string {
  const current = scaler.periods.find(
    (period) => period.name === scaler.periodName,
  );
  if (current && !isIdlePeriodName(scaler.periodName)) {
    return current.timezone.trim() || "UTC";
  }
  return scaler.nextTransitionTimezone.trim() || "UTC";
}

/** Format the next change with weekday, and the date when it is not today. */
export function formatNextChange(
  iso: string,
  timeZone = "UTC",
  now = new Date(),
): string {
  const clock = formatClock(iso, timeZone);
  if (!clock) return "";
  const date = new Date(iso);
  const zone = timeZone.trim() || "UTC";
  const labels = (tz: string) => ({
    weekday: date.toLocaleDateString("en-GB", { weekday: "short", timeZone: tz }),
    dayMonth: date.toLocaleDateString("en-GB", {
      day: "numeric",
      month: "short",
      timeZone: tz,
    }),
  });
  let parts: { weekday: string; dayMonth: string };
  try {
    parts = labels(zone);
  } catch {
    parts = labels("UTC");
  }
  const { weekday, dayMonth } = parts;
  if (localDateKey(date, zone) === localDateKey(now, zone)) {
    return `${weekday} ${clock}`;
  }
  return `${weekday} ${dayMonth} ${clock}`;
}

/** Format an ISO instant as HH:mm in the given IANA timezone. */
export function formatClock(iso: string, timeZone = "UTC"): string {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  const zone = timeZone.trim() || "UTC";
  try {
    return date.toLocaleTimeString("en-GB", {
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
      timeZone: zone,
    });
  } catch {
    return date.toLocaleTimeString("en-GB", {
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
      timeZone: "UTC",
    });
  }
}

export function formatPeriodWindow(period: ScalerPeriod): string {
  const days =
    period.days.length === 0 || period.days.includes("all")
      ? "every day"
      : period.days.join(", ");
  const window =
    period.start || period.end ? `${period.start}–${period.end}` : "";
  const tz = period.timezone || "UTC";
  const bits = [period.name, period.type, tz];
  if (period.recurring) bits.push(days);
  if (window) bits.push(window);
  if (period.once) bits.push("once");
  if (period.reverse) bits.push("reverse");
  if (period.gracePeriod) bits.push(`grace ${period.gracePeriod}`);
  return bits.filter(Boolean).join(" · ");
}

export function filterScalers(
  scalers: readonly Scaler[],
  filters: ScalerFilters,
): Scaler[] {
  const search = filters.search.trim().toLowerCase();
  const state = filters.state;
  return scalers.filter((scaler) => {
    if (search && !scaler.name.toLowerCase().includes(search)) return false;
    if (filters.kind && scaler.kind !== filters.kind) return false;
    if (state && scalerStateLabel(scaler.periodType) !== state) return false;
    if (filters.failingOnly && !scaler.failing) return false;
    return true;
  });
}
