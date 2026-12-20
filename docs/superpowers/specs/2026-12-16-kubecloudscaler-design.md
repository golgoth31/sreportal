# KubeCloudScaler — status conventions and portal view

- **Date**: 2026-12-16
- **Status**: Design — approved 2026-12-19
- **Scope**:
  - Upstream PR on [kubecloudscaler/kubecloudscaler](https://github.com/kubecloudscaler/kubecloudscaler) (`api/common`, `api/v1alpha3`, K8s / Gcp / Flow controllers, CRDs, docs)
  - SRE Portal: read-only watcher, read store, Connect API, MCP tool, page `/:portalName/scalers`, remote portal sync, feature flag
- **Out of scope**: editing schedules, scaling history, live replica counts, a portal CRD that copies schedules, a new kubecloudscaler API version

## 1. Intent

Operators open a portal and see, for that portal, every KubeCloudScaler schedule running in the cluster: whether resources are scaled up, scaled down, or idle, when the next change is, and which objects failed. KubeCloudScaler stays the only place schedules are defined.

The same work updates KubeCloudScaler status so it follows current Kubernetes status conventions. The page reads that status. Until the upstream release is installed, the page still works from the status that exists today.

## 2. Goals

- A per-portal page of `K8s`, `Gcp`, and `Flow` objects, routed by the annotation `sreportal.io/portal` (missing annotation → portal `main`).
- Each card shows the active period (`up`, `down`, or idle), dry-run, the next transition computed from the spec, and the success / failure lists.
- A `Flow` card shows its steps. Child objects created by a Flow are not also shown as their own cards.
- `K8s`, `Gcp`, and `Flow` status uses `observedGeneration` and a `Ready` condition, with the write path leaving `lastTransitionTime` unchanged when the condition status does not change.
- The portal process starts when the KubeCloudScaler CRDs are not installed.

## 3. Non-goals

- Creating, editing, or deleting scaler objects from the portal.
- An audit log of past periods. Status keeps the current period only, and the portal does not store one.
- Reading auth secrets referenced by scalers, or talking to GCP.
- Importing KubeCloudScaler controller or GCP implementation packages into the portal module.
- Migrating KubeCloudScaler status writes from merge-patch to Server-Side Apply.
- Removing `status.comments` or `status.currentPeriod.spec`.
- Introducing `v1alpha4`. Fields added here are optional on `v1alpha3`, which stays the storage version.
- CRD `selectableFields`.
- Watching `v1alpha1` or `v1alpha2`. The watch is `kubecloudscaler.cloud/v1alpha3` only.

## 4. Anti-goals

- A second schedule source owned by the portal.
- The portal patching KubeCloudScaler objects (no finalizer, no annotation write, no status write).
- The portal failing to start because those CRDs are absent.

## 5. Constraints

- Portal patterns stay: chain-of-responsibility reconciler, in-memory read store, Connect RPC, feature flag on `Portal.spec.features` defaulting to on, remote data pulled on the existing portal reconcile (`DefaultRemoteSyncInterval`, 5 minutes).
- KubeCloudScaler is a separate module (`go 1.27`, Kubernetes 0.37, controller-runtime 0.25) and depends on the GCP client and `actions-runner-controller`. The portal may take only the pinned API-module dependency; it must not import controller or GCP implementation packages. It watches unstructured objects and decodes the fields below.
- Flow children already have a controller ownerRef and labels `flow` and `resource`. `FlowReconciler.SetupWithManager` already `Owns` `K8s` and `Gcp`.
- The Flow watch uses `IgnoreDeletionPredicate`, which ignores updates that do not change `metadata.generation`. A child status update does not enqueue the Flow. The upstream PR changes that for owned objects only.
- UI copy stays English, like the other portal pages.

## 6. Approaches

| Approach | What it does | Why it lost or won |
|---|---|---|
| Portal reader only | Watch the three CRDs and render current status. Flow detail is joined from children. | Works today. Status stays off the Kubernetes conventions: no `Ready`, no `observedGeneration`, failures have no namespace, Flow publishes a non-standard `Processed` condition. |
| **Reader + upstream status PR** | Same reader. The PR brings status in line with current conventions and adds the identity and rollup fields the page cannot invent. | **Chosen.** The page ships against either generation of the API. |
| Portal CRD that copies schedules | A `CloudScaler` CR the portal owns. | Rejected. Two writers for one schedule. |

## 7. Upstream PR — status

Reference for the schema rules: [Kubernetes API conventions — typical status properties](https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md#typical-status-properties) and `metav1.Condition` (fixed fields, positive polarity, `reason` in CamelCase, `lastTransitionTime` only when `status` changes). Use `meta.SetStatusCondition` / `meta.FindStatusCondition`. Do not add a `phase`. The period type stays a domain field on the current period.

`v1alpha3` remains the storage version. New fields are optional. `make manifests` and `make generate` regenerate CRDs and deepcopy. API docs are regenerated with the project's doc target.

### 7.1 Shared status (`api/common`)

`ScalerStatus` gains:

```go
// observedGeneration is the spec generation last reconciled.
// Clients compare it to metadata.generation; a lower value means the status is stale.
// +optional
ObservedGeneration int64 `json:"observedGeneration,omitempty"`

// conditions describe the scaler health.
// The only type is Ready.
// +listType=map
// +listMapKey=type
// +optional
// +patchMergeKey=type
// +patchStrategy=merge
Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type"`
```

`status.comments` stays. Controllers keep writing a one-line summary so current readers do not break. Godoc marks it as legacy. `conditions[].message` is the canonical text. `status.currentPeriod.spec` and `specSHA` stay. Do not copy any more of the spec into the status.

`ScalerStatusPeriod` gains:

```go
// lastTransitionTime is when type or name last changed.
// It is domain state ("down since"), distinct from the Ready condition's lastTransitionTime,
// which also moves when a failure appears or clears.
// +optional
LastTransitionTime *metav1.Time `json:"lastTransitionTime,omitempty"`
```

Preserve the previous `lastTransitionTime` when `type` and `name` are unchanged.

`ScalerStatusSuccess` and `ScalerStatusFailed` gain:

```go
// namespace of the scaled object. Empty for cluster-scoped objects and for GCP resources.
// +optional
Namespace string `json:"namespace,omitempty"`
```

Both slices are replaced as a whole on each reconcile. Mark them `+listType=atomic` so a strategic merge does not merge by index.

`Ready` for `K8s` and `Gcp`:

| Situation | status | reason |
|---|---|---|
| Active period applied, `failed` empty, including a transition to `noaction` | True | `PeriodApplied` when type is `up` or `down`; `NoAction` when type is `noaction` |
| `failed` is non-empty | False | `ScalingFailed` |
| Period spec cannot be evaluated | False | `PeriodInvalid` |

`message` states the success and failure counts. `observedGeneration` on the condition and on the status is `metadata.generation` of the object that was reconciled.

The steady-state skip (previous and current type are both `noaction`) still skips the write. The transition into `noaction` does write, so `Ready` and `currentPeriod` move together. The period-invalid path, which today patches `comments` and returns before the status handler, also sets `Ready=False` and `observedGeneration`.

### 7.2 Flow status (`api/v1alpha3`)

Replace the published condition type `Processed` with `Ready`. This is a break for clients matching `Processed`, acceptable on `v1alpha3`, and called out in the PR. Do not emit both.

```go
type FlowStatus struct {
    ObservedGeneration int64 `json:"observedGeneration,omitempty"`

    // +listType=map
    // +listMapKey=type
    // +optional
    // +patchMergeKey=type
    // +patchStrategy=merge
    Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type"`

    // currentPeriod is the parent window, before per-resource delays.
    // +optional
    CurrentPeriod *FlowPeriodStatus `json:"currentPeriod,omitempty"`

    // resources is the latest observation of each owned child. Replaced as a whole.
    // +listType=atomic
    // +optional
    Resources []FlowResourceStatus `json:"resources,omitempty"`
}

type FlowPeriodStatus struct {
    Name string `json:"name,omitempty"`
    Type string `json:"type,omitempty"`
}

type FlowResourceStatus struct {
    // name is the spec.resources.*.name, not the generated child CR name.
    Name string `json:"name"`
    // kind is "K8s" or "Gcp".
    Kind string `json:"kind"`
    PeriodType string `json:"periodType,omitempty"`
    PeriodName string `json:"periodName,omitempty"`
    // ready mirrors the child Ready condition status. Empty when the child has no Ready condition yet.
    Ready metav1.ConditionStatus `json:"ready,omitempty"`
    SuccessCount int32 `json:"successCount,omitempty"`
    FailedCount int32 `json:"failedCount,omitempty"`
}
```

`Ready` for `Flow`:

| Situation | status | reason |
|---|---|---|
| Processing succeeded and every owned child is `Ready=True`, or there is no child | True | `Reconciled` |
| A child exists with no `Ready` condition yet | Unknown | `ChildrenNotReady` |
| Any child is `Ready=False` | False | `ChildScalingFailed` |
| Flow spec failed validation | False | `InvalidFlow` |

`message` names the failing step when there is one.

`Owns(&K8s{})` and `Owns(&Gcp{})` stay. Split predicates:

- The Flow object keeps `IgnoreDeletionPredicate` (generation change or deletion timestamp).
- Owned children use a predicate that enqueues the Flow when `status.currentPeriod.type`, `status.currentPeriod.name`, the failure-list length, or the `Ready` condition status/reason changes. Metadata-only child updates do not enqueue.

On that reconcile the Flow controller reads the children it owns and writes `status.resources` and `Ready`. It does not copy per-object failure rows; those stay on the child. `status.currentPeriod` is the parent window evaluated without per-resource delays.

### 7.3 Write hygiene

Shared by the K8s, Gcp, and Flow status handlers:

- Build the desired status.
- Set conditions through `meta.SetStatusCondition`, so an unchanged condition status keeps its `lastTransitionTime`.
- Skip the status patch when the desired status is semantically equal to the current one.
- Keep the existing optimistic-lock merge patch and conflict retry. Do not switch these controllers to Server-Side Apply in this PR.
- Set `observedGeneration` from the generation that was read for this reconcile, not from a later Get inside the retry, if that later object has a newer generation. On a generation conflict, requeue instead of publishing a status for a spec the handler did not run.

### 7.4 Printer columns

On `K8s`, `Gcp`, and `Flow`:

- `Ready` → `.status.conditions[?(@.type=="Ready")].status`
- `Period` → `.status.currentPeriod.type`
- `Age` → `.metadata.creationTimestamp`

### 7.5 Tests (upstream)

- Condition table for the four `Ready` rows of a scaler and the four rows of a Flow.
- `lastTransitionTime` on the condition does not move when a second reconcile finds the same `Ready` status.
- `currentPeriod.lastTransitionTime` does not move when type and name are unchanged, and does move when type changes.
- `namespace` is copied from the scaled object for namespaced kinds and left empty for GCP.
- A child status change enqueues the Flow and refreshes `status.resources` and `Ready`.
- A metadata-only child update does not.
- An equal status does not issue a patch.

## 8. Portal

### 8.1 Feature flag

Add `cloudScaler *bool` to `PortalFeatures` and the matching bool on `PortalFeaturesStatus`, with the same nil-means-enabled helper as the other flags (`IsCloudScalerEnabled`). Thread it through the portal status copy, the remote feature AND, the proto portal message, the web portal type, and the sidebar. Default is on. `make helm` and `make proto` regenerate manifests and clients.

When the flag is off for a portal, that portal's entries leave the read store immediately, and the page is hidden. This matches the other features, which purge from the portal reconcile rather than waiting for each object to be reconciled again.

`CleanupDisabledFeaturesHandler` deletes shadow CRs. Scalers are not shadow CRs, so a sibling handler on the same portal chain talks to the read store directly:

- Flag off: delete the store slice for that portal.
- Flag on: list `K8s`, `Gcp`, and `Flow` once and project the objects routed to that portal.
- The scaler reconciler still checks the flag before every write, so a watch event that races the purge does not put the slice back while the flag is off.

No field indexer. The store is already keyed by portal. The list on enable uses the same unstructured client as the watcher. If the CRDs are absent, the enable path leaves the slice empty and records a sync error.

### 8.2 Watch

One reconciler, cluster-scoped, unstructured:

- GVKs: `kubecloudscaler.cloud/v1alpha3`, kinds `K8s`, `Gcp`, `Flow`.
- RBAC: `get`, `list`, `watch` on the CRD plurals (`k8s`, `gcps`, `flows` — copy `spec.names.plural` from the installed CRDs). No write verbs. No secret access.

Discovery checks `k8s`, `gcps`, and `flows` one by one. A group/version that is not served (NotFound) means "not installed"; any other discovery error is logged and retried, never read as absence. A manager runnable (`CRDWatcher`) polls every minute and registers the watch for each kind as soon as it is served, then stops once all three are watched. A kind whose controller setup fails is logged and retried at the next poll; the failure never stops the manager. Installing kubecloudscaler after the portal needs no restart. Until a kind is served, the portal records the sync error "kubecloudscaler CRDs are not installed" and the list is empty.

The watcher reads through the manager cache, whose informers its own watches already run. The portal-chain refill keeps direct LISTs.

Do not decode or store `spec.config.authSecret`.

### 8.3 Routing and Flow children

- Portal key = annotation `sreportal.io/portal`, or `main` when the annotation is absent.
- An object is a Flow child when its controller ownerRef has kind `Flow` and apiGroup `kubecloudscaler.cloud`, or, without such an ownerRef, when it has the label `flow=<flow name>`. The reconciler, the Flow join, and the portal-chain refill use this one rule. A child is not a top-level card. Its portal is the parent's. A portal annotation on the child is ignored.
- A child whose Flow does not exist is shown as a standalone card (logged at V(1)) until the Flow is projected. A child that loses its ownerRef and label becomes its own card.
- Steps are matched to children by the `resource` label, else the object name.
- Standalone `K8s` and `Gcp` use their own annotation.
- Deleting an object removes its read-store entry. Deleting a Flow removes the Flow entry and re-projects its remaining children. The reconcile requeues at the earliest boundary of the re-projected children, so their state does not freeze.

The reconciler checks `IsCloudScalerEnabled` the same way the release controller checks its flag. It lists Portal objects and treats those without `spec.remote` as local. It only ever writes local portal buckets; remote buckets belong to the portal-chain handler.

- Target portal enabled: move the card there in one locked store step, clearing the same kind/name from every other local portal.
- Target portal disabled, remote, or absent: clear the card from every local portal and do not write it. An absent portal also logs a warning, since it usually means an annotation typo. Creating that portal later triggers a portal reconcile whose refill brings the card back.

The page only queries the portal it is showing.

### 8.4 Read model

In-memory store keyed by `(portal, kind, name)`. Domain type, independent of the unstructured JSON:

- Identity: portal, kind (`K8s`, `Gcp`, `Flow`), name, UID.
- `dryRun` from spec (Flow has none; children are created with `dryRun: false`).
- Generation and `observedGeneration`. `stale` is true when `observedGeneration` is set and lower than `metadata.generation`.
- `ready` (`True`, `False`, `Unknown`, or empty), `reason`, `message`.
- Current period type and name, and `lastTransitionTime` when present.
- Spec summary for the card: resource types, namespace include/exclude (K8s) or project and region (Gcp), and the period windows (type, name, recurring or fixed, timezone).
- `success[]` and `failed[]`: kind, namespace, name, comment or reason. Namespace may be empty.
- Flow `steps[]`: name, kind, period type, period name, ready, success count, failed count.
- `nextTransition` (`time.Time`, zero when none), the timezone of the period that owns it, and `inWindow` bool, computed below.
- `scheduleError`: set when the periods cannot be evaluated (bad timezone, time format, or day list). The schedule fields are then empty, and the card shows the error.

One failure rule lives in the domain and is used by the RPC, MCP, and page: a card is failing when it has failed rows, a step with failures (`max(failedCount, len(failed))`), or `ready=False`. Card counts are computed in the domain too; a Flow sums its steps. The store copies views on write and read.

**Status compatibility.** When `Ready` is absent (scaler not yet upgraded):

- `failed` non-empty → ready `False`, reason `ScalingFailed`.
- `currentPeriod.type` is `up`, `down`, or `noaction` and `failed` is empty → ready `True`, reason `PeriodApplied` or `NoAction`.
- Otherwise ready is empty.

When `status.resources` is absent on a Flow, build `steps` by joining children (ownerRef, falling back to label `flow=<flow name>`). Prefer `status.resources` when the field is present, including when it is an empty list.

**Next transition.** Pure function in the domain package, tested without a cluster. Supported inputs:

These follow kubecloudscaler's `pkg/period`:

- Recurring windows: `days`, `startTime`, `endTime` (`HH:MM`), `timezone` (empty → UTC). A day matches on its first 3 lowercase letters (`mon`, `Monday`, `MONDAY`); `all` matches every day; an empty list matches no day. A window stays within one calendar day: `endTime` `00:00` means the end of the day (23:59:59), and an `endTime` before `startTime` (`19:00`–`07:00`) is a schedule error. Reverse a daytime window to get a night one.
- Fixed windows: `startTime` and `endTime` as `YYYY-MM-DD HH:MM:SS`, with timezone. An end before the start is a schedule error.
- `reverse: true` inverts a recurring window on its days only: active on those days outside the window, never on the others. Fixed windows ignore `reverse`.
- Several periods: the first active period in spec order wins, matching `SetActivePeriod`. If none is active, the state is idle.

`once` and `gracePeriod` are copied onto the window for display. They do not affect `nextTransition`. When either is set, the card marks the next change as approximate. The portal does not reimplement run-once hashing.

`nextTransition` is the nearest future boundary of any period, or zero when every period is fixed and already over.

Weekdays come from the calendar date, not from local midnight, so zones where midnight does not exist on a DST day (America/Santiago) keep their windows. An occurrence that falls wholly inside a spring-forward gap is skipped. A time inside a gap moves forward by the gap (Paris 02:30 becomes 03:30 CEST).

Requeue the object at that boundary. If the boundary is more than 15 minutes away, or there is none, requeue in 15 minutes so a restarted process and a clock-adjacent window still refresh. Also reconcile on add, update, and delete as usual.

### 8.5 API

`proto/sreportal/v1/scaler.proto`, same style as `image.proto`:

- `ScalerService.ListScalers(ListScalersRequest) returns (ListScalersResponse)`.
- Request: `portal`, optional `search` (substring on name), optional `kind` filter, optional `failing_only` (the domain failure rule).
- Response: the projected cards, including periods, resources, steps, ready, next transition and its timezone, schedule error, failing, stale, dry-run, and counts. Also `sync_error` (why the list may be incomplete or stale) and `last_synced`. Timestamps as `google.protobuf.Timestamp`.

The handler reads the store only. It does not touch the API server.

MCP, behind the existing `--enable-mcp` flag: one tool `list_scalers` on a server mounted at `/mcp/scalers`. Same arguments as the RPC; `portal` defaults to `main`. It checks the portal's `cloudScaler` flag like the RPC. No write tool.

The store keeps a sync state per portal (`lastSynced`, `error`, and whether the bucket mirrors a remote portal). `SyncScalersHandler` runs on every portal reconcile, just before `UpdateStatus`, so a scaler failure never stops DNS or status work. It sets a `ScalersSynced` portal condition:

| Situation | status | reason | effect |
|---|---|---|---|
| Local refill or remote fetch succeeded | True | `ScalersSynced` | bucket replaced, `lastSynced` set |
| CRDs not served | True | `CRDsNotInstalled` | bucket empty, sync error recorded for the page, logged at V(1), no requeue: the CRD watcher triggers a reconcile of the portal-namespace Portals when kubecloudscaler kinds get served |
| Some local objects cannot be decoded or joined | False | `ScalersPartiallySynced` | bucket replaced without them, `lastSynced` set, skips listed in the sync error, requeue after `DefaultRemoteSyncInterval` |
| Remote health check, client build, or FQDN fetch failed | False | `RemoteUnreachable` | previous remote bucket kept (a bucket still holding local cards is purged), sync error recorded |
| Remote advertises `cloudScaler=false`, or answers `Unimplemented` | False | `RemoteUnsupported` | bucket purged, no metric, no retry |
| Any other remote or refill failure | False | `ScalersSyncFailed` | previous bucket kept, sync error recorded, metric bumped, requeue after `DefaultRemoteSyncInterval` |

Remote portals: the handler reuses the remote client built earlier in the chain and calls the remote `ListScalers`. No shadow CR. `FetchScalers` does not retry `Unimplemented`, `NotFound`, `PermissionDenied`, `Unauthenticated`, or `InvalidArgument`. An empty `spec.remote.portal` reads the remote main portal's bucket: `FetchScalers` resolves its name through the remote `ListPortals`. Feature off: purge the portal's bucket, and close it in the store so a scaler reconcile racing the purge cannot add a card back until the next refill. If the remote health check, client build, or FQDN fetch fails, the chain stops before this handler; those handlers record the `RemoteUnreachable` outcome themselves, so the page shows the sync error while the portal shows `Ready=False`.

### 8.6 Page

Route `/:portalName/scalers`. Sidebar entry **Scalers**, Lucide `CalendarClock`, shown when `features.cloudScaler` is true. Place it with the other resource links.

```
nightly-downscale     DOWN     12 ok · 0 failed     back 07:00
  K8s · deployments · Europe/Paris · every day 19:00–00:00

db-hibernation        IDLE     next down Fri 20:00
  K8s · cnpg-clusters · staging

full-env-downscale    DOWN     1 step failing
  apps 20:00 ok · vms 20:05  1 failed
```

- Search by name. Filters: kind, state (`down` / `up` / `idle`), failing only. These filters are client-side on the list the RPC returns; the RPC filter exists for MCP and for a narrowed fetch, and the page uses `search` plus `failing_only` when those controls are set.
- State label: `down` and `up` from the current period type, `idle` for `noaction` or an empty type.
- Dry-run badge from spec, so a green card is not read as a real scale.
- Stale badge when `stale` is true.
- Expanding a card shows each window, the resource selector, and the success and failed rows (kind, namespace, name, reason). A Flow expansion shows steps; selecting a step shows that step's failure rows when the projection has them (from the child join). When only the rollup counts are present, show the counts.
- Ready badge: `False` shows "Not ready: <reason>" with the message in a tooltip; `Unknown` is muted; `True` or empty shows nothing. Flow steps show their ready state too.
- Schedule error: shown on the card ("Schedule unparseable: …") instead of an idle-looking card.
- Counts and the failing-only filter use the server's `successCount`, `failedCount`, and `failing`. The next change is formatted in the server's next-transition timezone.
- Sync error: a banner with `sync_error` and the last sync time, above the list.
- Empty list: short text that no scaler is routed to this portal, or "Scaler data unavailable: …" when a sync error is set.
- Error banner uses the same component as the other pages. When a refetch fails and cached data exists, the banner shows above the last-known list.

The page does not offer create or edit actions.

### 8.7 Tests (portal)

- Domain: end-of-day `00:00`, end-before-start error, day prefixes, timezone, `reverse`, first-period-wins, fixed window in the past, `once` flagged approximate and ignored by the clock.
- Reconciler: annotation routing, default `main`, Flow child hidden and attached, feature flag off drops the entry, delete drops the entry, missing `Ready` uses the compatibility rule, Flow with empty `status.resources` joins children.
- Portal chain: flag off deletes the slice without waiting for a scaler reconcile; flag on refills it from a list.
- RPC: portal isolation, search, `failing_only`.
- Web: state label, dry-run badge, failed row, empty state. Vitest, same level as the neighbouring feature tests.

Decoder and projection tests use JSON fixtures committed next to the package (`testdata/status-current.json`, `testdata/status-with-ready.json`). Decoder tests use committed JSON fixtures through the pinned API adapter and do not require an upstream checkout or CRD installation. The controller test uses a fake client with unstructured objects. A minimal CRD is added only if a test needs envtest, and its status schema sets `x-kubernetes-preserve-unknown-fields: true` so the fixture does not track upstream OpenAPI.

## 9. Order

1. Open the kubecloudscaler PR (section 7). The portal does not wait for it to merge.
2. Implement the portal against the compatibility rules in section 8.4, so both old and new status render.
3. After the upstream release, no portal change is required for namespace, `Ready`, and Flow rollup to show up.

## 10. Calls made in this design

- No import of KubeCloudScaler controller/GCP implementation packages; the pinned API-module import is limited to `api/common` and `api/v1alpha3`. Unstructured watch of `v1alpha3` only.
- CRD presence is checked per kind, and a runnable rediscovers every minute, so a later install needs no restart. No watch is registered for a kind that is not served.
- Remote scalers are written straight into the read store. No shadow CR. The scaler reconciler never writes remote buckets.
- A scaler annotated for an absent portal is not projected; the portal's creation refills it.
- Sync health is a `ScalersSynced` portal condition plus `sync_error` / `last_synced` on the RPC.
- One failure and count rule, in the domain. Clients do not recompute it.
- `Processed` is removed rather than kept beside `Ready`.
- `comments` and `currentPeriod.spec` stay.
- Status writes stay on merge-patch.
- `once` and `gracePeriod` are displayed and excluded from the next-transition clock.
- Requeue horizon is 15 minutes.
- Sidebar icon is `CalendarClock`. The page is English.
- MCP ships in the same change, one read tool, at `/mcp/scalers`.
- Turning `cloudScaler` off purges that portal's slice on the portal reconcile, immediately. Turning it on lists the three kinds once and refills the slice. No field indexer.
- Tests of the new status shape use committed JSON fixtures, not a checkout of the upstream PR.
