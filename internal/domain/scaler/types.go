// Package scaler holds the pure domain logic for the KubeCloudScaler view:
// schedule evaluation and status compatibility. It has no dependency on the
// kubecloudscaler module nor on Kubernetes types.
package scaler

import "time"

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
