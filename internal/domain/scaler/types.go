// Package scaler holds the pure domain logic for the KubeCloudScaler view:
// schedule evaluation and status compatibility. It has no dependency on the
// kubecloudscaler module nor on Kubernetes types.
package scaler

import (
	"context"
	"time"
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
	// Days holds "mon".."sun" or "all". Only used by recurring windows.
	Days       []string
	Start, End string
	// Once and Reverse mirror the spec flags. Reverse inverts the window.
	Once, Reverse bool
	GracePeriod   string
	// Approximate is true when Once or GracePeriod is set.
	Approximate bool
}

// ScheduleResult is the outcome of evaluating a set of periods at one instant.
type ScheduleResult struct {
	// ActiveType is "up", "down", or "noaction".
	ActiveType string
	ActiveName string
	InWindow   bool
	// NextTransition is the nearest future boundary of any period, zero when none.
	NextTransition time.Time
	Approximate    bool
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
	InWindow                   bool
	ResourceTypes              []string
	Namespaces                 []string
	ExcludeNamespaces          []string
	ProjectID, Region          string
	Periods                    []PeriodWindow
	Success, Failed            []ResourceResult
	Steps                      []Step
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

// Reader reads scaler views from the projection.
type Reader interface {
	List(ctx context.Context, portal string) ([]View, error)
}

// Writer mutates the scaler projection.
type Writer interface {
	Upsert(ctx context.Context, view View) error
	Delete(ctx context.Context, portal, kind, name string) error
	// DeleteKindName removes kind/name from every portal slice.
	DeleteKindName(ctx context.Context, kind, name string) error
	ReplacePortal(ctx context.Context, portal string, views []View) error
	DeletePortal(ctx context.Context, portal string) error
}

// CardCounts returns the success and failure counts shown on a scaler card.
// Flow projections keep those rows on steps, so a Flow sums step counts and
// uses failure rows when a step count is 0.
func CardCounts(v View) (success, failed int32) {
	if v.Kind == "Flow" {
		for _, step := range v.Steps {
			success += step.SuccessCount
			if step.FailedCount > 0 {
				failed += step.FailedCount
				continue
			}
			failed += int32(len(step.Failed)) //nolint:gosec // status row counts fit in int32
		}
		return success, failed
	}
	return int32(len(v.Success)), int32(len(v.Failed)) //nolint:gosec // status row counts fit in int32
}
