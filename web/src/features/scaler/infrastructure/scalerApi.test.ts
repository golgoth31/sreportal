import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  ListScalersResponseSchema,
  ScalerSchema,
  ScalerStepSchema,
} from "@/gen/sreportal/v1/scaler_pb";

const { listScalersMock } = vi.hoisted(() => ({ listScalersMock: vi.fn() }));

vi.mock("@connectrpc/connect", () => ({
  createClient: () => ({ listScalers: listScalersMock }),
}));
vi.mock("@connectrpc/connect-web", () => ({
  createGrpcWebTransport: () => ({}),
}));

import { listScalers, timestampToIso, toDomainScaler } from "./scalerApi";

beforeEach(() => listScalersMock.mockReset());

describe("timestampToIso", () => {
  it("returns empty for a missing timestamp", () => {
    expect(timestampToIso(undefined)).toBe("");
  });

  it("returns empty when seconds is unset", () => {
    expect(timestampToIso({ nanos: 5 })).toBe("");
  });

  it("converts seconds and nanos, rounding to milliseconds", () => {
    expect(timestampToIso({ seconds: 1_800_000_000n, nanos: 123_456_789 })).toBe(
      "2027-01-15T08:00:00.123Z",
    );
    expect(timestampToIso({ seconds: 1_800_000_000n })).toBe(
      "2027-01-15T08:00:00.000Z",
    );
  });

  it("returns empty and warns for a timestamp out of the Date range", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    expect(timestampToIso({ seconds: 10n ** 15n })).toBe("");
    expect(warn).toHaveBeenCalledOnce();
    warn.mockRestore();
  });
});

describe("toDomainScaler", () => {
  it("maps new and existing fields", () => {
    const next = new Date("2026-12-17T06:00:00Z");
    const proto = create(ScalerSchema, {
      portal: "main",
      kind: "Flow",
      name: "flow",
      ready: "False",
      readyReason: "Boom",
      readyMessage: "msg",
      nextTransition: timestampFromDate(next),
      scheduleError: "bad tz",
      failing: true,
      nextTransitionTimezone: "Europe/Paris",
      successCount: 4,
      failedCount: 2,
      generation: 3n,
      steps: [create(ScalerStepSchema, { name: "s1", ready: "Unknown" })],
    });
    const out = toDomainScaler(proto);
    expect(out).toMatchObject({
      kind: "Flow",
      ready: "False",
      readyReason: "Boom",
      scheduleError: "bad tz",
      failing: true,
      nextTransitionTimezone: "Europe/Paris",
      successCount: 4,
      failedCount: 2,
      generation: 3,
      nextTransition: next.toISOString(),
      lastTransition: "",
    });
    expect(out.steps[0]).toMatchObject({ name: "s1", ready: "Unknown" });
  });

  it("passes an unknown kind through as a string", () => {
    expect(toDomainScaler(create(ScalerSchema, { kind: "Azure" })).kind).toBe(
      "Azure",
    );
  });
});

describe("listScalers", () => {
  it("returns scalers, syncError and lastSynced", async () => {
    const synced = new Date("2026-12-17T10:00:00Z");
    listScalersMock.mockResolvedValue(
      create(ListScalersResponseSchema, {
        scalers: [create(ScalerSchema, { name: "a" })],
        syncError: "remote down",
        lastSynced: timestampFromDate(synced),
      }),
    );
    const res = await listScalers("main", { search: "a", failingOnly: true });
    expect(res.scalers.map((s) => s.name)).toEqual(["a"]);
    expect(res.syncError).toBe("remote down");
    expect(res.lastSynced).toBe(synced.toISOString());
    expect(listScalersMock.mock.calls[0]?.[0]).toMatchObject({
      portal: "main",
      search: "a",
      failingOnly: true,
    });
  });

  it("returns empty sync info when unset", async () => {
    listScalersMock.mockResolvedValue(create(ListScalersResponseSchema, {}));
    expect(await listScalers("main")).toEqual({
      scalers: [],
      syncError: "",
      lastSynced: "",
    });
  });
});
