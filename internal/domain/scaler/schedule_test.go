package scaler

import (
	"testing"
	"time"
)

func parisLoc(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatalf("load Europe/Paris: %v", err)
	}
	return loc
}

// nightWindow is active from 19:00 to 07:00 Paris every day: kubecloudscaler
// windows never cross midnight, so it reverses the 07:00-19:00 day window.
func nightWindow(name, typ string) PeriodWindow {
	return PeriodWindow{
		Name:      name,
		Type:      typ,
		Timezone:  "Europe/Paris",
		Recurring: true,
		Days:      []string{dayAll},
		Start:     "07:00",
		End:       "19:00",
		Reverse:   true,
	}
}

func TestMidnightWindow(t *testing.T) {
	t.Parallel()
	paris := parisLoc(t)
	periods := []PeriodWindow{nightWindow("night", PeriodDown)}

	at := time.Date(2026, 12, 16, 22, 0, 0, 0, paris)
	got, err := EvaluateSchedule(periods, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodDown || got.ActiveName != "night" || !got.InWindow {
		t.Fatalf("22:00 Paris: got %+v, want active down/night", got)
	}
	if want := time.Date(2026, 12, 17, 7, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("22:00 Paris: NextTransition = %v, want %v", got.NextTransition, want)
	}

	// After midnight, still the same window that started the day before.
	at = time.Date(2026, 12, 17, 3, 0, 0, 0, paris)
	got, err = EvaluateSchedule(periods, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodDown || !got.InWindow {
		t.Fatalf("03:00 Paris: got %+v, want active down", got)
	}
	if want := time.Date(2026, 12, 17, 7, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("03:00 Paris: NextTransition = %v, want %v", got.NextTransition, want)
	}

	at = time.Date(2026, 12, 16, 12, 0, 0, 0, paris)
	got, err = EvaluateSchedule(periods, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodNoAction || got.InWindow || got.ActiveName != "" {
		t.Fatalf("12:00 Paris: got %+v, want noaction", got)
	}
	if want := time.Date(2026, 12, 16, 19, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("12:00 Paris: NextTransition = %v, want %v", got.NextTransition, want)
	}
}

func TestTimezoneConversion(t *testing.T) {
	t.Parallel()
	// 21:30 UTC is 22:30 Paris in December: inside the window.
	at := time.Date(2026, 12, 16, 21, 30, 0, 0, time.UTC)
	got, err := EvaluateSchedule([]PeriodWindow{nightWindow("night", PeriodDown)}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodDown {
		t.Fatalf("got %+v, want down", got)
	}
}

func TestEmptyTimezoneIsUTC(t *testing.T) {
	t.Parallel()
	p := PeriodWindow{Name: "w", Type: PeriodUp, Recurring: true, Days: []string{"all"}, Start: "08:00", End: "10:00"}
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	got, err := EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodUp {
		t.Fatalf("got %+v, want up", got)
	}
	if want := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}
}

func TestUnknownTimezone(t *testing.T) {
	t.Parallel()
	p := nightWindow("night", PeriodDown)
	p.Timezone = "Mars/Olympus"
	if _, err := EvaluateSchedule([]PeriodWindow{p}, time.Now()); err == nil {
		t.Fatal("expected error for unknown timezone")
	}
}

func TestDaysFilter(t *testing.T) {
	t.Parallel()
	paris := parisLoc(t)
	p := nightWindow("friday-night", PeriodDown)
	p.Days = []string{"fri"}

	// 2026-12-18 is a Friday; 2026-12-19 a Saturday.
	fri := time.Date(2026, 12, 18, 22, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{p}, fri)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodDown {
		t.Fatalf("Friday 22:00: got %+v, want down", got)
	}
	if want := time.Date(2026, 12, 19, 0, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("Friday 22:00: NextTransition = %v, want %v (end of Friday)", got.NextTransition, want)
	}

	// Saturday: a reversed period applies only on its days.
	sat := time.Date(2026, 12, 19, 3, 0, 0, 0, paris)
	got, err = EvaluateSchedule([]PeriodWindow{p}, sat)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodNoAction {
		t.Fatalf("Saturday 03:00: got %+v, want noaction", got)
	}
	if want := time.Date(2026, 12, 25, 0, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}
}

func TestInvalidDay(t *testing.T) {
	t.Parallel()
	p := nightWindow("night", PeriodDown)
	p.Days = []string{"funday"}
	if _, err := EvaluateSchedule([]PeriodWindow{p}, time.Now()); err == nil {
		t.Fatal("expected error for invalid day")
	}
}

func TestInvalidClock(t *testing.T) {
	t.Parallel()
	p := nightWindow("night", PeriodDown)
	p.Start = "7pm"
	if _, err := EvaluateSchedule([]PeriodWindow{p}, time.Now()); err == nil {
		t.Fatal("expected error for invalid start time")
	}
}

func TestPlainDayWindow(t *testing.T) {
	t.Parallel()
	paris := parisLoc(t)
	p := nightWindow("night", PeriodDown)
	p.Reverse = false // the plain 07:00-19:00 day window

	at := time.Date(2026, 12, 16, 22, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodNoAction || got.InWindow {
		t.Fatalf("22:00: got %+v, want noaction", got)
	}
	// Boundary is the next start of the window.
	if want := time.Date(2026, 12, 17, 7, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}

	at = time.Date(2026, 12, 16, 12, 0, 0, 0, paris)
	got, err = EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodDown || !got.InWindow {
		t.Fatalf("12:00: got %+v, want down", got)
	}
}

func TestFirstPeriodWins(t *testing.T) {
	t.Parallel()
	paris := parisLoc(t)
	first := nightWindow("first", PeriodDown)
	second := nightWindow("second", PeriodUp)
	at := time.Date(2026, 12, 16, 22, 0, 0, 0, paris)

	got, err := EvaluateSchedule([]PeriodWindow{first, second}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodDown || got.ActiveName != "first" {
		t.Fatalf("got %+v, want first/down", got)
	}

	got, err = EvaluateSchedule([]PeriodWindow{second, first}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodUp || got.ActiveName != "second" {
		t.Fatalf("got %+v, want second/up", got)
	}
}

func fixedWindow(start, end string) PeriodWindow {
	return PeriodWindow{
		Name:     "fixed",
		Type:     PeriodDown,
		Timezone: "Europe/Paris",
		Start:    start,
		End:      end,
	}
}

func TestFixedWindowActive(t *testing.T) {
	t.Parallel()
	paris := parisLoc(t)
	p := fixedWindow("2026-12-16 10:00:00", "2026-12-17 10:00:00")
	at := time.Date(2026, 12, 16, 12, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodDown || !got.InWindow {
		t.Fatalf("got %+v, want down", got)
	}
	if want := time.Date(2026, 12, 17, 10, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}
}

func TestFixedWindowInTheFuture(t *testing.T) {
	t.Parallel()
	paris := parisLoc(t)
	p := fixedWindow("2026-12-25 10:00:00", "2026-12-26 10:00:00")
	at := time.Date(2026, 12, 16, 12, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodNoAction {
		t.Fatalf("got %+v, want noaction", got)
	}
	if want := time.Date(2026, 12, 25, 10, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}
}

func TestFixedWindowInThePast(t *testing.T) {
	t.Parallel()
	paris := parisLoc(t)
	p := fixedWindow("2026-12-14 10:00:00", "2026-12-15 10:00:00")
	at := time.Date(2026, 12, 16, 12, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodNoAction || got.InWindow {
		t.Fatalf("got %+v, want noaction", got)
	}
	if !got.NextTransition.IsZero() {
		t.Fatalf("NextTransition = %v, want zero", got.NextTransition)
	}
}

func TestInvalidFixedWindow(t *testing.T) {
	t.Parallel()
	p := fixedWindow("tomorrow", "2026-12-15 10:00:00")
	if _, err := EvaluateSchedule([]PeriodWindow{p}, time.Now()); err == nil {
		t.Fatal("expected error for invalid fixed start")
	}
}

func TestNextTransitionNearestAcrossPeriods(t *testing.T) {
	t.Parallel()
	paris := parisLoc(t)
	night := nightWindow("night", PeriodDown)
	soon := fixedWindow("2026-12-16 13:00:00", "2026-12-16 14:00:00")
	at := time.Date(2026, 12, 16, 12, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{night, soon}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := time.Date(2026, 12, 16, 13, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}
}

func TestNoPeriods(t *testing.T) {
	t.Parallel()
	got, err := EvaluateSchedule(nil, time.Now())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != PeriodNoAction || got.InWindow || !got.NextTransition.IsZero() || got.Approximate {
		t.Fatalf("got %+v, want idle zero result", got)
	}
}

func TestOnceIsApproximate(t *testing.T) {
	t.Parallel()
	paris := parisLoc(t)
	at := time.Date(2026, 12, 16, 22, 0, 0, 0, paris)

	plain := nightWindow("night", PeriodDown)
	once := nightWindow("night", PeriodDown)
	once.Once = true

	base, err := EvaluateSchedule([]PeriodWindow{plain}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, err := EvaluateSchedule([]PeriodWindow{once}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if base.Approximate {
		t.Fatal("plain window must not be approximate")
	}
	if !got.Approximate {
		t.Fatal("once window must be approximate")
	}
	if !got.NextTransition.Equal(base.NextTransition) {
		t.Fatalf("once changed NextTransition: %v vs %v", got.NextTransition, base.NextTransition)
	}
	if got.ActiveType != base.ActiveType || got.InWindow != base.InWindow {
		t.Fatalf("once changed active state: %+v vs %+v", got, base)
	}
}

func TestGracePeriodIsApproximate(t *testing.T) {
	t.Parallel()
	paris := parisLoc(t)
	at := time.Date(2026, 12, 16, 22, 0, 0, 0, paris)

	plain := nightWindow("night", PeriodDown)
	grace := nightWindow("night", PeriodDown)
	grace.GracePeriod = "5m"

	base, err := EvaluateSchedule([]PeriodWindow{plain}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, err := EvaluateSchedule([]PeriodWindow{grace}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Approximate {
		t.Fatal("gracePeriod window must be approximate")
	}
	if !got.NextTransition.Equal(base.NextTransition) {
		t.Fatalf("gracePeriod changed NextTransition: %v vs %v", got.NextTransition, base.NextTransition)
	}
}
