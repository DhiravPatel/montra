package invcalc

import (
	"math"
	"math/big"
	"testing"
	"time"
)

func d(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// Reference values computed independently with exact fractions (FD,
// projections) and 80-digit decimals (RD), rounded half away from zero.
func TestFDMaturityReferenceValues(t *testing.T) {
	cases := []struct {
		principal, ppm int64
		comp           string
		months, days   int
		want           int64
		exactInt       bool
	}{
		{10000000, 70000, CompQuarterly, 60, 0, 14147782, false}, // ₹1,00,000 at 7 % for 5 years = ₹1,41,477.82
		{10000000, 70000, CompMonthly, 12, 0, 10722901, false},
		{10000000, 70000, CompHalfYearly, 24, 0, 11475230, false},
		{10000000, 70000, CompYearly, 36, 0, 12250430, true},
		{10000000, 70000, CompSimple, 24, 0, 11400000, true},
		{2500000, 71000, CompQuarterly, 13, 15, 2705979, false}, // a whole-quarter part plus 1 month and 15 days of simple interest
		{50000000, 66000, CompQuarterly, 0, 180, 51627397, false},
		{1234567, 72500, CompMonthly, 7, 10, 1290293, false},
	}
	for _, c := range cases {
		m, err := FD(c.principal, c.ppm, c.comp, c.months, c.days)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if m.Value != c.want {
			t.Errorf("%+v: maturity %d, want %d (exact %s)", c, m.Value, c.want, m.Exact.FloatString(6))
		}
		if m.Exact.IsInt() != c.exactInt {
			t.Errorf("%+v: exact integer = %v", c, m.Exact.IsInt())
		}
		if m.Interest != m.Value-c.principal || m.Invested != c.principal {
			t.Errorf("%+v: interest %d invested %d", c, m.Interest, m.Invested)
		}
		// The rounding shown is half away from zero of the exact value.
		diff := new(big.Rat).Sub(m.Exact, big.NewRat(m.Value, 1))
		if diff.Cmp(big.NewRat(1, 2)) >= 0 || diff.Cmp(big.NewRat(-1, 2)) < 0 {
			t.Errorf("%+v: rounding difference %s", c, diff.FloatString(6))
		}
	}
	// Quarterly: 4 whole quarters and 1 month left over for 13 months.
	m, _ := FD(2500000, 71000, CompQuarterly, 13, 15)
	if m.Periods != 4 || m.RemMonths != 1 || m.RemDays != 15 {
		t.Fatalf("periods %d rem %d days %d", m.Periods, m.RemMonths, m.RemDays)
	}
}

func TestFDRejectsBadTerms(t *testing.T) {
	for _, c := range []struct {
		p, r   int64
		comp   string
		mo, dy int
	}{
		{0, 70000, CompQuarterly, 12, 0}, {100, -1, CompQuarterly, 12, 0}, {100, RateScale, CompQuarterly, 12, 0},
		{100, 70000, "weekly", 12, 0}, {100, 70000, CompQuarterly, 0, 0}, {100, 70000, CompQuarterly, 1201, 0},
		{100, 70000, CompQuarterly, 1, 366}, {MaxMinor + 1, 70000, CompSimple, 12, 0},
	} {
		if _, err := FD(c.p, c.r, c.comp, c.mo, c.dy); err == nil {
			t.Errorf("%+v accepted", c)
		}
	}
	// Zero rate returns the principal.
	m, err := FD(100000, 0, CompMonthly, 12, 0)
	if err != nil || m.Value != 100000 || m.Interest != 0 {
		t.Fatalf("zero rate: %+v %v", m, err)
	}
}

func TestRDMaturityStandardIndianFormula(t *testing.T) {
	cases := []struct {
		inst, ppm int64
		months    int
		want      int64
	}{
		{100000, 68000, 12, 1244873},     // ₹1,000 a month for 12 months at 6.8 % = ₹12,448.73
		{500000, 70000, 60, 35966395},    // ₹5,000 a month for 5 years at 7 % = ₹3,59,663.95
		{200000, 75000, 24, 5191050},     // 5,191,049.9359 rounds up
		{100000, 60000, 10, 1027776},     // not a whole number of quarters
		{1000000, 65000, 120, 168987952}, // 10 years
	}
	for _, c := range cases {
		m, err := RD(c.inst, c.ppm, c.months)
		if err != nil {
			t.Fatal(err)
		}
		if m.Value != c.want {
			t.Errorf("%+v: maturity %d, want %d (exact %s)", c, m.Value, c.want, m.Exact.FloatString(8))
		}
		if m.Invested != c.inst*int64(c.months) || m.Interest != m.Value-m.Invested || m.Periods != c.months {
			t.Errorf("%+v: %+v", c, m)
		}
	}
	// For a whole number of quarters the series equals the closed form
	// R × ((1+i)^n − 1) ÷ (1 − (1+i)^(−1/3)).
	m, _ := RD(500000, 70000, 60)
	i := 0.07 / 4
	closed := 500000 * (math.Pow(1+i, 20) - 1) / (1 - math.Pow(1+i, -1.0/3))
	got, _ := m.Exact.Float64()
	if math.Abs(got-closed) > 1e-4 {
		t.Fatalf("series %f, closed form %f", got, closed)
	}
	if _, err := RD(100000, 68000, 0); err == nil {
		t.Fatal("0 months accepted")
	}
}

func TestProjectionEstimate(t *testing.T) {
	p, err := Project(50000000, 15000000, 71000, 10)
	if err != nil || p.Value != 322293071 || len(p.Rows) != 10 {
		t.Fatalf("projection %+v %v", p, err)
	}
	p, _ = Project(0, 15000000, 71000, 15) // ₹1.5 lakh a year for 15 years at 7.1 %
	if p.Value != 406820922 {
		t.Fatalf("15-year projection %d", p.Value)
	}
	if p.Rows[0].Opening != 0 || p.Rows[14].Closing != p.Value {
		t.Fatalf("rows %+v", p.Rows)
	}
	p, _ = Project(12345, 0, 0, 0)
	if p.Value != 12345 || len(p.Rows) != 0 {
		t.Fatalf("zero years %+v", p)
	}
}

func TestXIRRKnownValues(t *testing.T) {
	// The classic spreadsheet example: 37.34 %.
	r, why := SolveXIRR([]CashFlow{{d("2008-01-01"), -10000}, {d("2008-03-01"), 2750}, {d("2008-10-30"), 4250},
		{d("2009-02-15"), 3250}, {d("2009-04-01"), 2750}})
	if r == nil || math.Abs(r.Rate-0.373362535) > 1e-6 || r.BP != 3734 {
		t.Fatalf("classic: %+v %s", r, why)
	}
	// 10 % over a leap year (366 days): 1.1^(365/366) − 1 = 9.97 %.
	r, _ = SolveXIRR([]CashFlow{{d("2020-01-01"), -100000}, {d("2021-01-01"), 110000}})
	if want := math.Pow(1.1, 365.0/366) - 1; r == nil || math.Abs(r.Rate-want) > 1e-8 || r.BP != 997 {
		t.Fatalf("one year: %+v", r)
	}
	// Losing half in exactly 365 days: −50 %.
	r, _ = SolveXIRR([]CashFlow{{d("2021-01-01"), -1000}, {d("2022-01-01"), 500}})
	if r == nil || r.BP != -5000 {
		t.Fatalf("loss: %+v", r)
	}
	// Breaking even: 0 %.
	r, _ = SolveXIRR([]CashFlow{{d("2021-01-01"), -1000}, {d("2021-07-01"), 1000}})
	if r == nil || r.BP != 0 {
		t.Fatalf("even: %+v", r)
	}
	// Monthly SIP of 1,000 for 12 months valued at 12,500 a month after the last.
	flows := []CashFlow{}
	for m := 0; m < 12; m++ {
		flows = append(flows, CashFlow{AddMonths(d("2024-01-05"), m), -1000})
	}
	flows = append(flows, CashFlow{d("2025-01-05"), 12500})
	r, _ = SolveXIRR(flows)
	if r == nil {
		t.Fatal("sip: no answer")
	}
	// Reproduce: the flows discount to zero at the solved rate.
	if v, _ := npv(flows, r.Rate); math.Abs(v) > 1e-4 {
		t.Fatalf("sip npv %f at %f", v, r.Rate)
	}
	if r.BP < 700 || r.BP > 900 {
		t.Fatalf("sip rate %d bp", r.BP)
	}
	// Order does not matter.
	r2, _ := SolveXIRR([]CashFlow{flows[12], flows[3], flows[0], flows[11], flows[1], flows[2], flows[4], flows[5], flows[6], flows[7],
		flows[8], flows[9], flows[10]})
	if r2 == nil || r2.BP != r.BP {
		t.Fatalf("unordered %+v vs %+v", r2, r)
	}
}

func TestXIRRNotEnoughData(t *testing.T) {
	for _, c := range []struct {
		flows []CashFlow
		why   string
	}{
		{nil, XIRRTooFewFlows},
		{[]CashFlow{{d("2024-01-01"), -1000}}, XIRRTooFewFlows},
		{[]CashFlow{{d("2024-01-01"), -1000}, {d("2024-02-01"), 0}}, XIRRTooFewFlows},
		{[]CashFlow{{d("2024-01-01"), -1000}, {d("2024-06-01"), -500}}, XIRRNoSign},
		{[]CashFlow{{d("2024-01-01"), 1000}, {d("2024-06-01"), 500}}, XIRRNoSign},
		{[]CashFlow{{d("2024-01-01"), -1000}, {d("2024-01-01"), 1100}}, XIRRNoSolution},
		// 100x in 30 days is far beyond 1,000,000 % a year.
		{[]CashFlow{{d("2024-01-01"), -100}, {d("2024-01-31"), 10000}}, XIRRNoSolution},
	} {
		if r, why := SolveXIRR(c.flows); r != nil || why != c.why {
			t.Errorf("%v: %+v %q, want %q", c.flows, r, why, c.why)
		}
	}
}

func TestXIRRBisectionFallback(t *testing.T) {
	flows := []CashFlow{{d("2021-01-01"), -1000}, {d("2022-01-01"), 3000}} // 200 %
	r, why := bisect(flows)
	if r == nil || r.Method != MethodBisection || math.Abs(r.Rate-2) > 1e-8 || r.BP != 20000 {
		t.Fatalf("bisection %+v %s", r, why)
	}
	r, _ = SolveXIRR(flows)
	if r == nil || r.BP != 20000 {
		t.Fatalf("solve %+v", r)
	}
}

func TestAllocationSharesAddUpExactly(t *testing.T) {
	s := Allocate(map[string]int64{"fd": 1, "mutual_fund": 1, "gold": 1})
	var sum int64
	for _, x := range s {
		sum += x.BP
	}
	if sum != 10000 || s[0].BP != 3334 {
		t.Fatalf("thirds %+v", s)
	}
	s = Allocate(map[string]int64{"fd": 750000, "stock": 250000, "other": 0})
	if s[0].Key != "fd" || s[0].BP != 7500 || s[1].BP != 2500 || s[2].BP != 0 {
		t.Fatalf("quarters %+v", s)
	}
	if s := Allocate(map[string]int64{"fd": 0}); s[0].BP != 0 {
		t.Fatalf("empty %+v", s)
	}
	s = Allocate(map[string]int64{"a": 999_999_999_999_999, "b": 1})
	if s[0].BP+s[1].BP != 10000 || s[0].BP != 10000 {
		t.Fatalf("large %+v", s)
	}
}

func TestStalenessAndDates(t *testing.T) {
	if Stale(d("2026-08-20"), d("2026-11-18")) || !Stale(d("2026-08-19"), d("2026-11-18")) {
		t.Fatal("90-day boundary")
	}
	if got := AddMonths(d("2026-01-31"), 1); !got.Equal(d("2026-02-28")) {
		t.Fatalf("clamp %v", got)
	}
	if got := MaturityDate(d("2025-11-18"), 12, 10); !got.Equal(d("2026-11-28")) {
		t.Fatalf("maturity %v", got)
	}
	end := d("2026-04-30")
	due := SIPDueDates(d("2026-01-10"), &end, 5, d("2026-11-18"))
	if len(due) != 3 || !due[0].Equal(d("2026-02-05")) || !due[2].Equal(d("2026-04-05")) {
		t.Fatalf("sip due %v", due)
	}
	due = SIPDueDates(d("2026-10-05"), nil, 5, d("2026-11-18"))
	if len(due) != 2 || !due[0].Equal(d("2026-10-05")) {
		t.Fatalf("sip due from start day %v", due)
	}
}

func TestDecimalsRatesAndUnits(t *testing.T) {
	q, err := ParsePositive("12.3456", MaxUnitPlaces)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"12.34567", "-1", "abc", "", "1e3", "0"} {
		if _, err := ParsePositive(bad, MaxUnitPlaces); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	nav, _ := ParsePositive("45.678912", MaxPricePlaces)
	exact, rounded := MinorFromQuantity(q, nav, 2)
	// 12.3456 × 45.678912 = 563.93356…; in paise 56393.356 → 56393
	if rounded != 56393 || exact.IsInt() {
		t.Fatalf("units × NAV = %s → %d", exact.FloatString(6), rounded)
	}
	if TrimDecimal(q, 4) != "12.3456" || FormatDecimal(big.NewRat(5, 2), 4) != "2.5000" || TrimDecimal(big.NewRat(5, 1), 4) != "5" {
		t.Fatal("formatting")
	}
	if ppm, ok := ParseRatePercent("7.1"); !ok || ppm != 71000 || RatePercent(ppm) != "7.1" {
		t.Fatalf("rate %d", ppm)
	}
	if ppm, ok := ParseRatePercent("7.125"); !ok || ppm != 71250 || RatePercent(ppm) != "7.125" {
		t.Fatalf("rate %d", ppm)
	}
	for _, bad := range []string{"100", "7.12345", "-1", "x"} {
		if _, ok := ParseRatePercent(bad); ok {
			t.Errorf("rate %q accepted", bad)
		}
	}
	if Round(big.NewRat(-5, 2)) != -3 || Round(big.NewRat(5, 2)) != 3 || Round(big.NewRat(249, 100)) != 2 {
		t.Fatal("round half away from zero")
	}
}

func TestGainAndNetWorthSum(t *testing.T) {
	tot := Sum([]string{FlowInvest, FlowSIP, FlowFee, FlowRedeem, FlowPayout}, []int64{100000, 5000, 100, 20000, 1500})
	if tot.PutIn != 105100 || tot.TakenOut != 21500 || tot.NetInvested() != 83600 || tot.Gain(90000) != 6400 {
		t.Fatalf("totals %+v", tot)
	}
	if Signed(FlowSIP, 100) != -100 || Signed(FlowPayout, 100) != 100 {
		t.Fatal("signs")
	}
	n := NetWorth{AccountsAssets: 5_400_000, AccountsLiabilities: 120_000, Holdings: 650_000, OwedToMe: 30_000, IOwe: 10_000, ClaimsReceivable: 4_500}
	total, err := n.Total()
	if err != nil || total != 5_954_500 {
		t.Fatalf("total %d %v", total, err)
	}
	n.AccountsAssets = -500 // an overdrawn account
	if total, err = n.Total(); err != nil || total != 554_000 {
		t.Fatalf("overdrawn total %d %v", total, err)
	}
	n.Holdings = -1
	if _, err := n.Total(); err == nil {
		t.Fatal("negative holdings accepted")
	}
}

func TestRDGrowthSumsToMaturity(t *testing.T) {
	g, err := RDGrowth(100000, 68000, 12)
	if err != nil || len(g) != 12 {
		t.Fatal(err)
	}
	sum := new(big.Rat)
	for _, x := range g {
		sum.Add(sum, x)
	}
	m, _ := RD(100000, 68000, 12)
	diff, _ := new(big.Rat).Sub(sum, m.Exact).Float64()
	if math.Abs(diff) > 1e-30 || g[0].Cmp(g[11]) <= 0 {
		t.Fatalf("growth sum differs by %g", diff)
	}
	// The last installment stays one month: R × (1 + r/4)^(1/3).
	last, _ := g[11].Float64()
	if math.Abs(last-100000*math.Pow(1.017, 1.0/3)) > 1e-6 {
		t.Fatalf("last installment %f", last)
	}
}
