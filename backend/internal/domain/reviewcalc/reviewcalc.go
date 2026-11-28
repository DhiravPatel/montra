// Package reviewcalc holds the deterministic week and streak rules of the
// Weekly Review (docs/WAVE4_FEATURES.md §6, docs/FEATURES.md §3.54,
// ADR-074): the review week that contains a moment in the person's time
// zone and week start, which week a finished review counts for, the streak
// of weeks finished in a row, and when the optional weekly reminder is due.
// It does no I/O.
//
// Dates are calendar dates: midnight UTC values whose year, month and day
// are the person's local date (like the ledger's local_date). Converting a
// moment to a local date is the only step that uses the time zone, so
// daylight-saving changes never make a week shorter or longer than seven
// days.
package reviewcalc

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// DateLayout is the wire format of a calendar date.
const DateLayout = "2006-01-02"

// WeekDays is the length of a review week.
const WeekDays = 7

// middleOffset is the day of a week that decides which week a finished
// review counts for when the week start has changed since (ADR-074).
const middleOffset = 3

// Week is one review week: Start to End inclusive (seven calendar days).
type Week struct {
	Start time.Time
	End   time.Time
}

// Contains reports whether the calendar date d is in the week.
func (w Week) Contains(d time.Time) bool { return !d.Before(w.Start) && !d.After(w.End) }

// Previous is the week before w.
func (w Week) Previous() Week { return WeekStarting(w.Start.AddDate(0, 0, -WeekDays)) }

// Middle is the fourth day of the week.
func (w Week) Middle() time.Time { return w.Start.AddDate(0, 0, middleOffset) }

// String formats the week as "YYYY-MM-DD..YYYY-MM-DD".
func (w Week) String() string { return w.Start.Format(DateLayout) + ".." + w.End.Format(DateLayout) }

// Date returns the calendar date y-m-d (midnight UTC).
func Date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// ParseDate parses YYYY-MM-DD into a calendar date.
func ParseDate(s string) (time.Time, error) { return time.ParseInLocation(DateLayout, s, time.UTC) }

// LocalDate is the calendar date of the moment t in loc (UTC when nil).
func LocalDate(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	l := t.In(loc)
	return Date(l.Year(), l.Month(), l.Day())
}

// WeekStarting is the week that begins on the calendar date start.
func WeekStarting(start time.Time) Week {
	s := Date(start.Year(), start.Month(), start.Day())
	return Week{Start: s, End: s.AddDate(0, 0, WeekDays-1)}
}

// WeekOf is the week containing the calendar date d when weeks begin on
// weekStart.
func WeekOf(d time.Time, weekStart time.Weekday) Week {
	day := Date(d.Year(), d.Month(), d.Day())
	diff := (int(day.Weekday()) - int(weekStart) + WeekDays) % WeekDays
	return WeekStarting(day.AddDate(0, 0, -diff))
}

// Current is the review week containing the moment now in loc.
func Current(now time.Time, loc *time.Location, weekStart time.Weekday) Week {
	return WeekOf(LocalDate(now, loc), weekStart)
}

// CountsFor is the week, under the current week start, that a review
// finished for the week beginning on finishedStart counts for: the one
// that shares at least four of its seven days with it, which is the week
// containing its middle (fourth) day. With an unchanged week start that is
// the same week; after a change every finished week still counts for
// exactly one week, and consecutive finished weeks still land on
// consecutive weeks, so a week-start change never breaks a streak.
func CountsFor(finishedStart time.Time, weekStart time.Weekday) Week {
	return WeekOf(WeekStarting(finishedStart).Middle(), weekStart)
}

// IsFinished reports whether a review finished for one of finishedStarts
// counts for the week w under weekStart.
func IsFinished(finishedStarts []time.Time, w Week, weekStart time.Weekday) bool {
	for _, s := range finishedStarts {
		if CountsFor(s, weekStart).Start.Equal(w.Start) {
			return true
		}
	}
	return false
}

// Streak is the run of weeks finished in a row.
type Streak struct {
	// Weeks is the number of consecutive finished weeks ending with the
	// current week, or with the previous week while the current one is
	// not finished yet (it is still open, so it does not break the run).
	// A missed week resets it to 0.
	Weeks int
	// FinishedThisWeek reports whether the current week is finished.
	FinishedThisWeek bool
	// Since is the first week of the run (nil when Weeks is 0).
	Since *Week
	// Longest is the longest run among all finished weeks.
	Longest int
}

// ComputeStreak computes the streak at the current week from the start
// dates of the weeks reviews were finished for (as stored when they were
// finished, under whichever week start applied then). Each finished week
// is first mapped to the current week start with CountsFor.
func ComputeStreak(finishedStarts []time.Time, current Week, weekStart time.Weekday) Streak {
	set := map[time.Time]bool{}
	for _, s := range finishedStarts {
		w := CountsFor(s, weekStart)
		if w.Start.After(current.Start) {
			continue // a week after the current one cannot be finished yet
		}
		set[w.Start] = true
	}
	out := Streak{FinishedThisWeek: set[current.Start]}
	w := current
	if !out.FinishedThisWeek {
		w = current.Previous()
	}
	for set[w.Start] {
		out.Weeks++
		since := w
		out.Since = &since
		w = w.Previous()
	}
	starts := make([]time.Time, 0, len(set))
	for s := range set {
		starts = append(starts, s)
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i].Before(starts[j]) })
	run := 0
	for i, s := range starts {
		if i > 0 && s.Equal(starts[i-1].AddDate(0, 0, WeekDays)) {
			run++
		} else {
			run = 1
		}
		out.Longest = max(out.Longest, run)
	}
	return out
}

// Reminder is the optional weekly reminder: a weekday and a local time.
type Reminder struct {
	Weekday time.Weekday
	// Minute is minutes after local midnight (0..1439), a multiple of
	// ReminderStepMinutes.
	Minute int
}

// ReminderStepMinutes is the granularity of the reminder time (the job
// that sends reminders runs every 15 minutes).
const ReminderStepMinutes = 15

// ErrBadTime is returned for a reminder time that is not HH:MM on a
// quarter hour.
var ErrBadTime = errors.New("use HH:MM in 24-hour time, on the hour or at :15, :30 or :45")

// ParseTime parses "HH:MM" into minutes after midnight.
func ParseTime(s string) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil || len(s) != 5 {
		return 0, ErrBadTime
	}
	m := t.Hour()*60 + t.Minute()
	if m%ReminderStepMinutes != 0 {
		return 0, ErrBadTime
	}
	return m, nil
}

// FormatTime formats minutes after midnight as "HH:MM".
func FormatTime(minute int) string { return fmt.Sprintf("%02d:%02d", minute/60, minute%60) }

// ReminderDue reports whether the reminder is due at the moment now in loc:
// on its weekday, at or after its time, until that local day ends. A
// reminder missed on its day is not sent later in the week (at most one
// per week, never a late nudge). The caller also checks that none was
// sent for the week yet and that the week is not finished.
func ReminderDue(now time.Time, loc *time.Location, r Reminder) bool {
	if loc == nil {
		loc = time.UTC
	}
	l := now.In(loc)
	return l.Weekday() == r.Weekday && l.Hour()*60+l.Minute() >= r.Minute
}
