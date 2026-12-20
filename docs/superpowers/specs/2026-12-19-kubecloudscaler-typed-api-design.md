# KubeCloudScaler typed API import for the portal decoder

- **Date**: 2026-12-19
- **Status**: Draft for written review (chat design approved 2026-12-19)
- **Scope**: Amend the KubeCloudScaler portal design to permit a pinned upstream Go module dependency limited to API types, replacing most manual unstructured field decoding.

## 1. Context and decision

The portal currently watches `kubecloudscaler.cloud/v1alpha3` K8s, Gcp, and Flow objects as unstructured values and manually reads their spec and status fields in `internal/controller/scaler/decode.go`. The approved design in `2026-12-16-kubecloudscaler-design.md` excludes importing the upstream Go module and vendoring its CRDs.

This proposal changes only that dependency boundary. It approves importing a pinned upstream KubeCloudScaler Go module for its API types, while retaining the portal's existing unstructured discovery, watches, domain model, read store, and read-only behavior.

## 2. Goals and non-goals

### Goals

- Reduce manual field-path decoding and catch API field/type drift at compile time.
- Preserve compatibility with older KubeCloudScaler status payloads.
- Preserve startup when KubeCloudScaler CRDs are absent and dynamic watch setup when they are installed later.
- Keep the portal domain independent of upstream Go types.

### Non-goals

- Importing KubeCloudScaler controllers, reconcilers, GCP clients, or other runtime implementation packages.
- Requiring KubeCloudScaler CRDs to be installed for the portal to start.
- Changing the watched API version, portal write behavior, schedule semantics, or read-store/API contracts.
- Vendoring upstream CRD manifests or making the portal track upstream `main`.

## 3. Dependency boundary

- Add one pinned `github.com/kubecloudscaler/kubecloudscaler` module requirement. Use the newest released version that provides the required `v1alpha3` API and passes the compatibility tests; record the selected version in `go.mod` and the implementation plan. Do not use a moving branch or an unpinned pseudo-version.
- Directly import only upstream `api/common` and `api/v1alpha3` packages. Any additional upstream imports must remain within its API packages; implementation must not import `internal`, controller, or GCP implementation packages.
- The API-only import does not compile the upstream controllers into the portal, but it does add the upstream module to the Go module graph. Review the resulting `go.mod` and dependency growth rather than assuming the import is dependency-free.
- Keep `internal/domain/scaler` free of upstream imports. Upstream types belong only in the controller adapter boundary.

## 4. Architecture and data flow

1. Keep the existing discovery and unstructured watches unchanged. CRD absence remains a normal state, and `CRDWatcher` continues to register watches as kinds become served.
2. Keep `Decode(*unstructured.Unstructured, time.Time)` as the caller-facing boundary used by the scaler reconciler and portal refill path.
3. In a focused adapter inside `internal/controller/scaler`, convert the unstructured object to the corresponding upstream typed object: `v1alpha3.K8s`, `v1alpha3.Gcp`, or `v1alpha3.Flow`.
4. Map the typed spec, metadata, and status into the existing `domainscaler.View`. Do not copy or expose `spec.config.authSecret`.
5. Use a small compatibility layer for legacy fields not represented by the pinned upstream Go types. Unstructured access may remain only for those compatibility fields; it must not be used to bypass the typed mapping for the main API schema.
6. Preserve the existing Flow behavior, including the distinction between absent and empty `status.resources`, and retain the existing child/owner-reference joining logic.

## 5. Error handling

- A malformed typed conversion is a decode error. The scaler reconciler returns the error for retry; portal refill skips only the affected object and reports it in the existing partial-sync outcome.
- Schedule parsing/evaluation errors remain non-fatal: return the view with `ScheduleError` and zeroed schedule-derived fields as today.
- Missing CRDs, absent optional status fields, and older status payloads must not cause startup failure or be mistaken for conversion failures.
- Existing deletion, feature-flag, remote-portal, and Flow-child behavior remains unchanged.

## 6. Testing and verification

- Reuse the existing JSON fixtures through the typed adapter and add coverage for all three kinds, legacy status, malformed conversion, absent versus empty Flow resources, schedule errors, and secret non-disclosure.
- Keep controller tests on fake unstructured clients; unit tests must not require upstream CRDs or an upstream checkout.
- Run focused scaler and portal-chain tests, then the full Go build/test suite and lint required by the repository workflow.
- Verify that the portal binary does not link upstream controller or GCP implementation packages and review the module/dependency diff for unintended growth.
- If the upstream module dependency is unacceptable after that review, stop and reconsider locally generated API types rather than silently importing implementation packages.

## 7. Documentation and rollout

- During implementation, update the earlier design's no-import constraint and the decoder comments to describe the new API-only dependency boundary.
- Pin upgrades deliberately with compatibility tests; do not follow upstream `main` automatically.
- No implementation or generated-code changes are authorized by this design document alone.

## 8. Acceptance criteria

- The main K8s, Gcp, and Flow fields are decoded through pinned upstream API types.
- Legacy payloads and Flow absent/empty distinctions remain covered by tests.
- The portal still starts without KubeCloudScaler CRDs and retains dynamic discovery.
- No upstream controller or GCP implementation package is imported.
- Focused and full verification passes, and the dependency review is recorded.
