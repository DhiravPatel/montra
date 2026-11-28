// Package cardcycle holds Credit Card Manager's deterministic rules
// (docs/WAVE3_FEATURES.md §2.3, ADR-061): billing cycles from a statement
// day, the due date of a statement, Montra's cycle total, the payment
// status of a recorded statement, interest-free days and utilization. All
// dates are calendar days (midnight UTC values standing for a date in the
// person's time zone); money is integer minor units. It has no I/O.
package cardcycle

import (
	"strconv"
	"strings"
	"time"
)

// Day is the calendar date of t (as seen in t's location) at midnight UTC.
func Day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Today is the calendar date of now in loc (UTC when loc is nil).
func Today(now time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	return Day(now.In(loc))
}

// DaysIn is the number of days in a month.
func DaysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// clampDay is day clamped to the month's last day.
func clampDay(year int, month time.Month, day int) int {
	if day < 1 {
		day = 1
	}
	if n := DaysIn(year, month); day > n {
		return n
	}
	return day
}

// StatementDate is the statement date of a month: the statement day,
// clamped to the month's last day (day 31 in April is 30 April).
func StatementDate(year int, month time.Month, statementDay int) time.Time {
	return time.Date(year, month, clampDay(year, month, statementDay), 0, 0, 0, 0, time.UTC)
}

// Cycle is one billing cycle: Start through End (the statement date),
// both inclusive.
type Cycle struct {
	Start time.Time
	End   time.Time
}

// Contains reports whether the date d falls in the cycle.
func (c Cycle) Contains(d time.Time) bool {
	d = Day(d)
	return !d.Before(c.Start) && !d.After(c.End)
}

// Days is the cycle's length in days.
func (c Cycle) Days() int { return DaysBetween(c.Start, c.End) + 1 }

// CycleEnding is the cycle whose statement date falls in year/month: from
// the day after the previous month's statement date through this month's.
func CycleEnding(year int, month time.Month, statementDay int) Cycle {
	end := StatementDate(year, month, statementDay)
	prevMonth := time.Date(year, month-1, 1, 0, 0, 0, 0, time.UTC)
	prev := StatementDate(prevMonth.Year(), prevMonth.Month(), statementDay)
	return Cycle{Start: prev.AddDate(0, 0, 1), End: end}
}

// CycleFor is the cycle that contains the date d.
func CycleFor(d time.Time, statementDay int) Cycle {
	d = Day(d)
	c := CycleEnding(d.Year(), d.Month(), statementDay)
	if d.After(c.End) {
		next := time.Date(d.Year(), d.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		return CycleEnding(next.Year(), next.Month(), statementDay)
	}
	return c
}

// Previous is the cycle before c.
func Previous(c Cycle, statementDay int) Cycle {
	return CycleFor(c.Start.AddDate(0, 0, -1), statementDay)
}

// Next is the cycle after c.
func Next(c Cycle, statementDay int) Cycle {
	return CycleFor(c.End.AddDate(0, 0, 1), statementDay)
}

// LastClosed is the latest cycle whose statement date is on or before
// today (the statement most recently generated), and the open one.
func LastClosed(today time.Time, statementDay int) (closed, open Cycle) {
	open = CycleFor(today, statementDay)
	return Previous(open, statementDay), open
}

// IsStatementDate reports whether d is a statement date for statementDay.
func IsStatementDate(d time.Time, statementDay int) bool {
	d = Day(d)
	return StatementDate(d.Year(), d.Month(), statementDay).Equal(d)
}

// DueDate is the payment due date of the statement dated statementDate:
// the first day after it that is the due day (clamped to that month's last
// day). A due day on or before the statement day falls in the next month.
func DueDate(statementDate time.Time, dueDay int) time.Time {
	s := Day(statementDate)
	same := time.Date(s.Year(), s.Month(), clampDay(s.Year(), s.Month(), dueDay), 0, 0, 0, 0, time.UTC)
	if same.After(s) {
		return same
	}
	n := time.Date(s.Year(), s.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	return time.Date(n.Year(), n.Month(), clampDay(n.Year(), n.Month(), dueDay), 0, 0, 0, 0, time.UTC)
}

// DaysBetween is the number of calendar days from a to b (negative when b
// is before a).
func DaysBetween(a, b time.Time) int {
	return int(Day(b).Sub(Day(a)).Hours() / 24)
}

// InterestFree is the due date of the statement that will include a
// purchase made on purchase, and the days from the purchase to it.
func InterestFree(purchase time.Time, statementDay, dueDay int) (due time.Time, days int) {
	c := CycleFor(purchase, statementDay)
	due = DueDate(c.End, dueDay)
	return due, DaysBetween(purchase, due)
}

// ---------------------------------------------------------------- cycle totals

// Kinds of a card transaction for the cycle total.
const (
	KindSpend      = "spend"       // counted: adds to the cycle total
	KindCredit     = "credit"      // counted: a refund or credit, subtracted
	KindPayment    = "payment"     // a payment to the card: never counted as spend
	KindNotCounted = "not_counted" // opening balances and balance adjustments
)

// Classify says how a transaction on the card account counts. Payments are
// transfers into the card (from a bank account); opening balances and
// adjustments are corrections, not spending. Every other outflow is spend
// (purchases, fees, a cash advance or money moved out) and every other
// inflow is a refund or credit (refunds, cashback, reversals).
func Classify(txType, direction string) string {
	switch txType {
	case "opening_balance", "adjustment":
		return KindNotCounted
	case "transfer":
		if direction == "inflow" {
			return KindPayment
		}
		return KindSpend
	}
	if direction == "inflow" {
		return KindCredit
	}
	return KindSpend
}

// Signed is how much a transaction adds to the cycle total: +amount for a
// spend, -amount for a credit, 0 for a payment or a correction.
func Signed(kind string, amount int64) int64 {
	switch kind {
	case KindSpend:
		return amount
	case KindCredit:
		return -amount
	}
	return 0
}

// Item is one transaction on the card.
type Item struct {
	Type      string
	Direction string
	Amount    int64 // > 0, minor units of the card's currency
}

// Totals are a cycle's figures.
type Totals struct {
	Spends   int64 // sum of spends
	Credits  int64 // sum of refunds and credits
	Payments int64 // sum of payments (not part of the total)
	Total    int64 // Spends - Credits: Montra's cycle total
	Counted  int   // transactions in the total
}

// Sum adds up a cycle's transactions. Total is exactly the sum of the
// signed amounts of the counted ones.
func Sum(items []Item) Totals {
	var t Totals
	for _, it := range items {
		switch k := Classify(it.Type, it.Direction); k {
		case KindSpend:
			t.Spends += it.Amount
			t.Counted++
		case KindCredit:
			t.Credits += it.Amount
			t.Counted++
		case KindPayment:
			t.Payments += it.Amount
		}
	}
	t.Total = t.Spends - t.Credits
	return t
}

// ---------------------------------------------------------------- status

// Statuses of a statement.
const (
	StatusPaidInFull    = "paid_in_full"
	StatusMinimumPaid   = "minimum_paid"
	StatusPartiallyPaid = "partially_paid"
	StatusUnpaid        = "unpaid"
	StatusOverdue       = "overdue"
	// StatusPaidLate: the due date passed below the minimum due (the
	// statement was overdue), and payments after the due date, up to the
	// next statement date, brought what was paid to at least the minimum
	// due. The bank may still charge a late fee and interest; the status
	// says the payment arrived, late, instead of staying overdue forever.
	StatusPaidLate    = "paid_late"
	StatusNotRecorded = "not_recorded" // no statement recorded: Montra shows an estimate, never a status or a minimum due
)

// StatusInput is a recorded statement and the payments made toward it.
type StatusInput struct {
	StatementAmount int64     // from the bank's statement
	MinimumDue      int64     // from the bank's statement
	DueDate         time.Time // from the bank's statement
	Paid            int64     // payments after the statement date through the due date
	PaidLate        int64     // payments after the due date through the next statement date
	Today           time.Time // in the person's time zone
}

// Status applies the rules in order: paid (on time) ≥ statement amount is
// paid in full; ≥ minimum due is minimum paid; on or before the due date,
// > 0 is partially paid and 0 is unpaid; after the due date anything below
// the minimum due is overdue, until late payments bring the total paid to
// at least the minimum due (paid late).
func Status(in StatusInput) string {
	switch {
	case in.Paid >= in.StatementAmount:
		return StatusPaidInFull
	case in.Paid >= in.MinimumDue:
		return StatusMinimumPaid
	case Day(in.Today).After(Day(in.DueDate)):
		if in.PaidLate > 0 && in.Paid+in.PaidLate >= in.MinimumDue {
			return StatusPaidLate
		}
		return StatusOverdue
	case in.Paid > 0:
		return StatusPartiallyPaid
	}
	return StatusUnpaid
}

// ---------------------------------------------------------------- utilization

// NoteAboveBP is the utilization above which a gentle note is shown (30 %).
const NoteAboveBP = 3000

// Utilization is outstanding ÷ limit in basis points (rounded half up),
// and whether it is above 30 % (compared exactly, not after rounding).
// ok is false without a positive limit. Nothing owed is 0.
func Utilization(outstanding, limit int64) (bp int64, above bool, ok bool) {
	if limit <= 0 {
		return 0, false, false
	}
	if outstanding <= 0 {
		return 0, false, true
	}
	bp = (outstanding*20000 + limit) / (2 * limit)
	return bp, outstanding*10000 > limit*NoteAboveBP, true
}

// PercentText formats basis points as a percent with up to 2 decimals
// ("34.5", "30", "0.07").
func PercentText(bp int64) string {
	neg := bp < 0
	if neg {
		bp = -bp
	}
	s := strconv.FormatInt(bp/100, 10)
	if f := bp % 100; f != 0 {
		frac := strings.TrimRight(strconv.FormatInt(100+f, 10)[1:], "0")
		s += "." + frac
	}
	if neg {
		s = "-" + s
	}
	return s
}

// ParseDecimal parses a non-negative decimal with at most scale decimals
// into an integer of 10^-scale units ("42.5", 4 → 425000).
func ParseDecimal(s string, scale int) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 18 {
		return 0, false
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > scale || strings.Contains(frac, ".") {
		return 0, false
	}
	for _, r := range whole + frac {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	frac += strings.Repeat("0", scale-len(frac))
	v, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// FormatDecimal formats units of 10^-scale without trailing zeros.
func FormatDecimal(v int64, scale int) string {
	p := int64(1)
	for i := 0; i < scale; i++ {
		p *= 10
	}
	s := strconv.FormatInt(v/p, 10)
	if f := v % p; f != 0 {
		fs := strconv.FormatInt(p+f, 10)[1:]
		s += "." + strings.TrimRight(fs, "0")
	}
	return s
}
