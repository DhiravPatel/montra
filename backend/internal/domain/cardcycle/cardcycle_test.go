package cardcycle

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

func ds(t time.Time) string { return t.Format("2006-01-02") }

func TestCardCycleBoundaries(t *testing.T) {
	cases := []struct {
		day        int
		on         string
		start, end string
	}{
		{15, "2026-03-15", "2026-02-16", "2026-03-15"}, // the statement date closes its own cycle
		{15, "2026-03-16", "2026-03-16", "2026-04-15"}, // the next day opens the next one
		{15, "2026-02-16", "2026-02-16", "2026-03-15"},
		{31, "2026-02-28", "2026-02-01", "2026-02-28"}, // day 31 clamps to 28 February
		{31, "2026-03-01", "2026-03-01", "2026-03-31"},
		{31, "2026-04-30", "2026-04-01", "2026-04-30"}, // 30 April
		{31, "2026-05-01", "2026-05-01", "2026-05-31"},
		{30, "2026-03-01", "2026-03-01", "2026-03-30"}, // after 28 Feb (30 clamped) the cycle starts 1 March
		{29, "2028-02-29", "2028-01-30", "2028-02-29"}, // leap year
		{29, "2027-03-01", "2027-03-01", "2027-03-29"}, // 2027: 29 clamps to 28 Feb
		{1, "2026-01-01", "2025-12-02", "2026-01-01"},  // across the year end
		{1, "2026-01-02", "2026-01-02", "2026-02-01"},
		{28, "2026-12-29", "2026-12-29", "2027-01-28"},
	}
	for _, c := range cases {
		got := CycleFor(d(c.on), c.day)
		if ds(got.Start) != c.start || ds(got.End) != c.end {
			t.Errorf("day %d on %s: got %s..%s, want %s..%s", c.day, c.on, ds(got.Start), ds(got.End), c.start, c.end)
		}
		if !got.Contains(d(c.on)) {
			t.Errorf("day %d: cycle does not contain %s", c.day, c.on)
		}
	}
	// Consecutive cycles tile the calendar with no gap or overlap.
	for _, day := range []int{1, 15, 28, 29, 30, 31} {
		c := CycleFor(d("2025-12-20"), day)
		for i := 0; i < 30; i++ {
			n := Next(c, day)
			if !n.Start.Equal(c.End.AddDate(0, 0, 1)) {
				t.Fatalf("day %d: gap between %s and %s", day, ds(c.End), ds(n.Start))
			}
			if p := Previous(n, day); !p.Start.Equal(c.Start) || !p.End.Equal(c.End) {
				t.Fatalf("day %d: Previous(Next) mismatch at %s", day, ds(c.End))
			}
			c = n
		}
	}
}

func TestCardCycleTimeZones(t *testing.T) {
	// 20:00 UTC on 15 March is already 16 March in India: the next cycle.
	now := time.Date(2026, 3, 15, 20, 0, 0, 0, time.UTC)
	ist, _ := time.LoadLocation("Asia/Kolkata")
	ny, _ := time.LoadLocation("America/New_York")
	if got := CycleFor(Today(now, ist), 15); ds(got.End) != "2026-04-15" {
		t.Fatalf("India: %s", ds(got.End))
	}
	if got := CycleFor(Today(now, ny), 15); ds(got.End) != "2026-03-15" {
		t.Fatalf("New York: %s", ds(got.End))
	}
	if got := CycleFor(Today(now, nil), 15); ds(got.End) != "2026-03-15" {
		t.Fatalf("UTC: %s", ds(got.End))
	}
	closed, open := LastClosed(Today(now, ist), 15)
	if ds(closed.End) != "2026-03-15" || ds(open.Start) != "2026-03-16" {
		t.Fatalf("last closed %s open %s", ds(closed.End), ds(open.Start))
	}
}

func TestCardDueDate(t *testing.T) {
	cases := []struct {
		stmt string
		due  int
		want string
	}{
		{"2026-03-15", 5, "2026-04-05"},  // due day before the statement day: next month
		{"2026-03-15", 15, "2026-04-15"}, // same day: next month
		{"2026-03-15", 25, "2026-03-25"}, // after: same month
		{"2026-01-31", 31, "2026-02-28"}, // clamped in the next month
		{"2026-02-28", 30, "2026-03-30"}, // 30 Feb does not exist (clamped to the statement date itself): next month
		{"2026-12-20", 10, "2027-01-10"},
	}
	for _, c := range cases {
		if got := DueDate(d(c.stmt), c.due); ds(got) != c.want {
			t.Errorf("DueDate(%s,%d)=%s want %s", c.stmt, c.due, ds(got), c.want)
		}
	}
}

func TestCardInterestFreeDays(t *testing.T) {
	// Statement day 15, due day 5: a purchase on 16 March is billed on 15
	// April and due 5 May (50 days); one on 15 March is due 5 April (21).
	due, n := InterestFree(d("2026-03-16"), 15, 5)
	if ds(due) != "2026-05-05" || n != 50 {
		t.Fatalf("16 Mar: %s %d", ds(due), n)
	}
	due, n = InterestFree(d("2026-03-15"), 15, 5)
	if ds(due) != "2026-04-05" || n != 21 {
		t.Fatalf("15 Mar: %s %d", ds(due), n)
	}
	due, n = InterestFree(d("2026-02-28"), 31, 20)
	if ds(due) != "2026-03-20" || n != 20 {
		t.Fatalf("28 Feb: %s %d", ds(due), n)
	}
}

func TestCardCycleTotalsExcludePayments(t *testing.T) {
	items := []Item{
		{"expense", "outflow", 120000},
		{"group_expense", "outflow", 30000},
		{"refund", "inflow", 20000},
		{"income", "inflow", 500}, // cashback
		{"transfer", "inflow", 999999},
		{"transfer", "outflow", 10000}, // cash advance / money moved out
		{"adjustment", "outflow", 77777},
		{"opening_balance", "outflow", 55555},
	}
	tot := Sum(items)
	if tot.Spends != 160000 || tot.Credits != 20500 || tot.Payments != 999999 || tot.Total != 139500 || tot.Counted != 5 {
		t.Fatalf("totals %+v", tot)
	}
	var signed int64
	for _, it := range items {
		signed += Signed(Classify(it.Type, it.Direction), it.Amount)
	}
	if signed != tot.Total {
		t.Fatalf("sum of signed %d != total %d", signed, tot.Total)
	}
	if Classify("transfer", "inflow") != KindPayment || Signed(KindPayment, 5) != 0 {
		t.Fatal("a payment must never count")
	}
}

func TestCardStatusBoundaries(t *testing.T) {
	due := d("2026-04-05")
	on, after := due, due.AddDate(0, 0, 1)
	before := due.AddDate(0, 0, -10)
	cases := []struct {
		paid  int64
		today time.Time
		want  string
	}{
		{100000, before, StatusPaidInFull},  // exactly the statement amount
		{100001, after, StatusPaidInFull},   // more, even after the due date
		{100000, after, StatusPaidInFull},   // paid in full before the due date stays paid after it
		{99999, before, StatusMinimumPaid},  // one short of the amount
		{5000, on, StatusMinimumPaid},       // exactly the minimum on the due date
		{5000, after, StatusMinimumPaid},    // minimum met: never overdue
		{4999, before, StatusPartiallyPaid}, // one short of the minimum
		{4999, on, StatusPartiallyPaid},     // the due date itself is not past it
		{4999, after, StatusOverdue},        // the day after the due date
		{1, before, StatusPartiallyPaid},
		{0, before, StatusUnpaid},
		{0, on, StatusUnpaid},
		{0, after, StatusOverdue},
	}
	for _, c := range cases {
		got := Status(StatusInput{StatementAmount: 100000, MinimumDue: 5000, DueDate: due, Paid: c.paid, Today: c.today})
		if got != c.want {
			t.Errorf("paid %d on %s: %s want %s", c.paid, ds(c.today), got, c.want)
		}
	}
	// Paid late: below the minimum by the due date, then late payments
	// (after the due date) reach the minimum: no longer overdue.
	late := []struct {
		paid, late int64
		today      time.Time
		want       string
	}{
		{0, 4999, after, StatusOverdue},          // one short of the minimum, late
		{0, 5000, after, StatusPaidLate},         // exactly the minimum, late
		{4999, 1, after, StatusPaidLate},         // on time plus late reach the minimum
		{0, 100000, after, StatusPaidLate},       // the full amount, late
		{4999, 0, after, StatusOverdue},          // nothing late
		{0, 5000, on, StatusUnpaid},              // not past the due date: late money is not counted
		{5000, 100000, after, StatusMinimumPaid}, // minimum met on time stays minimum paid
	}
	for _, c := range late {
		got := Status(StatusInput{StatementAmount: 100000, MinimumDue: 5000, DueDate: due, Paid: c.paid, PaidLate: c.late, Today: c.today})
		if got != c.want {
			t.Errorf("paid %d + late %d on %s: %s want %s", c.paid, c.late, ds(c.today), got, c.want)
		}
	}
	// A zero statement is paid in full; a zero minimum is met by nothing.
	if s := Status(StatusInput{StatementAmount: 0, MinimumDue: 0, DueDate: due, Today: after}); s != StatusPaidInFull {
		t.Fatal(s)
	}
	if s := Status(StatusInput{StatementAmount: 500, MinimumDue: 0, DueDate: due, Today: after}); s != StatusMinimumPaid {
		t.Fatal(s)
	}
}

func TestCardUtilization(t *testing.T) {
	cases := []struct {
		out, limit int64
		bp         int64
		above, ok  bool
	}{
		{30000, 100000, 3000, false, true}, // exactly 30 %: no note
		{30001, 100000, 3000, true, true},  // just above: note, though it rounds to 30.00 %
		{0, 100000, 0, false, true},
		{-500, 100000, 0, false, true}, // a credit balance
		{100, 0, 0, false, false},      // no limit
		{150000, 100000, 15000, true, true},
		{1, 3, 3333, true, true},
		{2, 3, 6667, true, true}, // half up
	}
	for _, c := range cases {
		bp, above, ok := Utilization(c.out, c.limit)
		if bp != c.bp || above != c.above || ok != c.ok {
			t.Errorf("%d/%d: %d %v %v", c.out, c.limit, bp, above, ok)
		}
	}
	for bp, want := range map[int64]string{3450: "34.5", 3000: "30", 7: "0.07", 15000: "150", 0: "0"} {
		if got := PercentText(bp); got != want {
			t.Errorf("PercentText(%d)=%s want %s", bp, got, want)
		}
	}
}

func TestCardParseDecimal(t *testing.T) {
	good := map[string]int64{"42": 420000, "42.5": 425000, "0": 0, "3.1234": 31234, " 18 ": 180000}
	for s, want := range good {
		if v, ok := ParseDecimal(s, 4); !ok || v != want {
			t.Errorf("%q: %d %v", s, v, ok)
		}
	}
	for _, s := range []string{"", "-1", "1.23456", "1e3", "1.2.3", ".5", "abc"} {
		if _, ok := ParseDecimal(s, 4); ok {
			t.Errorf("%q accepted", s)
		}
	}
	if FormatDecimal(425000, 4) != "42.5" || FormatDecimal(500, 2) != "5" || FormatDecimal(250, 2) != "2.5" {
		t.Fatal("FormatDecimal")
	}
	if !IsStatementDate(d("2026-04-30"), 31) || IsStatementDate(d("2026-04-29"), 31) {
		t.Fatal("IsStatementDate")
	}
}
