package invcalc

import (
	"math"
	"math/big"
	"testing"
)

// Reference values in this file were computed independently of this
// package (Python fractions for FD, 60-digit decimals for RD and a
// 250-step decimal bisection for XIRR) during the ADR-062 review.

func TestFDReferenceMonthsPlusDays(t *testing.T) {
	cases := []struct {
		principal, ppm int64
		comp           string
		months, days   int
		want           int64
	}{
		{10000000, 72500, CompQuarterly, 14, 20, 10917470}, // 4 quarters + 2 months + 20 days
		{10000000, 72500, CompHalfYearly, 8, 45, 10580337}, // 1 half-year + 2 months + 45 days
		{10000000, 72500, CompYearly, 18, 100, 11326812},   // 1 year + 6 months + 100 days
		{10000000, 72500, CompSimple, 7, 10, 10442780},     // simple, 7 months + 10 days
		{10000000, 72500, CompMonthly, 0, 46, 10091370},    // days only
		{9999999, 65000, CompQuarterly, 36, 0, 12134075},   // odd principal, whole quarters
	}
	for _, c := range cases {
		m, err := FD(c.principal, c.ppm, c.comp, c.months, c.days)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if m.Value != c.want {
			t.Errorf("%+v: maturity %d, want %d (exact %s)", c, m.Value, c.want, m.Exact.FloatString(6))
		}
	}
}

// Exact halves round away from zero, once, at the end.
func TestFDRoundsExactHalvesAwayFromZero(t *testing.T) {
	for _, c := range []struct {
		p, ppm int64
		comp   string
		months int
		exact  string
		want   int64
	}{
		{5, 100000, CompSimple, 12, "11/2", 6},   // 5 × 1.1 = 5.5
		{25, 100000, CompYearly, 12, "55/2", 28}, // 25 × 1.1 = 27.5
		{15, 100000, CompSimple, 12, "33/2", 17}, // 16.5
	} {
		m, err := FD(c.p, c.ppm, c.comp, c.months, 0)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := new(big.Rat).SetString(c.exact)
		if m.Exact.Cmp(want) != 0 || m.Value != c.want {
			t.Errorf("%+v: exact %s value %d", c, m.Exact.RatString(), m.Value)
		}
	}
	if Round(big.NewRat(-11, 2)) != -6 || Round(big.NewRat(-27, 5)) != -5 {
		t.Fatal("negative halves must round away from zero")
	}
}

func TestRDReferenceMore(t *testing.T) {
	for _, c := range []struct {
		inst, ppm int64
		months    int
		want      int64
	}{
		{100000, 75000, 12, 1249569},   // ₹1,000 × 12 at 7.5 %
		{1000000, 70000, 36, 40137298}, // ₹10,000 × 36 at 7 %
		{250000, 72500, 7, 1792547},    // not a whole number of quarters
	} {
		m, err := RD(c.inst, c.ppm, c.months)
		if err != nil || m.Value != c.want {
			t.Errorf("%+v: %+v %v", c, m, err)
		}
	}
}

func TestXIRRReferenceCases(t *testing.T) {
	for _, c := range []struct {
		name  string
		flows []CashFlow
		bp    int64
		rate  float64
	}{
		{"one year 10 %", []CashFlow{{d("2021-01-01"), -100000}, {d("2022-01-01"), 110000}}, 1000, 0.1},
		{"irregular SIP with a part redemption", []CashFlow{
			{d("2024-01-03"), -5000}, {d("2024-02-05"), -5000}, {d("2024-03-04"), -5000}, {d("2024-04-08"), -7500},
			{d("2024-05-06"), -5000}, {d("2024-06-10"), -5000}, {d("2024-08-01"), -10000}, {d("2024-09-15"), 2000},
			{d("2024-11-20"), -5000}, {d("2025-02-28"), 52000}}, 1789, 0.178898991730227},
		{"7 days +0.5 %", []CashFlow{{d("2025-03-01"), -1000000}, {d("2025-03-08"), 1005000}}, 2970, 0.297013954718396},
		{"1 day +0.1 %", []CashFlow{{d("2025-03-01"), -1000000}, {d("2025-03-02"), 1001000}}, 4403, 0.440251313429578},
		{"3 days −0.5 %", []CashFlow{{d("2025-03-01"), -1000000}, {d("2025-03-04"), 995000}}, -4566, -0.456572651733057},
	} {
		r, why := SolveXIRR(c.flows)
		if r == nil {
			t.Errorf("%s: no answer (%s)", c.name, why)
			continue
		}
		// 0.01 % precision: the basis points match and the rate is within
		// a hundredth of a basis point of the reference.
		if r.BP != c.bp || math.Abs(r.Rate-c.rate) > 1e-6 {
			t.Errorf("%s: %+v, want %d bp (%.12f)", c.name, r, c.bp, c.rate)
		}
	}
}
