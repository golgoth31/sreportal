package scaler

// DeriveReady returns the Ready view of a scaler. It prefers the upstream
// Ready condition when present with a non-empty status; a condition with an
// empty status falls through to the derivation below.
//
// An older kubecloudscaler that emits no Ready condition gets a readiness
// derived from the failure count and the current period type: failures give
// False/ScalingFailed, an up or down period gives True/PeriodApplied, and
// noaction gives True/NoAction. An unknown or empty period type gives an
// empty ReadyView.
func DeriveReady(condition *ReadyView, periodType string, failed int) ReadyView {
	if condition != nil && condition.Status != "" {
		return *condition
	}
	if failed > 0 {
		return ReadyView{Status: ReadyFalse, Reason: ReasonScalingFailed}
	}
	switch periodType {
	case PeriodUp, PeriodDown:
		return ReadyView{Status: ReadyTrue, Reason: ReasonPeriodApplied}
	case PeriodNoAction:
		return ReadyView{Status: ReadyTrue, Reason: ReasonNoAction}
	default:
		return ReadyView{}
	}
}
