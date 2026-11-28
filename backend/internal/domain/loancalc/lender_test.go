package loancalc

import (
	"math/rand"
	"testing"
)

func TestNoCostEMIAddsUpToThePrice(t *testing.T) {
	s, nc, err := BuildNoCost(3_000_000, 150_000, 6, d("2027-01-05"), 5, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Totals.Installments != 3_000_000 || len(s.Rows) != 6 || s.Rows[0].Installment != 500_000 {
		t.Fatalf("installments %d rows %d", s.Totals.Installments, len(s.Rows))
	}
	// The discount is exactly the interest, and the financed amount is the rest.
	if nc.Discount != s.Totals.Interest || nc.Financed+nc.Discount != nc.Price || nc.Financed >= nc.Price || s.Rows[0].Opening != nc.Financed {
		t.Fatalf("no-cost %+v, interest %d", nc, s.Totals.Interest)
	}
	checkInvariants(t, s, nc.Financed)
	// Every row but the last rounds interest normally; the last absorbs the remainder.
	for _, r := range s.Rows[:5] {
		if r.Interest != Interest(r.Opening, 150_000) {
			t.Fatalf("row %d interest %d", r.N, r.Interest)
		}
	}
	last := s.Last()
	if s.RoundingDifference != last.Interest-Interest(last.Opening, 150_000) || s.RoundingDifference < -6 || s.RoundingDifference > 6 {
		t.Fatalf("rounding difference %d", s.RoundingDifference)
	}
	// 0 %: nothing is discounted.
	z, nz, err := BuildNoCost(2_999_900, 0, 6, d("2027-01-05"), 5, nil)
	if err != nil || nz.Discount != 0 || z.Totals.Interest != 0 || z.Last().Installment != 499_985 {
		t.Fatalf("0 %%: %+v %v", nz, err)
	}
	rng := rand.New(rand.NewSource(3))
	for i := 0; i < 500; i++ {
		price := 1_000 + rng.Int63n(30_000_000)
		n := 1 + rng.Intn(24)
		ppm := rng.Int63n(300_000)
		s, nc, err := BuildNoCost(price, ppm, n, d("2027-01-05"), 5, nil)
		if err != nil {
			t.Fatalf("price %d n %d ppm %d: %v", price, n, ppm, err)
		}
		checkInvariants(t, s, nc.Financed)
		if s.Totals.Installments != price || s.Totals.Interest != nc.Discount {
			t.Fatalf("price %d: installments %d interest %d discount %d", price, s.Totals.Installments, s.Totals.Interest, nc.Discount)
		}
	}
	fc, _, err := BuildNoCost(3_000_000, 150_000, 6, d("2027-01-05"), 5, &Event{Kind: KindForeclosure, After: 2, Amount: 10_000})
	if err != nil || !fc.Foreclosed || len(fc.Rows) != 3 || fc.Last().Charge != 10_000 {
		t.Fatalf("foreclosed no-cost: %v", err)
	}
	if _, _, err := BuildNoCost(3_000_000, 150_000, 61, d("2027-01-05"), 5, nil); code(err) != CodeInvalid {
		t.Fatalf("too long: %v", err)
	}
}

func lenderFrom(s *Schedule) []LenderRow {
	out := make([]LenderRow, len(s.Rows))
	for i, r := range s.Rows {
		out[i] = LenderRow{N: r.N, Due: r.Due, Installment: r.Installment, Interest: r.Interest, Principal: r.Principal}
	}
	return out
}

func TestLenderScheduleAndDifference(t *testing.T) {
	tm := Terms{Principal: 10_000_000, RatePPM: 105_000, Tenure: 12, FirstDue: d("2027-01-05"), EMIDay: 5}
	f, _ := Build(tm, nil)
	rows := lenderFrom(f)
	same, err := BuildLender(rows, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkInvariants(t, same, tm.Principal)
	diffs, total := Compare(same, f)
	for _, x := range diffs {
		if x.Installment != 0 || x.Interest != 0 || x.Principal != 0 || x.Closing != 0 || x.Missing {
			t.Fatalf("identical tables differ: %+v", x)
		}
	}
	if total != 0 {
		t.Fatalf("total difference %d", total)
	}
	// A lender that rounds the EMI to the rupee: Montra shows the difference.
	alt := make([]LenderRow, len(rows))
	copy(alt, rows)
	alt[0].Interest += 3
	alt[0].Installment += 3
	alt[1].Interest -= 3
	alt[1].Installment -= 3
	lend, err := BuildLender(alt, nil)
	if err != nil {
		t.Fatal(err)
	}
	diffs, total = Compare(lend, f)
	if diffs[0].Interest != 3 || diffs[1].Interest != -3 || total != 0 || diffs[2].Interest != 0 {
		t.Fatalf("differences %+v total %d", diffs[:3], total)
	}
	// A table covering a different principal opens with what its rows repay
	// and still ends at zero (the caller shows the difference).
	bad := make([]LenderRow, len(rows))
	copy(bad, rows)
	bad[3].Principal += 100
	bad[3].Installment += 100
	other, err := BuildLender(bad, nil)
	if err != nil || other.Rows[0].Opening != tm.Principal+100 || other.Last().Closing != 0 {
		t.Fatalf("different principal: %v", err)
	}
	checkInvariants(t, other, tm.Principal+100)
	// Each row must add up; numbers run in order; dates increase.
	copy(bad, rows)
	bad[2].Installment++
	if _, err := BuildLender(bad, nil); code(err) != CodeLenderRow {
		t.Fatalf("row sum: %v", err)
	}
	copy(bad, rows)
	bad[4].Due = bad[3].Due
	if _, err := BuildLender(bad, nil); code(err) != CodeLenderRow {
		t.Fatalf("dates: %v", err)
	}
	copy(bad, rows)
	bad[5].N = 9
	if _, err := BuildLender(bad, nil); code(err) != CodeLenderRow {
		t.Fatalf("numbers: %v", err)
	}
	fc, err := BuildLender(rows, &Event{Kind: KindForeclosure, After: 6, Amount: 5_000})
	if err != nil || len(fc.Rows) != 7 || fc.Last().Principal != rows[6].Principal+rows[7].Principal+rows[8].Principal+rows[9].Principal+rows[10].Principal+rows[11].Principal {
		t.Fatalf("lender foreclosure: %v", err)
	}
	checkInvariants(t, fc, tm.Principal)
}

func TestParseLenderCSV(t *testing.T) {
	text := "EMI No,Due Date,EMI,Principal,Interest,Balance\n" +
		"1,05/01/2027,\"₹8,792.37\",\"8,000.00\",792.37,\"92,000.00\"\n" +
		"2,05-Feb-2027,8792.37,8100,692.37,83900\n" +
		"\n" +
		"3,2027-03-05,,8200.50,591.87,75699.50\n"
	rows, problems := ParseLenderCSV(text, "INR")
	if len(problems) != 0 || len(rows) != 3 {
		t.Fatalf("rows %+v problems %+v", rows, problems)
	}
	if rows[0].N != 1 || rows[0].Installment != 879_237 || rows[0].Principal != 800_000 || rows[0].Interest != 79_237 || rows[0].Due != d("2027-01-05") {
		t.Fatalf("row 1 %+v", rows[0])
	}
	if rows[1].Due != d("2027-02-05") || rows[2].Installment != 879_237 {
		t.Fatalf("rows %+v", rows)
	}
	// Without a header: number, date, installment, interest, principal; tabs work too.
	rows, problems = ParseLenderCSV("1\t2027-01-05\t1000\t100\t900\n2\t31/02/2027\t1000\t50\t950\n3\t2027-03-05\tabc\t1\t2\n", "INR")
	if len(rows) != 1 || len(problems) != 2 || problems[0].Problem != "date" || problems[0].Line != 2 || problems[1].Problem != "amount" {
		t.Fatalf("rows %+v problems %+v", rows, problems)
	}
	_, problems = ParseLenderCSV("1,2027-01-05,1000,100,800\n", "INR")
	if len(problems) != 1 || problems[0].Problem != "sum" {
		t.Fatalf("sum problem %+v", problems)
	}
}
