package invcalc

import (
	"errors"
	"math/big"
)

// Compounding options of a fixed deposit.
const (
	CompMonthly    = "monthly"
	CompQuarterly  = "quarterly" // the default
	CompHalfYearly = "half_yearly"
	CompYearly     = "yearly"
	CompSimple     = "simple"
)

// Compoundings lists the options in display order.
var Compoundings = []string{CompMonthly, CompQuarterly, CompHalfYearly, CompYearly, CompSimple}

// periodMonths is the length of one compounding period in months.
var periodMonths = map[string]int{CompMonthly: 1, CompQuarterly: 3, CompHalfYearly: 6, CompYearly: 12}

// ValidCompounding reports whether c is an option.
func ValidCompounding(c string) bool { _, ok := periodMonths[c]; return ok || c == CompSimple }

// Errors of the deposit maths.
var (
	ErrTerms = errors.New("invcalc: invalid deposit terms")
)

// Limits of deposit terms.
const (
	MaxTenureMonths = 1200
	MaxTenureDays   = 365
)

// Maturity is a computed maturity value with everything needed to show the
// calculation.
type Maturity struct {
	Formula   string   // the formula in words and symbols (English)
	Exact     *big.Rat // maturity value in minor units before rounding
	Value     int64    // Exact rounded half away from zero
	Invested  int64    // principal, or installment × months
	Interest  int64    // Value − Invested
	Periods   int      // whole compounding periods (FD) or installments (RD)
	RemMonths int      // FD: months left after the whole periods (simple interest)
	RemDays   int      // FD: extra days (simple interest)
}

// FD computes a fixed deposit's maturity: P × (1 + r/n)^q × (1 + r × (m/12
// + d/365)), where n is the compounding periods per year, q the whole
// periods in the tenure, m the months left over and d the extra days
// (simple interest on the compounded amount for the part period, as banks
// do). Simple interest: P × (1 + r × (months/12 + days/365)). ratePPM is
// the annual rate in parts per million.
func FD(principal, ratePPM int64, compounding string, months, days int) (*Maturity, error) {
	if principal <= 0 || principal > MaxMinor || ratePPM < 0 || ratePPM >= RateScale || months < 0 || days < 0 ||
		months > MaxTenureMonths || days > MaxTenureDays || (months == 0 && days == 0) || !ValidCompounding(compounding) {
		return nil, ErrTerms
	}
	r := big.NewRat(ratePPM, RateScale)
	P := new(big.Rat).SetInt64(principal)
	frac := func(m, d int) *big.Rat {
		f := new(big.Rat).Add(big.NewRat(int64(m), 12), big.NewRat(int64(d), 365))
		return new(big.Rat).Add(big.NewRat(1, 1), f.Mul(f, r))
	}
	out := &Maturity{Invested: principal, RemDays: days}
	var exact *big.Rat
	if compounding == CompSimple {
		exact = new(big.Rat).Mul(P, frac(months, days))
		out.Formula = "P × (1 + r × (months ÷ 12 + days ÷ 365))"
		out.RemMonths = months
	} else {
		pm := periodMonths[compounding]
		n := int64(12 / pm)
		q, rem := months/pm, months%pm
		step := new(big.Rat).Add(big.NewRat(1, 1), new(big.Rat).Quo(r, big.NewRat(n, 1)))
		exact = new(big.Rat).Mul(P, ratPow(step, q))
		exact.Mul(exact, frac(rem, days))
		out.Periods, out.RemMonths = q, rem
		out.Formula = "P × (1 + r ÷ n)^q × (1 + r × (m ÷ 12 + d ÷ 365))"
	}
	out.Exact = exact
	out.Value = Round(exact)
	if out.Value > MaxMinor {
		return nil, ErrTerms
	}
	out.Interest = out.Value - principal
	return out, nil
}

func ratPow(b *big.Rat, e int) *big.Rat {
	out := big.NewRat(1, 1)
	x := new(big.Rat).Set(b)
	for e > 0 {
		if e&1 == 1 {
			out.Mul(out, x)
		}
		x.Mul(x, x)
		e >>= 1
	}
	return out
}

// rdPrec is the binary precision of the RD's cube root and series (about
// 77 significant digits: the rounding to minor units is exact unless the
// value lies within 10⁻⁶⁰ of a half).
const rdPrec = 256

// RD computes a recurring deposit's maturity with the standard Indian
// formula: monthly installments R, interest compounded quarterly, each
// installment growing for the months it stays in: M = Σ_{k=1..N} R × (1 +
// r/4)^(k/3), which for N = 3n equals R × ((1+i)^n − 1) ÷ (1 − (1+i)^(−1/3))
// with i = r/4.
func RD(installment, ratePPM int64, months int) (*Maturity, error) {
	if installment <= 0 || installment > MaxMinor || ratePPM < 0 || ratePPM >= RateScale || months < 1 || months > MaxTenureMonths {
		return nil, ErrTerms
	}
	invested := new(big.Int).Mul(big.NewInt(installment), big.NewInt(int64(months)))
	if !invested.IsInt64() || invested.Int64() > MaxMinor {
		return nil, ErrTerms
	}
	i := big.NewRat(ratePPM, 4*RateScale)
	base := new(big.Float).SetPrec(rdPrec).SetRat(new(big.Rat).Add(big.NewRat(1, 1), i))
	q := cubeRoot(base)
	sum := new(big.Float).SetPrec(rdPrec)
	pow := new(big.Float).SetPrec(rdPrec).SetInt64(1)
	for k := 1; k <= months; k++ {
		pow.Mul(pow, q)
		sum.Add(sum, pow)
	}
	sum.Mul(sum, new(big.Float).SetPrec(rdPrec).SetInt64(installment))
	exact, _ := sum.Rat(nil)
	out := &Maturity{Formula: "Σ R × (1 + r ÷ 4)^(k ÷ 3), k = 1 … N (quarterly compounding)", Exact: exact, Value: Round(exact),
		Invested: invested.Int64(), Periods: months}
	if out.Value > MaxMinor {
		return nil, ErrTerms
	}
	out.Interest = out.Value - out.Invested
	return out, nil
}

// RDGrowth lists what each installment grows to by maturity: installment
// k (paid at the start of month k) stays N − k + 1 months, so it grows to
// R × (1 + r/4)^((N − k + 1)/3). The exact sum of the list is RD's value.
func RDGrowth(installment, ratePPM int64, months int) ([]*big.Rat, error) {
	if _, err := RD(installment, ratePPM, months); err != nil {
		return nil, err
	}
	i := big.NewRat(ratePPM, 4*RateScale)
	q := cubeRoot(new(big.Float).SetPrec(rdPrec).SetRat(new(big.Rat).Add(big.NewRat(1, 1), i)))
	r := new(big.Float).SetPrec(rdPrec).SetInt64(installment)
	pows := make([]*big.Rat, months)
	pow := new(big.Float).SetPrec(rdPrec).SetInt64(1)
	for m := 1; m <= months; m++ {
		pow.Mul(pow, q)
		v := new(big.Float).SetPrec(rdPrec).Mul(pow, r)
		pows[months-m], _ = v.Rat(nil) // installment k = months − m + 1 stays m months
	}
	return pows, nil
}

// cubeRoot solves y³ = x (x > 0) by Newton's method at rdPrec bits.
func cubeRoot(x *big.Float) *big.Float {
	f, _ := x.Float64()
	y := new(big.Float).SetPrec(rdPrec).SetFloat64(1 + (f-1)/3)
	three := new(big.Float).SetPrec(rdPrec).SetInt64(3)
	two := new(big.Float).SetPrec(rdPrec).SetInt64(2)
	for k := 0; k < 100; k++ {
		y2 := new(big.Float).SetPrec(rdPrec).Mul(y, y)
		t := new(big.Float).SetPrec(rdPrec).Quo(x, y2)
		next := new(big.Float).SetPrec(rdPrec).Mul(two, y)
		next.Add(next, t)
		next.Quo(next, three)
		if next.Cmp(y) == 0 {
			break
		}
		y = next
	}
	return y
}

// Projection is a PPF/EPF estimate at a stated rate: the balance and a
// yearly contribution (made at the start of each year) compounded yearly:
// B ← (B + C) × (1 + r), for each full year.
type Projection struct {
	Formula string
	Years   int
	Exact   *big.Rat
	Value   int64
	Rows    []ProjectionRow
}

// ProjectionRow is one year of a projection (rounded for display; the
// final value is rounded once from the exact figure).
type ProjectionRow struct {
	Year    int
	Opening int64
	Added   int64
	Closing int64
}

// Project computes the estimate for years full years.
func Project(balance, contribution, ratePPM int64, years int) (*Projection, error) {
	if balance < 0 || contribution < 0 || balance > MaxMinor || contribution > MaxMinor || ratePPM < 0 || ratePPM >= RateScale ||
		years < 0 || years > 100 {
		return nil, ErrTerms
	}
	g := new(big.Rat).Add(big.NewRat(1, 1), big.NewRat(ratePPM, RateScale))
	b := new(big.Rat).SetInt64(balance)
	c := new(big.Rat).SetInt64(contribution)
	out := &Projection{Formula: "B ← (B + C) × (1 + r), once a year", Years: years}
	for y := 1; y <= years; y++ {
		open := Round(b)
		b.Add(b, c)
		b.Mul(b, g)
		out.Rows = append(out.Rows, ProjectionRow{Year: y, Opening: open, Added: contribution, Closing: Round(b)})
	}
	out.Exact = b
	out.Value = Round(b)
	if out.Value > MaxMinor {
		return nil, ErrTerms
	}
	return out, nil
}
