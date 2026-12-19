export type ScalerStateLabel = "DOWN" | "UP" | "IDLE";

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
  readonly kind: string;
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
}

export interface ScalerFilters {
  readonly search: string;
  readonly kind: string;
  readonly state: string;
  readonly failingOnly: boolean;
}

/** `down` / `up` from the current period type; `noaction` or empty → IDLE. */
export function scalerStateLabel(periodType: string): ScalerStateLabel {
  const normalized = periodType.trim().toLowerCase();
  if (normalized === "down") return "DOWN";
  if (normalized === "up") return "UP";
  return "IDLE";
}

export function stepHasFailures(step: ScalerStep): boolean {
  return step.failedCount > 0 || step.failed.length > 0;
}

/** Flow failures live on steps; card-level failed is often empty. */
export function scalerHasFailures(scaler: Scaler): boolean {
  if (scaler.failedCount > 0 || scaler.failed.length > 0) return true;
  return scaler.steps.some(stepHasFailures);
}

export function scalerFailedCount(scaler: Scaler): number {
  if (scaler.steps.length > 0) {
    return scaler.steps.reduce(
      (sum, step) => sum + Math.max(step.failedCount, step.failed.length),
      0,
    );
  }
  return Math.max(scaler.failedCount, scaler.failed.length);
}

export function scalerSuccessCount(scaler: Scaler): number {
  if (scaler.steps.length > 0) {
    return scaler.steps.reduce((sum, step) => sum + step.successCount, 0);
  }
  return Math.max(scaler.successCount, scaler.success.length);
}

export function failingStepCount(scaler: Scaler): number {
  return scaler.steps.filter(stepHasFailures).length;
}

export function formatResourceRef(resource: ScalerResource): string {
  if (resource.namespace) return `${resource.namespace}/${resource.name}`;
  return resource.name;
}

/** Empty period timezone is UTC, matching spec 8.4. */
export function scalerClockTimeZone(scaler: Scaler): string {
  const current = scaler.periods.find(
    (period) => period.name === scaler.periodName && period.timezone,
  );
  if (current?.timezone) return current.timezone;
  const named = scaler.periods.find((period) => period.timezone);
  return named?.timezone || "UTC";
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
  const state = filters.state.trim().toUpperCase();
  return scalers.filter((scaler) => {
    if (search && !scaler.name.toLowerCase().includes(search)) return false;
    if (filters.kind && scaler.kind !== filters.kind) return false;
    if (state && scalerStateLabel(scaler.periodType) !== state) return false;
    if (filters.failingOnly && !scalerHasFailures(scaler)) return false;
    return true;
  });
}
