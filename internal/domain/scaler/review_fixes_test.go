package scaler

import (
	"strings"
	"testing"
	"time"
)

const (
	dayAll     = "all"
	fixedStart = "2027-01-10 08:00:00"
	fixedEnd   = "2027-01-10 10:00:00"
	tzParis    = "Europe/Paris"
	tzSantiago = "America/Santiago"
)

func mustEval(t *testing.T, periods []PeriodWindow, now time.Time) ScheduleResult {
	t.Helper()
	got, err := EvaluateSchedule(periods, now)
	if err != nil {
		t.Fatalf("EvaluateSchedule: %v", err)
	}
	return got
}

// daily builds a recurring window on days, every day when none is given.
func daily(tz, start, end string, days ...string) PeriodWindow {
	if len(days) == 0 {
		days = []string{dayAll}
	}
	return PeriodWindow{Name: "w", Type: PeriodDown, Timezone: tz, Recurring: true, Days: days, Start: start, End: end}
}

// utc builds an instant in 2027, the year of every DST fixture below.
func utc(m time.Month, d, h, mi int) time.Time {
	return time.Date(2027, m, d, h, mi, 0, 0, time.UTC)
}

func TestSpringGapPartialWindowStartsAfterGap(t *testing.T) {
	t.Parallel()
	p := []PeriodWindow{daily(tzParis, "02:30", "04:00")}
	// 03:15 CEST (01:15Z): 02:30 does not exist and resolves to 03:30 CEST.
	got := mustEval(t, p, utc(3, 28, 1, 15))
	if got.InWindow {
		t.Fatalf("03:15 CEST: %+v, want not yet active", got)
	}
	if want := utc(3, 28, 1, 30); !got.NextTransition.Equal(want) {
		t.Errorf("NextTransition = %v, want %v (03:30 CEST)", got.NextTransition, want)
	}
	if got := mustEval(t, p, utc(3, 28, 1, 45)); !got.InWindow || !got.NextTransition.Equal(utc(3, 28, 2, 0)) {
		t.Errorf("03:45 CEST: %+v, want active until 04:00 CEST", got)
	}
}

func TestSpringGapFullWindowIsSkipped(t *testing.T) {
	t.Parallel()
	p := []PeriodWindow{daily(tzParis, "02:00", "03:00")}
	// 01:00 CET (00:00Z) on the change day: the window lies in the gap.
	got := mustEval(t, p, utc(3, 28, 0, 0))
	if got.InWindow {
		t.Fatalf("got %+v, want inactive", got)
	}
	if want := utc(3, 29, 0, 0); !got.NextTransition.Equal(want) {
		t.Errorf("NextTransition = %v, want next day 02:00 CEST (%v)", got.NextTransition, want)
	}
}

func TestNightWindowAcrossDSTChanges(t *testing.T) {
	t.Parallel()
	night := daily(tzParis, "07:00", "19:00")
	night.Reverse = true
	p := []PeriodWindow{night}
	// Spring: 06:30 CEST, the window started 19:00 CET the day before.
	got := mustEval(t, p, utc(3, 28, 4, 30))
	if !got.InWindow || !got.NextTransition.Equal(utc(3, 28, 5, 0)) {
		t.Errorf("spring: %+v, want active until 07:00 CEST (05:00Z)", got)
	}
	// Fall: 06:30 CET, the window started 19:00 CEST the day before.
	got = mustEval(t, p, utc(10, 31, 5, 30))
	if !got.InWindow || !got.NextTransition.Equal(utc(10, 31, 6, 0)) {
		t.Errorf("fall: %+v, want active until 07:00 CET (06:00Z)", got)
	}
	if got.NextTransitionTimezone != tzParis {
		t.Errorf("NextTransitionTimezone = %q, want %s", got.NextTransitionTimezone, tzParis)
	}
}

func TestAmbiguousFallBackTimeUsesSecondOccurrence(t *testing.T) {
	t.Parallel()
	p := []PeriodWindow{daily(tzParis, "02:30", "03:30")}
	// 00:30Z is the first 02:30 (CEST): pinned as outside the window, which
	// starts at the second 02:30 (CET, 01:30Z).
	got := mustEval(t, p, utc(10, 31, 0, 30))
	if got.InWindow || !got.NextTransition.Equal(utc(10, 31, 1, 30)) {
		t.Errorf("first 02:30: %+v, want inactive, next 01:30Z", got)
	}
	if got := mustEval(t, p, utc(10, 31, 1, 45)); !got.InWindow {
		t.Errorf("second 02:45: %+v, want active", got)
	}
}

func TestMidnightDSTChangeKeepsWeekday(t *testing.T) {
	t.Parallel()
	// America/Santiago skips 00:00-01:00 on Sunday 2027-09-05.
	p := []PeriodWindow{daily(tzSantiago, "08:00", "10:00", "sun")}
	got := mustEval(t, p, utc(9, 5, 12, 0)) // 09:00 -03
	if !got.InWindow {
		t.Fatalf("Sunday 09:00 Santiago: %+v, want active", got)
	}
	if got := mustEval(t, p, utc(9, 4, 13, 0)); got.InWindow { // Saturday 09:00 -04
		t.Errorf("Saturday 09:00 Santiago: %+v, want inactive", got)
	}
}

func TestExactBoundaries(t *testing.T) {
	t.Parallel()
	w := daily("", "09:00", "17:00")
	got := mustEval(t, []PeriodWindow{w}, utc(1, 4, 9, 0))
	if !got.InWindow || !got.NextTransition.Equal(utc(1, 4, 17, 0)) {
		t.Errorf("now == start: %+v, want inside until 17:00", got)
	}
	got = mustEval(t, []PeriodWindow{w}, utc(1, 4, 17, 0))
	if got.InWindow || !got.NextTransition.Equal(utc(1, 5, 9, 0)) {
		t.Errorf("now == end: %+v, want outside, next = following start", got)
	}
	if got.NextTransitionTimezone != "" {
		t.Errorf("NextTransitionTimezone = %q, want empty (UTC)", got.NextTransitionTimezone)
	}

	w.Reverse = true
	if got := mustEval(t, []PeriodWindow{w}, utc(1, 4, 9, 0)); got.InWindow {
		t.Errorf("reverse at start: %+v, want inactive", got)
	}
	if got := mustEval(t, []PeriodWindow{w}, utc(1, 4, 17, 0)); !got.InWindow {
		t.Errorf("reverse at end: %+v, want active", got)
	}
}

func TestReverseEmptyWindowIsActiveAllDay(t *testing.T) {
	t.Parallel()
	w := daily("", "09:00", "09:00")
	w.Reverse = true
	got := mustEval(t, []PeriodWindow{w}, utc(1, 4, 12, 0))
	if !got.InWindow || got.ActiveType != PeriodDown || !got.NextTransition.IsZero() {
		t.Errorf("got %+v, want always active with no transition", got)
	}
}

func TestFixedWindowInZone(t *testing.T) {
	t.Parallel()
	w := PeriodWindow{Name: "f", Type: PeriodUp, Timezone: tzParis, Start: fixedStart, End: fixedEnd}
	got := mustEval(t, []PeriodWindow{w}, utc(1, 10, 7, 30))
	if !got.InWindow || !got.NextTransition.Equal(utc(1, 10, 9, 0)) || got.NextTransitionTimezone != tzParis {
		t.Errorf("got %+v, want active until 10:00 Paris (09:00Z)", got)
	}
	w.End = "2027-01-10"
	if _, err := EvaluateSchedule([]PeriodWindow{w}, utc(1, 10, 7, 30)); err == nil || !strings.Contains(err.Error(), "end") {
		t.Errorf("bad fixed end: err = %v", err)
	}
}

func TestDayParsing(t *testing.T) {
	t.Parallel()
	monday := utc(1, 4, 12, 0)
	for _, days := range [][]string{{"Monday"}, {"MONDAY"}, {"MON"}, {"All"}, {"tue", "aLL"}} {
		if got := mustEval(t, []PeriodWindow{daily("", "09:00", "17:00", days...)}, monday); !got.InWindow {
			t.Errorf("days %q on Monday: %+v, want active", days, got)
		}
	}
	friday := utc(1, 8, 12, 0)
	if got := mustEval(t, []PeriodWindow{daily("", "09:00", "17:00", "Friday")}, friday); !got.InWindow {
		t.Errorf(`"Friday" on Friday: %+v, want active`, got)
	}
	for _, bad := range []string{"funday", "mo", " Mon "} {
		if _, err := EvaluateSchedule([]PeriodWindow{daily("", "09:00", "17:00", bad)}, monday); err == nil {
			t.Errorf("invalid day %q accepted", bad)
		}
	}
}

// TestReversedFridayOnlyOnFriday pins kubecloudscaler's reverse: it applies
// only on the period's days, so a reversed Friday window is never active on
// other days.
func TestReversedFridayOnlyOnFriday(t *testing.T) {
	t.Parallel()
	w := daily("", "07:00", "19:00", "fri")
	w.Reverse = true
	p := []PeriodWindow{w}
	got := mustEval(t, p, utc(1, 7, 20, 0)) // Thursday
	if got.InWindow || !got.NextTransition.Equal(utc(1, 8, 0, 0)) {
		t.Errorf("Thursday 20:00: %+v, want inactive, next Friday 00:00", got)
	}
	if got := mustEval(t, p, utc(1, 8, 20, 0)); !got.InWindow || !got.NextTransition.Equal(utc(1, 9, 0, 0)) { // Friday 20:00
		t.Errorf("Friday 20:00: %+v, want active until Saturday 00:00", got)
	}
	if got := mustEval(t, p, utc(1, 9, 3, 0)); got.InWindow { // Saturday 03:00
		t.Errorf("Saturday 03:00: %+v, want inactive", got)
	}
}

func TestEndBeforeStartIsAnError(t *testing.T) {
	t.Parallel()
	if _, err := EvaluateSchedule([]PeriodWindow{daily("", "22:00", "06:00")}, utc(1, 4, 23, 0)); err == nil ||
		!strings.Contains(err.Error(), "after end") {
		t.Errorf("22:00-06:00: err = %v, want start after end", err)
	}
	fixed := PeriodWindow{Name: "f", Start: fixedEnd, End: fixedStart}
	if _, err := EvaluateSchedule([]PeriodWindow{fixed}, utc(1, 10, 9, 0)); err == nil {
		t.Error("fixed end before start accepted")
	}
}

func TestMidnightEndMeansEndOfDay(t *testing.T) {
	t.Parallel()
	w := daily("", "00:00", "00:00")
	got := mustEval(t, []PeriodWindow{w}, utc(1, 4, 12, 0))
	if !got.InWindow {
		t.Fatalf("00:00-00:00 at noon: %+v, want active", got)
	}
	if want := time.Date(2027, 1, 4, 23, 59, 59, 0, time.UTC); !got.NextTransition.Equal(want) {
		t.Errorf("NextTransition = %v, want %v", got.NextTransition, want)
	}
	if got := mustEval(t, []PeriodWindow{daily("", "08:00", "00:00")}, utc(1, 4, 22, 0)); !got.InWindow {
		t.Errorf("08:00-00:00 at 22:00: %+v, want active", got)
	}
	w.Reverse = true
	if got := mustEval(t, []PeriodWindow{w}, utc(1, 4, 12, 0)); got.InWindow {
		t.Errorf("reversed 00:00-00:00 at noon: %+v, want inactive", got)
	}
}

func TestEmptyDaysNeverActive(t *testing.T) {
	t.Parallel()
	w := PeriodWindow{Name: "w", Type: PeriodDown, Recurring: true, Start: "09:00", End: "17:00"}
	for _, rev := range []bool{false, true} {
		w.Reverse = rev
		if got := mustEval(t, []PeriodWindow{w}, utc(1, 4, 12, 0)); got.InWindow || !got.NextTransition.IsZero() {
			t.Errorf("reverse=%v: %+v, want never active", rev, got)
		}
	}
}

func TestFixedIgnoresReverse(t *testing.T) {
	t.Parallel()
	w := PeriodWindow{Name: "f", Type: PeriodUp, Start: fixedStart, End: fixedEnd, Reverse: true}
	if got := mustEval(t, []PeriodWindow{w}, utc(1, 10, 9, 0)); !got.InWindow {
		t.Errorf("reversed fixed inside: %+v, want active", got)
	}
	if got := mustEval(t, []PeriodWindow{w}, utc(1, 10, 12, 0)); got.InWindow {
		t.Errorf("reversed fixed outside: %+v, want inactive", got)
	}
}

func TestNextTransitionTimezoneIsOwner(t *testing.T) {
	t.Parallel()
	p := []PeriodWindow{
		daily("", "22:00", "23:00"),
		daily(tzParis, "13:00", "14:00"), // 12:00Z in winter, nearer
	}
	got := mustEval(t, p, utc(1, 4, 10, 0))
	if !got.NextTransition.Equal(utc(1, 4, 12, 0)) || got.NextTransitionTimezone != tzParis {
		t.Errorf("got %+v, want next 12:00Z owned by %s", got, tzParis)
	}
}

func TestIsApproximate(t *testing.T) {
	t.Parallel()
	if (PeriodWindow{}).IsApproximate() {
		t.Error("plain period approximate")
	}
	if !(PeriodWindow{Once: true}).IsApproximate() || !(PeriodWindow{GracePeriod: "5m"}).IsApproximate() {
		t.Error("once or grace period not approximate")
	}
}

func TestCountsAndFailures(t *testing.T) {
	t.Parallel()
	row := ResourceResult{Name: "x"}
	if got := (Step{FailedCount: 1, Failed: []ResourceResult{row, row}}).FailedTotal(); got != 2 {
		t.Errorf("FailedTotal rows = %d, want 2", got)
	}
	if got := (Step{FailedCount: 3, Failed: []ResourceResult{row}}).FailedTotal(); got != 3 {
		t.Errorf("FailedTotal count = %d, want 3", got)
	}

	flow := View{Kind: KindFlow, Failed: []ResourceResult{row}, Steps: []Step{
		{SuccessCount: 2, FailedCount: 1},
		{SuccessCount: 1, Failed: []ResourceResult{row, row}},
	}}
	if s, f := flow.CardCounts(); s != 3 || f != 4 {
		t.Errorf("Flow CardCounts = %d/%d, want 3/4", s, f)
	}
	k8s := View{Kind: KindK8s, Success: []ResourceResult{row}, Failed: []ResourceResult{row, row}}
	if s, f := k8s.CardCounts(); s != 1 || f != 2 {
		t.Errorf("K8s CardCounts = %d/%d, want 1/2", s, f)
	}

	cases := []struct {
		name string
		v    View
		want bool
	}{
		{"healthy", View{Kind: KindK8s, Ready: ReadyView{Status: ReadyTrue}}, false},
		{"rows", k8s, true},
		{"ready false", View{Kind: KindK8s, Ready: ReadyView{Status: ReadyFalse}}, true},
		{"step count", View{Kind: KindFlow, Steps: []Step{{FailedCount: 1}}}, true},
		{"step rows", View{Kind: KindFlow, Steps: []Step{{Failed: []ResourceResult{row}}}}, true},
	}
	for _, c := range cases {
		if got := c.v.HasFailures(); got != c.want {
			t.Errorf("%s: HasFailures = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCloneIsDeep(t *testing.T) {
	t.Parallel()
	v := View{
		ResourceTypes: []string{"a"}, Namespaces: []string{"n"}, ExcludeNamespaces: []string{"e"},
		Periods: []PeriodWindow{{Days: []string{"mon"}}},
		Success: []ResourceResult{{Name: "s"}}, Failed: []ResourceResult{{Name: "f"}},
		Steps: []Step{{Failed: []ResourceResult{{Name: "sf"}}}},
	}
	c := v.Clone()
	c.ResourceTypes[0], c.Namespaces[0], c.ExcludeNamespaces[0] = "x", "x", "x"
	c.Periods[0].Days[0] = "x"
	c.Success[0].Name, c.Failed[0].Name = "x", "x"
	c.Steps[0].Failed[0].Name = "x"
	if v.ResourceTypes[0] != "a" || v.Namespaces[0] != "n" || v.ExcludeNamespaces[0] != "e" ||
		v.Periods[0].Days[0] != "mon" || v.Success[0].Name != "s" || v.Failed[0].Name != "f" ||
		v.Steps[0].Failed[0].Name != "sf" {
		t.Errorf("Clone shares memory: %+v", v)
	}
	if (View{}).Clone().Steps != nil {
		t.Error("nil Steps became non-nil")
	}
	if (View{Steps: []Step{}}).Clone().Steps == nil {
		t.Error("empty Steps became nil")
	}
}
