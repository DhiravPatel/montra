package loancalc

import "testing"

// Reference figures computed independently of this package (a separate
// exact-fraction implementation of spec §1.3 written for the review of
// ADR-059), so a change to the arithmetic here cannot also change what
// the test expects.

func TestReferenceHomeLoan25Lakh(t *testing.T) {
	// ₹25,00,000 at 8.5 % over 240 months.
	tm := Terms{Principal: 250_000_000, RatePPM: 85_000, Tenure: 240, FirstDue: d("2027-01-05"), EMIDay: 5}
	s, err := Build(tm, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, s, tm.Principal)
	checkInterest(t, s)
	first, mid, last := s.Rows[0], s.Rows[119], s.Last()
	switch {
	case s.EMI != 2_169_559 || len(s.Rows) != 240:
		t.Fatalf("EMI %d rows %d", s.EMI, len(s.Rows))
	case s.Totals.Interest != 270_693_587 || s.Totals.Principal != 250_000_000:
		t.Fatalf("totals %+v", s.Totals)
	case first.Interest != 1_770_833 || first.Principal != 398_726 || first.Closing != 249_601_274:
		t.Fatalf("row 1 %+v", first)
	case mid.Opening != 175_907_928 || mid.Interest != 1_246_014 || mid.Principal != 923_545 || mid.Closing != 174_984_383:
		t.Fatalf("row 120 %+v", mid)
	case last.Opening != 2_153_730 || last.Interest != 15_256 || last.Installment != 2_168_986 || last.Closing != 0 || last.Kind != RowFinal:
		t.Fatalf("row 240 %+v", last)
	case s.RoundingDifference != 2_168_986-2_169_559:
		t.Fatalf("rounding difference %d", s.RoundingDifference)
	}

	// Prepay ₹2,00,000 after installment 24.
	for _, c := range []struct {
		mode   string
		rows   int
		emi    int64
		saved  int64
		lastIn int64
	}{
		{ModeReduceTenure, 203, 2_169_559, 60_627_021, 1_815_648},
		{ModeReduceEMI, 240, 1_988_467, 19_115_602, 1_988_164},
	} {
		p, err := Build(tm, []Event{{Ref: "p", Kind: KindPrepayment, After: 24, Amount: 20_000_000, Mode: c.mode}})
		if err != nil {
			t.Fatal(err)
		}
		checkInvariants(t, p, tm.Principal)
		saved := s.Totals.Interest - p.Totals.Interest
		if len(p.Rows) != c.rows || p.Rows[30].Installment != c.emi || saved != c.saved || p.Last().Installment != c.lastIn ||
			saved != s.RemainingInterest(24)-p.RemainingInterest(24) {
			t.Fatalf("%s: rows %d EMI %d saved %d last %d", c.mode, len(p.Rows), p.Rows[30].Installment, saved, p.Last().Installment)
		}
	}

	// The rate rises to 9.5 % from installment 13.
	for _, c := range []struct {
		mode     string
		rows     int
		inst13   int64
		interest int64
		lastIn   int64
	}{
		{ModeKeepEMI, 297, 2_169_559, 393_750_141, 1_560_677},
		{ModeChangeEMI, 240, 2_324_889, 306_109_339, 2_324_828},
	} {
		r, err := Build(tm, []Event{{Ref: "r", Kind: KindRateChange, From: 13, RatePPM: 95_000, Mode: c.mode}})
		if err != nil {
			t.Fatal(err)
		}
		checkInvariants(t, r, tm.Principal)
		checkInterest(t, r)
		if len(r.Rows) != c.rows || r.Rows[12].Installment != c.inst13 || r.Totals.Interest != c.interest || r.Last().Installment != c.lastIn {
			t.Fatalf("%s: rows %d inst13 %d interest %d last %d", c.mode, len(r.Rows), r.Rows[12].Installment, r.Totals.Interest, r.Last().Installment)
		}
	}
	// At 13 % the kept EMI (₹21,695.59) no longer covers a month's interest
	// on the balance; keeping it is refused.
	if _, err := Build(tm, []Event{{Kind: KindRateChange, From: 13, RatePPM: 130_000, Mode: ModeKeepEMI}}); code(err) != CodeEMIBelowInterest {
		t.Fatalf("keep EMI at 13 %%: %v", err)
	}
}

func TestReferenceOtherLoans(t *testing.T) {
	for _, c := range []struct {
		name     string
		p, ppm   int64
		n        int
		emi      int64
		interest int64
		lastIn   int64
	}{
		{"10L 8.5% 240", 100_000_000, 85_000, 240, 867_824, 108_277_287, 867_351},
		{"15L 10.5% 180", 150_000_000, 105_000, 180, 1_658_099, 148_457_555, 1_657_834},
		// A 0 % consumer loan: ₹59,999 over 12 months, ₹4,999.91 a month,
		// the last pays ₹4,999.99.
		{"0% consumer", 5_999_900, 0, 12, 499_991, 0, 499_999},
	} {
		s, err := Build(Terms{Principal: c.p, RatePPM: c.ppm, Tenure: c.n, FirstDue: d("2027-01-05"), EMIDay: 5}, nil)
		if err != nil {
			t.Fatal(err)
		}
		checkInvariants(t, s, c.p)
		checkInterest(t, s)
		if s.EMI != c.emi || s.Totals.Interest != c.interest || s.Last().Installment != c.lastIn || len(s.Rows) != c.n || s.Totals.Principal != c.p {
			t.Fatalf("%s: EMI %d interest %d last %d rows %d", c.name, s.EMI, s.Totals.Interest, s.Last().Installment, len(s.Rows))
		}
	}
}

func TestReferenceNoCost12Months(t *testing.T) {
	// ₹59,999 no-cost over 12 months at the lender's 15 %.
	s, nc, err := BuildNoCost(5_999_900, 150_000, 12, d("2027-01-05"), 5, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, s, nc.Financed)
	if s.Rows[0].Installment != 499_991 || s.Last().Installment != 499_999 || s.Totals.Installments != 5_999_900 {
		t.Fatalf("installments %d … %d (Σ %d)", s.Rows[0].Installment, s.Last().Installment, s.Totals.Installments)
	}
	if nc.Financed != 5_539_563 || nc.Discount != 460_337 || s.Totals.Interest != 460_337 {
		t.Fatalf("no-cost %+v interest %d", nc, s.Totals.Interest)
	}
	if last := s.Last(); last.Opening != 493_827 || last.Interest != 6_172 || s.RoundingDifference != -1 {
		t.Fatalf("last %+v rounding %d", last, s.RoundingDifference)
	}
}

func TestReferencePlanner(t *testing.T) {
	debts := []Debt{
		{ID: "loan", Balance: 10_000_000, RatePPM: 120_000, Min: MinRule{Fixed: 300_000}},
		{ID: "card", Balance: 2_000_000, RatePPM: 360_000, Min: MinRule{PercentBP: 500, Floor: 20_000}},
	}
	for _, c := range []struct {
		strategy string
		order    []string
		budget   int64
		months   int
		interest int64
		payoff   [2]int
	}{
		{StrategyAvalanche, nil, 503_000, 29, 2_120_653, [2]int{29, 12}},
		{StrategySnowball, nil, 503_000, 29, 2_120_653, [2]int{29, 12}},
		{StrategyCustom, []string{"loan"}, 503_000, 30, 2_791_835, [2]int{28, 30}},
		{StrategyMinimum, nil, 0, 105, 4_676_395, [2]int{41, 105}},
	} {
		in := PlanInput{Debts: debts, Strategy: c.strategy, Order: c.order, Extra: 100_000}
		p, err := Simulate(in)
		if err != nil {
			t.Fatal(err)
		}
		checkPlan(t, in, p)
		var sum int64
		for _, m := range p.Rows {
			sum += m.Interest
		}
		if !p.Finished || p.Budget != c.budget || p.Months != c.months || p.TotalInterest != c.interest || sum != c.interest ||
			p.PayoffMonth[0] != c.payoff[0] || p.PayoffMonth[1] != c.payoff[1] {
			t.Fatalf("%s: budget %d months %d interest %d (Σ rows %d) payoff %v", c.strategy, p.Budget, p.Months, p.TotalInterest, sum, p.PayoffMonth)
		}
	}
	// A 1 % minimum on a 48 % card never repays it: 600 months, not finished.
	p, err := Simulate(PlanInput{Debts: []Debt{{ID: "c", Balance: 10_000_000, RatePPM: 480_000, Min: MinRule{PercentBP: 100}}}, Strategy: StrategyMinimum})
	if err != nil || p.Finished || p.Months != MaxPeriods || p.Rows[MaxPeriods-1].Closing != 399_135_497_623_404 || p.TotalInterest != 539_372_280_572_170 {
		t.Fatalf("never finishes: %v finished %v months %d closing %d", err, p.Finished, p.Months, p.Rows[len(p.Rows)-1].Closing)
	}
}
