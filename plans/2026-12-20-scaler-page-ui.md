# Scaler page UI refresh Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make a closed Scalers card readable in one glance, matching the approved scan-first design and spec 8.6.

**Architecture:** Keep the existing read-only page, hook, and ListScalers contract. Add two domain formatters for the next-change label and the closed-card context line. Restyle `ScalerList` cards and move `failing only` onto the same filter row as search, kind, and state. No API, proto, store, or write-action changes.

**Tech Stack:** React 19, Vite, shadcn/ui, Vitest, Testing Library.

**Spec:** `docs/superpowers/specs/2026-12-20-scaler-page-ui-design.md`

## Global Constraints

- UI copy stays English.
- Next-change clocks stay in the scaler period timezone; empty timezone is UTC.
- Existing Vitest assertions stay valid or are updated in the same change: state labels, badges, `07:00`, weekday/date, `approx`, ready badges, schedule error, server counts, empty and sync-error copy.
- shadcn/ui and existing `surface` chrome. No new component library.
- Spec 8.6 remains the information contract.
- Scope is the read-only Scalers UI only: no API/proto/store/schedule changes, no write actions, no Images-style table, no restyle of the rest of the portal.
- Do not commit unless the user asks.

## Review Focus

- An idle scaler whose next clock matches a period `start` must show `next down` or `next up`; a clock that matches no start keeps the clock with no verb.
- A DOWN card whose next change is today shows `back 18:30` with no weekday; a change on another day still shows weekday and date.
- `approx` stays visible and prefixes the next-change label.
- Expanding a healthy K8s card must not render empty `None.` success/failed sections.
- `failing only` stays a toggle on the same row as search, kind, and state, and still sets the existing filter.

## File map

- Modify: `web/src/features/scaler/domain/scaler.types.ts` — `formatScalerNextChange`, `formatScalerContext`
- Modify: `web/src/features/scaler/domain/scaler.types.test.ts` — formatter cases
- Modify: `web/src/features/scaler/ui/ScalerList.tsx` — closed card, colours, expand
- Modify: `web/src/features/scaler/ui/ScalerList.test.tsx` — closed-card copy, expand
- Modify: `web/src/pages/ScalersPage.tsx` — filter row
- Modify: `web/src/pages/ScalersPage.test.tsx` — failing-only on the filter row

---

### Task 1: Domain formatters

**Files:**
- Modify: `web/src/features/scaler/domain/scaler.types.ts`
- Test: `web/src/features/scaler/domain/scaler.types.test.ts`

**Interfaces:**
- Consumes: `Scaler`, `scalerStateLabel`, `scalerClockTimeZone`, `formatClock`, `formatNextChange`, `failingStepCount`
- Produces:
  - `formatScalerNextChange(scaler: Scaler, now?: Date): string`
  - `formatScalerContext(scaler: Scaler): string`

Locked builder calls:

- DOWN verb is `back`. UP verb is `down`. IDLE verb is `next down` or `next up` when `formatClock(nextTransition, period.timezone || "UTC")` equals that period's `start`; otherwise no verb.
- When the next change is today in the scaler clock zone, the label is the verb plus `HH:mm` only. When it is not today, the label is the verb plus the existing `formatNextChange` string (weekday, date, clock).
- When `scaler.approximate` is true and a clock exists, prefix `approx · `.
- Empty `nextTransition` returns `""`.
- Context line bits, joined with ` · `, skipping empties: kind; resource types joined by `, ` (or `N step(s)` for Flow); namespaces joined by `, `, else `projectId` and `region`; `every day` or the day list, plus `start–end` when either bound exists; timezone of the context period, empty meaning `UTC`.
- Context period: the current period when `periodName` is not empty/`noaction` and a matching period exists; otherwise the period whose `start` matches the next clock; otherwise the first period.

- [ ] **Step 1: Write the failing tests**

Add to `scaler.types.test.ts`, reusing the existing `scaler()` helper and a Paris night period. Pin `now` to `2026-12-17T12:00:00Z` unless the case needs another day.

```ts
it("labels a DOWN next change as back with today's clock", () => {
  const view = scaler("night", [period("night", "Europe/Paris")]);
  expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe("back 07:00");
});

it("labels an UP next change as down", () => {
  const view: Scaler = {
    ...scaler("day", [{ ...period("day", "Europe/Paris"), type: "up", start: "08:00", end: "19:00" }]),
    periodType: "up",
    periodName: "day",
    nextTransition: "2026-12-17T19:00:00+01:00",
  };
  expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe("down 19:00");
});

it("labels an IDLE next change as next down when the clock matches a down start", () => {
  const view: Scaler = {
    ...scaler("noaction", [{ ...period("evening", "Europe/Paris"), name: "evening", start: "19:00", end: "21:00" }]),
    periodType: "noaction",
    periodName: "noaction",
    inWindow: false,
    nextTransition: "2026-12-17T19:00:00+01:00",
  };
  expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe("next down 19:00");
});

it("keeps the clock with no verb when the idle next start cannot be derived", () => {
  const view: Scaler = {
    ...scaler("noaction", [period("night", "Europe/Paris")]),
    periodType: "noaction",
    periodName: "noaction",
    inWindow: false,
    nextTransition: "2026-12-17T15:00:00+01:00",
  };
  expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe("15:00");
});

it("prefixes approx on the next-change label", () => {
  const view = { ...scaler("night", [period("night", "Europe/Paris")]), approximate: true };
  expect(formatScalerNextChange(view, new Date("2026-12-17T12:00:00Z"))).toBe("approx · back 07:00");
});

it("includes weekday and date when the next change is not today", () => {
  const view = scaler("night", [period("night", "Europe/Paris")]);
  expect(formatScalerNextChange(view, new Date("2026-12-16T12:00:00Z"))).toBe("back Thu 17 Dec 07:00");
});

it("builds the closed-card context line from the active window", () => {
  const view: Scaler = {
    ...scaler("night", [period("night", "Europe/Paris")]),
    resourceTypes: ["deployments"],
    namespaces: ["staging"],
  };
  expect(formatScalerContext(view)).toBe(
    "K8s · deployments · staging · every day 19:00–07:00 · Europe/Paris",
  );
});

it("uses the upcoming window on the idle context line", () => {
  const view: Scaler = {
    ...scaler("noaction", [{ ...period("evening", "Europe/Paris"), name: "evening", start: "19:00", end: "21:00" }]),
    periodType: "noaction",
    periodName: "noaction",
    inWindow: false,
    nextTransition: "2026-12-17T19:00:00+01:00",
    resourceTypes: ["deployments"],
    namespaces: ["kcs-demo"],
  };
  expect(formatScalerContext(view)).toBe(
    "K8s · deployments · kcs-demo · every day 19:00–21:00 · Europe/Paris",
  );
});
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd web && TZ=UTC node --no-experimental-webstorage ./node_modules/vitest/vitest.mjs run src/features/scaler/domain/scaler.types.test.ts`

Expected: FAIL because `formatScalerNextChange` and `formatScalerContext` are not exported.

- [ ] **Step 3: Implement the two formatters in `scaler.types.ts`**

Keep `formatNextChange` unchanged. Add the two exports after it.

- [ ] **Step 4: Run tests to verify they pass**

Run: same Vitest command as Step 2.

Expected: PASS, including the existing clock and timezone cases.

- [ ] **Step 5: Commit**

Skip unless the user asks.

---

### Task 2: Closed and expanded scaler cards

**Files:**
- Modify: `web/src/features/scaler/ui/ScalerList.tsx`
- Test: `web/src/features/scaler/ui/ScalerList.test.tsx`

**Interfaces:**
- Consumes: `formatScalerNextChange(scaler)`, `formatScalerContext(scaler)`, `scalerStateLabel`
- Produces: closed card with name, coloured state, counts, next-change label, context line; expanded panel without empty `None.` sections

Closed card layout:

```
name  STATE  [Dry run] [Stale] [Not ready]  N ok · M failed          back 18:30
K8s · deployments · ns · every day 17:00–18:30 · Europe/Paris
staging/api
```

- DOWN badge: amber (`border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-400`)
- UP badge: emerald (`border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400`)
- IDLE badge: muted outline
- Next-change label sits on the right of the first line, not in muted grey on the counts line
- Kind moves off the first line onto the context line
- Failed refs and schedule error stay on the closed card
- Expanded: keep windows, selector, success/failed rows, Flow steps. Omit a Success or Failed section when that list is empty. Omit the windows section when there are no periods. Keep Flow step selection.

- [ ] **Step 1: Write the failing tests**

Keep every existing assertion that still matches (`DOWN`, badges, `/07:00/`, `staging/api`, `approx`, weekday/date, ready, schedule error, `7 ok · 3 failed`, empty copy). Add:

```ts
it("shows the scan-first closed card copy", () => {
  render(/* nightlyDownscale */);
  expect(screen.getByText(/back .*07:00/)).toBeInTheDocument();
  expect(
    screen.getByText("K8s · deployments · staging · every day 19:00–07:00 · Europe/Paris"),
  ).toBeInTheDocument();
});

it("colours the DOWN badge amber", () => {
  render(/* nightlyDownscale */);
  expect(screen.getByText("DOWN").className).toMatch(/amber/);
});

it("hides empty success and failed sections until they have rows", async () => {
  const user = userEvent.setup();
  render(/* nightlyDownscale with failed: [] , failedCount: 0, success: [] */);
  await user.click(screen.getByRole("button", { expanded: false }));
  expect(screen.queryByText("None.")).not.toBeInTheDocument();
  expect(screen.getByText(/night · down · Europe\/Paris/)).toBeInTheDocument();
});
```

Use `userEvent` from `@testing-library/user-event`. The expand trigger is the card button.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd web && TZ=UTC node --no-experimental-webstorage ./node_modules/vitest/vitest.mjs run src/features/scaler/ui/ScalerList.test.tsx`

Expected: FAIL on the new context line, `back`, amber class, or `None.`

- [ ] **Step 3: Restyle `ScalerCard` and drop empty expanded sections**

Use `formatScalerNextChange(scaler)` and `formatScalerContext(scaler)`. Keep loading, empty, and sync-error branches unchanged.

- [ ] **Step 4: Run tests to verify they pass**

Run: same ScalerList Vitest command.

Expected: PASS.

- [ ] **Step 5: Commit**

Skip unless the user asks.

---

### Task 3: Filter row

**Files:**
- Modify: `web/src/pages/ScalersPage.tsx`
- Test: `web/src/pages/ScalersPage.test.tsx`

**Interfaces:**
- Consumes: existing `failingOnly` / `setFailingOnly` from `useScalers`
- Produces: `failing only` rendered as a `FilterBar` child, same row as search, kind, and state

- [ ] **Step 1: Write the failing test**

```ts
it("puts failing only on the same filter row as search", () => {
  renderPage({});
  const search = screen.getByLabelText("Search scalers");
  const failing = screen.getByRole("button", { name: "failing only" });
  expect(search.compareDocumentPosition(failing) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(failing.closest("div")?.contains(search)).toBe(true);
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && TZ=UTC node --no-experimental-webstorage ./node_modules/vitest/vitest.mjs run src/pages/ScalersPage.test.tsx`

Expected: FAIL because `failing only` currently sits in its own row above `FilterBar`.

- [ ] **Step 3: Move the failing-only badge into `FilterBar` children**

Remove the standalone badge row. Keep the same pressed styles, `aria-pressed`, click, and keyboard handlers.

- [ ] **Step 4: Run test to verify it passes**

Run: same ScalersPage Vitest command.

Expected: PASS, including the existing loading, error, empty, sync, and cached-list cases.

- [ ] **Step 5: Commit**

Skip unless the user asks.

---

### Task 4: Verification

- [ ] **Step 1: Run the scaler Vitest suite under TZ=UTC**

Run: `cd web && TZ=UTC node --no-experimental-webstorage ./node_modules/vitest/vitest.mjs run src/features/scaler src/pages/ScalersPage.test.tsx`

Expected: PASS.

- [ ] **Step 2: Typecheck**

Run: `cd web && npx tsc -b`

Expected: exit 0. If `shortcode-map.json` is missing, run `npx tsx scripts/generate-shortcode-map.ts` first.

- [ ] **Step 3: Browser check**

Open the local Scalers page and check closed cards, expand, filters, and light/dark if the toggle is used. Live `https://sreportal.notrenet.ovh` still serves the deployed build; local verification uses the workspace UI. Do not start a localhost reverse proxy to the live portal.
