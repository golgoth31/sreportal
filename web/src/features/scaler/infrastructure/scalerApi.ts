import { create } from "@bufbuild/protobuf";
import { createClient } from "@connectrpc/connect";
import { createGrpcWebTransport } from "@connectrpc/connect-web";

import {
  ListScalersRequestSchema,
  ScalerService,
  type Scaler as ProtoScaler,
  type ScalerPeriod as ProtoPeriod,
  type ScalerResource as ProtoResource,
  type ScalerStep as ProtoStep,
} from "@/gen/sreportal/v1/scaler_pb";
import type {
  Scaler,
  ScalerPeriod,
  ScalerResource,
  ScalerStep,
} from "../domain/scaler.types";

const transport = createGrpcWebTransport({ baseUrl: window.location.origin });
const client = createClient(ScalerService, transport);

/**
 * ISO string of a protobuf Timestamp; "" when it is missing. A value out of
 * the Date range is reported on the console and also gives "", so one bad
 * row cannot fail the whole list.
 */
export function timestampToIso(
  ts: { seconds?: bigint; nanos?: number } | undefined,
): string {
  if (ts == null || ts.seconds == null) return "";
  const ms = Number(ts.seconds) * 1000 + (ts.nanos ?? 0) / 1e6;
  const date = new Date(ms);
  if (Number.isNaN(date.getTime())) {
    console.warn(`scaler: timestamp out of range (seconds=${ts.seconds})`);
    return "";
  }
  return date.toISOString();
}

function toDomainResource(r: ProtoResource): ScalerResource {
  return {
    kind: r.kind,
    namespace: r.namespace,
    name: r.name,
    detail: r.detail,
  };
}

function toDomainPeriod(p: ProtoPeriod): ScalerPeriod {
  return {
    name: p.name,
    type: p.type,
    timezone: p.timezone,
    recurring: p.recurring,
    days: [...p.days],
    start: p.start,
    end: p.end,
    once: p.once,
    reverse: p.reverse,
    gracePeriod: p.gracePeriod,
    approximate: p.approximate,
  };
}

function toDomainStep(s: ProtoStep): ScalerStep {
  return {
    name: s.name,
    kind: s.kind,
    periodType: s.periodType,
    periodName: s.periodName,
    ready: s.ready,
    successCount: s.successCount,
    failedCount: s.failedCount,
    failed: s.failed.map(toDomainResource),
  };
}

export function toDomainScaler(s: ProtoScaler): Scaler {
  return {
    portal: s.portal,
    // Unknown kinds pass through as raw strings (typed ScalerKind | string).
    kind: s.kind,
    name: s.name,
    uid: s.uid,
    dryRun: s.dryRun,
    stale: s.stale,
    approximate: s.approximate,
    generation: Number(s.generation),
    observedGeneration: Number(s.observedGeneration),
    ready: s.ready,
    readyReason: s.readyReason,
    readyMessage: s.readyMessage,
    periodType: s.periodType,
    periodName: s.periodName,
    lastTransition: timestampToIso(s.lastTransition),
    nextTransition: timestampToIso(s.nextTransition),
    inWindow: s.inWindow,
    resourceTypes: [...s.resourceTypes],
    namespaces: [...s.namespaces],
    excludeNamespaces: [...s.excludeNamespaces],
    projectId: s.projectId,
    region: s.region,
    periods: s.periods.map(toDomainPeriod),
    success: s.success.map(toDomainResource),
    failed: s.failed.map(toDomainResource),
    steps: s.steps.map(toDomainStep),
    successCount: s.successCount,
    failedCount: s.failedCount,
    scheduleError: s.scheduleError,
    failing: s.failing,
    nextTransitionTimezone: s.nextTransitionTimezone,
  };
}

export interface ListScalersOptions {
  readonly search?: string;
  readonly failingOnly?: boolean;
}

export interface ListScalersResult {
  readonly scalers: Scaler[];
  /** Why the list may be incomplete or stale; "" when the last sync succeeded. */
  readonly syncError: string;
  /** ISO instant of the last successful sync; "" when never. */
  readonly lastSynced: string;
}

/**
 * Only `search` and `failingOnly` are sent to the server. `kind` and `state`
 * filters are client-only (the kind dropdown is built from the unfiltered
 * list, and state is derived from the period type).
 */
export async function listScalers(
  portal: string,
  options: ListScalersOptions = {},
): Promise<ListScalersResult> {
  const req = create(ListScalersRequestSchema, {
    portal,
    search: options.search ?? "",
    kind: "",
    failingOnly: options.failingOnly ?? false,
  });
  const res = await client.listScalers(req);
  return {
    scalers: res.scalers.map(toDomainScaler),
    syncError: res.syncError,
    lastSynced: timestampToIso(res.lastSynced),
  };
}
