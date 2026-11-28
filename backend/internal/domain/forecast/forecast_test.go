package forecast

import (
	"errors"
	"math"
	"testing"
	"time"

	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/recurrence"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestLinearProjections(t *testing.T) {
	cases := []struct {
		name           string
		value          int64
		elapsed, total int
		atPace, share  int64
	}{
		{"third of the period", 15000, 10, 30, 45000, 5000},
		{"rounds half away from zero", 1000, 3, 10, 3333, 300},
		{"nothing elapsed keeps the value", 700, 0, 30, 700, 0},
		{"full period is the value", 700, 30, 30, 700, 700},
		{"negative value projects negative", -900, 3, 9, -2700, -300},
		{"zero total has no pace", 500, 5, 0, 500, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := AtPace(c.value, c.elapsed, c.total)
			if err != nil || got != c.atPace {
				t.Fatalf("AtPace = %d, %v want %d", got, err, c.atPace)
			}
			if got, err = EvenShare(c.value, c.elapsed, c.total); err != nil || got != c.share {
				t.Fatalf("EvenShare = %d, %v want %d", got, err, c.share)
			}
		})
	}
	if _, err := AtPace(money.MaxMinor*1000, 1, 1_000_000_000); !errors.Is(err, money.ErrOverflow) {
		t.Fatalf("overflow = %v", err)
	}
}

func TestAverageAndPeriods(t *testing.T) {
	if got, err := Average(90001, 3); err != nil || got != 30000 {
		t.Fatalf("Average = %d, %v", got, err)
	}
	if got, err := Average(-5, 2); err != nil || got != -3 { // -2.5 rounds away from zero
		t.Fatalf("Average(-5,2) = %d, %v", got, err)
	}
	if _, err := Average(1, 0); !errors.Is(err, ErrInvalidPeriod) {
		t.Fatalf("Average by zero = %v", err)
	}
	periods := []struct {
		remaining, perPeriod, want int64
		err                        error
	}{
		{0, 100, 0, nil}, {-5, 100, 0, nil}, {100, 100, 1, nil}, {101, 100, 2, nil}, {1, 100, 1, nil},
		{100, 0, 0, ErrNoPace}, {100, -3, 0, ErrNoPace}, {money.MaxMinor, 1, money.MaxMinor, nil},
	}
	for _, p := range periods {
		got, err := PeriodsToReach(p.remaining, p.perPeriod)
		if !errors.Is(err, p.err) || got != p.want {
			t.Errorf("PeriodsToReach(%d,%d) = %d, %v want %d, %v", p.remaining, p.perPeriod, got, err, p.want, p.err)
		}
	}
	required := []struct{ remaining, periods, want int64 }{
		{1000, 3, 334}, {1000, 4, 250}, {1000, 0, 0}, {0, 3, 0}, {1, 7, 1},
	}
	for _, r := range required {
		if got := RequiredPerPeriod(r.remaining, r.periods); got != r.want {
			t.Errorf("RequiredPerPeriod(%d,%d) = %d want %d", r.remaining, r.periods, got, r.want)
		}
	}
}

func TestCalendarHelpers(t *testing.T) {
	today := date(2026, 1, 31)
	if got := AddPeriods(today, ScheduleWeekly, 2); !got.Equal(date(2026, 2, 14)) {
		t.Fatalf("weekly = %s", got)
	}
	if got := AddPeriods(today, ScheduleBiweekly, 1); !got.Equal(date(2026, 2, 14)) {
		t.Fatalf("biweekly = %s", got)
	}
	if got := AddPeriods(today, ScheduleMonthly, 1); !got.Equal(date(2026, 3, 3)) { // Go's AddDate normalizes Feb 31
		t.Fatalf("monthly = %s", got)
	}
	if got := AddMonths(today, 1); !got.Equal(date(2026, 2, 28)) {
		t.Fatalf("AddMonths clamps = %s", got)
	}
	if got := AddMonths(date(2026, 3, 31), -1); !got.Equal(date(2026, 2, 28)) {
		t.Fatalf("AddMonths back = %s", got)
	}
	months := []struct {
		a, b time.Time
		want int64
	}{
		{date(2026, 1, 15), date(2026, 4, 15), 3},
		{date(2026, 1, 15), date(2026, 4, 14), 2},
		{date(2026, 1, 15), date(2026, 1, 20), 1},
		{date(2026, 1, 15), date(2025, 1, 20), 1},
		{date(2025, 11, 30), date(2026, 1, 1), 1},
	}
	for _, m := range months {
		if got := MonthsBetween(m.a, m.b); got != m.want {
			t.Errorf("MonthsBetween(%s,%s) = %d want %d", m.a.Format("2006-01-02"), m.b.Format("2006-01-02"), got, m.want)
		}
	}
	if DaysBetween(today, date(2026, 2, 10)) != 10 || DaysBetween(today, date(2026, 1, 30)) != -1 {
		t.Fatal("DaysBetween")
	}
	if WeeksLeft(0) != 1 || WeeksLeft(-3) != 1 || WeeksLeft(7) != 1 || WeeksLeft(8) != 2 {
		t.Fatal("WeeksLeft")
	}
}

func TestGoalProjection(t *testing.T) {
	today := date(2026, 3, 10)
	target := date(2026, 9, 1)
	t.Run("achieved short-circuits", func(t *testing.T) {
		r, err := Goal(GoalInput{Today: today, RemainingMinor: 0, MonthlyPaceMinor: 100, TargetDate: &target})
		if err != nil || !r.Achieved || r.ProjectedCompletion != nil || r.OnTrack != nil || r.DaysLeft != nil {
			t.Fatalf("%+v %v", r, err)
		}
	})
	t.Run("pace and schedule", func(t *testing.T) {
		r, err := Goal(GoalInput{Today: today, RemainingMinor: 25000, MonthlyPaceMinor: 10000, PlannedPerPeriod: 5000, Schedule: ScheduleWeekly, TargetDate: &target})
		if err != nil {
			t.Fatal(err)
		}
		if r.ProjectedCompletion == nil || !r.ProjectedCompletion.Equal(date(2026, 6, 10)) { // 3 months
			t.Fatalf("projected = %v", r.ProjectedCompletion)
		}
		if r.PlannedCompletion == nil || !r.PlannedCompletion.Equal(date(2026, 4, 14)) { // 5 weeks
			t.Fatalf("planned = %v", r.PlannedCompletion)
		}
		if r.DaysLeft == nil || *r.DaysLeft != 175 || *r.RequiredPerMonth != 5000 || *r.RequiredPerWeek != 1000 { // 5 months, 25 weeks
			t.Fatalf("deadline = %d %d %d", *r.DaysLeft, *r.RequiredPerMonth, *r.RequiredPerWeek)
		}
		if r.OnTrack == nil || !*r.OnTrack {
			t.Fatal("expected on track")
		}
	})
	t.Run("no pace, schedule none, late", func(t *testing.T) {
		near := date(2026, 3, 20)
		r, err := Goal(GoalInput{Today: today, RemainingMinor: 25000, MonthlyPaceMinor: -200, PlannedPerPeriod: 5000, Schedule: ScheduleNone, TargetDate: &near})
		if err != nil || r.ProjectedCompletion != nil || r.PlannedCompletion != nil {
			t.Fatalf("%+v %v", r, err)
		}
		if *r.DaysLeft != 10 || *r.RequiredPerMonth != 25000 || *r.RequiredPerWeek != 12500 || *r.OnTrack {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("planned beats pace for on-track", func(t *testing.T) {
		near := date(2026, 4, 1)
		r, err := Goal(GoalInput{Today: today, RemainingMinor: 1000, MonthlyPaceMinor: 100, PlannedPerPeriod: 1000, Schedule: ScheduleBiweekly, TargetDate: &near})
		if err != nil || !*r.OnTrack || !r.PlannedCompletion.Equal(date(2026, 3, 24)) || !r.ProjectedCompletion.Equal(date(2027, 1, 10)) {
			t.Fatalf("%+v %v", r, err)
		}
	})
	t.Run("beyond the horizon is not forecast", func(t *testing.T) {
		r, err := Goal(GoalInput{Today: today, RemainingMinor: money.MaxMinor, MonthlyPaceMinor: 1, PlannedPerPeriod: 1, Schedule: ScheduleWeekly, TargetDate: &target})
		if err != nil || r.ProjectedCompletion != nil || r.PlannedCompletion != nil || r.OnTrack == nil || *r.OnTrack {
			t.Fatalf("%+v %v", r, err)
		}
		r, _ = Goal(GoalInput{Today: today, RemainingMinor: 1200, MonthlyPaceMinor: 1})
		if r.ProjectedCompletion == nil || !r.ProjectedCompletion.Equal(date(2126, 3, 10)) {
			t.Fatalf("100 years is still forecast: %+v", r)
		}
	})
	t.Run("without a target date", func(t *testing.T) {
		r, err := Goal(GoalInput{Today: today, RemainingMinor: 1000, MonthlyPaceMinor: 300})
		if err != nil || r.OnTrack != nil || r.DaysLeft != nil || r.RequiredPerMonth != nil || r.ProjectedCompletion == nil {
			t.Fatalf("%+v %v", r, err)
		}
	})
	t.Run("today keeps only the civil date", func(t *testing.T) {
		r, _ := Goal(GoalInput{Today: time.Date(2026, 3, 10, 23, 59, 0, 0, time.FixedZone("x", 5*3600)), RemainingMinor: 10, MonthlyPaceMinor: 10})
		if !r.ProjectedCompletion.Equal(date(2026, 4, 10)) {
			t.Fatalf("projected = %v", r.ProjectedCompletion)
		}
	})
}

func TestBudgetProjection(t *testing.T) {
	cases := []struct {
		name           string
		limit, spent   int64
		elapsed, total int
		want           BudgetProjection
	}{
		{"ahead of pace", 30000, 15000, 10, 30, BudgetProjection{10, 30, 10000, 45000, 15000, 750}},
		{"on the last day", 30000, 15000, 30, 30, BudgetProjection{30, 30, 30000, 15000, 0, 0}},
		{"nothing elapsed", 30000, 500, 0, 30, BudgetProjection{0, 30, 0, 500, 0, 983}},
		{"overspent has no allowance", 30000, 31000, 10, 30, BudgetProjection{10, 30, 10000, 93000, 63000, 0}},
		{"elapsed is clamped", 30000, 1000, 40, 30, BudgetProjection{30, 30, 30000, 1000, 0, 0}},
		{"negative elapsed is clamped", 30000, 1000, -4, 30, BudgetProjection{0, 30, 0, 1000, 0, 966}},
		{"zero total is one day", 100, 50, 1, 0, BudgetProjection{1, 1, 100, 50, 0, 0}},
		{"zero limit", 0, 500, 1, 30, BudgetProjection{1, 30, 0, 15000, 15000, 0}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Budget(c.limit, c.spent, c.elapsed, c.total)
			if err != nil || got != c.want {
				t.Fatalf("Budget = %+v, %v want %+v", got, err, c.want)
			}
		})
	}
}

func TestRenewalProjections(t *testing.T) {
	cycles := []struct {
		b        Billing
		num, den int64
	}{
		{Billing{Frequency: "weekly"}, 52, 1}, {Billing{Frequency: "monthly"}, 12, 1}, {Billing{Frequency: "quarterly"}, 4, 1},
		{Billing{Frequency: "semiannual"}, 2, 1}, {Billing{Frequency: "yearly"}, 1, 1},
		{Billing{Frequency: "custom", Interval: 10, Unit: "day"}, 365, 10}, {Billing{Frequency: "custom", Interval: 2, Unit: "week"}, 52, 2},
		{Billing{Frequency: "custom", Interval: 3, Unit: "month"}, 12, 3}, {Billing{Frequency: "custom", Interval: 2, Unit: "year"}, 1, 2},
		{Billing{Frequency: "custom"}, 12, 1}, {Billing{Frequency: "custom", Interval: -4}, 12, 1},
	}
	for _, c := range cycles {
		if num, den := c.b.PeriodsPerYear(); num != c.num || den != c.den {
			t.Errorf("%+v periods = %d/%d want %d/%d", c.b, num, den, c.num, c.den)
		}
	}
	if annual, monthly, err := NormalizedCost(49900, Billing{Frequency: "quarterly"}); err != nil || annual != 199600 || monthly != 16633 {
		t.Fatalf("quarterly cost = %d %d %v", annual, monthly, err)
	}
	if annual, monthly, err := NormalizedCost(119900, Billing{Frequency: "yearly"}); err != nil || annual != 119900 || monthly != 9992 {
		t.Fatalf("yearly cost = %d %d %v", annual, monthly, err)
	}
	if _, _, err := NormalizedCost(math.MaxInt64, Billing{Frequency: "weekly"}); !errors.Is(err, money.ErrOverflow) {
		t.Fatalf("overflow = %v", err)
	}

	// Jan 31 start renewing on Feb 28 keeps the 31st.
	r := RenewalRule(Billing{Frequency: "monthly"}, date(2026, 1, 31), date(2026, 2, 28))
	if r.ByMonthDay != 31 || !r.Start.Equal(date(2026, 2, 28)) || r.Frequency != recurrence.Monthly {
		t.Fatalf("rule = %+v", r)
	}
	due := r.Between(date(2026, 2, 1), date(2026, 4, 30), 10)
	if len(due) != 3 || !due[1].Equal(date(2026, 3, 31)) || !due[2].Equal(date(2026, 4, 30)) {
		t.Fatalf("due = %v", due)
	}
	if r = RenewalRule(Billing{Frequency: "custom", Interval: 0, Unit: "week"}, date(2026, 1, 1), date(2026, 1, 8)); r.Interval != 1 || r.Unit != "week" || r.ByMonthDay != 0 {
		t.Fatalf("custom rule = %+v", r)
	}
	if r = RenewalRule(Billing{Frequency: "weekly"}, date(2026, 1, 31), date(2026, 2, 28)); r.ByMonthDay != 0 {
		t.Fatalf("weekly must not pin a month day: %+v", r)
	}

	prev := []struct {
		b    Billing
		next time.Time
		want time.Time
	}{
		{Billing{Frequency: "weekly"}, date(2026, 3, 7), date(2026, 2, 28)},
		{Billing{Frequency: "monthly"}, date(2026, 3, 31), date(2026, 2, 28)},
		{Billing{Frequency: "quarterly"}, date(2026, 5, 31), date(2026, 2, 28)},
		{Billing{Frequency: "semiannual"}, date(2026, 8, 31), date(2026, 2, 28)},
		{Billing{Frequency: "yearly"}, date(2028, 2, 29), date(2027, 2, 28)},
		{Billing{Frequency: "custom", Interval: 10, Unit: "day"}, date(2026, 3, 7), date(2026, 2, 25)},
		{Billing{Frequency: "custom", Interval: 2, Unit: "week"}, date(2026, 3, 7), date(2026, 2, 21)},
		{Billing{Frequency: "custom", Interval: 2, Unit: "year"}, date(2026, 3, 7), date(2024, 3, 7)},
		{Billing{Frequency: "custom", Interval: 2}, date(2026, 3, 31), date(2026, 1, 31)},
	}
	for _, p := range prev {
		if got := PreviousRenewal(p.b, p.next); !got.Equal(p.want) {
			t.Errorf("PreviousRenewal(%+v, %s) = %s want %s", p.b, p.next.Format("2006-01-02"), got.Format("2006-01-02"), p.want.Format("2006-01-02"))
		}
	}

	rule := RenewalRule(Billing{Frequency: "weekly"}, date(2026, 1, 5), date(2026, 3, 2))
	if n, total, err := RenewalSpend(999, rule, date(2026, 3, 1), date(2026, 3, 31), 100); err != nil || n != 5 || total != 4995 {
		t.Fatalf("spend = %d %d %v", n, total, err)
	}
	if n, total, err := RenewalSpend(999, rule, date(2026, 2, 1), date(2026, 2, 28), 100); err != nil || n != 0 || total != 0 {
		t.Fatalf("no renewals = %d %d %v", n, total, err)
	}
	if _, _, err := RenewalSpend(math.MaxInt64, rule, date(2026, 3, 1), date(2026, 3, 31), 100); !errors.Is(err, money.ErrOverflow) {
		t.Fatalf("overflow = %v", err)
	}
}

// FuzzProjections checks that no input panics, that overflow is reported
// rather than wrapped, and that the invariants hold for in-range inputs.
func FuzzProjections(f *testing.F) {
	f.Add(int64(30000), int64(15000), 10, 30, int64(25000), int64(10000), int64(5000), int64(90), int16(1))
	f.Add(int64(0), int64(0), 0, 0, int64(0), int64(0), int64(0), int64(0), int16(0))
	f.Add(money.MaxMinor, -money.MaxMinor, 1, 1<<30, money.MaxMinor, int64(1), int64(1), int64(-40000), int16(-7))
	f.Add(int64(-1), int64(-1), -1, -1, int64(-1), int64(-1), int64(-1), int64(1), int16(3))
	f.Fuzz(func(t *testing.T, limit, spent int64, elapsed, total int, remaining, pace, planned, days int64, interval int16) {
		p, err := Budget(limit, spent, elapsed, total)
		if err != nil {
			if !errors.Is(err, money.ErrOverflow) {
				t.Fatalf("Budget error %v", err)
			}
		} else {
			if p.TotalDays < 1 || p.ElapsedDays < 0 || p.ElapsedDays > p.TotalDays || p.DailyAllowanceMinor < 0 || p.ProjectedOverMinor < 0 {
				t.Fatalf("Budget invariants: %+v", p)
			}
			if p.ElapsedDays == p.TotalDays && (p.ProjectedMinor != spent || p.ExpectedByNowMinor != limit) {
				t.Fatalf("full period must be exact: %+v", p)
			}
		}
		today := date(2026, 1, 1)
		target := today.AddDate(0, 0, int(days%100000))
		schedules := []string{ScheduleNone, ScheduleWeekly, ScheduleBiweekly, ScheduleMonthly}
		g, err := Goal(GoalInput{Today: today, RemainingMinor: remaining, MonthlyPaceMinor: pace, PlannedPerPeriod: planned,
			Schedule: schedules[int(uint16(interval))%len(schedules)], TargetDate: &target})
		if err != nil {
			t.Fatalf("Goal never fails on int64 inputs: %v", err)
		}
		if g.Achieved != (remaining <= 0) {
			t.Fatalf("achieved mismatch: %+v", g)
		}
		if !g.Achieved {
			months, _ := PeriodsToReach(remaining, pace)
			if (g.ProjectedCompletion != nil) != (pace > 0 && months <= MaxHorizonMonths) {
				t.Fatalf("projection presence: %+v", g)
			}
			if g.PlannedCompletion != nil && (planned <= 0 || schedules[int(uint16(interval))%len(schedules)] == ScheduleNone) {
				t.Fatalf("planned completion without a plan: %+v", g)
			}
			if g.ProjectedCompletion != nil && g.ProjectedCompletion.Before(today) {
				t.Fatalf("completion before today: %+v", g)
			}
			if *g.RequiredPerMonth <= 0 || *g.RequiredPerWeek <= 0 {
				t.Fatalf("required amounts must be positive while remaining > 0: %+v", g)
			}
		}
		b := Billing{Frequency: []string{"weekly", "monthly", "quarterly", "semiannual", "yearly", "custom", "custom", "custom"}[int(uint16(interval))%8],
			Interval: int(interval), Unit: []string{"", "day", "week", "month", "year"}[int(uint16(interval))%5]}
		num, den := b.PeriodsPerYear()
		if num <= 0 || den <= 0 {
			t.Fatalf("periods per year %d/%d for %+v", num, den, b)
		}
		if annual, monthly, err := NormalizedCost(spent, b); err != nil {
			if !errors.Is(err, money.ErrOverflow) {
				t.Fatalf("NormalizedCost error %v", err)
			}
		} else if (annual < 0) != (spent < 0) && annual != 0 || (monthly < 0) != (spent < 0) && monthly != 0 {
			t.Fatalf("sign flipped: %d %d from %d", annual, monthly, spent)
		}
		next := today.AddDate(0, 0, int(days%1000))
		prev := PreviousRenewal(b, next)
		if !prev.Before(next) {
			t.Fatalf("previous renewal %s not before %s (%+v)", prev, next, b)
		}
		rule := RenewalRule(b, today, next)
		if _, _, err := RenewalSpend(limit, rule, today, today.AddDate(0, 0, 400), 50); err != nil && !errors.Is(err, money.ErrOverflow) {
			t.Fatalf("RenewalSpend error %v", err)
		}
	})
}
