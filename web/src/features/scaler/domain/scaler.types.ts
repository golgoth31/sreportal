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

/** An empty IANA zone means UTC. */
function zoneOrUtc(timeZone: string): string {
  return timeZone.trim() || "UTC";
}

function stepsLabel(count: number): string {
  return `${count} step${count === 1 ? "" : "s"}`;
}

/** A Flow scaler orchestrates steps instead of targeting resources. */
export function isFlowScaler(scaler: Scaler): boolean {
  return scaler.kind === "Flow" || scaler.steps.length > 0;
}

/** The period named by `periodName`, unless the scaler is idle. */
function currentPeriod(scaler: Scaler): ScalerPeriod | undefined {
  if (isIdlePeriodName(scaler.periodName)) return undefined;
  return scaler.periods.find((period) => period.name === scaler.periodName);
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
  const current = currentPeriod(scaler);
  return zoneOrUtc(current ? current.timezone : scaler.nextTransitionTimezone);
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
  const zone = zoneOrUtc(timeZone);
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
  if (isSameClockDay(iso, zone, now)) {
    return `${weekday} ${clock}`;
  }
  return `${weekday} ${dayMonth} ${clock}`;
}

/**
 * Clock at which the period becomes active. A reversed recurring period is
 * active outside its window, so it is entered at its end clock. A fixed
 * window ignores Reverse.
 */
function periodEntryClock(period: ScalerPeriod): string {
  return period.recurring && period.reverse ? period.end : period.start;
}

function weekdayKey(iso: string, timeZone: string): string {
  const date = new Date(iso);
  const format = (tz: string) =>
    date.toLocaleDateString("en-US", { weekday: "short", timeZone: tz });
  try {
    return format(timeZone).slice(0, 3).toLowerCase();
  } catch {
    return format("UTC").slice(0, 3).toLowerCase();
  }
}

/** Days match on their first 3 lowercase letters, as on the server. */
function periodRunsOn(period: ScalerPeriod, iso: string): boolean {
  if (!period.recurring) return true;
  if (period.days.length === 0) return true;
  const day = weekdayKey(iso, zoneOrUtc(period.timezone));
  return period.days.some((d) => {
    const key = d.trim().slice(0, 3).toLowerCase();
    return key === "all" || key === day;
  });
}

function periodEntryMatches(period: ScalerPeriod, iso: string): boolean {
  const clock = periodEntryClock(period);
  if (!iso || !clock) return false;
  if (formatClock(iso, zoneOrUtc(period.timezone)) !== clock) return false;
  return periodRunsOn(period, iso);
}

/**
 * Period entered at the next transition. Undefined when no period, or more
 * than one, starts at that instant: the verb would be a guess.
 */
function upcomingPeriod(scaler: Scaler): ScalerPeriod | undefined {
  if (!scaler.nextTransition) return undefined;
  const matches = scaler.periods.filter((period) =>
    periodEntryMatches(period, scaler.nextTransition),
  );
  return matches.length === 1 ? matches[0] : undefined;
}

function contextPeriod(scaler: Scaler): ScalerPeriod | undefined {
  return currentPeriod(scaler) ?? upcomingPeriod(scaler) ?? scaler.periods[0];
}

function nextChangeVerb(scaler: Scaler): string {
  const state = scalerStateLabel(scaler.periodType);
  if (state === "DOWN") return "back";
  if (state === "UP") return "down";
  const type = upcomingPeriod(scaler)?.type.trim().toLowerCase() ?? "";
  if (type === "down") return "next down";
  if (type === "up") return "next up";
  return "";
}

function isSameClockDay(iso: string, timeZone: string, now: Date): boolean {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return false;
  const zone = zoneOrUtc(timeZone);
  return localDateKey(date, zone) === localDateKey(now, zone);
}

/** Next-change label for a closed card: verb, clock, weekday/date, approx. */
export function formatScalerNextChange(
  scaler: Scaler,
  now = new Date(),
): string {
  const zone = scalerClockTimeZone(scaler);
  const clock = formatClock(scaler.nextTransition, zone);
  if (!clock) return "";
  const when = isSameClockDay(scaler.nextTransition, zone, now)
    ? clock
    : formatNextChange(scaler.nextTransition, zone, now);
  const verb = nextChangeVerb(scaler);
  const label = verb ? `${verb} ${when}` : when;
  return scaler.approximate ? `approx · ${label}` : label;
}

/** Closed-card counts: failing/total steps for a Flow, ok/failed rows otherwise. */
export function formatScalerCounts(scaler: Scaler): string {
  // Server counts are authoritative (a Flow sums its steps).
  if (!isFlowScaler(scaler)) {
    return `${scaler.successCount} ok · ${scaler.failedCount} failed`;
  }
  const failing = failingStepCount(scaler);
  return failing > 0
    ? `${stepsLabel(failing)} failing`
    : stepsLabel(scaler.steps.length);
}

/** Closed-card context: kind, targets, window, timezone. */
export function formatScalerContext(scaler: Scaler): string {
  const period = contextPeriod(scaler);
  const bits = [
    scaler.kind,
    isFlowScaler(scaler)
      ? stepsLabel(scaler.steps.length)
      : scaler.resourceTypes.join(", "),
    scaler.namespaces.length > 0
      ? scaler.namespaces.join(", ")
      : [scaler.projectId, scaler.region].filter(Boolean).join(" · "),
    period ? [periodDays(period), periodClockRange(period)].filter(Boolean).join(" ") : "",
    period ? zoneOrUtc(period.timezone) : "",
  ];
  return bits.filter(Boolean).join(" · ");
}

/** Format an ISO instant as HH:mm in the given IANA timezone. */
export function formatClock(iso: string, timeZone = "UTC"): string {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  const zone = zoneOrUtc(timeZone);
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

function periodDays(period: ScalerPeriod): string {
  return period.days.length === 0 || period.days.includes("all")
    ? "every day"
    : period.days.join(", ");
}

function periodClockRange(period: ScalerPeriod): string {
  return period.start || period.end ? `${period.start}–${period.end}` : "";
}

export function formatPeriodWindow(period: ScalerPeriod): string {
  const days = periodDays(period);
  const window = periodClockRange(period);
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
