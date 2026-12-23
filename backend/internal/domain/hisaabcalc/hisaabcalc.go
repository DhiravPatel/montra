// Package hisaabcalc is the pure month maths of Household Help and Daily
// Hisaab (docs/FEATURES.md §3.56): what a helper earned in a month from
// their salary, working days, leaves and absences, and what a daily supply
// (milk, newspaper, tiffin, water) cost from the quantity delivered each
// day and the rate in force that day.
//
// Only exceptions are stored: a working (or delivery) day with no mark
// counts as present (or delivered at the usual quantity). All money is in
// integer minor units; each line is rounded once (half up) and the total
// is the sum of the rounded lines, so the sum shown always adds up.
package hisaabcalc

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Kinds of item.
const (
	KindHelper = "helper"
	KindSupply = "supply"
)

// Pay bases.
const (
	BasisMonthly = "monthly"  // helper: a monthly salary, prorated over the month's working days
	BasisPerDay  = "per_day"  // helper: paid for each day worked
	BasisPerUnit = "per_unit" // supply: quantity × rate
)

// Day statuses. A stored mark has one of the first six; off and none are
// computed.
const (
	Present   = "present"
	Absent    = "absent"
	HalfDay   = "half_day"
	PaidLeave = "paid_leave"
	Delivered = "delivered"
	Skipped   = "skipped"
	Off       = "off"  // not a working or delivery day and not marked
	None      = "none" // outside the item's start and end dates
)

// Line codes of a month statement.
const (
	LineSalary     = "salary"            // monthly: scheduled days × salary ÷ working days in the month
	LineExtraDays  = "extra_days"        // monthly: days worked on an off day
	LineAbsence    = "absence_deduction" // monthly: absences beyond the paid leaves (subtracted)
	LineDayPay     = "day_pay"           // per_day: days worked × day rate
	LineSupply     = "supply"            // per_unit: quantity × rate
	QtyScale       = 100                 // quantities are kept in hundredths
	MaxQtyCenti    = 100000              // 1000 units a day
	MaxAmountMinor = 1_000_000_000_000   // 10^12 minor units per rate or entry
)

// Rate is an amount in force from a date: a monthly salary, a day rate or
// a price per unit.
type Rate struct {
	From   time.Time
	Amount int64
}

// Mark is a stored exception for one day. Qty (hundredths) is set only for
// a delivered supply.
type Mark struct {
	Status string
	Qty    int64
}

// Item is what the maths needs to know about a helper or supply.
type Item struct {
	Kind           string
	Basis          string
	WorkDays       int // bit 0 = Monday … bit 6 = Sunday
	DefaultQty     int64
	PaidLeaves     int
	DeductAbsences bool
	Start          time.Time
	End            *time.Time
	Rates          []Rate // at least one
}

// Day is one calendar day of a month statement.
type Day struct {
	Date      time.Time
	InRange   bool
	Scheduled bool // a working or delivery day within the item's dates
	Status    string
	Marked    bool
	Qty       int64 // supply: hundredths delivered
	Rate      int64
	Future    bool
}

// Line is one row of the sum. Units are half days for helpers and
// hundredths for supplies. Amount is never negative; Subtract says whether
// it is taken away.
type Line struct {
	Code     string
	Units    int64
	Rate     int64
	Amount   int64
	Subtract bool
}

// Month is a computed month statement.
type Month struct {
	Days          []Day
	WorkingDays   int // scheduled days in the whole month (the salary divisor)
	Scheduled     int // scheduled days within the item's dates
	WorkedHalves  int64
	AbsentDays    int
	HalfDays      int
	PaidLeaveDays int
	ExtraHalves   int64
	UnpaidHalves  int64
	Delivered     int
	Skipped       int
	TotalQty      int64
	Lines         []Line
	Earned        int64
	Projected     bool // some counted days are after today
}

// WeekdayBit is the work_days bit of a date (Monday = bit 0).
func WeekdayBit(d time.Time) int {
	wd := int(d.Weekday()) // Sunday = 0
	return 1 << ((wd + 6) % 7)
}

// Scheduled reports whether d is one of the item's working days.
func Scheduled(workDays int, d time.Time) bool { return workDays&WeekdayBit(d) != 0 }

// MaskFromDays turns ISO weekdays (1 = Monday … 7 = Sunday) into a mask.
func MaskFromDays(days []int) (int, error) {
	m := 0
	for _, d := range days {
		if d < 1 || d > 7 {
			return 0, errors.New("weekday out of range")
		}
		m |= 1 << (d - 1)
	}
	if m == 0 {
		return 0, errors.New("no weekdays")
	}
	return m, nil
}

// DaysFromMask is the inverse of MaskFromDays, in order.
func DaysFromMask(m int) []int {
	out := []int{}
	for d := 1; d <= 7; d++ {
		if m&(1<<(d-1)) != 0 {
			out = append(out, d)
		}
	}
	return out
}

// MonthStart is the first day of t's month (UTC midnight).
func MonthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// ParseMonth reads YYYY-MM.
func ParseMonth(s string) (time.Time, error) {
	t, err := time.Parse("2006-01", strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, errors.New("month must be YYYY-MM")
	}
	return MonthStart(t), nil
}

// FormatMonth writes YYYY-MM.
func FormatMonth(t time.Time) string { return t.Format("2006-01") }

// RateOn is the rate in force on d: the latest that starts on or before d,
// or the earliest when d comes before all of them.
func RateOn(rates []Rate, d time.Time) int64 {
	if len(rates) == 0 {
		return 0
	}
	r := rates[0].Amount
	for _, x := range rates {
		if x.From.After(d) {
			break
		}
		r = x.Amount
	}
	return r
}

// SortRates orders rates by start date.
func SortRates(r []Rate) { sort.Slice(r, func(i, j int) bool { return r[i].From.Before(r[j].From) }) }

// divRound is n ÷ d rounded half up, for n ≥ 0 and d > 0.
func divRound(n, d int64) int64 { return (n*2 + d) / (d * 2) }

func inRange(it *Item, d time.Time) bool {
	return !d.Before(it.Start) && (it.End == nil || !d.After(*it.End))
}

// MarkAllowed reports whether a status can be stored for the item on d
// (scheduled tells whether d is a working or delivery day).
func MarkAllowed(it *Item, status string, scheduled bool) bool {
	if it.Kind == KindSupply {
		return status == Delivered || status == Skipped
	}
	switch status {
	case Present, HalfDay:
		return true
	case Absent, PaidLeave:
		return scheduled // an off day cannot be missed
	}
	return false
}

// group accumulates units per rate, in order of first appearance.
type group struct {
	order []int64
	units map[int64]int64
}

func newGroup() *group { return &group{units: map[int64]int64{}} }

func (g *group) add(rate, units int64) {
	if units == 0 {
		return
	}
	if _, ok := g.units[rate]; !ok {
		g.order = append(g.order, rate)
	}
	g.units[rate] += units
}

// Compute builds the statement of the month starting at month for the
// item, from its stored marks (keyed by date) and today.
func Compute(it Item, month time.Time, marks map[time.Time]Mark, today time.Time) Month {
	month = MonthStart(month)
	end := month.AddDate(0, 1, 0)
	SortRates(it.Rates)
	var m Month
	for d := month; d.Before(end); d = d.AddDate(0, 0, 1) {
		if Scheduled(it.WorkDays, d) {
			m.WorkingDays++
		}
	}
	salary, extra, deduct, dayPay, supply := newGroup(), newGroup(), newGroup(), newGroup(), newGroup()
	allowance := int64(it.PaidLeaves) * 2
	for d := month; d.Before(end); d = d.AddDate(0, 0, 1) {
		day := Day{Date: d, Status: None, Future: d.After(today), Rate: RateOn(it.Rates, d)}
		if !inRange(&it, d) {
			m.Days = append(m.Days, day)
			continue
		}
		day.InRange = true
		day.Scheduled = Scheduled(it.WorkDays, d)
		mk, marked := marks[d]
		// A mark that no longer fits (the working days changed) is ignored.
		marked = marked && MarkAllowed(&it, mk.Status, day.Scheduled)
		day.Marked = marked
		counted := false
		if it.Kind == KindSupply {
			switch {
			case marked && mk.Status == Skipped:
				day.Status = Skipped
				m.Skipped++
			case marked && mk.Status == Delivered:
				day.Status, day.Qty = Delivered, mk.Qty
			case day.Scheduled:
				day.Status, day.Qty = Delivered, it.DefaultQty
			default:
				day.Status = Off
			}
			if day.Status == Delivered && day.Qty > 0 {
				m.Delivered++
				m.TotalQty += day.Qty
				supply.add(day.Rate, day.Qty)
				counted = true
			}
		} else {
			day.Status = Off
			if day.Scheduled {
				day.Status = Present
				m.Scheduled++
			}
			if marked {
				day.Status = mk.Status
			}
			worked := int64(0)
			switch day.Status {
			case Present:
				worked = 2
			case HalfDay:
				worked = 1
				m.HalfDays++
			case PaidLeave:
				worked = 2
				m.PaidLeaveDays++
			case Absent:
				m.AbsentDays++
			}
			if it.Basis == BasisPerDay {
				if worked > 0 {
					dayPay.add(day.Rate, worked)
					m.WorkedHalves += worked
					counted = true
				}
			} else if day.Scheduled {
				salary.add(day.Rate, 2)
				counted = true
				if day.Status != PaidLeave {
					m.WorkedHalves += worked
				}
				missed := 2 - worked
				if day.Status == PaidLeave {
					missed = 0
				}
				if missed > 0 && it.DeductAbsences {
					use := min(missed, allowance)
					allowance -= use
					if missed-use > 0 {
						deduct.add(day.Rate, missed-use)
						m.UnpaidHalves += missed - use
					}
				}
			} else if worked > 0 {
				extra.add(day.Rate, worked)
				m.ExtraHalves += worked
				m.WorkedHalves += worked
				counted = true
			}
		}
		if counted && day.Future {
			m.Projected = true
		}
		m.Days = append(m.Days, day)
	}
	w := int64(m.WorkingDays)
	emit := func(g *group, code string, sub bool, amount func(rate, units int64) int64) {
		for _, r := range g.order {
			a := amount(r, g.units[r])
			m.Lines = append(m.Lines, Line{Code: code, Units: g.units[r], Rate: r, Amount: a, Subtract: sub})
			if sub {
				m.Earned -= a
			} else {
				m.Earned += a
			}
		}
	}
	perWorkingHalf := func(rate, units int64) int64 { return divRound(rate*units, 2*w) }
	emit(salary, LineSalary, false, perWorkingHalf)
	emit(extra, LineExtraDays, false, perWorkingHalf)
	emit(deduct, LineAbsence, true, perWorkingHalf)
	emit(dayPay, LineDayPay, false, func(rate, units int64) int64 { return divRound(rate*units, 2) })
	emit(supply, LineSupply, false, func(rate, units int64) int64 { return divRound(rate*units, QtyScale) })
	return m
}

// ParseQty reads a quantity such as "1", "0.5" or "12.25" into hundredths
// (more than 0, at most 1000, at most two decimals).
func ParseQty(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("empty")
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" || (hasFrac && (frac == "" || len(frac) > 2)) {
		return 0, errors.New("format")
	}
	for _, c := range whole + frac {
		if c < '0' || c > '9' {
			return 0, errors.New("format")
		}
	}
	if len(whole) > 4 {
		return 0, errors.New("range")
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	f := int64(0)
	if hasFrac {
		f, _ = strconv.ParseInt(frac, 10, 64)
		if len(frac) == 1 {
			f *= 10
		}
	}
	v := w*QtyScale + f
	if v <= 0 || v > MaxQtyCenti {
		return 0, errors.New("range")
	}
	return v, nil
}

// FormatQty writes hundredths without trailing zeros ("1.5", "2").
func FormatQty(v int64) string {
	s := strconv.FormatInt(v/QtyScale, 10)
	if f := v % QtyScale; f != 0 {
		fs := strings.TrimRight(strconv.FormatInt(100+f, 10)[1:], "0")
		s += "." + fs
	}
	return s
}

// FormatHalves writes half days ("21.5", "22").
func FormatHalves(h int64) string {
	s := strconv.FormatInt(h/2, 10)
	if h%2 != 0 {
		s += ".5"
	}
	return s
}
