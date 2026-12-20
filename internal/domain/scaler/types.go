// Package scaler holds the pure domain logic for the KubeCloudScaler view:
// schedule evaluation, status compatibility, card counts and the read-store
// ports. It has no dependency on the kubecloudscaler module nor on Kubernetes
// types.
package scaler

import (
	"context"
	"slices"
	"time"
)

// Kinds of kubecloudscaler.cloud/v1alpha3 objects projected by the portal.
const (
	KindK8s  = "K8s"
	KindGcp  = "Gcp"
	KindFlow = "Flow"
)

// Period types understood by the schedule evaluator and the status
// compatibility rules.
const (
	PeriodUp       = "up"
	PeriodDown     = "down"
	PeriodNoAction = "noaction"
)

// Ready statuses and the reasons derived when the upstream condition is absent.
const (
	ReadyTrue  = "True"
	ReadyFalse = "False"

	ReasonScalingFailed = "ScalingFailed"
	ReasonPeriodApplied = "PeriodApplied"
	ReasonNoAction      = "NoAction"
)

// PeriodWindow is one scheduling period of a scaler, copied from its spec.
type PeriodWindow struct {
	Name, Type, Timezone string
	// Recurring selects HH:MM windows on Days; otherwise Start and End are
	// fixed "YYYY-MM-DD HH:MM:SS" instants.
	Recurring bool
	// Days holds day names read on their first 3 letters, case-insensitive
	// ("mon", "Monday"), or "all". An empty list matches no day. Only used
	// by recurring windows.
	Days       []string
	Start, End string
	// Once and Reverse mirror the spec flags. Reverse inverts a recurring
	// window on its days; fixed windows ignore it.
	Once, Reverse bool
	GracePeriod   string
}

// IsApproximate reports whether the period makes schedule predictions
// approximate: a once period or a grace period shifts the real transition
// away from the clock.
func (p PeriodWindow) IsApproximate() bool {
	return p.Once || p.GracePeriod != ""
}

// ScheduleResult is the outcome of evaluating a set of periods at one instant.
type ScheduleResult struct {
	// ActiveType is the active period's Type, or "noaction" when no period
	// is active.
	ActiveType string
	ActiveName string
	// InWindow is true when a period is active. For a Reverse period that
	// means now is outside its window.
	InWindow bool
	// NextTransition is the nearest future boundary of any period, zero when none.
	NextTransition time.Time
	// NextTransitionTimezone is the timezone of the period that owns
	// NextTransition. Empty means UTC.
	NextTransitionTimezone string
	Approximate            bool
}

// ReadyView is the Ready condition of a scaler as shown by the portal.
type ReadyView struct {
	// Status is "True", "False", "Unknown", or "" when unknown to the portal.
	Status  string
	Reason  string
	Message string
}

// View is the portal projection of one scaler resource.
type View struct {
	Portal, Kind, Name, UID    string
	DryRun, Stale, Approximate bool
	Generation                 int64
	ObservedGeneration         int64
	Ready                      ReadyView
	PeriodType, PeriodName     string
	LastTransition             time.Time
	NextTransition             time.Time
	// NextTransitionTimezone is the timezone of the period that owns
	// NextTransition. Empty means UTC.
	NextTransitionTimezone string
	// InWindow is true when a period is active. For a Reverse period that
	// means now is outside its window.
	InWindow bool
	// ScheduleError is set when the periods could not be evaluated (bad
	// timezone, time format or day). InWindow, NextTransition and
	// Approximate are then zero.
	ScheduleError     string
	ResourceTypes     []string
	Namespaces        []string
	ExcludeNamespaces []string
	ProjectID, Region string
	Periods           []PeriodWindow
	Success, Failed   []ResourceResult
	Steps             []Step
}

// ResourceResult is the outcome of scaling one resource.
type ResourceResult struct {
	Kind, Namespace, Name, Detail string
}

// Step is one step of a flow scaler.
type Step struct {
	Name, Kind, PeriodType, PeriodName, Ready string
	SuccessCount, FailedCount                 int32
	Failed                                    []ResourceResult
}

// FailedTotal is the number of failures of the step: the reported
// FailedCount, or the number of failure rows when that is larger.
func (s Step) FailedTotal() int32 {
	return max(s.FailedCount, int32(len(s.Failed))) //nolint:gosec // status row counts fit in int32
}

// CardCounts returns the success and failure counts shown on a scaler card.
// A Flow keeps its rows on steps, so it sums the step SuccessCount and
// FailedTotal, plus its own failure rows.
func (v View) CardCounts() (success, failed int32) {
	if v.Kind == KindFlow {
		for _, step := range v.Steps {
			success += step.SuccessCount
			failed += step.FailedTotal()
		}
		return success, failed + int32(len(v.Failed)) //nolint:gosec // status row counts fit in int32
	}
	return int32(len(v.Success)), int32(len(v.Failed)) //nolint:gosec // status row counts fit in int32
}

// HasFailures reports whether the scaler is failing: it has failure rows, a
// step with failures, or a Ready condition of "False".
func (v View) HasFailures() bool {
	if len(v.Failed) > 0 || v.Ready.Status == ReadyFalse {
		return true
	}
	for _, step := range v.Steps {
		if step.FailedTotal() > 0 {
			return true
		}
	}
	return false
}

// Clone returns a deep copy of v. Nil slices stay nil and empty slices stay
// empty, so a Flow whose Steps is empty but non-nil keeps that shape.
func (v View) Clone() View {
	out := v
	out.ResourceTypes = slices.Clone(v.ResourceTypes)
	out.Namespaces = slices.Clone(v.Namespaces)
	out.ExcludeNamespaces = slices.Clone(v.ExcludeNamespaces)
	out.Success = slices.Clone(v.Success)
	out.Failed = slices.Clone(v.Failed)
	if v.Periods != nil {
		out.Periods = make([]PeriodWindow, len(v.Periods))
		for i, p := range v.Periods {
			p.Days = slices.Clone(p.Days)
			out.Periods[i] = p
		}
	}
	if v.Steps != nil {
		out.Steps = make([]Step, len(v.Steps))
		for i, s := range v.Steps {
			s.Failed = slices.Clone(s.Failed)
			out.Steps[i] = s
		}
	}
	return out
}

// SyncState is the refresh state of one portal's scaler bucket.
type SyncState struct {
	// LastSynced is when the bucket was last refreshed successfully. Zero
	// when it never was.
	LastSynced time.Time
	// Error explains why the last refresh failed. Empty when it succeeded.
	Error string
	// Remote is true when the bucket mirrors a remote portal, false when it
	// holds local cards. A portal that switches between local and remote
	// purges a bucket of the other kind when its first refresh fails.
	Remote bool
}

// Reader reads scaler views from the projection.
type Reader interface {
	// List returns copies of the views of portal's bucket, sorted by kind
	// then name.
	List(ctx context.Context, portal string) ([]View, error)
	// SyncState returns the refresh state of portal's bucket.
	SyncState(ctx context.Context, portal string) (SyncState, error)
}

// Writer mutates the scaler projection. The projection holds one bucket per
// portal; each bucket holds at most one view per kind/name.
type Writer interface {
	// Upsert stores a copy of view in the bucket of view.Portal. It rejects
	// a view with an empty Portal, Kind or Name. It does nothing when
	// view.Portal was purged by DeletePortal and not refilled since.
	Upsert(ctx context.Context, view View) error
	// Move atomically removes view's kind/name from each bucket in
	// clearFrom (except view.Portal) and upserts view. It rejects the same
	// views as Upsert, and skips the upsert into a purged portal as Upsert
	// does.
	Move(ctx context.Context, view View, clearFrom []string) error
	// DeleteKindName removes kind/name from each bucket in portals. Other
	// buckets are left untouched.
	//
	// Upsert, Move and DeleteKindName never change a bucket written by
	// ReplaceRemote: it mirrors a remote portal.
	DeleteKindName(ctx context.Context, kind, name string, portals []string) error
	// ReplacePortal replaces portal's bucket with copies of views, as a
	// local bucket. Each view's Portal is rewritten to portal; when two
	// views share a kind/name the last one wins. An empty slice deletes the
	// bucket. The sync state of the portal is kept. It reopens a portal
	// purged by DeletePortal.
	ReplacePortal(ctx context.Context, portal string, views []View) error
	// BeginRefill starts a local refill of portal and returns a mark to
	// take before listing the objects. Until ReplacePortalSince or
	// EndRefill, the incremental writes to portal are recorded.
	BeginRefill(ctx context.Context, portal string) (uint64, error)
	// ReplacePortalSince is ReplacePortal for a refill begun at mark: the
	// incremental writes to portal recorded after mark are replayed over
	// views, so a delete or update made while the refill listed its
	// objects is not undone by the older list. It ends the refill.
	ReplacePortalSince(ctx context.Context, portal string, views []View, mark uint64) error
	// EndRefill ends a refill that does not replace the bucket.
	EndRefill(ctx context.Context, portal string) error
	// ReplaceRemote replaces portal's bucket as ReplacePortal does, and
	// marks it as the mirror of a remote portal until a local replace or
	// DeletePortal.
	ReplaceRemote(ctx context.Context, portal string, views []View) error
	// DeletePortal removes portal's bucket and its sync state, and closes
	// the portal to Upsert and Move until ReplacePortal refills it.
	DeletePortal(ctx context.Context, portal string) error
	// RecordSync stores the refresh state of portal's bucket.
	RecordSync(ctx context.Context, portal string, s SyncState) error
}
