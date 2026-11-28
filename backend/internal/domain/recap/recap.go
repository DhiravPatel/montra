// Package recap holds the deterministic rules of Year in Review
// (docs/WAVE3_FEATURES.md §8, ADR-065): recap periods (calendar year,
// financial year April–March, and any month) with their availability
// dates, no-spend days and the longest streak, the biggest and quietest
// month, the savings rate, which sections are shown, and when the recap
// notifications are due. It does no I/O; every figure it is given comes
// from the person's own records through the Analytics code paths.
//
// Dates are calendar dates: midnight UTC values whose year, month and day
// are the person's local date (the ledger's local_date).
package recap

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"time"

	"montra/backend/internal/domain/money"
)

// Period kinds.
const (
	KindYear   = "calendar_year"
	KindFY     = "financial_year"
	KindMonth  = "month"
	MinYear    = 2000
	MaxYear    = 2100
	fyMonth    = time.April
	yearOpens  = time.December // a calendar year's recap opens on 1 December of that year
	fyOpens    = time.March    // a financial year's recap opens on 1 March, its last month
	notifyHour = 9             // notifications go out from 9:00 local time
)

// ErrBadPeriod is returned for a period key that is not YYYY, FYYYYY or
// YYYY-MM within the supported years.
var ErrBadPeriod = errors.New("use 2026 (calendar year), FY2026 (April 2026 to March 2027) or 2026-10 (a month)")

var keyRe = regexp.MustCompile(`^(FY)?([0-9]{4})(?:-([0-9]{2}))?$`)

// Period is a recap period.
type Period struct {
	Kind  string
	Year  int        // the calendar year, the financial year's start year, or the month's year
	Month time.Month // months only
}

// Year returns the calendar-year period.
func Year(y int) Period { return Period{Kind: KindYear, Year: y} }

// FY returns the financial year starting in April of y.
func FY(y int) Period { return Period{Kind: KindFY, Year: y} }

// Month returns the month period.
func Month(y int, m time.Month) Period { return Period{Kind: KindMonth, Year: y, Month: m} }

// Parse reads a period key: "2026", "FY2026" or "2026-10".
func Parse(key string) (Period, error) {
	m := keyRe.FindStringSubmatch(key)
	if m == nil {
		return Period{}, ErrBadPeriod
	}
	y, _ := strconv.Atoi(m[2])
	if y < MinYear || y > MaxYear {
		return Period{}, ErrBadPeriod
	}
	switch {
	case m[1] != "" && m[3] != "":
		return Period{}, ErrBadPeriod
	case m[1] != "":
		return FY(y), nil
	case m[3] != "":
		mo, _ := strconv.Atoi(m[3])
		if mo < 1 || mo > 12 {
			return Period{}, ErrBadPeriod
		}
		return Month(y, time.Month(mo)), nil
	}
	return Year(y), nil
}

// Key is the period's stable key ("2026", "FY2026", "2026-10").
func (p Period) Key() string {
	switch p.Kind {
	case KindFY:
		return fmt.Sprintf("FY%04d", p.Year)
	case KindMonth:
		return fmt.Sprintf("%04d-%02d", p.Year, int(p.Month))
	}
	return fmt.Sprintf("%04d", p.Year)
}

// Label is the period's English label ("2026", "FY 2026-27",
// "October 2026"); clients localize from the kind, year and month.
func (p Period) Label() string {
	switch p.Kind {
	case KindFY:
		return fmt.Sprintf("FY %04d-%02d", p.Year, (p.Year+1)%100)
	case KindMonth:
		return fmt.Sprintf("%s %04d", p.Month, p.Year)
	}
	return fmt.Sprintf("%04d", p.Year)
}

// Bounds returns the period's first and last dates (inclusive).
func (p Period) Bounds() (from, to time.Time) {
	switch p.Kind {
	case KindFY:
		from = Date(p.Year, fyMonth, 1)
		return from, from.AddDate(1, 0, -1)
	case KindMonth:
		from = Date(p.Year, p.Month, 1)
		return from, from.AddDate(0, 1, -1)
	}
	from = Date(p.Year, time.January, 1)
	return from, from.AddDate(1, 0, -1)
}

// AvailableFrom is the first date the recap can be opened: 1 December for
// a calendar year, 1 March (its last month) for a financial year, and the
// 1st of the next month for a month.
func (p Period) AvailableFrom() time.Time {
	switch p.Kind {
	case KindFY:
		return Date(p.Year+1, fyOpens, 1)
	case KindMonth:
		return Date(p.Year, p.Month, 1).AddDate(0, 1, 0)
	}
	return Date(p.Year, yearOpens, 1)
}

// Available reports whether the recap can be opened on today.
func (p Period) Available(today time.Time) bool { return !today.Before(p.AvailableFrom()) }

// Complete reports whether the period has ended by today.
func (p Period) Complete(today time.Time) bool {
	_, to := p.Bounds()
	return today.After(to)
}

// Date builds a calendar date (midnight UTC).
func Date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// Day truncates t to its calendar date as written (its own location).
func Day(t time.Time) time.Time { return Date(t.Year(), t.Month(), t.Day()) }

// Today is the person's local date at now in loc (UTC when nil).
func Today(now time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	return Day(now.In(loc))
}

// DateString formats a calendar date as YYYY-MM-DD.
func DateString(t time.Time) string { return t.Format("2006-01-02") }

// ParseDate reads YYYY-MM-DD as a calendar date.
func ParseDate(s string) (time.Time, error) { return time.Parse("2006-01-02", s) }

// ---------------------------------------------------------------- periods

// Periods lists the recaps that can be opened on today, newest first:
// calendar years and financial years from the year of first (the person's
// first recorded transaction) and the months of the last 24 that are not
// before first's month. Nothing is listed without a first transaction.
func Periods(today time.Time, first *time.Time) (years, fys, months []Period) {
	years, fys, months = []Period{}, []Period{}, []Period{}
	if first == nil {
		return
	}
	f := Day(*first)
	for y := today.Year(); y >= f.Year() && y >= MinYear; y-- {
		if p := Year(y); p.Available(today) {
			years = append(years, p)
		}
	}
	for y := today.Year(); y >= f.Year()-1 && y >= MinYear; y-- {
		p := FY(y)
		if _, to := p.Bounds(); p.Available(today) && !to.Before(f) {
			fys = append(fys, p)
		}
	}
	m := Date(today.Year(), today.Month(), 1).AddDate(0, -1, 0)
	firstMonth := Date(f.Year(), f.Month(), 1)
	for i := 0; i < 24 && !m.Before(firstMonth) && m.Year() >= MinYear; i++ {
		months = append(months, Month(m.Year(), m.Month()))
		m = m.AddDate(0, -1, 0)
	}
	return
}

// Featured is the recap the app leads with on today: the calendar year
// itself in December, the previous calendar year in January, and the
// previous month otherwise.
func Featured(today time.Time) Period {
	switch today.Month() {
	case time.December:
		return Year(today.Year())
	case time.January:
		return Year(today.Year() - 1)
	}
	m := Date(today.Year(), today.Month(), 1).AddDate(0, -1, 0)
	return Month(m.Year(), m.Month())
}

// DashboardSeason reports whether the dashboard card shows without being
// pinned: 1 December to 31 January.
func DashboardSeason(today time.Time) bool {
	return today.Month() == time.December || today.Month() == time.January
}

// ---------------------------------------------------------------- notifications

// YearlyDue returns the calendar year whose recap notification is due at
// localNow: from 9:00 on 1 January for the year just ended. A worker that
// was down catches up until 7 January; the sent-marker keeps it to one.
func YearlyDue(localNow time.Time) (Period, bool) {
	if localNow.Month() != time.January || localNow.Day() > 7 || (localNow.Day() == 1 && localNow.Hour() < notifyHour) {
		return Period{}, false
	}
	return Year(localNow.Year() - 1), true
}

// MonthlyDue returns the month whose recap notification is due at
// localNow: from 9:00 on the 1st for the previous month, catching up until
// the 3rd.
func MonthlyDue(localNow time.Time) (Period, bool) {
	if localNow.Day() > 3 || (localNow.Day() == 1 && localNow.Hour() < notifyHour) {
		return Period{}, false
	}
	m := Date(localNow.Year(), localNow.Month(), 1).AddDate(0, -1, 0)
	return Month(m.Year(), m.Month()), true
}

// ---------------------------------------------------------------- no-spend days

// NoSpend is the no-spend figure of a period.
type NoSpend struct {
	From, To      time.Time // the days counted: the period, from the first tracked day, up to today
	TrackedDays   int       // days counted
	SpendDays     int       // days with spending
	Days          int       // no-spend days (TrackedDays − SpendDays)
	LongestStreak int       // the longest run of consecutive no-spend days
	StreakFrom    time.Time // its first day (the earliest such run)
	StreakTo      time.Time // its last day
}

// CountNoSpend counts the no-spend days of [from, to]: days on which no
// expense was recorded. Only days that have happened (up to today) and
// that are on or after the person's first tracked day count. spend lists
// the days with an expense in any currency (transfers and other movements
// are never spending). ok is false when nothing can be counted: no tracked
// days, or no spending at all (a period with no expenses is no data, not
// a no-spend record).
func CountNoSpend(from, to, today time.Time, firstTracked *time.Time, spend []time.Time) (NoSpend, bool) {
	from, to, today = Day(from), Day(to), Day(today)
	if firstTracked == nil {
		return NoSpend{}, false
	}
	if f := Day(*firstTracked); f.After(from) {
		from = f
	}
	if today.Before(to) {
		to = today
	}
	if to.Before(from) {
		return NoSpend{}, false
	}
	days := map[time.Time]bool{}
	for _, d := range spend {
		d = Day(d)
		if !d.Before(from) && !d.After(to) {
			days[d] = true
		}
	}
	n := NoSpend{From: from, To: to, SpendDays: len(days)}
	run := 0
	var runStart time.Time
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		n.TrackedDays++
		if days[d] {
			run = 0
			continue
		}
		if run == 0 {
			runStart = d
		}
		run++
		if run > n.LongestStreak {
			n.LongestStreak, n.StreakFrom, n.StreakTo = run, runStart, d
		}
	}
	n.Days = n.TrackedDays - n.SpendDays
	if n.SpendDays == 0 || n.Days == 0 {
		return n, false
	}
	return n, true
}

// ---------------------------------------------------------------- money

// SavingsRateBP is (income − net expense) / income in basis points, as
// Analytics computes savings_rate_bp; ok is false without income.
func SavingsRateBP(income, netExpense int64) (int64, bool) {
	if income <= 0 {
		return 0, false
	}
	return money.PercentBasisPoints(income-netExpense, income), true
}

// MonthAmount is one month's net spending in one currency.
type MonthAmount struct {
	Month time.Time // the month's first day
	Minor int64
}

// BiggestQuietest picks the month with the most and the least net spending
// among months with spending (net expense above zero); ties go to the
// earlier month. ok is false with fewer than two such months.
func BiggestQuietest(months []MonthAmount) (biggest, quietest MonthAmount, ok bool) {
	var ms []MonthAmount
	for _, m := range months {
		if m.Minor > 0 {
			ms = append(ms, m)
		}
	}
	if len(ms) < 2 {
		return MonthAmount{}, MonthAmount{}, false
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].Month.Before(ms[j].Month) })
	biggest, quietest = ms[0], ms[0]
	for _, m := range ms[1:] {
		if m.Minor > biggest.Minor {
			biggest = m
		}
		if m.Minor < quietest.Minor {
			quietest = m
		}
	}
	return biggest, quietest, true
}

// ---------------------------------------------------------------- sections

// Section keys in story order.
const (
	SectionMoney          = "money"
	SectionCategories     = "top_categories"
	SectionMerchants      = "top_merchants"
	SectionMonths         = "months"
	SectionNoSpend        = "no_spend"
	SectionSubscriptions  = "subscriptions"
	SectionGoals          = "goals"
	SectionThinkTwice     = "think_twice"
	SectionGroups         = "groups"
	SectionCashDrawer     = "cash_drawer"
	SectionLoanInterest   = "loan_interest"
	SectionCardInterest   = "card_interest"
	SectionNetWorth       = "net_worth"
	SectionReimbursements = "reimbursements"
)

// Sections lists every section in story order.
func Sections() []string {
	return []string{SectionMoney, SectionCategories, SectionMerchants, SectionMonths, SectionNoSpend, SectionSubscriptions, SectionGoals,
		SectionThinkTwice, SectionGroups, SectionCashDrawer, SectionLoanInterest, SectionCardInterest, SectionNetWorth, SectionReimbursements}
}

// Visible returns the sections that have data, in story order. A section
// with no data is hidden: never shown as zero and never filled with
// sample data.
func Visible(has map[string]bool) []string {
	out := []string{}
	for _, s := range Sections() {
		if has[s] {
			out = append(out, s)
		}
	}
	return out
}

// TopN keeps the first n items of each currency of a list already ordered
// by currency and rank, dropping items whose amount is not positive.
func TopN[T any](items []T, n int, currency func(T) string, amount func(T) int64) []T {
	out := []T{}
	count := map[string]int{}
	for _, it := range items {
		c := currency(it)
		if amount(it) <= 0 || count[c] >= n {
			continue
		}
		count[c]++
		out = append(out, it)
	}
	return out
}
