# Scaler page UI refresh

- **Date**: 2026-12-20
- **Status**: Approved
- **Scope**: Read-only Scalers page layout and card presentation (`web/src/pages/ScalersPage.tsx`, `web/src/features/scaler/`)
- **Out of scope**: API, proto, store, schedule evaluation, write actions, a new visual system

## Intent

The Scalers page already shows the right data, but a closed card is hard to scan: `DOWN` / `UP` / `IDLE` look alike, the next change sits in muted grey, and the window, timezone, and targets appear only after expand. The user asked to improve the UI and called the current page ugly. The job of the page is unchanged: an SRE opens a portal and sees which scalers are down, up, or idle, and when they next change.

## Goals

- Make a closed card readable in one glance, following the spec 8.6 sketch.
- Keep the page inside the existing Soft Material portal language (same header, filters, surfaces, badges).
- Keep every current behaviour: search, kind, state, failing-only, expand, Flow steps, ready badges, dry-run, stale, approximate, schedule error, sync banner, empty states.

## Non-goals

- Replacing cards with an Images-style table.
- Adding create, edit, or scale actions.
- Changing ListScalers, MCP, or backend projection.
- Restyling the rest of the portal.

## Anti-goals

- A decorative redesign that fights neighbouring pages.
- Hiding failure, stale, dry-run, or schedule-error information to look cleaner.

## Constraints

- UI copy stays English.
- Next-change clocks stay in the scaler period timezone; empty timezone is UTC.
- Existing Vitest assertions stay valid or are updated in the same change: state labels, badges, `07:00`, weekday/date, `approx`, ready badges, schedule error, server counts, empty and sync-error copy.
- shadcn/ui and existing `surface` chrome. No new component library.
- Spec 8.6 remains the information contract.

## Approaches

1. **Scan-first cards (chosen).** Keep expandable cards. Put state, counts, next change, and a context line on the closed card. Colour the state. Tighten the expanded panel. Matches spec 8.6 and the current expand model.
2. **Dense table like Images.** Better for dozens of rows, weaker for Flow steps and failure rows, and a larger departure from the current page.
3. **Timeline of upcoming transitions.** Good for “what happens next”, weaker as the main inventory of scalers.

The user approved approach 1.

## Design

### Page chrome

Keep the title **Scaler schedules**, refresh, and count. Put `failing only` on the same filter row as search, kind, and state, in the Images quick-filter style. Kind and state selects stay.

### Closed card

```
kcs-demo-now          DOWN     1 ok · 0 failed          back 18:30
K8s · deployments · kcs-demo · every day 17:00–18:30 · Europe/Paris
```

- Name stays the primary label.
- State badge is coloured: `DOWN` amber, `UP` green, `IDLE` muted.
- Dry-run, stale, and Ready=False / Unknown badges stay visible.
- Counts stay: `N ok · M failed`, or Flow `N step(s)` / `N step(s) failing`.
- Next change sits on the right of the first line, still formatted in the period timezone, still showing weekday and date when the change is not today, still marked `approx` when required.
- Next-change wording follows the sketch: `back 18:30` when the scaler is `DOWN`, `down 19:00` when it is `UP`, `next down Sun 19:00` when it is `IDLE` and the upcoming window type is known. If the upcoming type cannot be derived, keep the clock without a verb.
- Second line, visible while closed: kind, resource types or Flow, namespaces or project/region, the active or next window, timezone.
- Failed resource refs stay on the closed card when present.
- Schedule error stays on the closed card.

### Expanded card

Keep windows, resource selector, success/failed rows, and Flow steps. Drop empty `None.` sections. Keep uppercase section labels only if they still help scan; prefer a compact definition list over a stack of sparse blocks. Selecting a Flow step still shows that step’s failures or counts.

### Unchanged states

Loading skeletons, empty copy, filter-empty clear action, fetch error, cached list under a refetch error, and the sync-error banner stay.

## Builder’s calls

- Exact Tailwind classes for state colours, as long as they use existing semantic tokens and stay readable in light and dark.
- How the upcoming window type is derived from `periods` and `nextTransition`.
- Whether the context line uses the active period or the next period when idle.
- Test updates for the new closed-card copy.

## Verification

- Vitest for scaler domain helpers, `ScalerList`, and `ScalersPage`.
- `npx tsc -b` in `web/`.
- Browser check of `/main/scalers` against live data on `https://sreportal.notrenet.ovh`: closed cards, expand K8s and Flow, filters, light and dark if the theme toggle is used.
