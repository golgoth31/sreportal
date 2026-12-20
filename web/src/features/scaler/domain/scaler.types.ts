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

/** Period type the scheduler acts on; the API keeps any other value raw. */
export type ScalerPeriodType = "up" | "down";

/** `up` / `down`, trimmed and case-insensitive; anything else → "". */
export function normalizePeriodType(type: string): ScalerPeriodType | "" {
  const normalized = type.trim().toLowerCase();
  return normalized === "up" || normalized === "down" ? normalized : "";
}

/** DOWN / UP from the current period type; anything else → IDLE. */
export function scalerStateLabel(periodType: string): ScalerStateLabel {
  const type = normalizePeriodType(periodType);
  if (type === "down") return "DOWN";
  if (type === "up") return "UP";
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

/** An empty name or `noaction` means no period is active. */
function isIdlePeriodName(periodName: string): boolean {
  const name = periodName.trim().toLowerCase();
  return name === "" || name === "noaction";
}

/** An empty IANA zone means UTC. */
function zoneOrUtc(timeZone: string): string {
  return timeZone.trim() || "UTC";
}

const zoneValidity = new Map<string, boolean>();

/**
 * True when Intl accepts the IANA zone (an empty zone is UTC). An invalid
 * zone is reported once on the console; callers must not hide it.
 */
export function isValidTimeZone(timeZone: string): boolean {
  const zone = zoneOrUtc(timeZone);
  const cached = zoneValidity.get(zone);
  if (cached !== undefined) return cached;
  let valid = true;
  try {
    new Intl.DateTimeFormat("en-GB", { timeZone: zone });
  } catch {
    valid = false;
    console.warn(`scaler: invalid timezone "${zone}", times are shown in UTC`);
  }
  zoneValidity.set(zone, valid);
  return valid;
}

/** Zone to format with: the given zone, or UTC when it is empty or invalid. */
function formatZone(timeZone: string): string {
  return isValidTimeZone(timeZone) ? zoneOrUtc(timeZone) : "UTC";
}

/** Zone as shown to the user: an invalid zone is flagged, not hidden. */
export function zoneLabel(timeZone: string): string {
  const zone = zoneOrUtc(timeZone);
  return isValidTimeZone(zone) ? zone : `UTC (invalid zone ${zone})`;
}

function stepsLabel(count: number): string {
  return `${count} step${count === 1 ? "" : "s"}`;
}

/** A Flow scaler orchestrates steps instead of targeting resources. */
export function isFlowScaler(scaler: Scaler): boolean {
  return scaler.kind === "Flow" || scaler.steps.length > 0;
}

/** The period named by `periodName`; undefined when no period is active. */
function currentPeriod(scaler: Scaler): ScalerPeriod | undefined {
  if (isIdlePeriodName(scaler.periodName)) return undefined;
  return scaler.periods.find((period) => period.name === scaler.periodName);
}

function parseInstant(iso: string): Date | undefined {
  if (!iso) return undefined;
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? undefined : date;
}

/** Calendar date as YYYY-MM-DD in the zone (UTC when invalid). */
function localDateKey(date: Date, timeZone: string): string {
  return date.toLocaleDateString("en-CA", { timeZone: formatZone(timeZone) });
}

/**
 * IANA zone used to display the scaler clock. Resolution order:
 * 1. the current (non-idle) period's timezone;
 * 2. the server's `nextTransitionTimezone` (zone of the period owning the next change);
 * 3. UTC.
 * An empty zone always means UTC. The formatters show an invalid IANA name
 * in UTC and flag it.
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
  const date = parseInstant(iso);
  if (!date) return "";
  const zone = formatZone(timeZone);
  const clock = formatClock(iso, zone);
  const weekday = date.toLocaleDateString("en-GB", {
    weekday: "short",
    timeZone: zone,
  });
  if (isSameClockDay(iso, zone, now)) return `${weekday} ${clock}`;
  const dayMonth = date.toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    timeZone: zone,
  });
  return `${weekday} ${dayMonth} ${clock}`;
}

const WEEKDAYS = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"] as const;

/** Server rule: a day is read on its first 3 lowercase letters. */
function dayKey(day: string): string {
  return day.trim().toLowerCase().slice(0, 3);
}

/** "all" (any case) matches every day. */
function isEveryDay(days: readonly string[]): boolean {
  return days.some((day) => dayKey(day) === "all");
}

/** Weekday index (0 = Sunday) of the instant in the zone. */
function weekdayIndex(date: Date, timeZone: string): number {
  const name = date
    .toLocaleDateString("en-US", { weekday: "short", timeZone })
    .toLowerCase();
  return WEEKDAYS.indexOf(name.slice(0, 3) as (typeof WEEKDAYS)[number]);
}

/** As on the server, an empty day list matches no day. */
function runsOnWeekday(period: ScalerPeriod, index: number): boolean {
  if (isEveryDay(period.days)) return true;
  return period.days.some((day) => dayKey(day) === WEEKDAYS[index]);
}

/** A fixed start is "YYYY-MM-DD HH:MM:SS"; keep "YYYY-MM-DD HH:MM". */
function fixedMinute(value: string): string {
  return value.trim().replace("T", " ").slice(0, 16);
}

/** The server reads a recurring end of 00:00 as 23:59:59, shown 23:59. */
function recurringEndClock(end: string): string {
  return end === "00:00" ? "23:59" : end;
}

/**
 * True when the period becomes active at the instant, following the server
 * schedule (internal/domain/scaler/schedule.go):
 * - a fixed window starts at its date and clock and ignores Reverse;
 * - a recurring window starts at its start clock on its days, unless empty;
 * - a reversed recurring period is active 00:00–start and end–24:00 on its
 *   days, so it is entered at its end clock, or at 00:00 when the day before
 *   is not one of its days.
 * Clocks are compared in the period zone; an invalid zone never matches.
 */
function periodEntersAt(period: ScalerPeriod, iso: string): boolean {
  const date = parseInstant(iso);
  if (!date || !isValidTimeZone(period.timezone)) return false;
  const zone = zoneOrUtc(period.timezone);
  const clock = formatClock(iso, zone);
  if (!period.recurring) {
    return (
      period.start !== "" &&
      `${localDateKey(date, zone)} ${clock}` === fixedMinute(period.start)
    );
  }
  const day = weekdayIndex(date, zone);
  if (!runsOnWeekday(period, day)) return false;
  const end = recurringEndClock(period.end);
  if (!period.reverse)
    return (
      period.start !== "" && period.start !== end && clock === period.start
    );
  if (period.start !== end && clock === end) return true;
  return (
    clock === "00:00" &&
    period.start !== "00:00" &&
    !runsOnWeekday(period, (day + 6) % 7)
  );
}

/**
 * Period entered at the next transition. Undefined when no period, or more
 * than one, enters at that instant: the verb would be a guess.
 */
function upcomingPeriod(scaler: Scaler): ScalerPeriod | undefined {
  const matches = scaler.periods.filter((period) =>
    periodEntersAt(period, scaler.nextTransition),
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
  const type = normalizePeriodType(upcomingPeriod(scaler)?.type ?? "");
  return type ? `next ${type}` : "";
}

function isSameClockDay(iso: string, timeZone: string, now: Date): boolean {
  const date = parseInstant(iso);
  if (!date) return false;
  return localDateKey(date, timeZone) === localDateKey(now, timeZone);
}

/** Shown when the server sends a next change that cannot be parsed. */
export const INVALID_NEXT_CHANGE = "next change: invalid time";

/**
 * Next-change label for a closed card: verb, clock, weekday/date, approx.
 * Empty when nothing is scheduled. A clock shown in UTC because the zone is
 * invalid ends with "UTC".
 */
export function formatScalerNextChange(
  scaler: Scaler,
  now = new Date(),
): string {
  if (!scaler.nextTransition) return "";
  if (!parseInstant(scaler.nextTransition)) return INVALID_NEXT_CHANGE;
  const zone = scalerClockTimeZone(scaler);
  const clock = formatClock(scaler.nextTransition, zone);
  const day = isSameClockDay(scaler.nextTransition, zone, now)
    ? clock
    : formatNextChange(scaler.nextTransition, zone, now);
  const when = isValidTimeZone(zone) ? day : `${day} UTC`;
  const verb = nextChangeVerb(scaler);
  const label = verb ? `${verb} ${when}` : when;
  return scaler.approximate ? `approx · ${label}` : label;
}

/** Closed-card counts: failing/total steps for a Flow, ok/failed rows otherwise. */
export function formatScalerCounts(scaler: Scaler): string {
  if (!isFlowScaler(scaler)) {
    // Non-Flow: the server's row counts are used as they are.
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
    period ? periodSchedule(period) : "",
    period ? zoneLabel(period.timezone) : "",
  ];
  return bits.filter(Boolean).join(" · ");
}

/** Format an ISO instant as HH:mm (00–23) in the zone; UTC when invalid. */
export function formatClock(iso: string, timeZone = "UTC"): string {
  const date = parseInstant(iso);
  if (!date) return "";
  return date.toLocaleTimeString("en-GB", {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    timeZone: formatZone(timeZone),
  });
}

function periodDays(period: ScalerPeriod): string {
  if (isEveryDay(period.days)) return "every day";
  if (period.days.length === 0) return "no days";
  return period.days.join(", ");
}

function periodClockRange(period: ScalerPeriod): string {
  return period.start || period.end ? `${period.start}–${period.end}` : "";
}

/** Days (recurring only) and clock range of the period. */
function periodSchedule(period: ScalerPeriod): string {
  return [period.recurring ? periodDays(period) : "", periodClockRange(period)]
    .filter(Boolean)
    .join(" ");
}

export function formatPeriodWindow(period: ScalerPeriod): string {
  const window = periodClockRange(period);
  const bits = [period.name, period.type, zoneLabel(period.timezone)];
  if (period.recurring) bits.push(periodDays(period));
  if (window) bits.push(window);
  if (period.once) bits.push("once");
  // A fixed window ignores Reverse.
  if (period.recurring && period.reverse) bits.push("reverse");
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
