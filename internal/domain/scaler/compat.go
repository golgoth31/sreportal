package scaler

// DeriveReady returns the Ready view of a scaler. It prefers the upstream
// condition when present. When the scaler has not been upgraded yet and the
// condition is absent, it derives readiness from the failure count and the
// current period type.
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
