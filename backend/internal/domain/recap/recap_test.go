package recap

import (
	"testing"
	"time"
)

func d(s string) time.Time {
	t, err := ParseDate(s)
	if err != nil {
		panic(err)
	}
	return t
}

func days(ss ...string) []time.Time {
	out := make([]time.Time, 0, len(ss))
	for _, s := range ss {
		out = append(out, d(s))
	}
	return out
}

func TestParseKeysAndBounds(t *testing.T) {
	cases := []struct {
		key, kind, from, to, label, opens string
	}{
		{"2026", KindYear, "2026-01-01", "2026-12-31", "2026", "2026-12-01"},
		{"FY2026", KindFY, "2026-04-01", "2027-03-31", "FY 2026-27", "2027-03-01"},
		{"FY2099", KindFY, "2099-04-01", "2100-03-31", "FY 2099-00", "2100-03-01"},
		{"2026-02", KindMonth, "2026-02-01", "2026-02-28", "February 2026", "2026-03-01"},
		{"2028-02", KindMonth, "2028-02-01", "2028-02-29", "February 2028", "2028-03-01"}, // leap year
		{"2026-12", KindMonth, "2026-12-01", "2026-12-31", "December 2026", "2027-01-01"},
	}
	for _, c := range cases {
		p, err := Parse(c.key)
		if err != nil {
			t.Fatalf("%s: %v", c.key, err)
		}
		from, to := p.Bounds()
		if p.Kind != c.kind || DateString(from) != c.from || DateString(to) != c.to || p.Label() != c.label || p.Key() != c.key ||
			DateString(p.AvailableFrom()) != c.opens {
			t.Fatalf("%s: %+v %s..%s %q opens %s", c.key, p, DateString(from), DateString(to), p.Label(), DateString(p.AvailableFrom()))
		}
	}
	for _, bad := range []string{"", "26", "1999", "2101", "FY2026-01", "2026-13", "2026-00", "fy2026", "2026-1", " 2026"} {
		if _, err := Parse(bad); err == nil {
			t.Fatalf("%q parsed", bad)
		}
	}
}

func TestAvailability(t *testing.T) {
	y := Year(2026)
	if y.Available(d("2026-11-30")) || !y.Available(d("2026-12-01")) || y.Complete(d("2026-12-31")) || !y.Complete(d("2027-01-01")) {
		t.Fatal("calendar year opens on 1 December and completes after 31 December")
	}
	fy := FY(2026)
	if fy.Available(d("2027-02-28")) || !fy.Available(d("2027-03-01")) {
		t.Fatal("a financial year opens on 1 March, its last month")
	}
	m := Month(2026, time.October)
	if m.Available(d("2026-10-31")) || !m.Available(d("2026-11-01")) {
		t.Fatal("a month opens on the 1st of the next month")
	}
	// Month boundary across the year end.
	if !Month(2026, time.December).Available(d("2027-01-01")) || Month(2026, time.December).Available(d("2026-12-31")) {
		t.Fatal("December opens on 1 January")
	}
}

func TestPeriodsAndFeatured(t *testing.T) {
	first := d("2025-02-15")
	years, fys, months := Periods(d("2026-12-01"), &first)
	if len(years) != 2 || years[0].Key() != "2026" || years[1].Key() != "2025" {
		t.Fatalf("years %v", years)
	}
	// FY2024 (Apr 2024–Mar 2025) holds the first transaction; FY2025 opens 1 March 2026; FY2026 is not open yet.
	if len(fys) != 2 || fys[0].Key() != "FY2025" || fys[1].Key() != "FY2024" {
		t.Fatalf("fys %v", fys)
	}
	if len(months) != 22 || months[0].Key() != "2026-11" || months[len(months)-1].Key() != "2025-02" {
		t.Fatalf("months %d %v", len(months), months)
	}
	if y, f, m := Periods(d("2026-12-01"), nil); len(y)+len(f)+len(m) != 0 {
		t.Fatal("no periods without data")
	}
	for today, want := range map[string]string{"2026-12-15": "2026", "2027-01-10": "2026", "2027-02-01": "2027-01", "2026-03-01": "2026-02"} {
		if got := Featured(d(today)).Key(); got != want {
			t.Fatalf("featured on %s = %s, want %s", today, got, want)
		}
	}
	for today, want := range map[string]bool{"2026-11-30": false, "2026-12-01": true, "2027-01-31": true, "2027-02-01": false} {
		if DashboardSeason(d(today)) != want {
			t.Fatalf("dashboard season on %s", today)
		}
	}
}

func TestNotificationsDue(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	at := func(s string, h int) time.Time {
		x := d(s)
		return time.Date(x.Year(), x.Month(), x.Day(), h, 0, 0, 0, ist)
	}
	if _, ok := YearlyDue(at("2027-01-01", 8)); ok {
		t.Fatal("before 9:00")
	}
	if p, ok := YearlyDue(at("2027-01-01", 9)); !ok || p.Key() != "2026" {
		t.Fatalf("yearly %v %v", p, ok)
	}
	if _, ok := YearlyDue(at("2027-01-08", 12)); ok {
		t.Fatal("after the catch-up week")
	}
	if _, ok := YearlyDue(at("2026-12-31", 23)); ok {
		t.Fatal("December")
	}
	if p, ok := MonthlyDue(at("2027-01-01", 10)); !ok || p.Key() != "2026-12" {
		t.Fatalf("monthly across the year end %v", p)
	}
	if p, ok := MonthlyDue(at("2026-03-03", 1)); !ok || p.Key() != "2026-02" {
		t.Fatalf("monthly catch-up %v", p)
	}
	if _, ok := MonthlyDue(at("2026-03-04", 10)); ok {
		t.Fatal("after the 3rd")
	}
}

func TestNoSpendDaysAndStreak(t *testing.T) {
	first := d("2026-01-01")
	n, ok := CountNoSpend(d("2026-01-01"), d("2026-01-31"), d("2027-01-01"), &first,
		days("2026-01-02", "2026-01-03", "2026-01-10", "2026-01-31", "2025-12-31", "2026-02-01"))
	// Spend on 2, 3, 10, 31 (outside days ignored): runs 1 | 4–9 (6) | 11–30 (20).
	if !ok || n.TrackedDays != 31 || n.SpendDays != 4 || n.Days != 27 || n.LongestStreak != 20 ||
		DateString(n.StreakFrom) != "2026-01-11" || DateString(n.StreakTo) != "2026-01-30" {
		t.Fatalf("%+v", n)
	}
	// Ties go to the earliest run.
	n, _ = CountNoSpend(d("2026-03-01"), d("2026-03-07"), d("2026-12-01"), &first, days("2026-03-04"))
	if n.LongestStreak != 3 || DateString(n.StreakFrom) != "2026-03-01" || n.Days != 6 {
		t.Fatalf("tie %+v", n)
	}
	// Counting starts at the first tracked day and stops today.
	late := d("2026-06-10")
	n, ok = CountNoSpend(d("2026-06-01"), d("2026-06-30"), d("2026-06-20"), &late, days("2026-06-12", "2026-06-25"))
	if !ok || DateString(n.From) != "2026-06-10" || DateString(n.To) != "2026-06-20" || n.TrackedDays != 11 || n.SpendDays != 1 || n.Days != 10 {
		t.Fatalf("clipped %+v", n)
	}
	// Hidden: nothing tracked, no spending at all, or no no-spend day.
	if _, ok := CountNoSpend(d("2026-06-01"), d("2026-06-30"), d("2026-07-01"), nil, days("2026-06-02")); ok {
		t.Fatal("no tracked day")
	}
	if _, ok := CountNoSpend(d("2026-06-01"), d("2026-06-30"), d("2026-07-01"), &first, nil); ok {
		t.Fatal("no spending is no data")
	}
	if _, ok := CountNoSpend(d("2026-06-01"), d("2026-06-02"), d("2026-07-01"), &first, days("2026-06-01", "2026-06-02")); ok {
		t.Fatal("zero no-spend days are hidden")
	}
	if _, ok := CountNoSpend(d("2026-06-01"), d("2026-06-30"), d("2026-05-01"), &first, days("2026-06-02")); ok {
		t.Fatal("a period that has not started")
	}
}

// The person's local date decides which day an instant belongs to: the
// same instant is a different day in Kolkata (UTC+5:30, no DST), New York
// (DST) and UTC, and DST changes never add or drop a counted day.
func TestNoSpendTimeZones(t *testing.T) {
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Skip("no tz database")
	}
	ny, _ := time.LoadLocation("America/New_York")
	instant := time.Date(2026, time.March, 31, 19, 0, 0, 0, time.UTC) // 1 April 00:30 in Kolkata, 31 March 15:00 in New York
	if DateString(Today(instant, kolkata)) != "2026-04-01" || DateString(Today(instant, ny)) != "2026-03-31" || DateString(Today(instant, nil)) != "2026-03-31" {
		t.Fatal("local dates")
	}
	// In Kolkata that instant is already in FY2026 and April; in New York it is still March (FY2025).
	if !FY(2026).Available(Today(time.Date(2027, time.February, 28, 19, 0, 0, 0, time.UTC), kolkata)) {
		t.Fatal("FY2026 opens on 1 March in Kolkata while it is still 28 February in UTC")
	}
	first := d("2026-01-01")
	// March 2026 has 31 days in every zone, including New York's DST change on 8 March.
	nyToday := Today(time.Date(2026, time.April, 2, 3, 0, 0, 0, time.UTC), ny) // 1 April 23:00 in New York
	n, ok := CountNoSpend(d("2026-03-01"), d("2026-03-31"), nyToday, &first, days("2026-03-08"))
	if !ok || n.TrackedDays != 31 || n.Days != 30 {
		t.Fatalf("DST month %+v", n)
	}
	// On 31 March in New York (1 April in Kolkata) the month is still running in New York.
	n, _ = CountNoSpend(d("2026-03-01"), d("2026-03-31"), Today(instant, ny), &first, days("2026-03-08"))
	k, _ := CountNoSpend(d("2026-03-01"), d("2026-03-31"), Today(instant, kolkata), &first, days("2026-03-08"))
	if n.TrackedDays != 31 || k.TrackedDays != 31 {
		t.Fatalf("ny %+v kolkata %+v", n, k)
	}
	n, _ = CountNoSpend(d("2026-04-01"), d("2026-04-30"), Today(instant, ny), &first, days("2026-04-01"))
	k, okK := CountNoSpend(d("2026-04-01"), d("2026-04-30"), Today(instant, kolkata), &first, days("2026-04-01"))
	if n.TrackedDays != 0 || okK || k.TrackedDays != 1 || k.SpendDays != 1 {
		t.Fatalf("April has begun in Kolkata only: ny %+v kolkata %+v", n, k)
	}
}

func TestSavingsRate(t *testing.T) {
	for _, c := range []struct {
		inc, exp, want int64
		ok             bool
	}{
		{100000, 77000, 2300, true},
		{100000, 100000, 0, true},
		{100000, 150000, -5000, true},
		{3, 2, 3333, true}, // 33.33 %
		{0, 5000, 0, false},
		{-100, 0, 0, false},
	} {
		got, ok := SavingsRateBP(c.inc, c.exp)
		if got != c.want || ok != c.ok {
			t.Fatalf("%d/%d = %d %v", c.inc, c.exp, got, ok)
		}
	}
}

func TestBiggestQuietest(t *testing.T) {
	ms := []MonthAmount{{d("2026-03-01"), 500}, {d("2026-01-01"), 900}, {d("2026-02-01"), 0}, {d("2026-04-01"), -50},
		{d("2026-05-01"), 300}, {d("2026-06-01"), 900}, {d("2026-07-01"), 300}}
	b, q, ok := BiggestQuietest(ms)
	if !ok || DateString(b.Month) != "2026-01-01" || DateString(q.Month) != "2026-05-01" || q.Minor != 300 {
		t.Fatalf("%v %v", b, q)
	}
	if _, _, ok := BiggestQuietest([]MonthAmount{{d("2026-03-01"), 500}, {d("2026-04-01"), 0}}); ok {
		t.Fatal("one month with spending")
	}
}

func TestVisibleSectionsAndTopN(t *testing.T) {
	if got := Visible(map[string]bool{SectionNetWorth: true, SectionMoney: true, SectionCardInterest: false}); len(got) != 2 ||
		got[0] != SectionMoney || got[1] != SectionNetWorth {
		t.Fatalf("%v", got)
	}
	if len(Visible(nil)) != 0 {
		t.Fatal("empty")
	}
	type it struct {
		c string
		v int64
	}
	items := []it{{"INR", 9}, {"INR", 8}, {"INR", 7}, {"INR", -1}, {"USD", 5}, {"USD", 0}, {"USD", 4}}
	got := TopN(items, 2, func(x it) string { return x.c }, func(x it) int64 { return x.v })
	if len(got) != 4 || got[1].v != 8 || got[2].c != "USD" || got[3].v != 4 {
		t.Fatalf("%v", got)
	}
}

// Leap years: 2028 and FY2027 (April 2027–March 2028) have 366 days, and
// February 2028 has 29; every day is counted once.
func TestLeapYears(t *testing.T) {
	first := d("2020-01-01")
	for _, c := range []struct {
		p    Period
		days int
	}{{Year(2028), 366}, {FY(2027), 366}, {Month(2028, time.February), 29}, {Year(2027), 365}, {FY(2028), 365}, {Year(2100), 365}} {
		from, to := c.p.Bounds()
		n, ok := CountNoSpend(from, to, d("2101-01-01"), &first, days("2028-02-29", "2027-06-01", "2028-06-01", "2100-06-01"))
		if !ok || n.TrackedDays != c.days || int(to.Sub(from).Hours()/24)+1 != c.days {
			t.Fatalf("%s: %d tracked days, want %d (%+v)", c.p.Key(), n.TrackedDays, c.days, n)
		}
	}
	if from, to := FY(2027).Bounds(); DateString(from) != "2027-04-01" || DateString(to) != "2028-03-31" {
		t.Fatal("FY2027 bounds")
	}
	if !Month(2028, time.February).Available(d("2028-03-01")) || Month(2028, time.February).Available(d("2028-02-29")) {
		t.Fatal("February 2028 opens on 1 March, not on the 29th")
	}
}

// A no-spend run that crosses a period boundary is counted within each
// period only: the recap of a period never reaches into another.
func TestStreakAcrossPeriodBoundary(t *testing.T) {
	first := d("2026-01-01")
	// Spending on 20 January and 10 February: the run 21 January–9 February spans the month boundary.
	spend := days("2026-01-20", "2026-02-10")
	jan, _ := CountNoSpend(d("2026-01-01"), d("2026-01-31"), d("2027-01-01"), &first, spend)
	feb, _ := CountNoSpend(d("2026-02-01"), d("2026-02-28"), d("2027-01-01"), &first, spend)
	year, _ := CountNoSpend(d("2026-01-01"), d("2026-12-31"), d("2027-01-01"), &first, spend)
	if jan.LongestStreak != 19 || DateString(jan.StreakFrom) != "2026-01-01" || DateString(jan.StreakTo) != "2026-01-19" {
		t.Fatalf("January %+v", jan)
	}
	if feb.LongestStreak != 18 || DateString(feb.StreakFrom) != "2026-02-11" || DateString(feb.StreakTo) != "2026-02-28" {
		t.Fatalf("February %+v", feb)
	}
	// The year sees the whole run (21 January–9 February is 20 days) but the longest is after 10 February.
	if year.LongestStreak != 324 || DateString(year.StreakFrom) != "2026-02-11" || DateString(year.StreakTo) != "2026-12-31" {
		t.Fatalf("year %+v", year)
	}
	// A run across the year end is cut at 31 December and starts again on 1 January.
	dec, _ := CountNoSpend(d("2026-12-01"), d("2026-12-31"), d("2027-02-01"), &first, days("2026-12-10", "2027-01-05"))
	jan27, _ := CountNoSpend(d("2027-01-01"), d("2027-01-31"), d("2027-02-01"), &first, days("2026-12-10", "2027-01-05"))
	if DateString(dec.StreakTo) != "2026-12-31" || dec.LongestStreak != 21 || DateString(jan27.StreakFrom) != "2027-01-06" || jan27.LongestStreak != 26 {
		t.Fatalf("year end: December %+v January %+v", dec, jan27)
	}
}

// The yearly notification follows each person's local clock: on 31
// December 20:00 UTC it is already 1 January 09:00 in Auckland (UTC+13)
// but not yet in Los Angeles.
func TestNotificationsDueInLocalTime(t *testing.T) {
	akl, err := time.LoadLocation("Pacific/Auckland")
	if err != nil {
		t.Skip("no tz database")
	}
	la, _ := time.LoadLocation("America/Los_Angeles")
	at := time.Date(2026, time.December, 31, 20, 0, 0, 0, time.UTC)
	if p, ok := YearlyDue(at.In(akl)); !ok || p.Key() != "2026" {
		t.Fatalf("Auckland %v %v", p, ok)
	}
	if _, ok := YearlyDue(at.In(la)); ok {
		t.Fatal("Los Angeles is still on 31 December")
	}
	// Los Angeles' catch-up ends at the end of its own 7 January (8 January 08:00 UTC).
	if _, ok := YearlyDue(time.Date(2027, time.January, 8, 7, 59, 0, 0, time.UTC).In(la)); !ok {
		t.Fatal("7 January 23:59 in Los Angeles is inside the window")
	}
	if _, ok := YearlyDue(time.Date(2027, time.January, 8, 8, 0, 0, 0, time.UTC).In(la)); ok {
		t.Fatal("8 January in Los Angeles is outside the window")
	}
}
