// Package inscalc is the pure maths of the Insurance Tracker
// (docs/WAVE4_FEATURES.md §2, ADR-070): premium due dates by frequency
// with month-end and leap-day handling, which premium is next, the
// active → in grace → lapsed transitions (R2), the yearly premium (R6)
// and the default dates of a renewal (R3). It reads no clock and no
// database: today is always passed in, so every rule is unit tested.
//
// Dates are calendar days at UTC midnight (Day).
package inscalc

import "time"

// Premium frequencies.
const (
	FreqOnce       = "once"
	FreqMonthly    = "monthly"
	FreqQuarterly  = "quarterly"
	FreqHalfYearly = "half_yearly"
	FreqYearly     = "yearly"
)

// Premium states of a policy (R2). The other policy statuses (matured,
// surrendered, claimed out, closed) are recorded by the person.
const (
	StatusActive  = "active"
	StatusInGrace = "in_grace"
	StatusLapsed  = "lapsed"
)

// States of one premium due row.
const (
	DuePaid     = "paid"     // a live payment whose transaction counts
	DueUpcoming = "upcoming" // due after today
	DueToday    = "due"      // due today
	DueInGrace  = "in_grace" // past due, grace days not over
	DueOverdue  = "overdue"  // past the grace days: the policy lapsed on it
	DueMissed   = "missed"   // unpaid on or before a reinstatement: it no longer drives the status
)

// MaxDues bounds one schedule (100 years of monthly premiums).
const MaxDues = 1200

// MaxGraceDays bounds the grace period.
const MaxGraceDays = 365

// Day is the calendar date at UTC midnight.
func Day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// DaysBetween is b − a in whole days.
func DaysBetween(a, b time.Time) int { return int(Day(b).Sub(Day(a)).Hours() / 24) }

// ValidFrequency reports whether f is a premium frequency.
func ValidFrequency(f string) bool { return f == FreqOnce || StepMonths(f) > 0 }

// StepMonths is the months between two premiums (0 for a single premium
// or an unknown frequency).
func StepMonths(f string) int {
	switch f {
	case FreqMonthly:
		return 1
	case FreqQuarterly:
		return 3
	case FreqHalfYearly:
		return 6
	case FreqYearly:
		return 12
	}
	return 0
}

// PerYear is how many premiums fall in a year (0 for a single premium).
func PerYear(f string) int {
	if m := StepMonths(f); m > 0 {
		return 12 / m
	}
	return 0
}

// AnnualPremium is premium × premiums per year (R6): 0 for a single
// premium, which is not a yearly cost.
func AnnualPremium(premiumMinor int64, f string) int64 { return premiumMinor * int64(PerYear(f)) }

// addMonths adds n calendar months to the anchor, keeping its day of the
// month and clamping to the last day of a shorter month.
func addMonths(anchor time.Time, n int) time.Time {
	anchor = Day(anchor)
	first := time.Date(anchor.Year(), anchor.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	day := anchor.Day()
	if day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}

// DueDate is the n-th due date (0-based) of a schedule that starts on
// first. Every date is computed from first, never from the one before, so
// a clamped month does not shift the ones after it: 31 Jan monthly gives
// 28 (or 29) Feb, then 31 Mar; 29 Feb yearly gives 28 Feb in common years
// and 29 Feb again in leap years. A single premium has only n = 0.
func DueDate(first time.Time, freq string, n int) time.Time {
	return addMonths(first, n*StepMonths(freq))
}

// InTerm reports whether a due date belongs to the term: on or after the
// first due date and strictly before the end date (a premium falling on
// the day the cover ends would pay for nothing). No end date means the
// term never ends.
func InTerm(d time.Time, end *time.Time) bool { return end == nil || Day(d).Before(Day(*end)) }

// DueDates lists the schedule's due dates d with d ≤ until, oldest first,
// stopping at the end date (exclusive) and after MaxDues dates.
func DueDates(first time.Time, freq string, end *time.Time, until time.Time) []time.Time {
	out := []time.Time{}
	if !ValidFrequency(freq) {
		return out
	}
	until = Day(until)
	for n := 0; n < MaxDues; n++ {
		d := DueDate(first, freq, n)
		if d.After(until) || !InTerm(d, end) {
			break
		}
		out = append(out, d)
		if freq == FreqOnce {
			break
		}
	}
	return out
}

// GraceEnds is the last day of grace for a premium due on due.
func GraceEnds(due time.Time, graceDays int) time.Time { return Day(due).AddDate(0, 0, graceDays) }

// DueState is the state of an unpaid premium on today (R2): due after
// today → upcoming; due today → due; past due → in grace until the grace
// days pass, then overdue (the policy has lapsed, as recorded).
func DueState(due time.Time, graceDays int, today time.Time) string {
	due, today = Day(due), Day(today)
	switch {
	case due.After(today):
		return DueUpcoming
	case due.Equal(today):
		return DueToday
	case !today.After(GraceEnds(due, graceDays)):
		return DueInGrace
	}
	return DueOverdue
}

// Terms are a policy term's premium terms.
type Terms struct {
	FirstDue  time.Time
	Frequency string
	End       *time.Time // nil: no end date
	GraceDays int
	// Reinstated is the day the person last reinstated the policy: premiums
	// due on or before it that are still unpaid are "missed" and no longer
	// put the policy in grace or lapse it.
	Reinstated *time.Time
}

// Row is one premium due date with its state.
type Row struct {
	Date      time.Time
	State     string
	GraceEnds time.Time
}

// Schedule is a term's premium schedule on a given day.
type Schedule struct {
	Rows []Row // oldest first: every due date up to today, then up to `ahead` later ones
	// NextDue is the oldest unpaid premium that still counts (after any
	// reinstatement): it may be in the past while the policy is in grace or
	// lapsed. Nil when every premium of the term is paid (a single premium
	// that is paid has no schedule left).
	NextDue *time.Time
	// Status is active, in_grace or lapsed, from NextDue alone.
	Status string
	// GraceEnds is NextDue + grace days while the policy is in grace.
	GraceEnds *time.Time
	// LapsedOn is the first day the policy counts as lapsed (the day after
	// the grace days of NextDue ran out), set while lapsed.
	LapsedOn *time.Time
}

func key(d time.Time) string { return Day(d).Format("2006-01-02") }

// Build computes the schedule of terms on today. paid holds the due dates
// (YYYY-MM-DD) that have a payment that counts. ahead bounds how many
// future due dates are listed (the next one is always found, even with
// ahead = 0).
func Build(t Terms, paid map[string]bool, today time.Time, ahead int) Schedule {
	today = Day(today)
	s := Schedule{Rows: []Row{}, Status: StatusActive}
	if !ValidFrequency(t.Frequency) {
		return s
	}
	future := 0
	for n := 0; n < MaxDues; n++ {
		d := DueDate(t.FirstDue, t.Frequency, n)
		if !InTerm(d, t.End) {
			break
		}
		isFuture := d.After(today)
		isPaid := paid[key(d)]
		if isFuture && future >= ahead && (s.NextDue != nil || isPaid) {
			if s.NextDue != nil {
				break
			}
			// Paid ahead of time: keep looking for the next unpaid one.
			if t.Frequency == FreqOnce {
				break
			}
			continue
		}
		r := Row{Date: d, GraceEnds: GraceEnds(d, t.GraceDays)}
		switch {
		case isPaid:
			r.State = DuePaid
		case t.Reinstated != nil && !d.After(Day(*t.Reinstated)):
			r.State = DueMissed
		default:
			r.State = DueState(d, t.GraceDays, today)
			if s.NextDue == nil {
				next := d
				s.NextDue = &next
			}
		}
		if isFuture {
			future++
		}
		if !isFuture || future <= ahead || (s.NextDue != nil && s.NextDue.Equal(d)) {
			s.Rows = append(s.Rows, r)
		}
		if t.Frequency == FreqOnce {
			break
		}
	}
	if s.NextDue != nil {
		switch DueState(*s.NextDue, t.GraceDays, today) {
		case DueInGrace:
			s.Status = StatusInGrace
			g := GraceEnds(*s.NextDue, t.GraceDays)
			s.GraceEnds = &g
		case DueOverdue:
			s.Status = StatusLapsed
			l := GraceEnds(*s.NextDue, t.GraceDays).AddDate(0, 0, 1)
			s.LapsedOn = &l
		}
	}
	return s
}

// Scheduled reports whether d is one of the term's due dates.
func Scheduled(t Terms, d time.Time) bool {
	d = Day(d)
	if !ValidFrequency(t.Frequency) || d.Before(Day(t.FirstDue)) || !InTerm(d, t.End) {
		return false
	}
	for n := 0; n < MaxDues; n++ {
		x := DueDate(t.FirstDue, t.Frequency, n)
		if x.Equal(d) {
			return true
		}
		if x.After(d) || t.Frequency == FreqOnce {
			return false
		}
	}
	return false
}

// TermEnded reports whether the term's end date has passed on today. A
// policy without an end date (whole life) never ends.
func TermEnded(end *time.Time, today time.Time) bool {
	return end != nil && Day(today).After(Day(*end))
}

// RenewalDefaults suggests the next term of a yearly-renewed policy: it
// starts the day after the current term ends and runs one year (ending
// the day before the same date next year).
func RenewalDefaults(end time.Time) (start, newEnd time.Time) {
	start = Day(end).AddDate(0, 0, 1)
	return start, addMonths(start, 12).AddDate(0, 0, -1)
}

// CoverState compares cover on record with the person's own target (R4):
// "met" when the total reaches it, "below" with the shortfall otherwise.
// Without a target there is no judgement ("none").
func CoverState(totalMinor int64, targetMinor *int64) (state string, shortfall int64) {
	if targetMinor == nil {
		return "none", 0
	}
	if totalMinor >= *targetMinor {
		return "met", 0
	}
	return "below", *targetMinor - totalMinor
}
