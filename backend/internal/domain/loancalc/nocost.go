package loancalc

import (
	"math/big"
	"time"
)

// MaxNoCostTenure bounds no-cost EMIs (consumer offers run for months, not years).
const MaxNoCostTenure = 60

// NoCost explains a no-cost EMI: the installments add up to the item price
// because the lender's interest is offset by an upfront discount, so the
// amount financed is the price minus that discount.
type NoCost struct {
	Price int64 // the item price: Σ installments
	// Financed is the present value of the installments at the lender's
	// rate, Σ Eₖ ÷ (1 + r)ᵏ, rounded half away from zero.
	Financed      int64
	FinancedExact *big.Rat
	// Discount is Price − Financed: the interest the discount offsets
	// (equal to the schedule's total interest).
	Discount int64
}

// SplitEven splits total into n installments: total ÷ n rounded down, the
// remainder in the last one.
func SplitEven(total int64, n int) []int64 {
	out := make([]int64, n)
	base := total / int64(n)
	for i := range out {
		out[i] = base
	}
	out[n-1] = total - base*int64(n-1)
	return out
}

// BuildNoCost computes a no-cost EMI's schedule: n installments adding up
// to the price, on the amount financed at the lender's rate. Each
// installment's interest is round(opening × r); the last one's interest
// is whatever makes the schedule end at exactly zero (its rounding
// difference from round(opening × r) is RoundingDifference). An optional
// foreclosure ends it early.
func BuildNoCost(price, ratePPM int64, n int, first time.Time, emiDay int, foreclosure *Event) (*Schedule, *NoCost, error) {
	switch {
	case price <= 0 || price > MaxBalance:
		return nil, nil, fail(CodeInvalid, "field", "principal")
	case ratePPM < 0 || ratePPM > MaxRatePPM:
		return nil, nil, fail(CodeInvalid, "field", "rate")
	case n < 1 || n > MaxNoCostTenure:
		return nil, nil, fail(CodeInvalid, "field", "tenure")
	case emiDay < 1 || emiDay > 31 || first.IsZero():
		return nil, nil, fail(CodeInvalid, "field", "emi_day")
	}
	inst := SplitEven(price, n)
	nc := &NoCost{Price: price}
	if ratePPM == 0 {
		nc.Financed, nc.FinancedExact = price, new(big.Rat).SetInt64(price)
	} else {
		// PV = Σ Eₖ·bᵏ·c^(n−k) ÷ cⁿ with r = a/b and c = a + b (Horner, no gcd until the end).
		a, b := big.NewInt(ratePPM), big.NewInt(monthDen)
		c := new(big.Int).Add(a, b)
		acc, bk := new(big.Int), big.NewInt(1)
		for k := 1; k <= n; k++ {
			bk.Mul(bk, b)
			acc.Mul(acc, c)
			acc.Add(acc, new(big.Int).Mul(big.NewInt(inst[k-1]), bk))
		}
		nc.FinancedExact = new(big.Rat).SetFrac(acc, new(big.Int).Exp(c, big.NewInt(int64(n)), nil))
		nc.Financed = RoundHalfAway(nc.FinancedExact)
	}
	nc.Discount = price - nc.Financed
	if foreclosure != nil && (foreclosure.After < 1 || foreclosure.After >= n) {
		if foreclosure.After < 1 {
			return nil, nil, fail(CodeBeforeFirst)
		}
		return nil, nil, fail(CodeEventAfterEnd, "installment", foreclosure.After)
	}
	s := &Schedule{EMI: inst[0], Tenure: n}
	bal := nc.Financed
	for k := 1; k <= n; k++ {
		row := Row{N: k, Due: Due(first, emiDay, k), RatePPM: ratePPM, EMI: inst[0], Opening: bal, Installment: inst[k-1]}
		i := Interest(bal, ratePPM)
		if k == n {
			row.Kind, row.Principal, row.Interest = RowFinal, bal, inst[k-1]-bal
			s.RoundingDifference = row.Interest - i
			bal = 0
		} else {
			if inst[k-1] < i {
				return nil, nil, fail(CodeEMIBelowInterest, "installment", k, "emi", inst[k-1], "interest", i)
			}
			row.Kind, row.Interest, row.Principal = RowInstallment, i, inst[k-1]-i
			bal -= row.Principal
		}
		row.Closing = bal
		s.Rows = append(s.Rows, row)
		if foreclosure != nil && foreclosure.After == k {
			on := foreclosure.On
			if on.IsZero() {
				on = row.Due
			}
			s.Rows = append(s.Rows, Row{N: k + 1, Due: Day(on), Kind: RowForeclosure, RatePPM: ratePPM, EMI: inst[0], Opening: bal, Principal: bal,
				Charge: foreclosure.Amount, Installment: bal + foreclosure.Amount, Refs: []string{foreclosure.Ref}})
			s.Foreclosed = true
			break
		}
	}
	rd := s.RoundingDifference
	s.total()
	s.RoundingDifference = rd
	if s.Foreclosed {
		s.RoundingDifference = 0
	}
	return s, nc, nil
}
