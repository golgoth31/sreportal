package scaler

import (
	"fmt"
	"strings"
	"time"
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

// interval is a half-open [start, end) span of time.
type interval struct {
	start, end time.Time
}

// EvaluateSchedule computes the active period at now and the nearest future
// boundary of any period.
//
// An empty timezone means UTC. A recurring window whose end is before its
// start crosses midnight and is one window attributed to the day it starts.
// Windows are half-open: now == start is inside, now == end is outside.
// Reverse inverts the window. The first active period in slice order wins;
// when none is active the result is "noaction". Once and GracePeriod only set
// Approximate: they never change the clock.
//
// Recurring windows with identical start and end, and fixed windows whose end
// is not after their start, are empty. A Reverse period with an empty window
// is therefore always active.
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
// One invalid period (bad timezone, time format, or day) fails the whole
// evaluation: the error names that period.
func EvaluateSchedule(periods []PeriodWindow, now time.Time) (ScheduleResult, error) {
	res := ScheduleResult{ActiveType: PeriodNoAction}
	var (
		activeFound  bool
		nextApprox   bool
		activeApprox bool
	)

	for _, p := range periods {
		ivs, err := p.intervals(now)
		if err != nil {
			return ScheduleResult{}, fmt.Errorf("period %q: %w", p.Name, err)
		}
		approx := p.IsApproximate()

		inside := false
		for _, iv := range ivs {
			if !now.Before(iv.start) && now.Before(iv.end) {
				inside = true
			}
			for _, b := range [2]time.Time{iv.start, iv.end} {
				if !b.After(now) {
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

		if !activeFound && inside != p.Reverse {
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

// intervals returns the occurrences of the (non-reversed) window that can
// contain now or start/end after it.
func (p PeriodWindow) intervals(now time.Time) ([]interval, error) {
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
	if !end.After(start) {
		return nil, nil
	}
	return []interval{{start: start, end: end}}, nil
}

func (p PeriodWindow) recurringIntervals(now time.Time, loc *time.Location) ([]interval, error) {
	start, err := time.Parse(clockLayout, p.Start)
	if err != nil {
		return nil, fmt.Errorf("parse start time %q: %w", p.Start, err)
	}
	end, err := time.Parse(clockLayout, p.End)
	if err != nil {
		return nil, fmt.Errorf("parse end time %q: %w", p.End, err)
	}
	days, err := parseDays(p.Days)
	if err != nil {
		return nil, err
	}
	startMin := start.Hour()*60 + start.Minute()
	endMin := end.Hour()*60 + end.Minute()
	if startMin == endMin {
		return nil, nil
	}
	crossesMidnight := endMin < startMin

	y, m, d := now.Date()
	var out []interval
	// Start one day back so a window that began yesterday and ends today counts.
	for offset := -1; offset <= maxLookaheadDays; offset++ {
		// The calendar day and its weekday come from a UTC noon: local
		// midnight may not exist on a DST change day (America/Santiago).
		day := time.Date(y, m, d+offset, 12, 0, 0, 0, time.UTC)
		if !days[day.Weekday()] {
			continue
		}
		dy, dm, dd := day.Date()
		s := time.Date(dy, dm, dd, start.Hour(), start.Minute(), 0, 0, loc)
		endDay := dd
		if crossesMidnight {
			endDay++
		}
		e := time.Date(dy, dm, endDay, end.Hour(), end.Minute(), 0, 0, loc)
		if !e.After(s) {
			// The whole window falls in a spring-forward gap this day.
			continue
		}
		out = append(out, interval{start: s, end: e})
	}
	return out, nil
}

// parseDays turns the spec day list into a weekday set. An empty list means
// every day, like "all".
func parseDays(days []string) (map[time.Weekday]bool, error) {
	set := make(map[time.Weekday]bool, 7)
	if len(days) == 0 {
		days = []string{"all"}
	}
	for _, raw := range days {
		name := strings.ToLower(strings.TrimSpace(raw))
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
