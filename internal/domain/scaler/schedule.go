package scaler

import (
	"fmt"
	"strings"
	"time"

	// Embed IANA zone data so time.LoadLocation can resolve IANA names when host
	// zoneinfo is unavailable. Host sources retain precedence. Programs importing
	// scaler intentionally inherit this fallback for static images.
	_ "time/tzdata"
)

const (
	clockLayout = "15:04"
	fixedLayout = "2006-01-02 15:04:05"

	// maxLookaheadDays bounds the search for recurring occurrences. A window
	// restricted to a single weekday recurs within 7 days; one more day
	// covers an occurrence that starts later than now on the same weekday
	// one week ahead, so the next start is always found.
	maxLookaheadDays = 8
)

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday,
	"mon": time.Monday,
	"tue": time.Tuesday,
	"wed": time.Wednesday,
	"thu": time.Thursday,
	"fri": time.Friday,
	"sat": time.Saturday,
}

// interval is a half-open [start, end) span of time. clipped marks an end
// cut by the search horizon rather than a real boundary.
type interval struct {
	start, end time.Time
	clipped    bool
}

// EvaluateSchedule computes the active period at now and the nearest future
// boundary of any period. It follows kubecloudscaler (pkg/period):
//
//   - An empty timezone means UTC.
//   - A recurring window is anchored to one calendar day: endTime "00:00"
//     means the end of that day (23:59:59), and an endTime before startTime
//     is an error. Windows never cross midnight; reverse a daytime window to
//     get a night one.
//   - Days match on their first 3 lowercase letters ("Monday" is "mon");
//     "all" matches every day. An empty day list matches no day, so the
//     period is never active, also when reversed.
//   - Reverse inverts the window only on the days the period matches: a
//     reversed period is active on those days outside the window, and never
//     on the other days.
//   - A fixed window ignores Reverse, and an end before its start is an
//     error.
//
// Windows are half-open: now == start is inside, now == end is outside.
// The first active period in slice order wins; when none is active the
// result is "noaction". Once and GracePeriod only set Approximate: they
// never change the clock. A recurring window with identical start and end,
// and a fixed window with identical start and end, are empty; a reversed
// recurring period with an empty window is active all day on its days.
//
// Wall clock times are resolved in the period timezone for each calendar
// day with time.Date. A time inside a spring-forward gap is shifted by the
// gap length (in Europe/Paris, 02:30 becomes 03:30 CEST); an occurrence whose
// start and end resolve to the same instant (a window fully inside the gap)
// is skipped that day. An ambiguous fall-back time resolves as time.Date
// does (in Europe/Paris, 02:30 on the fall-back night is 02:30 CET, the
// second occurrence). Weekdays always come from the calendar date, so a zone
// whose DST change happens at midnight keeps the right weekday.
//
// One invalid period (bad timezone, time format, order, or day) fails the
// whole evaluation: the error names that period.
func EvaluateSchedule(periods []PeriodWindow, now time.Time) (ScheduleResult, error) {
	res := ScheduleResult{ActiveType: PeriodNoAction}
	var (
		activeFound  bool
		nextApprox   bool
		activeApprox bool
	)

	for _, p := range periods {
		ivs, err := p.activeIntervals(now)
		if err != nil {
			return ScheduleResult{}, fmt.Errorf("period %q: %w", p.Name, err)
		}
		approx := p.IsApproximate()

		inside := false
		for _, iv := range ivs {
			if !now.Before(iv.start) && now.Before(iv.end) {
				inside = true
			}
			for i, b := range [2]time.Time{iv.start, iv.end} {
				if !b.After(now) || (i == 1 && iv.clipped) {
					continue
				}
				if res.NextTransition.IsZero() || b.Before(res.NextTransition) {
					res.NextTransition = b
					res.NextTransitionTimezone = p.Timezone
					nextApprox = approx
				} else if b.Equal(res.NextTransition) && approx {
					nextApprox = true
				}
			}
		}

		if !activeFound && inside {
			activeFound = true
			res.ActiveType = p.Type
			res.ActiveName = p.Name
			res.InWindow = true
			activeApprox = approx
		}
	}

	res.Approximate = activeApprox || (!res.NextTransition.IsZero() && nextApprox)
	return res, nil
}

// activeIntervals returns, sorted and merged, the spans during which the
// period is active (Reverse applied) that can contain now or start/end
// after it.
func (p PeriodWindow) activeIntervals(now time.Time) ([]interval, error) {
	loc := time.UTC
	if p.Timezone != "" {
		l, err := time.LoadLocation(p.Timezone)
		if err != nil {
			return nil, fmt.Errorf("load timezone %q: %w", p.Timezone, err)
		}
		loc = l
	}
	if p.Recurring {
		return p.recurringIntervals(now.In(loc), loc)
	}
	return p.fixedIntervals(loc)
}

func (p PeriodWindow) fixedIntervals(loc *time.Location) ([]interval, error) {
	start, err := time.ParseInLocation(fixedLayout, p.Start, loc)
	if err != nil {
		return nil, fmt.Errorf("parse start time %q: %w", p.Start, err)
	}
	end, err := time.ParseInLocation(fixedLayout, p.End, loc)
	if err != nil {
		return nil, fmt.Errorf("parse end time %q: %w", p.End, err)
	}
	if start.After(end) {
		return nil, fmt.Errorf("start time %q is after end time %q", p.Start, p.End)
	}
	if start.Equal(end) {
		return nil, nil
	}
	return []interval{{start: start, end: end}}, nil
}

// clock is a wall clock time of day.
type clock struct{ h, m, s int }

func (c clock) seconds() int { return c.h*3600 + c.m*60 + c.s }

func (p PeriodWindow) recurringIntervals(now time.Time, loc *time.Location) ([]interval, error) {
	st, err := time.Parse(clockLayout, p.Start)
	if err != nil {
		return nil, fmt.Errorf("parse start time %q: %w", p.Start, err)
	}
	et, err := time.Parse(clockLayout, p.End)
	if err != nil {
		return nil, fmt.Errorf("parse end time %q: %w", p.End, err)
	}
	start := clock{h: st.Hour(), m: st.Minute()}
	end := clock{h: et.Hour(), m: et.Minute()}
	if end == (clock{}) {
		// kubecloudscaler reads an endTime of 00:00 as the end of the day.
		end = clock{h: 23, m: 59, s: 59}
	}
	if start.seconds() > end.seconds() {
		return nil, fmt.Errorf("start time %q is after end time %q", p.Start, p.End)
	}
	days, err := parseDays(p.Days)
	if err != nil {
		return nil, err
	}

	y, m, d := now.Date()
	var out []interval
	add := func(s, e time.Time) {
		if !e.After(s) {
			// Empty, or fully inside a spring-forward gap this day.
			return
		}
		if n := len(out); n > 0 && !s.After(out[n-1].end) {
			if e.After(out[n-1].end) {
				out[n-1].end = e
			}
			return
		}
		out = append(out, interval{start: s, end: e})
	}
	// Start one day back so a reversed span that began yesterday counts.
	for offset := -1; offset <= maxLookaheadDays; offset++ {
		// The calendar day and its weekday come from a UTC noon: local
		// midnight may not exist on a DST change day (America/Santiago).
		day := time.Date(y, m, d+offset, 12, 0, 0, 0, time.UTC)
		if !days[day.Weekday()] {
			continue
		}
		dy, dm, dd := day.Date()
		s := time.Date(dy, dm, dd, start.h, start.m, start.s, 0, loc)
		e := time.Date(dy, dm, dd, end.h, end.m, end.s, 0, loc)
		if !p.Reverse {
			add(s, e)
			continue
		}
		add(time.Date(dy, dm, dd, 0, 0, 0, 0, loc), s)
		add(e, time.Date(dy, dm, dd+1, 0, 0, 0, 0, loc))
	}
	// A reversed span running into the last searched day may go on past it:
	// its end is the search horizon, not a transition.
	if n := len(out); n > 0 {
		horizon := time.Date(y, m, d+maxLookaheadDays+1, 0, 0, 0, 0, loc)
		out[n-1].clipped = !out[n-1].end.Before(horizon)
	}
	return out, nil
}

// dayPrefixLen is how many leading letters of a day kubecloudscaler reads.
const dayPrefixLen = 3

// parseDays turns the spec day list into a weekday set, as kubecloudscaler
// reads it: each day matches on its first 3 lowercase letters, "all" (any
// case) matches every day, and an empty list matches no day.
func parseDays(days []string) (map[time.Weekday]bool, error) {
	set := make(map[time.Weekday]bool, 7)
	for _, raw := range days {
		if len(raw) < dayPrefixLen {
			return nil, fmt.Errorf("invalid day %q", raw)
		}
		name := strings.ToLower(raw)[:dayPrefixLen]
		if name == "all" {
			for _, wd := range weekdays {
				set[wd] = true
			}
			continue
		}
		wd, ok := weekdays[name]
		if !ok {
			return nil, fmt.Errorf("invalid day %q", raw)
		}
		set[wd] = true
	}
	return set, nil
}
