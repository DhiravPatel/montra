// Package invcalc is the pure arithmetic of Investments & Net Worth
// (docs/WAVE3_FEATURES.md §3, ADR-062): exact decimals for units, grams
// and prices; fixed and recurring deposit maturity; PPF/EPF projections at
// a stated rate; XIRR; gain; allocation shares; staleness; SIP due dates;
// and the net-worth sum. Money is integer minor units. Every deposit and
// projection figure is computed in exact rational arithmetic (the RD's
// cube root, the one irrational step, to 256 bits) and rounded once, half
// away from zero, at the end; the exact value is returned with it so the
// rounding can be shown. No I/O, no clock, no feeds.
package invcalc

import (
	"errors"
	"math/big"
	"regexp"
	"strings"
	"time"
)

// Holding types.
const (
	TypeFD          = "fd"
	TypeRD          = "rd"
	TypePPF         = "ppf"
	TypeEPF         = "epf"
	TypeNPS         = "nps"
	TypeMutualFund  = "mutual_fund"
	TypeStock       = "stock"
	TypeGold        = "gold"
	TypeRealEstate  = "real_estate"
	TypeOther       = "other"
	MaxMinor        = int64(1_000_000_000_000_000)
	StaleAfterDays  = 90
	RateScale       = 1_000_000 // rates are parts per million of 1 (7.1 % = 71000)
	MaxUnitPlaces   = 4         // units and grams
	MaxPricePlaces  = 6         // NAV, price and price per gram (major units)
	MaxDecimalValue = 1_000_000_000_000
)

// Types lists every holding type in display order.
var Types = []string{TypeFD, TypeRD, TypePPF, TypeEPF, TypeNPS, TypeMutualFund, TypeStock, TypeGold, TypeRealEstate, TypeOther}

// ValidType reports whether t is a holding type.
func ValidType(t string) bool {
	for _, x := range Types {
		if x == t {
			return true
		}
	}
	return false
}

// IsDeposit reports whether the type has deposit terms (maturity maths).
func IsDeposit(t string) bool { return t == TypeFD || t == TypeRD }

// Projectable reports whether the type takes a projection at a stated rate.
func Projectable(t string) bool { return t == TypePPF || t == TypeEPF }

// ErrDecimal is returned for a malformed or out-of-range decimal.
var ErrDecimal = errors.New("invcalc: invalid decimal")

var decimalRe = regexp.MustCompile(`^[0-9]{1,13}(?:\.[0-9]+)?$`)

// ParseDecimal parses a non-negative decimal with at most places fraction
// digits and at most 1,000,000,000,000 as an exact rational.
func ParseDecimal(s string, places int) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if !decimalRe.MatchString(s) {
		return nil, ErrDecimal
	}
	if i := strings.IndexByte(s, '.'); i >= 0 && len(s)-i-1 > places {
		return nil, ErrDecimal
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Cmp(big.NewRat(MaxDecimalValue, 1)) > 0 {
		return nil, ErrDecimal
	}
	return r, nil
}

// ParsePositive is ParseDecimal that also refuses zero.
func ParsePositive(s string, places int) (*big.Rat, error) {
	r, err := ParseDecimal(s, places)
	if err != nil {
		return nil, err
	}
	if r.Sign() <= 0 {
		return nil, ErrDecimal
	}
	return r, nil
}

// FormatDecimal prints r with exactly places fraction digits (r must be
// representable; values are rounded half away from zero otherwise).
func FormatDecimal(r *big.Rat, places int) string {
	if r == nil {
		return ""
	}
	scale := pow10(places)
	v := Round(new(big.Rat).Mul(r, new(big.Rat).SetInt(scale)))
	return new(big.Rat).SetFrac(big.NewInt(v), scale).FloatString(places)
}

// TrimDecimal prints r with up to places fraction digits, trailing zeros
// removed ("12.5000" → "12.5").
func TrimDecimal(r *big.Rat, places int) string {
	s := FormatDecimal(r, places)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

// Round rounds an exact value half away from zero. Values outside int64
// saturate (callers bound their inputs well below that).
func Round(r *big.Rat) int64 {
	num := new(big.Int).Abs(r.Num())
	den := r.Denom()
	q, m := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Mul(m, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if r.Sign() < 0 {
		q.Neg(q)
	}
	if !q.IsInt64() {
		if q.Sign() < 0 {
			return -MaxMinor
		}
		return MaxMinor
	}
	return q.Int64()
}

// ParseRatePercent parses an annual rate in percent ("7.1", up to 4
// decimals, below 100) as parts per million of 1.
func ParseRatePercent(s string) (int64, bool) {
	r, err := ParseDecimal(s, 4)
	if err != nil || r.Cmp(big.NewRat(100, 1)) >= 0 {
		return 0, false
	}
	ppm := new(big.Rat).Mul(r, big.NewRat(RateScale/100, 1))
	if !ppm.IsInt() {
		return 0, false
	}
	return ppm.Num().Int64(), true
}

// RatePercent prints a rate in parts per million as a percentage with up
// to 4 decimals ("7.1").
func RatePercent(ppm int64) string {
	return TrimDecimal(big.NewRat(ppm, RateScale/100), 4)
}

// MinorFromQuantity is quantity × unit price (major units) in minor units
// of a currency with exp fraction digits: the exact product and its
// rounding.
func MinorFromQuantity(qty, price *big.Rat, exp int) (exact *big.Rat, rounded int64) {
	exact = new(big.Rat).Mul(qty, price)
	exact.Mul(exact, new(big.Rat).SetInt(pow10(exp)))
	return exact, Round(exact)
}

// Day truncates t to its calendar date at UTC midnight.
func Day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// AddMonths adds n calendar months, keeping the day of the month and
// clamping to the last day of a shorter month (31 Jan + 1 month = 28 or
// 29 Feb).
func AddMonths(d time.Time, n int) time.Time {
	d = Day(d)
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	day := d.Day()
	if day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}

// MaturityDate is the start date plus months (clamped) plus days.
func MaturityDate(start time.Time, months, days int) time.Time {
	return AddMonths(start, months).AddDate(0, 0, days)
}

// DaysBetween counts calendar days from a to b (negative when b is before a).
func DaysBetween(a, b time.Time) int { return int(Day(b).Sub(Day(a)).Hours() / 24) }

// Stale reports whether a value dated valueDate is older than 90 days on today.
func Stale(valueDate, today time.Time) bool { return DaysBetween(valueDate, today) > StaleAfterDays }
