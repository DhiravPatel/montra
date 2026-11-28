package invcalc

import (
	"math"
	"sort"
	"time"
)

// CashFlow is one dated amount from the investor's side: money put in is
// negative, money back (and the current value at its date) positive.
type CashFlow struct {
	Date   time.Time
	Amount int64
}

// XIRR methods.
const (
	MethodNewton    = "newton"
	MethodBisection = "bisection"
)

// XIRR is a solved annual rate.
type XIRR struct {
	Rate       float64 // annual rate as a fraction (0.0725 = 7.25 %)
	BP         int64   // Rate in basis points, rounded half away from zero (0.01 % precision)
	Method     string  // newton or bisection
	Iterations int
}

// Reasons XIRR has no answer.
const (
	XIRRTooFewFlows = "too_few_flows"  // fewer than 2 flows
	XIRRNoSign      = "no_sign_change" // all money in or all money out
	XIRRNoSolution  = "no_solution"    // no rate in range makes the flows net to zero
)

// xirrTol is the convergence tolerance on the rate (far below 0.01 %).
const xirrTol = 1e-10

// npv is Σ cᵢ ÷ (1+x)^tᵢ with tᵢ = (dᵢ − d₀) ÷ 365, and its derivative.
func npv(flows []CashFlow, x float64) (v, d float64) {
	d0 := flows[0].Date
	for _, f := range flows {
		t := float64(DaysBetween(d0, f.Date)) / 365
		c := float64(f.Amount)
		p := math.Pow(1+x, -t)
		v += c * p
		d += -t * c * p / (1 + x)
	}
	return v, d
}

// SolveXIRR finds x with Σ CFᵢ ÷ (1+x)^((dᵢ−d₀)/365) = 0 by Newton–Raphson
// from 10 %, falling back to bisection over (−99.99 %, 10⁶ %] when Newton
// does not converge to a valid rate. reason is set when there is no
// answer: fewer than 2 flows, no sign change, or no root.
func SolveXIRR(in []CashFlow) (res *XIRR, reason string) {
	flows := make([]CashFlow, 0, len(in))
	for _, f := range in {
		if f.Amount != 0 {
			flows = append(flows, CashFlow{Date: Day(f.Date), Amount: f.Amount})
		}
	}
	if len(flows) < 2 {
		return nil, XIRRTooFewFlows
	}
	sort.SliceStable(flows, func(i, j int) bool { return flows[i].Date.Before(flows[j].Date) })
	pos, neg := false, false
	var scale float64
	for _, f := range flows {
		if f.Amount > 0 {
			pos = true
		} else {
			neg = true
		}
		scale += math.Abs(float64(f.Amount))
	}
	if !pos || !neg {
		return nil, XIRRNoSign
	}
	if DaysBetween(flows[0].Date, flows[len(flows)-1].Date) == 0 {
		return nil, XIRRNoSolution
	}
	valid := func(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) && x > -0.9999 && x <= 1e4 }
	x := 0.1
	for i := 1; i <= 100; i++ {
		v, d := npv(flows, x)
		if d == 0 || math.IsNaN(v) || math.IsNaN(d) {
			break
		}
		next := x - v/d
		if !valid(next) {
			break
		}
		if math.Abs(next-x) < xirrTol {
			if r, _ := npv(flows, next); math.Abs(r) <= 1e-6*scale {
				return result(next, MethodNewton, i), ""
			}
			break
		}
		x = next
	}
	return bisect(flows)
}

// bisect finds a bracket with a sign change between −99.99 % and 10⁶ %,
// then halves it to the tolerance.
func bisect(flows []CashFlow) (*XIRR, string) {
	lo, hi := -0.9999, 1.0
	vlo, _ := npv(flows, lo)
	vhi, _ := npv(flows, hi)
	for math.Signbit(vlo) == math.Signbit(vhi) && hi < 1e4 {
		hi *= 4
		vhi, _ = npv(flows, hi)
	}
	if math.Signbit(vlo) == math.Signbit(vhi) || math.IsNaN(vlo) || math.IsNaN(vhi) {
		return nil, XIRRNoSolution
	}
	for i := 1; i <= 300; i++ {
		mid := (lo + hi) / 2
		vm, _ := npv(flows, mid)
		if math.Signbit(vm) == math.Signbit(vlo) {
			lo, vlo = mid, vm
		} else {
			hi = mid
		}
		if hi-lo < xirrTol {
			return result((lo+hi)/2, MethodBisection, i), ""
		}
	}
	return nil, XIRRNoSolution
}

func result(x float64, method string, it int) *XIRR {
	return &XIRR{Rate: x, BP: int64(math.Round(x * 10000)), Method: method, Iterations: it}
}
