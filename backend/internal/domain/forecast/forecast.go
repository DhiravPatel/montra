// Package forecast holds the pure projection math shared by goals, budgets
// and subscriptions (spec §8, BE-008): linear and even-pace projections,
// goal completion dates at a saving pace or on a contribution schedule,
// budget spend projected to the end of a period, and subscription renewal
// projections (normalized yearly/monthly cost, renewal rules, spend due in a
// window).
//
// Every amount is an integer in minor units and every division is exact and
// rounded half away from zero through domain/money; nothing here reads the
// clock (callers pass "today") or imports a platform, store or feature
// package. Arithmetic that would leave the int64 range returns
// money.ErrOverflow instead of wrapping.
package forecast

import (
	"errors"
	"time"

	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/recurrence"
)

// Errors returned by the projections (money.ErrOverflow for range errors).
var (
	ErrNoPace        = errors.New("forecast: pace must be positive")
	ErrInvalidPeriod = errors.New("forecast: number of periods must be positive")
)

// MaxHorizonMonths bounds projected dates: a completion more than 100 years
// out is not a forecast anybody can act on, so Goal reports none (and the
// calendar arithmetic stays within time.Time's range).
const MaxHorizonMonths = 1200

// Contribution schedules (goals). Monthly is the default for any other value.
const (
	ScheduleNone     = "none"
	ScheduleWeekly   = "weekly"
	ScheduleBiweekly = "biweekly"
	ScheduleMonthly  = "monthly"
)

// ----------------------------------------------------------------- linear

// AtPace extrapolates a value accumulated over elapsed of total units to
// the full total at the same pace: round(value × total ÷ elapsed). With no
// elapsed time there is no pace yet and the value itself is returned.
func AtPace(value int64, elapsed, total int) (int64, error) {
	if elapsed <= 0 || total <= 0 {
		return value, nil
	}
	return money.MulRatio(value, int64(total), int64(elapsed))
}

// EvenShare is the part of a whole that an even pace reaches after elapsed
// of total units: round(whole × elapsed ÷ total). A non-positive total has
// no share.
func EvenShare(whole int64, elapsed, total int) (int64, error) {
	if total <= 0 {
		return 0, nil
	}
	if elapsed < 0 {
		elapsed = 0
	}
	return money.MulRatio(whole, int64(elapsed), int64(total))
}

// Average divides a total over a number of periods (round half away from
// zero), e.g. the net saved in 90 days ÷ 3 = the recent monthly pace.
func Average(total, periods int64) (int64, error) {
	if periods <= 0 {
		return 0, ErrInvalidPeriod
	}
	return money.MulRatio(total, 1, periods)
}

// PeriodsToReach is the number of whole periods needed to cover remaining
// at perPeriod each (ceiling). Nothing remaining needs no period; without a
// positive pace the target is never reached (ErrNoPace).
func PeriodsToReach(remaining, perPeriod int64) (int64, error) {
	if remaining <= 0 {
		return 0, nil
	}
	if perPeriod <= 0 {
		return 0, ErrNoPace
	}
	return ceilDiv(remaining, perPeriod), nil
}

// RequiredPerPeriod is the amount per period that covers remaining in the
// given number of periods, rounded up to the minor unit so the target is
// met rather than missed by a rounding step. Zero when periods ≤ 0.
func RequiredPerPeriod(remaining, periods int64) int64 {
	if periods <= 0 || remaining <= 0 {
		return 0
	}
	return ceilDiv(remaining, periods)
}

// ceilDiv is ⌈a ÷ b⌉ for a ≥ 0 and b > 0 without the a+b-1 overflow.
func ceilDiv(a, b int64) int64 {
	q, r := a/b, a%b
	if r != 0 {
		q++
	}
	return q
}

// --------------------------------------------------------------- calendar

// DateOnly returns the civil date of t at midnight UTC (dates in Montra are
// local calendar dates stored without a time of day).
func DateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// AddPeriods moves a date forward by n contribution periods of a schedule
// (weekly 7 days, biweekly 14 days, otherwise calendar months). Negative n
// moves backwards.
func AddPeriods(from time.Time, schedule string, n int) time.Time {
	switch schedule {
	case ScheduleWeekly:
		return from.AddDate(0, 0, 7*n)
	case ScheduleBiweekly:
		return from.AddDate(0, 0, 14*n)
	default:
		return from.AddDate(0, n, 0)
	}
}

// AddMonths moves a date by whole months, clamping to the month's end (Mar
// 31 minus one month is Feb 28; Jan 31 plus one month is Feb 28/29).
func AddMonths(d time.Time, months int) time.Time {
	first := time.Date(d.Year(), d.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(d.Day(), last), 0, 0, 0, 0, time.UTC)
}

// MonthsBetween counts whole calendar months from a to b, never fewer
// than 1, so a target inside the current month is still "one month away".
func MonthsBetween(a, b time.Time) int64 {
	m := int64((b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month()))
	if b.Day() < a.Day() {
		m--
	}
	return max(m, 1)
}

// DaysBetween is the number of whole days from a to b (negative when b is
// before a).
func DaysBetween(a, b time.Time) int {
	return int(b.Sub(a).Hours() / 24)
}

// WeeksLeft turns a day count into whole weeks, never fewer than 1.
func WeeksLeft(days int) int64 {
	return max(ceilDiv(int64(max(days, 0)), 7), 1)
}

// ------------------------------------------------------------------- goal

// GoalInput describes a savings goal as of Today (a civil date).
type GoalInput struct {
	Today            time.Time
	RemainingMinor   int64      // target − saved, floored at 0 (0 = achieved)
	MonthlyPaceMinor int64      // recent net saving per month; ≤ 0 = no pace
	PlannedPerPeriod int64      // planned contribution per schedule period; ≤ 0 = none
	Schedule         string     // ScheduleNone disables the planned projection
	TargetDate       *time.Time // optional deadline (civil date)
}

// GoalResult is the goal projection. Pointers are nil when the input gives
// nothing to project (no pace, no plan, no target date).
type GoalResult struct {
	Achieved            bool
	ProjectedCompletion *time.Time // at MonthlyPaceMinor, whole months from Today
	PlannedCompletion   *time.Time // at PlannedPerPeriod on Schedule
	DaysLeft            *int       // to TargetDate (negative when passed)
	RequiredPerMonth    *int64     // to reach the target by TargetDate (rounded up)
	RequiredPerWeek     *int64
	OnTrack             *bool // the earlier of the two completions is on or before TargetDate
}

// Goal projects when a goal completes at the recent pace and on its planned
// schedule, what the deadline requires per month and week, and whether the
// goal is on track. Amounts are exact; no growth, interest or inflation is
// assumed.
func Goal(in GoalInput) (GoalResult, error) {
	today := DateOnly(in.Today)
	out := GoalResult{Achieved: in.RemainingMinor <= 0}
	if out.Achieved {
		return out, nil
	}
	if in.MonthlyPaceMinor > 0 {
		months, err := PeriodsToReach(in.RemainingMinor, in.MonthlyPaceMinor)
		if err != nil {
			return GoalResult{}, err
		}
		out.ProjectedCompletion = completion(today, ScheduleMonthly, months)
	}
	if in.PlannedPerPeriod > 0 && in.Schedule != ScheduleNone {
		periods, err := PeriodsToReach(in.RemainingMinor, in.PlannedPerPeriod)
		if err != nil {
			return GoalResult{}, err
		}
		out.PlannedCompletion = completion(today, in.Schedule, periods)
	}
	if in.TargetDate != nil {
		target := DateOnly(*in.TargetDate)
		days := DaysBetween(today, target)
		out.DaysLeft = &days
		pm := RequiredPerPeriod(in.RemainingMinor, MonthsBetween(today, target))
		pw := RequiredPerPeriod(in.RemainingMinor, WeeksLeft(days))
		out.RequiredPerMonth, out.RequiredPerWeek = &pm, &pw
		best := out.ProjectedCompletion
		if out.PlannedCompletion != nil && (best == nil || out.PlannedCompletion.Before(*best)) {
			best = out.PlannedCompletion
		}
		onTrack := best != nil && !best.After(target)
		out.OnTrack = &onTrack
	}
	return out, nil
}

// completion is today plus n periods of a schedule, or nil beyond
// MaxHorizonMonths.
func completion(today time.Time, schedule string, n int64) *time.Time {
	const maxDays = MaxHorizonMonths * 31
	switch schedule {
	case ScheduleWeekly:
		if n > maxDays/7 {
			return nil
		}
	case ScheduleBiweekly:
		if n > maxDays/14 {
			return nil
		}
	default:
		if n > MaxHorizonMonths {
			return nil
		}
	}
	d := AddPeriods(today, schedule, int(n))
	return &d
}

// ----------------------------------------------------------------- budget

// BudgetProjection is a budget period's spend projected at the current pace.
type BudgetProjection struct {
	ElapsedDays         int   // clamped to [0, TotalDays]
	TotalDays           int   // at least 1
	ExpectedByNowMinor  int64 // even-pace expectation for the elapsed days
	ProjectedMinor      int64 // spent extrapolated to the full period
	ProjectedOverMinor  int64 // projected − limit when positive
	DailyAllowanceMinor int64 // remaining ÷ days left (truncated); 0 on the last day
}

// Budget projects a period's spend to its end at the pace so far and
// derives the daily allowance for the remaining days. limit includes any
// rollover carried in.
func Budget(limit, spent int64, elapsed, total int) (BudgetProjection, error) {
	if total <= 0 {
		total = 1
	}
	elapsed = min(max(elapsed, 0), total)
	p := BudgetProjection{ElapsedDays: elapsed, TotalDays: total}
	var err error
	if p.ExpectedByNowMinor, err = EvenShare(limit, elapsed, total); err != nil {
		return BudgetProjection{}, err
	}
	if p.ProjectedMinor, err = AtPace(spent, elapsed, total); err != nil {
		return BudgetProjection{}, err
	}
	if p.ProjectedMinor > limit {
		p.ProjectedOverMinor = p.ProjectedMinor - limit
	}
	if left := total - elapsed; left > 0 && limit > spent {
		p.DailyAllowanceMinor = (limit - spent) / int64(left)
	}
	return p, nil
}

// --------------------------------------------------------------- renewals

// Billing is a subscription's billing cycle. Interval and Unit apply to the
// "custom" frequency only (every Interval Units; Unit day | week | month |
// year, month when empty).
type Billing struct {
	Frequency string
	Interval  int
	Unit      string
}

// PeriodsPerYear returns the billing cycles per year as the fraction
// num/den (weekly 52, monthly 12, quarterly 4, semiannual 2, yearly 1;
// custom: 365/n days, 52/n weeks, 12/n months, 1/n years).
func (b Billing) PeriodsPerYear() (num, den int64) {
	switch b.Frequency {
	case recurrence.Weekly:
		return 52, 1
	case recurrence.Monthly:
		return 12, 1
	case recurrence.Quarterly:
		return 4, 1
	case recurrence.Semiannual:
		return 2, 1
	case recurrence.Yearly:
		return 1, 1
	}
	n := int64(max(b.Interval, 1))
	switch b.Unit {
	case "day":
		return 365, n
	case "week":
		return 52, n
	case "year":
		return 1, n
	}
	return 12, n
}

// NormalizedCost projects a price per billing cycle to a yearly and a
// monthly cost at the current price (each rounded half away from zero).
func NormalizedCost(amount int64, b Billing) (annual, monthly int64, err error) {
	num, den := b.PeriodsPerYear()
	if annual, err = money.MulRatio(amount, num, den); err != nil {
		return 0, 0, err
	}
	if monthly, err = money.MulRatio(amount, num, den*12); err != nil {
		return 0, 0, err
	}
	return annual, monthly, nil
}

// RenewalRule builds the renewal recurrence anchored at the next renewal
// date. When that date was clamped to a short month's end, the original
// billing day (from the start date) is kept, so Jan 31 renews on Feb 28 and
// then Mar 31.
func RenewalRule(b Billing, start, next time.Time) recurrence.Rule {
	r := recurrence.Rule{Frequency: b.Frequency, Start: DateOnly(next)}
	if b.Frequency == recurrence.Custom {
		r.Interval = max(b.Interval, 1)
		r.Unit = b.Unit
	}
	monthly := b.Frequency == recurrence.Monthly || b.Frequency == recurrence.Quarterly || b.Frequency == recurrence.Semiannual ||
		b.Frequency == recurrence.Yearly || (b.Frequency == recurrence.Custom && (b.Unit == "month" || b.Unit == "year"))
	if monthly {
		lastDay := time.Date(next.Year(), next.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		if next.Day() == lastDay && start.Day() > next.Day() {
			r.ByMonthDay = start.Day()
		}
	}
	return r
}

// PreviousRenewal steps one billing cycle back from a renewal date (month
// steps clamp to the month's end).
func PreviousRenewal(b Billing, next time.Time) time.Time {
	n := max(b.Interval, 1)
	switch b.Frequency {
	case recurrence.Weekly:
		return next.AddDate(0, 0, -7)
	case recurrence.Monthly:
		return AddMonths(next, -1)
	case recurrence.Quarterly:
		return AddMonths(next, -3)
	case recurrence.Semiannual:
		return AddMonths(next, -6)
	case recurrence.Yearly:
		return AddMonths(next, -12)
	}
	switch b.Unit {
	case "day":
		return next.AddDate(0, 0, -n)
	case "week":
		return next.AddDate(0, 0, -7*n)
	case "year":
		return AddMonths(next, -12*n)
	}
	return AddMonths(next, -n)
}

// RenewalSpend counts the renewals of rule due in [from, to] (at most
// limit) and totals their charges at the current price.
func RenewalSpend(amount int64, rule recurrence.Rule, from, to time.Time, limit int) (count int, total int64, err error) {
	due := rule.Between(from, to, limit)
	for range due {
		if total, err = money.Add(total, amount); err != nil {
			return 0, 0, err
		}
	}
	return len(due), total, nil
}
