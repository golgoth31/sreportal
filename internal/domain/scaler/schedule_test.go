package scaler

import (
	"testing"
	"time"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load location %q: %v", name, err)
	}
	return loc
}

func nightWindow(name, typ string) PeriodWindow {
	return PeriodWindow{
		Name:      name,
		Type:      typ,
		Timezone:  "Europe/Paris",
		Recurring: true,
		Days:      []string{"all"},
		Start:     "19:00",
		End:       "07:00",
	}
}

func TestMidnightWindow(t *testing.T) {
	t.Parallel()
	paris := mustLoc(t, "Europe/Paris")
	periods := []PeriodWindow{nightWindow("night", "down")}

	at := time.Date(2026, 12, 16, 22, 0, 0, 0, paris)
	got, err := EvaluateSchedule(periods, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "down" || got.ActiveName != "night" || !got.InWindow {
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
	if got.ActiveType != "down" || !got.InWindow {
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
	if got.ActiveType != "noaction" || got.InWindow || got.ActiveName != "" {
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
	got, err := EvaluateSchedule([]PeriodWindow{nightWindow("night", "down")}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "down" {
		t.Fatalf("got %+v, want down", got)
	}
}

func TestEmptyTimezoneIsUTC(t *testing.T) {
	t.Parallel()
	p := PeriodWindow{Name: "w", Type: "up", Recurring: true, Days: []string{"all"}, Start: "08:00", End: "10:00"}
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	got, err := EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "up" {
		t.Fatalf("got %+v, want up", got)
	}
	if want := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}
}

func TestUnknownTimezone(t *testing.T) {
	t.Parallel()
	p := nightWindow("night", "down")
	p.Timezone = "Mars/Olympus"
	if _, err := EvaluateSchedule([]PeriodWindow{p}, time.Now()); err == nil {
		t.Fatal("expected error for unknown timezone")
	}
}

func TestDaysFilter(t *testing.T) {
	t.Parallel()
	paris := mustLoc(t, "Europe/Paris")
	p := nightWindow("friday-night", "down")
	p.Days = []string{"fri"}

	// 2026-12-18 is a Friday; 2026-12-19 a Saturday.
	fri := time.Date(2026, 12, 18, 22, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{p}, fri)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "down" {
		t.Fatalf("Friday 22:00: got %+v, want down", got)
	}

	// Saturday 03:00 belongs to the window that started Friday.
	sat := time.Date(2026, 12, 19, 3, 0, 0, 0, paris)
	got, err = EvaluateSchedule([]PeriodWindow{p}, sat)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "down" {
		t.Fatalf("Saturday 03:00: got %+v, want down", got)
	}

	// Saturday 22:00: no Saturday window; next start is next Friday 19:00.
	sat22 := time.Date(2026, 12, 19, 22, 0, 0, 0, paris)
	got, err = EvaluateSchedule([]PeriodWindow{p}, sat22)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "noaction" {
		t.Fatalf("Saturday 22:00: got %+v, want noaction", got)
	}
	if want := time.Date(2026, 12, 25, 19, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}
}

func TestInvalidDay(t *testing.T) {
	t.Parallel()
	p := nightWindow("night", "down")
	p.Days = []string{"funday"}
	if _, err := EvaluateSchedule([]PeriodWindow{p}, time.Now()); err == nil {
		t.Fatal("expected error for invalid day")
	}
}

func TestInvalidClock(t *testing.T) {
	t.Parallel()
	p := nightWindow("night", "down")
	p.Start = "7pm"
	if _, err := EvaluateSchedule([]PeriodWindow{p}, time.Now()); err == nil {
		t.Fatal("expected error for invalid start time")
	}
}

func TestReverseWindow(t *testing.T) {
	t.Parallel()
	paris := mustLoc(t, "Europe/Paris")
	p := nightWindow("night", "down")
	p.Reverse = true

	at := time.Date(2026, 12, 16, 22, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "noaction" || got.InWindow {
		t.Fatalf("22:00 reversed: got %+v, want noaction", got)
	}
	// Boundary is the end of the plain window.
	if want := time.Date(2026, 12, 17, 7, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}

	at = time.Date(2026, 12, 16, 12, 0, 0, 0, paris)
	got, err = EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "down" || !got.InWindow {
		t.Fatalf("12:00 reversed: got %+v, want down", got)
	}
}

func TestFirstPeriodWins(t *testing.T) {
	t.Parallel()
	paris := mustLoc(t, "Europe/Paris")
	first := nightWindow("first", "down")
	second := nightWindow("second", "up")
	at := time.Date(2026, 12, 16, 22, 0, 0, 0, paris)

	got, err := EvaluateSchedule([]PeriodWindow{first, second}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "down" || got.ActiveName != "first" {
		t.Fatalf("got %+v, want first/down", got)
	}

	got, err = EvaluateSchedule([]PeriodWindow{second, first}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "up" || got.ActiveName != "second" {
		t.Fatalf("got %+v, want second/up", got)
	}
}

func fixedWindow(start, end string) PeriodWindow {
	return PeriodWindow{
		Name:     "fixed",
		Type:     "down",
		Timezone: "Europe/Paris",
		Start:    start,
		End:      end,
	}
}

func TestFixedWindowActive(t *testing.T) {
	t.Parallel()
	paris := mustLoc(t, "Europe/Paris")
	p := fixedWindow("2026-12-16 10:00:00", "2026-12-17 10:00:00")
	at := time.Date(2026, 12, 16, 12, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "down" || !got.InWindow {
		t.Fatalf("got %+v, want down", got)
	}
	if want := time.Date(2026, 12, 17, 10, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}
}

func TestFixedWindowInTheFuture(t *testing.T) {
	t.Parallel()
	paris := mustLoc(t, "Europe/Paris")
	p := fixedWindow("2026-12-25 10:00:00", "2026-12-26 10:00:00")
	at := time.Date(2026, 12, 16, 12, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "noaction" {
		t.Fatalf("got %+v, want noaction", got)
	}
	if want := time.Date(2026, 12, 25, 10, 0, 0, 0, paris); !got.NextTransition.Equal(want) {
		t.Fatalf("NextTransition = %v, want %v", got.NextTransition, want)
	}
}

func TestFixedWindowInThePast(t *testing.T) {
	t.Parallel()
	paris := mustLoc(t, "Europe/Paris")
	p := fixedWindow("2026-12-14 10:00:00", "2026-12-15 10:00:00")
	at := time.Date(2026, 12, 16, 12, 0, 0, 0, paris)
	got, err := EvaluateSchedule([]PeriodWindow{p}, at)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ActiveType != "noaction" || got.InWindow {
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
	paris := mustLoc(t, "Europe/Paris")
	night := nightWindow("night", "down")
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
	if got.ActiveType != "noaction" || got.InWindow || !got.NextTransition.IsZero() || got.Approximate {
		t.Fatalf("got %+v, want idle zero result", got)
	}
}

func TestOnceIsApproximate(t *testing.T) {
	t.Parallel()
	paris := mustLoc(t, "Europe/Paris")
	at := time.Date(2026, 12, 16, 22, 0, 0, 0, paris)

	plain := nightWindow("night", "down")
	once := nightWindow("night", "down")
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
	paris := mustLoc(t, "Europe/Paris")
	at := time.Date(2026, 12, 16, 22, 0, 0, 0, paris)

	plain := nightWindow("night", "down")
	grace := nightWindow("night", "down")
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
