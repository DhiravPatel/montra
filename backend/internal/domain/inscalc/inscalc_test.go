package inscalc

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

func dp(s string) *time.Time { t := d(s); return &t }

func dates(ts []time.Time) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Format("2006-01-02")
	}
	return out
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestFrequencies(t *testing.T) {
	for f, want := range map[string][2]int{FreqOnce: {0, 0}, FreqMonthly: {1, 12}, FreqQuarterly: {3, 4}, FreqHalfYearly: {6, 2}, FreqYearly: {12, 1}} {
		if !ValidFrequency(f) || StepMonths(f) != want[0] || PerYear(f) != want[1] {
			t.Fatalf("%s: step %d per year %d", f, StepMonths(f), PerYear(f))
		}
	}
	if ValidFrequency("weekly") || ValidFrequency("") {
		t.Fatal("unknown frequency accepted")
	}
	if AnnualPremium(1500, FreqMonthly) != 18000 || AnnualPremium(1500, FreqQuarterly) != 6000 || AnnualPremium(1500, FreqHalfYearly) != 3000 ||
		AnnualPremium(1500, FreqYearly) != 1500 || AnnualPremium(1500, FreqOnce) != 0 {
		t.Fatal("annual premium")
	}
}

// 31 January monthly: February is clamped, and the months after it go
// back to the 31st (or their own last day) because every date is computed
// from the first due date.
func TestMonthEndMonthly(t *testing.T) {
	eq(t, dates(DueDates(d("2027-01-31"), FreqMonthly, nil, d("2027-06-30"))),
		[]string{"2027-01-31", "2027-02-28", "2027-03-31", "2027-04-30", "2027-05-31", "2027-06-30"})
	// Leap year February.
	eq(t, dates(DueDates(d("2028-01-31"), FreqMonthly, nil, d("2028-03-31"))), []string{"2028-01-31", "2028-02-29", "2028-03-31"})
	// The 30th: only February is clamped.
	eq(t, dates(DueDates(d("2026-12-30"), FreqMonthly, nil, d("2027-03-30"))), []string{"2026-12-30", "2027-01-30", "2027-02-28", "2027-03-30"})
}

func TestMonthEndQuarterlyAndHalfYearly(t *testing.T) {
	eq(t, dates(DueDates(d("2026-11-30"), FreqQuarterly, nil, d("2027-12-31"))),
		[]string{"2026-11-30", "2027-02-28", "2027-05-30", "2027-08-30", "2027-11-30"})
	eq(t, dates(DueDates(d("2027-08-31"), FreqHalfYearly, nil, d("2029-03-01"))),
		[]string{"2027-08-31", "2028-02-29", "2028-08-31", "2029-02-28"})
}

// 29 February yearly: 28 February in common years, 29 February again in
// the next leap year.
func TestLeapDayYearly(t *testing.T) {
	eq(t, dates(DueDates(d("2028-02-29"), FreqYearly, nil, d("2032-12-31"))),
		[]string{"2028-02-29", "2029-02-28", "2030-02-28", "2031-02-28", "2032-02-29"})
	// A century that is not a leap year.
	if got := DueDate(d("2096-02-29"), FreqYearly, 4).Format("2006-01-02"); got != "2100-02-28" {
		t.Fatalf("2100 = %s", got)
	}
}

// The end date is exclusive, a single premium has one due date, and a
// schedule without an end date goes on.
func TestEndDateAndSinglePremium(t *testing.T) {
	end := dp("2027-04-01")
	eq(t, dates(DueDates(d("2026-04-01"), FreqYearly, end, d("2030-01-01"))), []string{"2026-04-01"})
	eq(t, dates(DueDates(d("2026-04-01"), FreqQuarterly, dp("2027-03-31"), d("2030-01-01"))),
		[]string{"2026-04-01", "2026-07-01", "2026-10-01", "2027-01-01"})
	eq(t, dates(DueDates(d("2026-04-01"), FreqOnce, nil, d("2030-01-01"))), []string{"2026-04-01"})
	eq(t, dates(DueDates(d("2026-04-01"), FreqOnce, nil, d("2026-03-31"))), []string{})
	if n := len(DueDates(d("1990-01-01"), FreqMonthly, nil, d("2300-01-01"))); n != MaxDues {
		t.Fatalf("unbounded schedule lists %d dates", n)
	}
	if !Scheduled(Terms{FirstDue: d("2027-01-31"), Frequency: FreqMonthly}, d("2027-02-28")) ||
		Scheduled(Terms{FirstDue: d("2027-01-31"), Frequency: FreqMonthly}, d("2027-02-27")) ||
		Scheduled(Terms{FirstDue: d("2027-01-31"), Frequency: FreqMonthly, End: dp("2027-02-28")}, d("2027-02-28")) ||
		Scheduled(Terms{FirstDue: d("2027-01-31"), Frequency: FreqOnce}, d("2027-02-28")) ||
		Scheduled(Terms{FirstDue: d("2027-01-31"), Frequency: FreqMonthly}, d("2027-01-30")) {
		t.Fatal("Scheduled")
	}
}

// R2: due today is still active; the day after is in grace; grace lasts
// exactly the grace days; the day after that the policy has lapsed.
func TestGraceAndLapse(t *testing.T) {
	terms := Terms{FirstDue: d("2026-06-10"), Frequency: FreqYearly, GraceDays: 30}
	for _, c := range []struct{ today, status, state string }{
		{"2026-06-01", StatusActive, DueUpcoming},
		{"2026-06-10", StatusActive, DueToday},
		{"2026-06-11", StatusInGrace, DueInGrace},
		{"2026-07-10", StatusInGrace, DueInGrace},
		{"2026-07-11", StatusLapsed, DueOverdue},
		{"2027-01-01", StatusLapsed, DueOverdue},
	} {
		s := Build(terms, nil, d(c.today), 1)
		if s.Status != c.status || s.NextDue == nil || !s.NextDue.Equal(d("2026-06-10")) || s.Rows[0].State != c.state {
			t.Fatalf("%s: status %s next %v rows %+v", c.today, s.Status, s.NextDue, s.Rows)
		}
		if (c.status == StatusInGrace) != (s.GraceEnds != nil) || (c.status == StatusLapsed) != (s.LapsedOn != nil) {
			t.Fatalf("%s: grace %v lapsed %v", c.today, s.GraceEnds, s.LapsedOn)
		}
	}
	s := Build(terms, nil, d("2026-06-20"), 1)
	if !s.GraceEnds.Equal(d("2026-07-10")) {
		t.Fatalf("grace ends %v", s.GraceEnds)
	}
	if s := Build(terms, nil, d("2026-08-01"), 1); !s.LapsedOn.Equal(d("2026-07-11")) {
		t.Fatalf("lapsed on %v", s.LapsedOn)
	}
	// No grace days: lapsed the day after the due date.
	terms.GraceDays = 0
	if s := Build(terms, nil, d("2026-06-11"), 1); s.Status != StatusLapsed {
		t.Fatalf("no grace: %s", s.Status)
	}
	if s := Build(terms, nil, d("2026-06-10"), 1); s.Status != StatusActive {
		t.Fatalf("due today without grace: %s", s.Status)
	}
}

// Paying advances the next due date; un-paying brings it back.
func TestPayingAdvancesNextDue(t *testing.T) {
	terms := Terms{FirstDue: d("2026-01-15"), Frequency: FreqMonthly, GraceDays: 15}
	today := d("2026-03-20")
	s := Build(terms, map[string]bool{"2026-01-15": true, "2026-02-15": true}, today, 2)
	if !s.NextDue.Equal(d("2026-03-15")) || s.Status != StatusInGrace {
		t.Fatalf("next %v status %s", s.NextDue, s.Status)
	}
	s = Build(terms, map[string]bool{"2026-01-15": true, "2026-02-15": true, "2026-03-15": true}, today, 2)
	if !s.NextDue.Equal(d("2026-04-15")) || s.Status != StatusActive {
		t.Fatalf("after paying: next %v status %s", s.NextDue, s.Status)
	}
	got := []string{}
	for _, r := range s.Rows {
		got = append(got, r.Date.Format("2006-01-02")+" "+r.State)
	}
	eq(t, got, []string{"2026-01-15 paid", "2026-02-15 paid", "2026-03-15 paid", "2026-04-15 upcoming", "2026-05-15 upcoming"})
	// The February payment is taken back (its transaction was voided).
	s = Build(terms, map[string]bool{"2026-01-15": true, "2026-03-15": true}, today, 2)
	if !s.NextDue.Equal(d("2026-02-15")) || s.Status != StatusLapsed {
		t.Fatalf("after un-paying: next %v status %s", s.NextDue, s.Status)
	}
	// Paid ahead: the next unpaid one is found past the listed rows.
	s = Build(terms, map[string]bool{"2026-01-15": true, "2026-02-15": true, "2026-03-15": true, "2026-04-15": true}, today, 0)
	if !s.NextDue.Equal(d("2026-05-15")) || s.Rows[len(s.Rows)-1].Date != d("2026-05-15") {
		t.Fatalf("paid ahead: next %v rows %+v", s.NextDue, s.Rows)
	}
}

// A single premium has no schedule after it is paid; a term whose
// premiums are all paid has no next due date.
func TestSinglePremiumAndFullyPaidTerm(t *testing.T) {
	terms := Terms{FirstDue: d("2026-05-01"), Frequency: FreqOnce, GraceDays: 10}
	s := Build(terms, nil, d("2026-04-01"), 3)
	if len(s.Rows) != 1 || s.NextDue == nil || s.Status != StatusActive {
		t.Fatalf("single unpaid: %+v", s)
	}
	s = Build(terms, map[string]bool{"2026-05-01": true}, d("2030-01-01"), 3)
	if len(s.Rows) != 1 || s.Rows[0].State != DuePaid || s.NextDue != nil || s.Status != StatusActive {
		t.Fatalf("single paid: %+v", s)
	}
	yearly := Terms{FirstDue: d("2026-04-01"), Frequency: FreqYearly, End: dp("2027-03-31"), GraceDays: 30}
	s = Build(yearly, map[string]bool{"2026-04-01": true}, d("2027-06-01"), 3)
	if s.NextDue != nil || s.Status != StatusActive || len(s.Rows) != 1 {
		t.Fatalf("paid term: %+v", s)
	}
}

// Reinstating: premiums missed on or before that day stop driving the
// status; the next one does.
func TestReinstate(t *testing.T) {
	terms := Terms{FirstDue: d("2026-01-10"), Frequency: FreqQuarterly, GraceDays: 15}
	today := d("2026-06-01")
	s := Build(terms, nil, today, 1)
	if s.Status != StatusLapsed || !s.NextDue.Equal(d("2026-01-10")) {
		t.Fatalf("before: %+v", s)
	}
	terms.Reinstated = dp("2026-06-01")
	s = Build(terms, nil, today, 1)
	if s.Status != StatusActive || !s.NextDue.Equal(d("2026-07-10")) || s.Rows[0].State != DueMissed || s.Rows[1].State != DueMissed {
		t.Fatalf("after: %+v", s)
	}
	// It lapses again when the next premium goes unpaid past its grace days.
	if s := Build(terms, nil, d("2026-07-26"), 1); s.Status != StatusLapsed {
		t.Fatalf("lapses again: %s", s.Status)
	}
	// A missed premium can still be paid later.
	if s := Build(terms, map[string]bool{"2026-01-10": true}, today, 1); s.Rows[0].State != DuePaid || s.Rows[1].State != DueMissed {
		t.Fatalf("pay a missed one: %+v", s.Rows)
	}
}

func TestTermEndedAndRenewalDefaults(t *testing.T) {
	if TermEnded(nil, d("2999-01-01")) {
		t.Fatal("a policy with no end date never ends")
	}
	if TermEnded(dp("2026-03-31"), d("2026-03-31")) || !TermEnded(dp("2026-03-31"), d("2026-04-01")) {
		t.Fatal("term ended")
	}
	start, end := RenewalDefaults(d("2027-03-31"))
	if start.Format("2006-01-02") != "2027-04-01" || end.Format("2006-01-02") != "2028-03-31" {
		t.Fatalf("renewal %v %v", start, end)
	}
	// A term that ended on 28 February of a common year renews to 29 February... no: to the day before 1 March next year.
	start, end = RenewalDefaults(d("2027-02-28"))
	if start.Format("2006-01-02") != "2027-03-01" || end.Format("2006-01-02") != "2028-02-29" {
		t.Fatalf("leap renewal %v %v", start, end)
	}
}

func TestCoverState(t *testing.T) {
	if s, short := CoverState(500, nil); s != "none" || short != 0 {
		t.Fatal("no target, no judgement")
	}
	target := int64(1000)
	if s, short := CoverState(1000, &target); s != "met" || short != 0 {
		t.Fatal("met")
	}
	if s, short := CoverState(400, &target); s != "below" || short != 600 {
		t.Fatal("below")
	}
}

func TestDaysBetween(t *testing.T) {
	if DaysBetween(d("2028-02-28"), d("2028-03-01")) != 2 || DaysBetween(d("2027-02-28"), d("2027-03-01")) != 1 || DaysBetween(d("2027-03-01"), d("2027-02-01")) != -28 {
		t.Fatal("days between")
	}
}
