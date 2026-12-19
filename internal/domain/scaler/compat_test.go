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
			periodType: "down",
			failed:     1,
			want:       ReadyView{Status: "False", Reason: "ScalingFailed"},
		},
		{
			name:       "noaction without failure",
			periodType: "noaction",
			want:       ReadyView{Status: "True", Reason: "NoAction"},
		},
		{
			name:       "down without failure",
			periodType: "down",
			want:       ReadyView{Status: "True", Reason: "PeriodApplied"},
		},
		{
			name:       "up without failure",
			periodType: "up",
			want:       ReadyView{Status: "True", Reason: "PeriodApplied"},
		},
		{
			name:       "failed without period type",
			periodType: "",
			failed:     2,
			want:       ReadyView{Status: "False", Reason: "ScalingFailed"},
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
			periodType: "down",
			failed:     3,
			want:       ReadyView{Status: "Unknown", Reason: "ChildrenNotReady", Message: "waiting"},
		},
		{
			name:       "condition with empty status falls back",
			condition:  &ReadyView{Reason: "x"},
			periodType: "up",
			want:       ReadyView{Status: "True", Reason: "PeriodApplied"},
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
