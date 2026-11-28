// Package iou holds the Lend & Borrow rules (docs/PENDING_FEATURE.md §2,
// ADR-052) with no I/O: the IOU and item-loan state machines, and the
// exact remaining-amount calculation with optional simple interest.
//
// Interest is simple, never compounded: an annual rate in basis points on
// the remaining principal, counted in actual days over a 365-day year
// (actual/365). It accrues exactly (as a rational number of minor units)
// from the date the money was given; the accrued total is rounded half
// away from zero only when it is used or shown, and the rounding
// difference is reported. Every repayment and forgiven amount goes to the
// interest outstanding at its date first, then to principal. So at every
// point of the timeline
//
//	remaining = principal + rounded accrued interest − repayments − forgiven
//
// exactly, and an IOU closes (settled or forgiven) the day its remaining
// amount reaches zero: interest stops accruing then.
package iou

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"montra/backend/internal/domain/money"
)

// IOU states.
const (
	StatusDraft               = "draft"
	StatusPendingConfirmation = "pending_confirmation"
	StatusOpen                = "open"
	StatusSettled             = "settled"
	StatusDeclined            = "declined"
	StatusForgiven            = "forgiven"
)

// Item loan states.
const (
	ItemLent           = "lent"
	ItemReturned       = "returned"
	ItemClosedWithNote = "closed_with_note"
	ItemGivenAway      = "given_away"
)

// Money event kinds after the money was given.
const (
	EventRepayment   = "repayment"
	EventForgiveness = "forgiveness"
)

// DaysPerYear is the actual/365 day-count denominator.
const DaysPerYear = 365

// bpPerUnit is 100 % in basis points.
const bpPerUnit = 10000

var transitions = map[string][]string{
	StatusDraft:               {StatusPendingConfirmation, StatusOpen},
	StatusPendingConfirmation: {StatusOpen, StatusDeclined},
	StatusOpen:                {StatusSettled, StatusForgiven},
}

// CanTransition reports whether an IOU may move from one state to another
// (send, keep private, confirm, decline, settle, forgive). Settled,
// declined and forgiven are final.
func CanTransition(from, to string) bool {
	for _, t := range transitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

var itemTransitions = map[string][]string{
	ItemLent: {ItemReturned, ItemClosedWithNote, ItemGivenAway},
}

// CanTransitionItem reports whether an item loan may move between states.
// Only a lent item changes; returned, closed and given away are final.
func CanTransitionItem(from, to string) bool {
	for _, t := range itemTransitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

// IsFinal reports whether an IOU state is final.
func IsFinal(status string) bool {
	return status == StatusSettled || status == StatusDeclined || status == StatusForgiven
}

// IsOverdue reports whether an open IOU's promise date has passed (a
// display state, never stored: no penalties, no public labels).
func IsOverdue(status string, promise *time.Time, today time.Time) bool {
	return status == StatusOpen && promise != nil && DateOnly(today).After(DateOnly(*promise))
}

// DateOnly truncates a time to its calendar date at UTC midnight.
func DateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// DaysBetween counts actual calendar days from a to b (b − a).
func DaysBetween(a, b time.Time) int64 {
	return int64(DateOnly(b).Sub(DateOnly(a)).Hours() / 24)
}

// Terms are the agreed terms the calculation starts from.
type Terms struct {
	PrincipalMinor int64
	GivenOn        time.Time
	RateBP         int64 // 0 = no interest
}

// Event is a confirmed repayment or a forgiven amount.
type Event struct {
	Ref    string // caller's reference, echoed in Applied
	Kind   string // EventRepayment | EventForgiveness
	Date   time.Time
	Amount int64
}

// Segment is one accrual period at a constant remaining principal.
type Segment struct {
	From, To       time.Time
	Days           int64
	PrincipalMinor int64
	RateBP         int64
	Exact          *big.Rat // interest of the period in minor units, exact
}

// Applied is an event with its interest-first allocation.
type Applied struct {
	Event
	Interest       int64 // part that paid (or forgave) interest
	Principal      int64 // part that paid (or forgave) principal
	AccruedRounded int64 // rounded accrued interest up to the event date
	RemainingAfter int64
}

// Result is the full calculation as of a date.
type Result struct {
	Segments            []Segment
	Applied             []Applied
	AccrualEnd          time.Time // as-of date, or the closing date
	AccruedExact        *big.Rat  // total accrued interest in minor units, exact
	Accrued             int64     // AccruedExact rounded half away from zero
	Repaid              int64
	Forgiven            int64
	InterestPaid        int64 // by repayments and forgiveness
	PrincipalPaid       int64 // by repayments and forgiveness
	PrincipalRemaining  int64
	InterestOutstanding int64
	Remaining           int64
	ClosedOn            *time.Time
	ClosedBy            string // the kind of the event that brought remaining to zero
}

// RoundingDelta is exact − rounded accrued interest, in minor units.
func (r *Result) RoundingDelta() *big.Rat {
	return new(big.Rat).Sub(r.AccruedExact, new(big.Rat).SetInt64(r.Accrued))
}

// Errors.
var (
	ErrInvalidTerms = errors.New("invalid terms")
	ErrBeforeGiven  = errors.New("an event is dated before the money was given")
)

// ExceedsError is returned when an event is larger than the remaining
// amount (principal plus accrued interest) at its date.
type ExceedsError struct {
	Index     int   // position of the event in the sorted input
	Remaining int64 // remaining amount at the event's date
}

func (e *ExceedsError) Error() string {
	return fmt.Sprintf("event %d exceeds the remaining amount %d", e.Index, e.Remaining)
}

// SortEvents orders events by date, keeping the given order for the same
// date (callers pass them in recording order).
func SortEvents(events []Event) []Event {
	out := append([]Event(nil), events...)
	sort.SliceStable(out, func(i, j int) bool { return DateOnly(out[i].Date).Before(DateOnly(out[j].Date)) })
	return out
}

// Compute replays the terms and events (sorted by date, see SortEvents) up
// to asOf and returns the exact calculation. An event larger than the
// remaining amount at its date returns *ExceedsError; so does any event
// after the IOU closed.
func Compute(t Terms, events []Event, asOf time.Time) (*Result, error) {
	if t.PrincipalMinor <= 0 || t.RateBP < 0 {
		return nil, ErrInvalidTerms
	}
	given := DateOnly(t.GivenOn)
	r := &Result{AccruedExact: new(big.Rat), PrincipalRemaining: t.PrincipalMinor, Segments: []Segment{}, Applied: []Applied{}}
	cur := given
	settledInterest := int64(0) // interest paid or forgiven so far
	accrue := func(to time.Time) {
		to = DateOnly(to)
		if !to.After(cur) {
			return
		}
		days := DaysBetween(cur, to)
		if t.RateBP > 0 && r.PrincipalRemaining > 0 {
			exact := new(big.Rat).SetFrac(
				new(big.Int).Mul(new(big.Int).Mul(big.NewInt(r.PrincipalRemaining), big.NewInt(t.RateBP)), big.NewInt(days)),
				big.NewInt(bpPerUnit*DaysPerYear))
			r.Segments = append(r.Segments, Segment{From: cur, To: to, Days: days, PrincipalMinor: r.PrincipalRemaining, RateBP: t.RateBP, Exact: exact})
			r.AccruedExact.Add(r.AccruedExact, exact)
		}
		cur = to
	}
	rounded := func() (int64, error) { return money.RoundHalfAwayFromZero(r.AccruedExact) }
	for i, e := range events {
		d := DateOnly(e.Date)
		if d.Before(given) {
			return nil, ErrBeforeGiven
		}
		if e.Amount <= 0 {
			return nil, ErrInvalidTerms
		}
		if r.ClosedOn != nil {
			return nil, &ExceedsError{Index: i, Remaining: 0}
		}
		accrue(d)
		acc, err := rounded()
		if err != nil {
			return nil, err
		}
		unpaid := acc - settledInterest
		remaining := r.PrincipalRemaining + unpaid
		if e.Amount > remaining {
			return nil, &ExceedsError{Index: i, Remaining: remaining}
		}
		ip := min(e.Amount, unpaid)
		pp := e.Amount - ip
		settledInterest += ip
		r.PrincipalRemaining -= pp
		r.InterestPaid += ip
		r.PrincipalPaid += pp
		if e.Kind == EventForgiveness {
			r.Forgiven += e.Amount
		} else {
			r.Repaid += e.Amount
		}
		after := remaining - e.Amount
		r.Applied = append(r.Applied, Applied{Event: e, Interest: ip, Principal: pp, AccruedRounded: acc, RemainingAfter: after})
		if after == 0 {
			closed := d
			r.ClosedOn, r.ClosedBy = &closed, e.Kind
		}
	}
	if r.ClosedOn == nil {
		end := DateOnly(asOf)
		if end.Before(cur) {
			end = cur
		}
		accrue(end)
	}
	r.AccrualEnd = cur
	acc, err := rounded()
	if err != nil {
		return nil, err
	}
	r.Accrued = acc
	r.InterestOutstanding = acc - settledInterest
	r.Remaining = r.PrincipalRemaining + r.InterestOutstanding
	return r, nil
}

// FormatExact renders an exact minor-unit amount as a decimal string of
// minor units with up to places decimals (rounded half away from zero at
// the last place), trailing zeros trimmed: "14794.520548".
func FormatExact(r *big.Rat, places int) string {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(scale))
	n, err := money.RoundHalfAwayFromZero(scaled)
	if err != nil {
		return r.FloatString(places)
	}
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%0*d", places+1, n)
	whole, frac := s[:len(s)-places], strings.TrimRight(s[len(s)-places:], "0")
	out := whole
	if frac != "" {
		out += "." + frac
	}
	if neg && out != "0" {
		out = "-" + out
	}
	return out
}
