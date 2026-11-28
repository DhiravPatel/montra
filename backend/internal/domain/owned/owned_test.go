package owned

import (
	"errors"
	"reflect"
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

func dp(s string) *time.Time { t := d(s); return &t }
func ip(n int64) *int64      { return &n }

func TestStateMachine(t *testing.T) {
	ok := []struct{ from, action, end, to string }{
		{StatusOwned, ActionLend, "", StatusLent},
		{StatusLent, ActionReturned, "", StatusOwned},
		{StatusLent, ActionLoanLost, "", StatusLost},
		{StatusLent, ActionLoanGift, "", StatusGivenAway},
		{StatusOwned, ActionRepair, "", StatusInRepair},
		{StatusInRepair, ActionBack, "", StatusOwned},
		{StatusOwned, ActionEnd, StatusSold, StatusSold},
		{StatusInRepair, ActionEnd, StatusDiscarded, StatusDiscarded},
		{StatusOwned, ActionEnd, StatusStolen, StatusStolen},
	}
	for _, c := range ok {
		got, err := Next(c.from, c.action, c.end)
		if err != nil || got != c.to {
			t.Fatalf("%s --%s/%s--> %q %v, want %s", c.from, c.action, c.end, got, err, c.to)
		}
	}
	bad := []struct{ from, action, end string }{
		{StatusLent, ActionLend, ""}, {StatusLent, ActionEnd, StatusSold}, {StatusLent, ActionRepair, ""},
		{StatusInRepair, ActionLend, ""}, {StatusOwned, ActionEnd, StatusOwned}, {StatusOwned, ActionEnd, StatusLent},
		{StatusOwned, ActionReturned, ""}, {StatusOwned, ActionBack, ""},
	}
	for _, k := range EndKinds {
		for _, a := range []string{ActionLend, ActionReturned, ActionRepair, ActionBack, ActionLoanLost, ActionLoanGift} {
			bad = append(bad, struct{ from, action, end string }{k, a, ""})
		}
		bad = append(bad, struct{ from, action, end string }{k, ActionEnd, StatusSold})
	}
	for _, c := range bad {
		if _, err := Next(c.from, c.action, c.end); !errors.Is(err, ErrTransition) {
			t.Fatalf("%s --%s/%s--> allowed", c.from, c.action, c.end)
		}
	}
	if !Terminal(StatusLost) || Terminal(StatusLent) || Terminal(StatusInRepair) {
		t.Fatal("terminal statuses")
	}
}

func TestDates(t *testing.T) {
	if got := AddMonths(d("2026-01-31"), 1); !got.Equal(d("2026-02-28")) {
		t.Fatalf("31 Jan + 1 month = %s", got)
	}
	if got := AddMonths(d("2028-01-31"), 1); !got.Equal(d("2028-02-29")) {
		t.Fatalf("leap year = %s", got)
	}
	if got := AddMonths(d("2026-11-15"), 14); !got.Equal(d("2028-01-15")) {
		t.Fatalf("+14 months = %s", got)
	}
	if got := AddMonths(d("2026-03-15"), -3); !got.Equal(d("2025-12-15")) {
		t.Fatalf("-3 months = %s", got)
	}
	if got := WarrantyEndsOn(d("2026-01-15"), 12); !got.Equal(d("2027-01-14")) {
		t.Fatalf("warranty end = %s", got)
	}
	if got := ReturnClosesOn(d("2026-11-01"), 7); !got.Equal(d("2026-11-08")) {
		t.Fatalf("return closes = %s", got)
	}
	if MonthsBetween(d("2026-01-31"), d("2026-02-27")) != 0 || MonthsBetween(d("2026-01-31"), d("2026-02-28")) != 1 ||
		MonthsBetween(d("2026-01-15"), d("2027-01-15")) != 12 || MonthsBetween(d("2026-05-01"), d("2026-01-01")) != 0 {
		t.Fatal("months between")
	}
}

func TestBadges(t *testing.T) {
	base := CoverageInput{Status: StatusOwned, PurchasedOn: d("2026-11-01"), ReturnWindowDays: 7, WarrantyMonths: 12, WarrantyStart: d("2026-11-01")}
	cases := []struct {
		name  string
		in    CoverageInput
		today string
		want  []string
	}{
		{"new purchase", base, "2026-11-05", []string{BadgeReturnable, BadgeInWarranty}},
		{"last return day", base, "2026-11-08", []string{BadgeReturnable, BadgeInWarranty}},
		{"window closed", base, "2026-11-09", []string{BadgeInWarranty}},
		{"warranty last day", base, "2027-10-31", []string{BadgeInWarranty}},
		{"warranty over", base, "2027-11-01", []string{BadgeOutOfWarranty}},
		{"extended and insured", func() CoverageInput {
			c := base
			c.Extended = []Period{{Starts: dp("2027-11-01"), Ends: d("2029-10-31")}}
			c.Insurance = []Period{{Ends: d("2028-01-01")}}
			return c
		}(), "2027-12-01", []string{BadgeExtended, BadgeInsured}},
		{"extended not started yet", func() CoverageInput {
			c := base
			c.Extended = []Period{{Starts: dp("2027-11-01"), Ends: d("2029-10-31")}}
			return c
		}(), "2027-01-01", []string{BadgeInWarranty}},
		{"installation start", func() CoverageInput {
			c := base
			c.WarrantyStart = d("2026-12-01")
			return c
		}(), "2027-11-15", []string{BadgeInWarranty}},
		{"nothing recorded", CoverageInput{Status: StatusOwned, PurchasedOn: d("2026-01-01")}, "2026-06-01", []string{}},
		{"ended life", func() CoverageInput { c := base; c.Status = StatusSold; return c }(), "2026-11-05", []string{}},
		{"lent keeps badges", func() CoverageInput { c := base; c.Status = StatusLent; return c }(), "2026-11-05",
			[]string{BadgeReturnable, BadgeInWarranty}},
	}
	for _, c := range cases {
		if got := Badges(c.in, d(c.today)); !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func kinds(rs []Reminder) []string {
	out := []string{}
	for _, r := range rs {
		k := r.Kind
		if r.Superseded {
			k += "(superseded)"
		}
		out = append(out, k)
	}
	return out
}

func TestReminderThresholds(t *testing.T) {
	in := ReminderInput{Status: StatusOwned, ItemRef: "item", ReturnClosesOn: dp("2026-11-08"),
		Warranties: []WarrantyEnd{{Ref: "item", Ends: d("2027-10-31")}}, Covers: []CoverEnd{{Ref: "ins", Ends: d("2027-06-30")}}}
	cases := map[string][]string{
		"2026-11-05": {},
		"2026-11-06": {RemindReturn},
		"2026-11-08": {RemindReturn},
		"2026-11-09": {},
		"2027-09-30": {},
		"2027-10-01": {RemindWarr30},
		"2027-10-23": {RemindWarr30},
		"2027-10-24": {RemindWarr30 + "(superseded)", RemindWarr7},
		"2027-10-31": {RemindWarr30 + "(superseded)", RemindWarr7},
		"2027-11-01": {},
		"2027-05-31": {RemindCover},
		"2027-05-30": {},
	}
	for day, want := range cases {
		if got := kinds(DueReminders(in, d(day))); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %v, want %v", day, got, want)
		}
	}
	// Each threshold has a stable key, so it is sent once.
	a, b := DueReminders(in, d("2026-11-06")), DueReminders(in, d("2026-11-07"))
	if a[0].Key != b[0].Key || a[0].Key != "2026-11-08" {
		t.Fatalf("return key %v %v", a, b)
	}
	// Reminders stop when the item ends its life.
	for _, k := range EndKinds {
		x := in
		x.Status = k
		if got := DueReminders(x, d("2026-11-07")); len(got) != 0 {
			t.Fatalf("%s still reminds: %v", k, got)
		}
	}
	// A due service stays due until logged; the key is the cycle.
	s := ReminderInput{Status: StatusInRepair, Schedules: []ScheduleDue{{Ref: "s", Cycle: "c:2026-01-01", Due: true}}}
	if got := DueReminders(s, d("2030-01-01")); len(got) != 1 || got[0].Kind != RemindService || got[0].Key != "c:2026-01-01" {
		t.Fatalf("service due = %v", got)
	}
	if until, ok := CheckItNow(StatusOwned, []time.Time{d("2027-10-31"), d("2027-11-20")}, d("2027-10-15")); !ok || !until.Equal(d("2027-10-31")) {
		t.Fatalf("check it now = %v %v", until, ok)
	}
	if _, ok := CheckItNow(StatusOwned, []time.Time{d("2027-10-31")}, d("2027-09-15")); ok {
		t.Fatal("check it now too early")
	}
	if _, ok := CheckItNow(StatusSold, []time.Time{d("2027-10-31")}, d("2027-10-15")); ok {
		t.Fatal("check it now after the end of life")
	}
}

func TestSchedules(t *testing.T) {
	// By time: every 6 months.
	ac := Schedule{EveryMonths: 6, AnchorOn: d("2026-01-10")}
	on, r, err := NextDue(ac)
	if err != nil || !on.Equal(d("2026-07-10")) || r != nil {
		t.Fatalf("time next = %v %v %v", on, r, err)
	}
	if due, _ := Due(ac, d("2026-07-09"), nil); due {
		t.Fatal("due a day early")
	}
	if due, by := Due(ac, d("2026-07-10"), nil); !due || by != "time" {
		t.Fatal("not due on the date")
	}
	ac = Advance(ac, d("2026-07-20"), nil)
	if on, _, _ := NextDue(ac); !on.Equal(d("2027-01-20")) {
		t.Fatalf("moved forward to %v", on)
	}
	if Advance(ac, d("2026-01-01"), nil).AnchorOn != ac.AnchorOn {
		t.Fatal("an older service moved the schedule back")
	}
	// By usage: every 10,000 km from 12,000.
	car := Schedule{EveryUsage: 10000, AnchorOn: d("2026-01-01"), AnchorReading: ip(12000)}
	if on, r, _ := NextDue(car); on != nil || *r != 22000 {
		t.Fatalf("usage next = %v %v", on, r)
	}
	if due, _ := Due(car, d("2030-01-01"), ip(21999)); due {
		t.Fatal("due below the reading")
	}
	if due, by := Due(car, d("2026-02-01"), ip(22000)); !due || by != "usage" {
		t.Fatal("not due at the reading")
	}
	// Usage without any reading yet is never due by usage.
	if due, _ := Due(Schedule{EveryUsage: 10, AnchorOn: d("2026-01-01")}, d("2030-01-01"), ip(100)); due {
		t.Fatal("due without a base reading")
	}
	// Whichever comes first: 10,000 km or 12 months.
	both := Schedule{EveryMonths: 12, EveryUsage: 10000, AnchorOn: d("2026-01-01"), AnchorReading: ip(0)}
	if due, by := Due(both, d("2026-06-01"), ip(10500)); !due || by != "usage" {
		t.Fatal("usage first")
	}
	if due, by := Due(both, d("2027-01-01"), ip(4000)); !due || by != "time" {
		t.Fatal("time first")
	}
	if due, _ := Due(both, d("2026-12-31"), ip(9999)); due {
		t.Fatal("neither yet")
	}
	both = Advance(both, d("2026-06-01"), ip(10500))
	if on, r, _ := NextDue(both); !on.Equal(d("2027-06-01")) || *r != 20500 {
		t.Fatalf("both moved to %v %v", on, *r)
	}
	if CycleKey(both) != "c:2026-06-01:10500" {
		t.Fatalf("cycle key %s", CycleKey(both))
	}
	if _, _, err := NextDue(Schedule{AnchorOn: d("2026-01-01")}); !errors.Is(err, ErrSchedule) {
		t.Fatal("schedule without a rule")
	}
}

func TestCostOfOwnership(t *testing.T) {
	parts := []Part{
		{Kind: PartPurchase, Currency: "INR", Amount: 6000000},
		{Kind: PartExtended, Currency: "INR", Amount: 499900},
		{Kind: PartInsurance, Currency: "USD", Amount: 2500},
		{Kind: PartService, Currency: "INR", Amount: 150000},
		{Kind: PartAccessory, Currency: "INR", Amount: 99900},
		{Kind: PartService, Currency: "EUR", Amount: 1999},
		{Kind: PartSale, Currency: "INR", Amount: -2500000},
	}
	got := CostOfOwnership("INR", parts)
	if len(got) != 3 || got[0].Currency != "INR" || got[1].Currency != "EUR" || got[2].Currency != "USD" {
		t.Fatalf("currencies = %v", got)
	}
	for _, ct := range got {
		var sum int64
		for _, p := range ct.Parts {
			if p.Currency != ct.Currency {
				t.Fatalf("a %s part in the %s total", p.Currency, ct.Currency)
			}
			sum += p.Amount
		}
		if sum != ct.Total {
			t.Fatalf("%s total %d is not the sum of its parts %d", ct.Currency, ct.Total, sum)
		}
	}
	if got[0].Total != 6000000+499900+150000+99900-2500000 || len(got[0].Parts) != 5 {
		t.Fatalf("INR = %+v", got[0])
	}
	if len(CostOfOwnership("INR", nil)) != 0 {
		t.Fatal("empty")
	}
}

func TestCostPerUse(t *testing.T) {
	if EstimatedUses(d("2026-01-01"), d("2026-01-07"), 5, PeriodWeek) != 5 {
		t.Fatal("5 a week, one week")
	}
	if EstimatedUses(d("2026-01-01"), d("2026-12-31"), 2, PeriodMonth) != 24 {
		t.Fatal("2 a month, one year")
	}
	if EstimatedUses(d("2026-01-01"), d("2026-01-10"), 1, PeriodDay) != 10 {
		t.Fatal("daily")
	}
	if EstimatedUses(d("2026-01-10"), d("2026-01-01"), 1, PeriodDay) != 0 {
		t.Fatal("before purchase")
	}
	if DivRound(10, 4) != 3 || DivRound(9, 4) != 2 || DivRound(-10, 4) != -3 || DivRound(5, 0) != 0 {
		t.Fatal("rounding")
	}
	// Check-ins: a falling curve.
	ev := []UseEvent{{On: d("2026-01-05")}, {On: d("2026-02-03")}, {On: d("2026-02-10")}, {On: d("2026-03-01")}, {On: d("2026-03-02")},
		{On: d("2026-03-03")}, {On: d("2026-03-04")}, {On: d("2026-03-05")}}
	u := UseSpec{Method: UsesCheckIns, Purchased: d("2026-01-01"), Events: ev}
	if UsesAsOf(u, d("2026-02-28")) != 3 {
		t.Fatal("check-ins as of")
	}
	curve := Curve([]Dated{{On: d("2026-01-01"), Amount: 240000}, {On: d("2026-02-15"), Amount: 10000}}, u, d("2026-03-20"))
	want := []CurvePoint{{"2026-01", 240000, 1, 240000}, {"2026-02", 250000, 3, 83333}, {"2026-03", 250000, 8, 31250}}
	if !reflect.DeepEqual(curve, want) {
		t.Fatalf("curve = %+v", curve)
	}
	for i := 1; i < len(curve); i++ {
		if curve[i].CostPerUse > curve[i-1].CostPerUse {
			t.Fatal("the curve rose without new costs")
		}
	}
	// Readings: cost per km from the first reading.
	r := UseSpec{Method: UsesReadings, Purchased: d("2026-01-01"), Events: []UseEvent{{On: d("2026-01-01"), Reading: ip(100)},
		{On: d("2026-02-01"), Reading: ip(1100)}, {On: d("2026-01-15"), Reading: ip(600)}}}
	if UsesAsOf(r, d("2026-01-31")) != 500 || UsesAsOf(r, d("2026-02-01")) != 1000 || UsesAsOf(r, d("2025-12-01")) != 0 {
		t.Fatal("distance")
	}
	// Estimated.
	e := UseSpec{Method: UsesEstimated, Purchased: d("2026-01-01"), EstimateCount: 5, EstimatePer: PeriodWeek}
	if pts := Curve([]Dated{{On: d("2026-01-01"), Amount: 700}}, e, d("2026-01-14")); len(pts) != 1 || pts[0].Uses != 10 || pts[0].CostPerUse != 70 {
		t.Fatalf("estimated curve = %+v", pts)
	}
	// No uses: no points.
	if pts := Curve([]Dated{{On: d("2026-01-01"), Amount: 700}}, UseSpec{Method: UsesCheckIns, Purchased: d("2026-01-01")}, d("2026-05-01")); len(pts) != 0 {
		t.Fatal("points without uses")
	}
	// Bounded length.
	long := UseSpec{Method: UsesEstimated, Purchased: d("2000-01-01"), EstimateCount: 1, EstimatePer: PeriodDay}
	if pts := Curve(nil, long, d("2026-01-01")); len(pts) != MaxCurvePoints || pts[len(pts)-1].Month != "2026-01" {
		t.Fatalf("long curve %d", len(pts))
	}
}

func TestDepreciation(t *testing.T) {
	if StraightLine(1200000, d("2026-01-01"), d("2026-01-31"), 1) != 1200000 {
		t.Fatal("no whole month yet")
	}
	if StraightLine(1200000, d("2026-01-01"), d("2026-07-01"), 1) != 600000 {
		t.Fatal("half way")
	}
	if StraightLine(1200000, d("2026-01-01"), d("2030-01-01"), 1) != 0 {
		t.Fatal("fully depreciated")
	}
	if StraightLine(1000, d("2026-01-01"), d("2026-02-01"), 3) != 972 { // 1000*35/36 rounded down
		t.Fatal("rounded down")
	}
	if StraightLine(1000, d("2026-01-01"), d("2027-01-01"), 0) != 1000 {
		t.Fatal("off")
	}
}

func TestPriceShares(t *testing.T) {
	if err := CheckShare(10000, []int64{6000, 3000}, 1000); err != nil {
		t.Fatal("exactly the amount")
	}
	if err := CheckShare(10000, []int64{6000, 3000}, 1001); !errors.Is(err, ErrShareExceeded) {
		t.Fatal("above the amount")
	}
	if err := CheckShare(10000, nil, -1); !errors.Is(err, ErrShareExceeded) {
		t.Fatal("negative share")
	}
	if Remaining(10000, []int64{6000, 3000}) != 1000 || Remaining(100, []int64{300}) != 0 {
		t.Fatal("remaining")
	}
}
