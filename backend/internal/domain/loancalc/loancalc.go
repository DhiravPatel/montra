// Package loancalc is the exact arithmetic of Loans & EMI Planner
// (docs/WAVE3_FEATURES.md §1.3, docs/FEATURES.md §3.42, ADR-059): the
// monthly reducing-balance schedule with part-prepayments, rate changes,
// moratoriums and foreclosure; no-cost EMIs; lender schedules and their
// difference from the formula; and the debt-free planner.
//
// Money is integer minor units and every intermediate value is exact:
// rates are parts per million of 1 a year (8.5 % = 85,000 ppm), the monthly
// rate is ppm ÷ 12,000,000, and anything that is not an integer is a
// big.Rat until it is rounded. The rounding rules are fixed (spec §1.3):
//   - EMI = P·r·(1+r)ⁿ ÷ ((1+r)ⁿ − 1), rounded UP to the minor unit
//     (at 0 %, P ÷ n rounded down, the remainder in the last installment);
//   - interest = round(opening × r), half away from zero;
//   - the last installment pays exactly the remaining balance plus its
//     interest, so every schedule ends at exactly zero.
//
// Dates are calendar dates (UTC midnight values). Nothing here reads the
// clock or a database.
package loancalc

import (
	"fmt"
	"math/big"
	"math/bits"
	"strconv"
	"time"
)

// Limits.
const (
	// MaxPeriods caps a schedule and the debt-free planner (spec §1.3).
	MaxPeriods = 600
	// MaxRatePPM is the highest annual rate (just under 100 % a year).
	MaxRatePPM = 999_999
	// MaxBalance bounds any balance (10^15 minor units, as everywhere in Montra).
	MaxBalance int64 = 1_000_000_000_000_000
	// monthDen turns an annual ppm rate into a monthly rate: r = ppm / monthDen.
	monthDen = 12_000_000
)

// Rule codes returned in *Error (the API's detail codes).
const (
	CodeInvalid                  = "invalid_terms"
	CodeEMIBelowInterest         = "emi_below_interest"
	CodeTenureLimit              = "tenure_limit_exceeded"
	CodePrepaymentExceedsBalance = "prepayment_exceeds_balance"
	CodeEventAfterEnd            = "event_after_loan_end"
	CodeBeforeFirst              = "before_first_installment"
	CodeMoratoriumPastEnd        = "moratorium_past_end"
	CodeEventsOverlap            = "events_overlap"
	CodeBalanceTooLarge          = "balance_too_large"
	CodeLenderRow                = "lender_row_invalid"
)

// Error is a rule the inputs break. Code is stable; Params carry the
// numbers that explain it (installment numbers, amounts in minor units).
type Error struct {
	Code   string
	Params map[string]string
}

func (e *Error) Error() string {
	if len(e.Params) == 0 {
		return "loancalc: " + e.Code
	}
	return fmt.Sprintf("loancalc: %s %v", e.Code, e.Params)
}

func fail(code string, kv ...any) *Error {
	e := &Error{Code: code, Params: map[string]string{}}
	for i := 0; i+1 < len(kv); i += 2 {
		e.Params[fmt.Sprint(kv[i])] = fmt.Sprint(kv[i+1])
	}
	return e
}

// MonthlyRate is r = annual ppm ÷ 12,000,000 (exact).
func MonthlyRate(ratePPM int64) *big.Rat {
	return new(big.Rat).SetFrac64(ratePPM, monthDen)
}

// Interest is round(balance × r), half away from zero, for a balance ≥ 0
// (0 for a non-positive balance or a 0 % rate). It is exact: the product is
// formed in 128 bits.
func Interest(balance, ratePPM int64) int64 {
	if balance <= 0 || ratePPM <= 0 {
		return 0
	}
	hi, lo := bits.Mul64(uint64(balance), uint64(ratePPM))
	if hi >= monthDen { // never for balance ≤ MaxBalance and ppm ≤ MaxRatePPM
		return RoundHalfAway(InterestExact(balance, ratePPM))
	}
	q, rem := bits.Div64(hi, lo, monthDen)
	if 2*rem >= monthDen {
		q++
	}
	return int64(q)
}

// InterestExact is balance × r before rounding.
func InterestExact(balance, ratePPM int64) *big.Rat {
	return new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(balance), big.NewInt(ratePPM)), big.NewInt(monthDen))
}

// EMI returns the equated monthly installment for principal over n months
// at ratePPM a year, and its exact value. With r = a/b:
// EMI = P·a·(a+b)ⁿ ÷ (b·((a+b)ⁿ − bⁿ)), rounded up to the minor unit. At
// 0 % it is P ÷ n rounded down (the remainder goes to the last
// installment).
func EMI(principal, ratePPM int64, n int) (int64, *big.Rat) {
	if n <= 0 || principal <= 0 {
		return 0, new(big.Rat)
	}
	if ratePPM <= 0 {
		exact := new(big.Rat).SetFrac64(principal, int64(n))
		return principal / int64(n), exact
	}
	a, b := big.NewInt(ratePPM), big.NewInt(monthDen)
	c := new(big.Int).Add(a, b)
	cn := new(big.Int).Exp(c, big.NewInt(int64(n)), nil)
	bn := new(big.Int).Exp(b, big.NewInt(int64(n)), nil)
	num := new(big.Int).Mul(big.NewInt(principal), a)
	num.Mul(num, cn)
	den := new(big.Int).Sub(cn, bn)
	den.Mul(den, b)
	exact := new(big.Rat).SetFrac(num, den)
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if rem.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q.Int64(), exact
}

// RoundHalfAway rounds a non-negative or negative rational to the nearest
// integer, ties away from zero.
func RoundHalfAway(r *big.Rat) int64 {
	num := new(big.Int).Set(r.Num())
	neg := num.Sign() < 0
	if neg {
		num.Neg(num)
	}
	q, rem := new(big.Int).QuoRem(num, r.Denom(), new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(r.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q.Int64()
}

// mulBP is round(amount × bp ÷ 10,000), half away from zero.
func mulBP(amount, bp int64) int64 {
	if amount <= 0 || bp <= 0 {
		return 0
	}
	return RoundHalfAway(new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(amount), big.NewInt(bp)), big.NewInt(10_000)))
}

// FormatRatePPM renders an annual ppm rate as a percent string: 85000 → "8.5".
func FormatRatePPM(ppm int64) string {
	s := strconv.FormatInt(ppm/10_000, 10)
	frac := ppm % 10_000
	if frac == 0 {
		return s
	}
	f := fmt.Sprintf("%04d", frac)
	for len(f) > 0 && f[len(f)-1] == '0' {
		f = f[:len(f)-1]
	}
	return s + "." + f
}

// ParseRatePercent parses an annual percent ("8.5", "10.25", "0") with at
// most 4 decimal places into ppm. ok is false for anything else or a rate
// of 100 % or more.
func ParseRatePercent(s string) (int64, bool) {
	if s == "" || len(s) > 12 {
		return 0, false
	}
	intPart, frac := s, ""
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			intPart, frac = s[:i], s[i+1:]
			if frac == "" {
				return 0, false
			}
			break
		}
	}
	if intPart == "" || len(intPart) > 2 || len(frac) > 4 || !digits(intPart) || !digits(frac) {
		return 0, false
	}
	for len(frac) < 4 {
		frac += "0"
	}
	whole, _ := strconv.ParseInt(intPart, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	ppm := whole*10_000 + f
	if ppm > MaxRatePPM {
		return 0, false
	}
	return ppm, true
}

func digits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// FormatRat renders r with places decimal places (rounded half away from
// zero at the last place), for showing exact intermediate values.
func FormatRat(r *big.Rat, places int) string {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	v := RoundHalfAway(new(big.Rat).Mul(r, new(big.Rat).SetInt(scale)))
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.FormatInt(v, 10)
	if places > 0 {
		for len(s) <= places {
			s = "0" + s
		}
		s = s[:len(s)-places] + "." + s[len(s)-places:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// ---------------------------------------------------------------- dates

// Day truncates t to its calendar date (UTC midnight).
func Day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

func daysIn(y int, m time.Month) int { return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day() }

// onDay is day d of the month of t (the month's last day when shorter).
func onDay(y int, m time.Month, d int) time.Time {
	first := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	if dim := daysIn(first.Year(), first.Month()); d > dim {
		d = dim
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC)
}

// Due is the due date of installment n (1-based): first for n = 1, then
// emiDay of each following month (the month's last day when shorter).
func Due(first time.Time, emiDay, n int) time.Time {
	if n <= 1 {
		return Day(first)
	}
	return onDay(first.Year(), first.Month()+time.Month(n-1), emiDay)
}

// DefaultFirstDue is emiDay of the month after the start date.
func DefaultFirstDue(start time.Time, emiDay int) time.Time {
	return onDay(start.Year(), start.Month()+1, emiDay)
}

// DueBy counts the installments (up to limit) that fall due on or before d.
func DueBy(first time.Time, emiDay int, d time.Time, limit int) int {
	d = Day(d)
	n := 0
	for k := 1; k <= limit; k++ {
		if Due(first, emiDay, k).After(d) {
			break
		}
		n = k
	}
	return n
}

// FYStart is the first year of the Indian financial year (April–March)
// that contains d: 2027-03-31 → 2026, 2027-04-01 → 2027.
func FYStart(d time.Time) int {
	if d.Month() >= time.April {
		return d.Year()
	}
	return d.Year() - 1
}

// FYLabel names a financial year: 2026 → "2026-27".
func FYLabel(start int) string { return fmt.Sprintf("%d-%02d", start, (start+1)%100) }

// FYBounds are the first and last day of the financial year starting in April of start.
func FYBounds(start int) (time.Time, time.Time) {
	return time.Date(start, time.April, 1, 0, 0, 0, 0, time.UTC), time.Date(start+1, time.March, 31, 0, 0, 0, 0, time.UTC)
}

// Allocate splits an amount paid toward an installment: interest first,
// then principal (a partial payment covers the interest before any
// principal).
func Allocate(paid, interest, principal int64) (int64, int64) {
	if paid <= 0 {
		return 0, 0
	}
	i := min(paid, interest)
	p := min(paid-i, principal)
	return i, p
}
