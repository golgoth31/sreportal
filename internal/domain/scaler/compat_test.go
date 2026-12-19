package scaler

import "testing"

func TestLegacyStatusDerivesReady(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		condition  *ReadyView
		periodType string
		failed     int
		want       ReadyView
	}{
		{
			name:       "failed with down period",
			periodType: PeriodDown,
			failed:     1,
			want:       ReadyView{Status: ReadyFalse, Reason: ReasonScalingFailed},
		},
		{
			name:       "noaction without failure",
			periodType: PeriodNoAction,
			want:       ReadyView{Status: ReadyTrue, Reason: ReasonNoAction},
		},
		{
			name:       "down without failure",
			periodType: PeriodDown,
			want:       ReadyView{Status: ReadyTrue, Reason: ReasonPeriodApplied},
		},
		{
			name:       "up without failure",
			periodType: PeriodUp,
			want:       ReadyView{Status: ReadyTrue, Reason: ReasonPeriodApplied},
		},
		{
			name:       "failed without period type",
			periodType: "",
			failed:     2,
			want:       ReadyView{Status: ReadyFalse, Reason: ReasonScalingFailed},
		},
		{
			name:       "no period type no failure",
			periodType: "",
			want:       ReadyView{},
		},
		{
			name:       "unknown period type no failure",
			periodType: "sideways",
			want:       ReadyView{},
		},
		{
			name:       "condition wins",
			condition:  &ReadyView{Status: "Unknown", Reason: "ChildrenNotReady", Message: "waiting"},
			periodType: PeriodDown,
			failed:     3,
			want:       ReadyView{Status: "Unknown", Reason: "ChildrenNotReady", Message: "waiting"},
		},
		{
			name:       "condition with empty status falls back",
			condition:  &ReadyView{Reason: "x"},
			periodType: PeriodUp,
			want:       ReadyView{Status: ReadyTrue, Reason: ReasonPeriodApplied},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := DeriveReady(tt.condition, tt.periodType, tt.failed)
			if got != tt.want {
				t.Fatalf("DeriveReady() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
