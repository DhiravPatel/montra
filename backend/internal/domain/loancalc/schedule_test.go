package loancalc

import (
	"errors"
	"math"
	"math/big"
	"math/rand"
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

func code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// checkInvariants asserts what every schedule must satisfy: it ends at
// exactly zero, balances chain, each row adds up, and the totals are the
// sums of the rows.
func checkInvariants(t *testing.T, s *Schedule, principal int64) {
	t.Helper()
	if len(s.Rows) == 0 {
		t.Fatal("empty schedule")
	}
	if s.Rows[0].Opening != principal {
		t.Fatalf("opening %d != principal %d", s.Rows[0].Opening, principal)
	}
	var sum Totals
	for i, r := range s.Rows {
		if r.N != i+1 {
			t.Fatalf("row %d numbered %d", i+1, r.N)
		}
		if i > 0 && r.Opening != s.Rows[i-1].Closing {
			t.Fatalf("row %d opening %d != previous closing %d", r.N, r.Opening, s.Rows[i-1].Closing)
		}
		if r.Closing != r.Opening+r.Capitalized-r.Principal-r.Prepayment {
			t.Fatalf("row %d: closing %d != %d + %d - %d - %d", r.N, r.Closing, r.Opening, r.Capitalized, r.Principal, r.Prepayment)
		}
		if r.Installment != r.Interest+r.Principal+r.Charge-r.Capitalized {
			t.Fatalf("row %d: installment %d != interest %d + principal %d + charge %d - capitalized %d", r.N, r.Installment, r.Interest,
				r.Principal, r.Charge, r.Capitalized)
		}
		for _, v := range []int64{r.Opening, r.Installment, r.Interest, r.Principal, r.Capitalized, r.Prepayment, r.Charge, r.Closing} {
			if v < 0 {
				t.Fatalf("row %d has a negative figure: %+v", r.N, r)
			}
		}
		if r.Kind != RowForeclosure && r.Kind != RowFinal && r.Closing == 0 && i != len(s.Rows)-1 {
			t.Fatalf("row %d closes at zero before the end", r.N)
		}
		if i > 0 && !r.Due.After(s.Rows[i-1].Due) && r.Kind != RowForeclosure {
			t.Fatalf("row %d due %s not after %s", r.N, r.Due, s.Rows[i-1].Due)
		}
		sum.Installments += r.Installment
		sum.Interest += r.Interest
		sum.Principal += r.Principal
		sum.Prepaid += r.Prepayment
		sum.Capitalized += r.Capitalized
		sum.Charges += r.Charge
	}
	sum.Paid = sum.Installments + sum.Prepaid
	if s.Totals != sum {
		t.Fatalf("totals %+v != sums %+v", s.Totals, sum)
	}
	if last := s.Last(); last.Closing != 0 {
		t.Fatalf("schedule ends at %d, not zero", last.Closing)
	}
	// Σprincipal (with prepayments) repays the principal plus any interest
	// added to it, exactly.
	if sum.Principal+sum.Prepaid != principal+sum.Capitalized {
		t.Fatalf("Σprincipal %d + Σprepaid %d != principal %d + capitalized %d", sum.Principal, sum.Prepaid, principal, sum.Capitalized)
	}
	if sum.Paid != principal+sum.Interest+sum.Charges {
		t.Fatalf("paid %d != principal %d + interest %d + charges %d", sum.Paid, principal, sum.Interest, sum.Charges)
	}
}

// Every interest figure is round(opening × r), half away from zero.
func checkInterest(t *testing.T, s *Schedule) {
	t.Helper()
	for _, r := range s.Rows {
		if r.Kind == RowForeclosure {
			if r.Interest != 0 {
				t.Fatalf("foreclosure row charges interest %d", r.Interest)
			}
			continue
		}
		if want := RoundHalfAway(InterestExact(r.Opening, r.RatePPM)); r.Interest != want {
			t.Fatalf("row %d interest %d != round(%d × r) = %d", r.N, r.Interest, r.Opening, want)
		}
	}
}

func TestInterestMatchesExactRounding(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 20000; i++ {
		b := rng.Int63n(MaxBalance) + 1
		ppm := rng.Int63n(MaxRatePPM + 1)
		if got, want := Interest(b, ppm), RoundHalfAway(InterestExact(b, ppm)); got != want {
			t.Fatalf("Interest(%d, %d) = %d, want %d", b, ppm, got, want)
		}
	}
	// Ties round away from zero: 600 × 1 % ÷ 12 … 50 × 0.12 % → 0.5 → 1.
	if got := Interest(50, 1200); got != 0 { // 50 × 1200 / 12e6 = 0.005 → 0
		t.Fatalf("tiny interest = %d", got)
	}
	if got := Interest(5000, 1200); got != 1 { // exactly 0.5 → 1
		t.Fatalf("tie = %d, want 1", got)
	}
	if got := Interest(4999, 1200); got != 0 { // 0.4998 → 0
		t.Fatalf("below tie = %d", got)
	}
}

func TestEMIReferenceValues(t *testing.T) {
	for _, c := range []struct {
		name      string
		principal int64
		ppm       int64
		n         int
		want      int64
	}{
		// r = 1 %: 100 × 1.030301 ÷ 0.030301 = 3400.2211… → 3401.
		{"hand-checked", 10_000, 120_000, 3, 3401},
		// ₹10,00,000 at 10 % for 10 years: ₹13,215.07 (13,215.0737…).
		{"10L 10% 10y", 100_000_000, 100_000, 120, 1_321_508},
		// ₹20,00,000 at 8.5 % for 20 years: ₹17,356.47 (17,356.4669…).
		{"20L 8.5% 20y", 200_000_000, 85_000, 240, 1_735_647},
		// ₹5,00,000 at 0 % for 3 months: 166,666.66… → 166,666.66 (down; the remainder goes last).
		{"0%", 50_000_000, 0, 3, 16_666_666},
	} {
		got, exact := EMI(c.principal, c.ppm, c.n)
		if got != c.want {
			t.Fatalf("%s: EMI = %d, want %d (exact %s)", c.name, got, c.want, exact.FloatString(6))
		}
		// Rounded up: EMI − 1 < exact ≤ EMI (formula); floor at 0 %.
		e := new(big.Rat).SetInt64(got)
		if c.ppm > 0 && (exact.Cmp(e) > 0 || exact.Cmp(new(big.Rat).SetInt64(got-1)) <= 0) {
			t.Fatalf("%s: EMI %d is not exact %s rounded up", c.name, got, exact.FloatString(6))
		}
		// Independent float check of the closed form.
		if c.ppm > 0 {
			r := float64(c.ppm) / 12e6
			f := float64(c.principal) * r * math.Pow(1+r, float64(c.n)) / (math.Pow(1+r, float64(c.n)) - 1)
			if math.Abs(f-float64(got)) > 1.001 {
				t.Fatalf("%s: float %f vs %d", c.name, f, got)
			}
		}
	}
}

// A hand-checked reference schedule: ₹100.00 at 12 % for 3 months.
func TestReferenceScheduleByHand(t *testing.T) {
	s, err := Build(Terms{Principal: 10_000, RatePPM: 120_000, Tenure: 3, FirstDue: d("2027-01-05"), EMIDay: 5}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []Row{
		{N: 1, Opening: 10_000, Installment: 3401, Interest: 100, Principal: 3301, Closing: 6699, Kind: RowInstallment},
		{N: 2, Opening: 6699, Installment: 3401, Interest: 67, Principal: 3334, Closing: 3365, Kind: RowInstallment},
		{N: 3, Opening: 3365, Installment: 3399, Interest: 34, Principal: 3365, Closing: 0, Kind: RowFinal},
	}
	for i, w := range want {
		g := s.Rows[i]
		if g.N != w.N || g.Opening != w.Opening || g.Installment != w.Installment || g.Interest != w.Interest || g.Principal != w.Principal ||
			g.Closing != w.Closing || g.Kind != w.Kind {
			t.Fatalf("row %d = %+v, want %+v", i+1, g, w)
		}
	}
	if s.Totals.Interest != 201 || s.Totals.Principal != 10_000 || s.Totals.Installments != 10_201 || s.RoundingDifference != -2 {
		t.Fatalf("totals %+v rounding %d", s.Totals, s.RoundingDifference)
	}
	if s.Rows[1].Due != d("2027-02-05") || s.End() != d("2027-03-05") {
		t.Fatalf("dates %s %s", s.Rows[1].Due, s.End())
	}
	checkInvariants(t, s, 10_000)
	checkInterest(t, s)
}

// A long reference schedule against an independent recurrence: the
// installments equal the EMI except the last, which pays the rest.
func TestReferenceScheduleHomeLoan(t *testing.T) {
	s, err := Build(Terms{Principal: 200_000_000, RatePPM: 85_000, Tenure: 240, FirstDue: d("2027-01-10"), EMIDay: 10}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Rows) != 240 || s.EMI != 1_735_647 {
		t.Fatalf("%d rows, EMI %d", len(s.Rows), s.EMI)
	}
	b := int64(200_000_000)
	for i, r := range s.Rows {
		in := Interest(b, 85_000)
		if i < 239 {
			if r.Installment != s.EMI || r.Principal != s.EMI-in {
				t.Fatalf("row %d = %+v", r.N, r)
			}
			b -= s.EMI - in
		} else if r.Installment != b+in || r.Principal != b {
			t.Fatalf("final row %+v, balance %d", r, b)
		}
	}
	checkInvariants(t, s, 200_000_000)
	checkInterest(t, s)
	// Total interest is shown exactly: about ₹21.65 lakh on ₹20 lakh.
	if s.Totals.Interest < 216_000_000 || s.Totals.Interest > 217_000_000 {
		t.Fatalf("total interest %d", s.Totals.Interest)
	}
	if s.RoundingDifference > 0 || s.RoundingDifference < -3*240 { // up to a paisa a month over-paid, grown by interest
		t.Fatalf("rounding difference %d", s.RoundingDifference)
	}
}

func TestZeroRateRemainderInLastInstallment(t *testing.T) {
	s, err := Build(Terms{Principal: 100_000, RatePPM: 0, Tenure: 3, FirstDue: d("2027-01-31"), EMIDay: 31}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.EMI != 33_333 || s.Rows[0].Installment != 33_333 || s.Rows[1].Installment != 33_333 || s.Rows[2].Installment != 33_334 {
		t.Fatalf("rows %+v", s.Rows)
	}
	if s.Totals.Interest != 0 || s.RoundingDifference != 1 {
		t.Fatalf("totals %+v rounding %d", s.Totals, s.RoundingDifference)
	}
	// Day 31 falls on the month's last day when shorter.
	if s.Rows[1].Due != d("2027-02-28") || s.Rows[2].Due != d("2027-03-31") {
		t.Fatalf("dates %s %s", s.Rows[1].Due, s.Rows[2].Due)
	}
	checkInvariants(t, s, 100_000)
}

// Property: random loans (with and without events) always end at exactly
// zero, chain, add up, and round interest correctly.
func TestPropertyRandomSchedulesSumExactly(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	built := 0
	for i := 0; i < 1500; i++ {
		p := rng.Int63n(500_000_000) + 100
		ppm := rng.Int63n(300_001)
		if rng.Intn(10) == 0 {
			ppm = 0
		}
		n := rng.Intn(360) + 1
		tm := Terms{Principal: p, RatePPM: ppm, Tenure: n, FirstDue: d("2026-12-15"), EMIDay: 1 + rng.Intn(31)}
		var evs []Event
		switch rng.Intn(6) {
		case 1:
			after := 1 + rng.Intn(n)
			evs = append(evs, Event{Ref: "p", Kind: KindPrepayment, After: after, Amount: 1 + rng.Int63n(p/2+1),
				Mode: []string{ModeReduceTenure, ModeReduceEMI}[rng.Intn(2)]})
		case 2:
			evs = append(evs, Event{Ref: "r", Kind: KindRateChange, From: 1 + rng.Intn(n), RatePPM: rng.Int63n(300_001),
				Mode: []string{ModeKeepEMI, ModeChangeEMI}[rng.Intn(2)]})
		case 3:
			evs = append(evs, Event{Ref: "m", Kind: KindMoratorium, From: 1 + rng.Intn(n), Months: 1 + rng.Intn(6),
				Mode: []string{ModeExtendTenure, ModeKeepEndDate}[rng.Intn(2)], InterestPaid: rng.Intn(2) == 0})
		case 4:
			evs = append(evs, Event{Ref: "f", Kind: KindForeclosure, After: 1 + rng.Intn(n), Amount: rng.Int63n(100_000)})
		case 5:
			evs = append(evs, Event{Ref: "x", Kind: KindPrepayment, After: 1 + rng.Intn(n), Amount: 1 + rng.Int63n(p/10+1), Mode: ModeReduceTenure,
				Monthly: true})
		}
		s, err := Build(tm, evs)
		if err != nil {
			// Only the documented rules may refuse a random event.
			switch code(err) {
			case CodeEMIBelowInterest, CodeTenureLimit, CodePrepaymentExceedsBalance, CodeEventAfterEnd, CodeMoratoriumPastEnd:
				continue
			}
			t.Fatalf("case %d %+v %+v: %v", i, tm, evs, err)
		}
		built++
		checkInvariants(t, s, p)
		checkInterest(t, s)
		if len(evs) == 0 && len(s.Rows) > n {
			t.Fatalf("case %d: %d rows for tenure %d", i, len(s.Rows), n)
		}
	}
	if built < 1200 {
		t.Fatalf("only %d of 1500 random loans built", built)
	}
}

// A prepayment's interest saved is exactly the difference between the two
// schedules (their rows before it are identical).
func TestPrepaymentSavingsEqualScheduleDifference(t *testing.T) {
	tm := Terms{Principal: 300_000_000, RatePPM: 90_000, Tenure: 240, FirstDue: d("2027-01-05"), EMIDay: 5}
	base, err := Build(tm, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{ModeReduceTenure, ModeReduceEMI} {
		s, err := Build(tm, []Event{{Ref: "e1", Kind: KindPrepayment, After: 24, Amount: 5_000_000, Mode: mode}})
		if err != nil {
			t.Fatal(err)
		}
		checkInvariants(t, s, tm.Principal)
		checkInterest(t, s)
		for i := 0; i < 24; i++ {
			a, b := base.Rows[i], s.Rows[i]
			if a.Interest != b.Interest || a.Principal != b.Principal || (i < 23 && a.Closing != b.Closing) {
				t.Fatalf("%s: row %d differs before the prepayment", mode, i+1)
			}
		}
		saved := base.Totals.Interest - s.Totals.Interest
		if saved <= 0 || saved != base.RemainingInterest(24)-s.RemainingInterest(24) {
			t.Fatalf("%s: saved %d vs remaining difference %d", mode, saved, base.RemainingInterest(24)-s.RemainingInterest(24))
		}
		if s.Rows[23].Prepayment != 5_000_000 || s.Rows[23].Closing != base.Rows[23].Closing-5_000_000 {
			t.Fatalf("%s: prepayment row %+v", mode, s.Rows[23])
		}
		switch mode {
		case ModeReduceTenure:
			if len(s.Rows) >= 240 || s.Rows[30].Installment != base.EMI {
				t.Fatalf("reduce tenure: %d rows, EMI %d", len(s.Rows), s.Rows[30].Installment)
			}
		case ModeReduceEMI:
			if len(s.Rows) != 240 || s.Rows[30].Installment >= base.EMI {
				t.Fatalf("reduce EMI: %d rows, EMI %d", len(s.Rows), s.Rows[30].Installment)
			}
			// The new EMI is the formula over the remaining 216 months.
			want, _ := EMI(base.Rows[23].Closing-5_000_000, 90_000, 216)
			if s.Rows[24].EMI != want {
				t.Fatalf("new EMI %d, want %d", s.Rows[24].EMI, want)
			}
		}
	}
	// Prepaying everything is a foreclosure, not a prepayment.
	if _, err := Build(tm, []Event{{Kind: KindPrepayment, After: 24, Amount: base.Rows[23].Closing, Mode: ModeReduceTenure}}); code(err) != CodePrepaymentExceedsBalance {
		t.Fatalf("full prepayment: %v", err)
	}
	if _, err := Build(tm, []Event{{Kind: KindPrepayment, After: 0, Amount: 100, Mode: ModeReduceTenure}}); code(err) != CodeBeforeFirst {
		t.Fatalf("before first: %v", err)
	}
	if _, err := Build(tm, []Event{{Kind: KindPrepayment, After: 241, Amount: 100, Mode: ModeReduceTenure}}); code(err) != CodeEventAfterEnd {
		t.Fatalf("after end: %v", err)
	}
}

func TestMonthlyExtraShortensTheLoan(t *testing.T) {
	tm := Terms{Principal: 200_000_000, RatePPM: 85_000, Tenure: 240, FirstDue: d("2027-01-10"), EMIDay: 10}
	base, _ := Build(tm, nil)
	s, err := Build(tm, []Event{{Ref: "x", Kind: KindPrepayment, After: 1, Amount: 500_000, Mode: ModeReduceTenure, Monthly: true}})
	if err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, s, tm.Principal)
	checkInterest(t, s)
	if len(s.Rows) >= 200 || s.Totals.Interest >= base.Totals.Interest {
		t.Fatalf("%d rows, interest %d vs %d", len(s.Rows), s.Totals.Interest, base.Totals.Interest)
	}
	for _, r := range s.Rows[:len(s.Rows)-1] {
		if r.Prepayment != 500_000 {
			t.Fatalf("row %d prepaid %d", r.N, r.Prepayment)
		}
	}
}

func TestRateChangeKeepOrChangeEMI(t *testing.T) {
	tm := Terms{Principal: 100_000_000, RatePPM: 80_000, Tenure: 180, FirstDue: d("2027-01-05"), EMIDay: 5}
	base, _ := Build(tm, nil)
	keep, err := Build(tm, []Event{{Ref: "r", Kind: KindRateChange, From: 13, RatePPM: 95_000, Mode: ModeKeepEMI}})
	if err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, keep, tm.Principal)
	checkInterest(t, keep)
	if len(keep.Rows) <= 180 || keep.Rows[20].Installment != base.EMI || keep.Rows[12].RatePPM != 95_000 || keep.Rows[11].RatePPM != 80_000 {
		t.Fatalf("keep EMI: %d rows, row 21 %+v", len(keep.Rows), keep.Rows[20])
	}
	change, err := Build(tm, []Event{{Ref: "r", Kind: KindRateChange, From: 13, RatePPM: 95_000, Mode: ModeChangeEMI}})
	if err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, change, tm.Principal)
	checkInterest(t, change)
	want, _ := EMI(base.Rows[11].Closing, 95_000, 168)
	if len(change.Rows) != 180 || change.Rows[12].Installment != want || want <= base.EMI {
		t.Fatalf("change EMI: %d rows, EMI %d want %d", len(change.Rows), change.Rows[12].Installment, want)
	}
	// Keeping the EMI when it no longer covers the interest is refused.
	if _, err := Build(tm, []Event{{Kind: KindRateChange, From: 2, RatePPM: 900_000, Mode: ModeKeepEMI}}); code(err) != CodeEMIBelowInterest {
		t.Fatalf("emi below interest: %v", err)
	}
	if _, err := Build(tm, []Event{{Kind: KindRateChange, From: 2, RatePPM: 900_000, Mode: ModeChangeEMI}}); err != nil {
		t.Fatalf("change EMI at a high rate: %v", err)
	}
	// Keeping the EMI so long it passes 600 installments is refused.
	long := Terms{Principal: 100_000_000, RatePPM: 80_000, Tenure: 480, FirstDue: d("2027-01-05"), EMIDay: 5}
	if _, err := Build(long, []Event{{Kind: KindRateChange, From: 2, RatePPM: 88_000, Mode: ModeKeepEMI}}); code(err) != CodeTenureLimit && code(err) != CodeEMIBelowInterest {
		t.Fatalf("tenure limit: %v", err)
	}
}

func TestMoratoriumCapitalizedOrPaid(t *testing.T) {
	tm := Terms{Principal: 50_000_000, RatePPM: 100_000, Tenure: 60, FirstDue: d("2027-01-05"), EMIDay: 5}
	base, _ := Build(tm, nil)
	cap, err := Build(tm, []Event{{Ref: "m", Kind: KindMoratorium, From: 7, Months: 3, Mode: ModeExtendTenure}})
	if err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, cap, tm.Principal)
	checkInterest(t, cap)
	for k := 7; k <= 9; k++ {
		r := cap.Rows[k-1]
		if r.Kind != RowMoratoriumCapitalize || r.Installment != 0 || r.Capitalized != r.Interest || r.Closing != r.Opening+r.Interest {
			t.Fatalf("moratorium row %+v", r)
		}
	}
	if cap.Totals.Capitalized == 0 || len(cap.Rows) <= 63 || cap.Rows[9].Installment != base.EMI {
		t.Fatalf("capitalized %d, %d rows, EMI after %d", cap.Totals.Capitalized, len(cap.Rows), cap.Rows[9].Installment)
	}
	paid, err := Build(tm, []Event{{Ref: "m", Kind: KindMoratorium, From: 7, Months: 3, Mode: ModeExtendTenure, InterestPaid: true}})
	if err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, paid, tm.Principal)
	for k := 7; k <= 9; k++ {
		r := paid.Rows[k-1]
		if r.Kind != RowMoratoriumInterest || r.Installment != r.Interest || r.Closing != r.Opening || r.Capitalized != 0 {
			t.Fatalf("interest-paid row %+v", r)
		}
	}
	if len(paid.Rows) != 63 { // the three skipped installments move to the end
		t.Fatalf("interest paid: %d rows", len(paid.Rows))
	}
	keep, err := Build(tm, []Event{{Ref: "m", Kind: KindMoratorium, From: 7, Months: 3, Mode: ModeKeepEndDate}})
	if err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, keep, tm.Principal)
	if len(keep.Rows) != 60 || keep.Rows[9].Installment <= base.EMI {
		t.Fatalf("keep end date: %d rows, EMI %d", len(keep.Rows), keep.Rows[9].Installment)
	}
	if _, err := Build(tm, []Event{{Kind: KindMoratorium, From: 59, Months: 3, Mode: ModeKeepEndDate}}); code(err) != CodeMoratoriumPastEnd {
		t.Fatalf("past end: %v", err)
	}
	if _, err := Build(tm, []Event{{Kind: KindMoratorium, From: 7, Months: 3, Mode: ModeExtendTenure},
		{Kind: KindMoratorium, From: 9, Months: 2, Mode: ModeExtendTenure}}); code(err) != CodeEventsOverlap {
		t.Fatalf("overlap: %v", err)
	}
}

func TestForeclosureEndsTheSchedule(t *testing.T) {
	tm := Terms{Principal: 50_000_000, RatePPM: 100_000, Tenure: 60, FirstDue: d("2027-01-05"), EMIDay: 5}
	s, err := Build(tm, []Event{{Ref: "f", Kind: KindForeclosure, After: 12, On: d("2027-12-20"), Amount: 150_000}})
	if err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, s, tm.Principal)
	last := s.Last()
	if len(s.Rows) != 13 || last.Kind != RowForeclosure || last.Principal != s.Rows[11].Closing || last.Charge != 150_000 ||
		last.Due != d("2027-12-20") || !s.Foreclosed || s.Totals.Charges != 150_000 || s.RoundingDifference != 0 {
		t.Fatalf("foreclosure %+v", last)
	}
	// Changes planned after a foreclosure no longer apply (and do not block it).
	later, err := Build(tm, []Event{{Kind: KindForeclosure, After: 12}, {Kind: KindPrepayment, After: 14, Amount: 100, Mode: ModeReduceTenure},
		{Kind: KindRateChange, From: 20, RatePPM: 120_000, Mode: ModeKeepEMI}})
	if err != nil || len(later.Rows) != 13 || later.Totals.Prepaid != 0 {
		t.Fatalf("events after a foreclosure: %v", err)
	}
	checkInvariants(t, later, tm.Principal)
	if _, err := Build(tm, []Event{{Kind: KindPrepayment, After: 61, Amount: 100, Mode: ModeReduceTenure}}); code(err) != CodeEventAfterEnd {
		t.Fatalf("event after the end: %v", err)
	}
}

// Tenure from EMI: the person's EMI is kept and the tenure follows.
func TestTenureFromEMI(t *testing.T) {
	s, err := Build(Terms{Principal: 10_000, RatePPM: 120_000, EMI: 3401, FirstDue: d("2027-01-05"), EMIDay: 5}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := Build(Terms{Principal: 10_000, RatePPM: 120_000, Tenure: 3, FirstDue: d("2027-01-05"), EMIDay: 5}, nil)
	if s.Tenure != 3 || len(s.Rows) != 3 || s.Totals != f.Totals || s.EMIExact != nil {
		t.Fatalf("tenure %d rows %d totals %+v vs %+v", s.Tenure, len(s.Rows), s.Totals, f.Totals)
	}
	if _, err := Build(Terms{Principal: 10_000_000, RatePPM: 120_000, EMI: 100_000, FirstDue: d("2027-01-05"), EMIDay: 5}, nil); code(err) != CodeEMIBelowInterest {
		t.Fatalf("EMI equal to interest: %v", err)
	}
	if _, err := Build(Terms{Principal: 10_000_000, RatePPM: 120_000, EMI: 100_001, FirstDue: d("2027-01-05"), EMIDay: 5}, nil); code(err) != CodeTenureLimit {
		t.Fatalf("EMI barely above interest: %v", err)
	}
}

func TestDueDatesAndFinancialYears(t *testing.T) {
	first := d("2027-01-31")
	for n, want := range map[int]string{1: "2027-01-31", 2: "2027-02-28", 3: "2027-03-31", 14: "2028-02-29"} {
		if got := Due(first, 31, n); got != d(want) {
			t.Fatalf("Due(%d) = %s, want %s", n, got, want)
		}
	}
	if got := DefaultFirstDue(d("2027-01-20"), 5); got != d("2027-02-05") {
		t.Fatalf("default first due %s", got)
	}
	if got := DueBy(first, 31, d("2027-03-30"), 600); got != 2 {
		t.Fatalf("DueBy = %d", got)
	}
	if FYStart(d("2027-03-31")) != 2026 || FYStart(d("2027-04-01")) != 2027 || FYLabel(2026) != "2026-27" || FYLabel(2099) != "2099-00" {
		t.Fatal("financial years")
	}
	from, to := FYBounds(2026)
	if from != d("2026-04-01") || to != d("2027-03-31") {
		t.Fatal("bounds")
	}
	if i, p := Allocate(500, 300, 1000); i != 300 || p != 200 {
		t.Fatalf("allocate %d %d", i, p)
	}
	if i, p := Allocate(200, 300, 1000); i != 200 || p != 0 {
		t.Fatalf("allocate partial %d %d", i, p)
	}
}

func TestRatesParseAndFormat(t *testing.T) {
	for in, want := range map[string]int64{"8.5": 85_000, "0": 0, "10.25": 102_500, "99.9999": 999_999, "7.0001": 70_001} {
		got, ok := ParseRatePercent(in)
		if !ok || got != want || FormatRatePPM(got) != trimRate(in) {
			t.Fatalf("%s → %d %v (%s)", in, got, ok, FormatRatePPM(got))
		}
	}
	for _, bad := range []string{"", "100", "8.", ".5", "8.12345", "-1", "1e2", "abc", "8,5"} {
		if _, ok := ParseRatePercent(bad); ok {
			t.Fatalf("%q parsed", bad)
		}
	}
	if FormatRat(big.NewRat(2, 3), 4) != "0.6667" || FormatRat(big.NewRat(-1, 2), 0) != "-1" {
		t.Fatal("FormatRat")
	}
}

func trimRate(s string) string {
	if s == "7.0001" || s == "99.9999" || s == "10.25" || s == "8.5" {
		return s
	}
	return "0"
}
