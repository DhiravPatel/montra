package hisaabcalc

import (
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

const monToSat = 0b0111111 // Monday … Saturday

func helper(basis string) Item {
	return Item{Kind: KindHelper, Basis: basis, WorkDays: monToSat, Start: d("2026-01-01"),
		Rates: []Rate{{From: d("2026-01-01"), Amount: 600000}}} // ₹6,000 a month
}

func line(t *testing.T, m Month, code string) Line {
	t.Helper()
	for _, l := range m.Lines {
		if l.Code == code {
			return l
		}
	}
	t.Fatalf("no %s line in %+v", code, m.Lines)
	return Line{}
}

func sum(m Month) int64 {
	var s int64
	for _, l := range m.Lines {
		if l.Subtract {
			s -= l.Amount
		} else {
			s += l.Amount
		}
	}
	return s
}

func TestFullMonthPaysTheWholeSalary(t *testing.T) {
	// December 2026 has 31 days, 4 Sundays: 27 working days Monday to Saturday.
	m := Compute(helper(BasisMonthly), d("2026-12-01"), nil, d("2027-01-10"))
	if m.WorkingDays != 27 || m.Scheduled != 27 {
		t.Fatalf("working %d scheduled %d", m.WorkingDays, m.Scheduled)
	}
	if m.Earned != 600000 || len(m.Lines) != 1 || line(t, m, LineSalary).Units != 54 {
		t.Fatalf("earned %d lines %+v", m.Earned, m.Lines)
	}
	if m.Projected {
		t.Fatal("a past month is not projected")
	}
	if m.Days[5].Status != Off || m.Days[5].Date != d("2026-12-06") { // a Sunday
		t.Fatalf("day 6: %+v", m.Days[5])
	}
}

func TestAbsencesAreNotDeductedUnlessAsked(t *testing.T) {
	marks := map[time.Time]Mark{d("2026-12-02"): {Status: Absent}, d("2026-12-03"): {Status: HalfDay}}
	m := Compute(helper(BasisMonthly), d("2026-12-01"), marks, d("2027-01-10"))
	if m.Earned != 600000 || m.AbsentDays != 1 || m.HalfDays != 1 || m.UnpaidHalves != 0 {
		t.Fatalf("%+v", m)
	}
}

func TestAbsencesBeyondPaidLeavesAreDeductedInDateOrder(t *testing.T) {
	it := helper(BasisMonthly)
	it.DeductAbsences, it.PaidLeaves = true, 1
	marks := map[time.Time]Mark{
		d("2026-12-02"): {Status: Absent},    // uses the paid leave
		d("2026-12-03"): {Status: HalfDay},   // half a day unpaid
		d("2026-12-04"): {Status: Absent},    // a day unpaid
		d("2026-12-05"): {Status: PaidLeave}, // a leave you granted: never deducted
	}
	m := Compute(it, d("2026-12-01"), marks, d("2027-01-10"))
	if m.UnpaidHalves != 3 || m.PaidLeaveDays != 1 {
		t.Fatalf("unpaid %d paid leave %d", m.UnpaidHalves, m.PaidLeaveDays)
	}
	ded := line(t, m, LineAbsence)
	// 6000 × 1.5 / 27 = 333.333… → ₹333.33
	if !ded.Subtract || ded.Amount != 33333 || ded.Units != 3 {
		t.Fatalf("deduction %+v", ded)
	}
	if m.Earned != 600000-33333 || m.Earned != sum(m) {
		t.Fatalf("earned %d", m.Earned)
	}
}

func TestPartMonthAndRaiseAreProrated(t *testing.T) {
	it := helper(BasisMonthly)
	it.Start = d("2026-12-14") // a Monday
	it.Rates = append(it.Rates, Rate{From: d("2026-12-21"), Amount: 810000})
	m := Compute(it, d("2026-12-01"), nil, d("2027-01-10"))
	// 14–19 Dec: 6 days at 6000; 21–31 Dec: 10 days (25th is a Friday, Sundays 20 and 27 off) at 8100.
	if m.Scheduled != 16 || len(m.Lines) != 2 {
		t.Fatalf("scheduled %d lines %+v", m.Scheduled, m.Lines)
	}
	if l := m.Lines[0]; l.Rate != 600000 || l.Units != 12 || l.Amount != 133333 {
		t.Fatalf("first %+v", l)
	}
	if l := m.Lines[1]; l.Rate != 810000 || l.Units != 20 || l.Amount != 300000 {
		t.Fatalf("second %+v", l)
	}
	if m.Days[0].Status != None || m.Days[0].InRange {
		t.Fatalf("before start: %+v", m.Days[0])
	}
}

func TestExtraDayOnAnOffDayIsPaid(t *testing.T) {
	marks := map[time.Time]Mark{d("2026-12-06"): {Status: Present}} // Sunday
	m := Compute(helper(BasisMonthly), d("2026-12-01"), marks, d("2027-01-10"))
	if l := line(t, m, LineExtraDays); l.Units != 2 || l.Amount != 22222 {
		t.Fatalf("extra %+v", l)
	}
	if m.Earned != 622222 {
		t.Fatalf("earned %d", m.Earned)
	}
}

func TestPerDayHelperIsPaidForDaysWorked(t *testing.T) {
	it := helper(BasisPerDay)
	it.Rates = []Rate{{From: d("2026-01-01"), Amount: 30000}} // ₹300 a day
	it.WorkDays = 0b0000101                                   // Monday and Wednesday
	marks := map[time.Time]Mark{d("2026-12-02"): {Status: HalfDay}, d("2026-12-07"): {Status: Absent}, d("2026-12-05"): {Status: Present}}
	m := Compute(it, d("2026-12-01"), marks, d("2027-01-10"))
	// Mondays 7,14,21,28 and Wednesdays 2,9,16,23,30 = 9 days; minus 1 absent, the 2nd is half, plus Saturday the 5th.
	if m.WorkedHalves != 2*7+1+2 {
		t.Fatalf("worked %d", m.WorkedHalves)
	}
	if l := line(t, m, LineDayPay); l.Amount != 30000*17/2 {
		t.Fatalf("pay %+v", l)
	}
}

func TestSupplyQuantityTimesRateWithSkipsAndChanges(t *testing.T) {
	it := Item{Kind: KindSupply, Basis: BasisPerUnit, WorkDays: 0b1111111, DefaultQty: 100, Start: d("2026-01-01"),
		Rates: []Rate{{From: d("2026-01-01"), Amount: 6000}, {From: d("2026-12-16"), Amount: 6400}}} // ₹60 then ₹64 a litre
	marks := map[time.Time]Mark{
		d("2026-12-03"): {Status: Skipped},
		d("2026-12-20"): {Status: Delivered, Qty: 250},
	}
	m := Compute(it, d("2026-12-01"), marks, d("2026-12-22"))
	// 1–15: 15 days, one skipped = 14 L at ₹60; 16–31: 16 days, one at 2.5 L = 17.5 L at ₹64.
	if m.Delivered != 30 || m.Skipped != 1 || m.TotalQty != 3150 {
		t.Fatalf("delivered %d skipped %d qty %d", m.Delivered, m.Skipped, m.TotalQty)
	}
	if l := m.Lines[0]; l.Units != 1400 || l.Amount != 84000 {
		t.Fatalf("first %+v", l)
	}
	if l := m.Lines[1]; l.Units != 1750 || l.Amount != 112000 {
		t.Fatalf("second %+v", l)
	}
	if m.Earned != 196000 || !m.Projected {
		t.Fatalf("earned %d projected %v", m.Earned, m.Projected)
	}
}

func TestStoppedItemCountsOnlyUntilItsEnd(t *testing.T) {
	it := helper(BasisMonthly)
	end := d("2026-12-12")
	it.End = &end
	m := Compute(it, d("2026-12-01"), nil, d("2027-01-10"))
	if m.Scheduled != 11 || m.Days[12].InRange {
		t.Fatalf("scheduled %d", m.Scheduled)
	}
	if l := line(t, m, LineSalary); l.Amount != 244444 { // 6000 × 11 / 27
		t.Fatalf("salary %+v", l)
	}
}

func TestMarkThatNoLongerFitsIsIgnored(t *testing.T) {
	marks := map[time.Time]Mark{d("2026-12-06"): {Status: Absent}} // a Sunday, once a working day
	m := Compute(helper(BasisMonthly), d("2026-12-01"), marks, d("2027-01-10"))
	if m.AbsentDays != 0 || m.Days[5].Status != Off || m.Days[5].Marked || m.Earned != 600000 {
		t.Fatalf("%+v", m.Days[5])
	}
}

func TestMarkAllowed(t *testing.T) {
	h, s := helper(BasisMonthly), Item{Kind: KindSupply}
	cases := []struct {
		it        *Item
		status    string
		scheduled bool
		ok        bool
	}{
		{&h, Absent, true, true}, {&h, Absent, false, false}, {&h, PaidLeave, false, false}, {&h, Present, false, true},
		{&h, HalfDay, false, true}, {&h, Delivered, true, false}, {&s, Skipped, false, true}, {&s, Present, true, false},
	}
	for _, c := range cases {
		if got := MarkAllowed(c.it, c.status, c.scheduled); got != c.ok {
			t.Errorf("%s %s scheduled=%v: %v", c.it.Kind, c.status, c.scheduled, got)
		}
	}
}

func TestQuantities(t *testing.T) {
	for in, want := range map[string]int64{"1": 100, "0.5": 50, "12.25": 1225, "1000": 100000, " 2.0 ": 200} {
		if got, err := ParseQty(in); err != nil || got != want {
			t.Errorf("%q: %d %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "0", "-1", "1.234", "1e2", "1001", ".5", "5.", "1,5"} {
		if _, err := ParseQty(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for v, want := range map[int64]string{100: "1", 150: "1.5", 1225: "12.25", 5: "0.05", 100000: "1000"} {
		if got := FormatQty(v); got != want {
			t.Errorf("%d: %q", v, got)
		}
	}
	if FormatHalves(43) != "21.5" || FormatHalves(44) != "22" {
		t.Fatal("halves")
	}
}

func TestWeekdayMask(t *testing.T) {
	m, err := MaskFromDays([]int{1, 2, 3, 4, 5, 6})
	if err != nil || m != monToSat {
		t.Fatalf("%b %v", m, err)
	}
	if got := DaysFromMask(m); len(got) != 6 || got[5] != 6 {
		t.Fatalf("%v", got)
	}
	if _, err := MaskFromDays(nil); err == nil {
		t.Fatal("empty accepted")
	}
	if _, err := MaskFromDays([]int{8}); err == nil {
		t.Fatal("8 accepted")
	}
	if !Scheduled(monToSat, d("2026-12-07")) || Scheduled(monToSat, d("2026-12-06")) {
		t.Fatal("scheduled")
	}
	if RateOn([]Rate{{From: d("2026-06-01"), Amount: 1}, {From: d("2026-12-01"), Amount: 2}}, d("2026-01-01")) != 1 {
		t.Fatal("rate before all")
	}
}
