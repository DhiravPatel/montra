package insights

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
)

// Seasonality (spec §20B.14, ANOM-005): spending that is normal for the
// time of year (a yearly insurance premium, a festival month) is not
// unusual. When the user has at least 12 months of history in the
// currency, a candidate is compared with the same period in up to three
// previous years; if one of them had comparable spending (the candidate is
// at most 25% above it) the candidate is not recorded. With less history
// the rules behave as before. Every recorded anomaly that went through the
// check says what it found (SeasonalityDTO).

const (
	seasonalHistoryMonths = 12 // history needed before seasonality is checked
	seasonalMaxYears      = 3  // earlier years compared
	seasonalWindowDays    = 30 // days either side of the anniversary (transactions)
	seasonalTolerancePct  = 25 // a candidate up to 25% above the earlier period is seasonal
)

// Seasonality codes.
const (
	// SeasonalPattern: the same period in an earlier year had comparable
	// spending, so this is normal for the time of year (the part it applies
	// to is not flagged).
	SeasonalPattern = "seasonal_pattern"
	// AboveSeasonalPattern: earlier years were also high at this time (more
	// than 25% above the usual level), but this is more than 25% above even
	// that.
	AboveSeasonalPattern = "above_seasonal_pattern"
	// NoSeasonalPattern: nothing comparable in the same period of earlier years.
	NoSeasonalPattern = "no_seasonal_pattern"
	// SeasonalHistoryInsufficient: under 12 months of history; not checked.
	SeasonalHistoryInsufficient = "seasonal_history_insufficient"
)

// SeasonalityDTO says how an anomaly compares with the same period in
// earlier years.
type SeasonalityDTO struct {
	Code   string         `json:"code" enum:"seasonal_pattern,above_seasonal_pattern,no_seasonal_pattern,seasonal_history_insufficient"`
	Params map[string]any `json:"params" doc:"history_months, required_months, years_compared, tolerance_percent, window_days, reference (Money: the largest comparable amount found), reference_months (YYYY-MM), reference_transaction_ids, compared (the period the code is about: amount, month or spending)"`
}

// seasonCheck is the outcome of a seasonality comparison.
type seasonCheck struct {
	// seasonal: normal for the time of year; do not flag.
	seasonal bool
	note     *SeasonalityDTO
}

// monthsBetween counts calendar months from a to b (b later).
func monthsBetween(a, b time.Time) int {
	return (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
}

func insufficient(first, at time.Time) seasonCheck {
	hist := 0
	if !first.IsZero() {
		hist = max(monthsBetween(first, at), 0)
	}
	return seasonCheck{note: &SeasonalityDTO{Code: SeasonalHistoryInsufficient,
		Params: map[string]any{"history_months": hist, "required_months": seasonalHistoryMonths}}}
}

// yearsCovered is how many earlier years the history reaches for a month
// (0 when under 12 months of history).
func yearsCovered(first, at time.Time) int {
	if first.IsZero() {
		return 0
	}
	hist := monthsBetween(first, at)
	if hist < seasonalHistoryMonths {
		return 0
	}
	return min(hist/12, seasonalMaxYears)
}

// withinTolerance: current ≤ reference × 125%.
func withinTolerance(current, reference int64) bool {
	return reference > 0 && current*100 <= reference*(100+seasonalTolerancePct)
}

// seasonalMonth judges a month's total (a category, or all spending)
// against the same calendar month in earlier years. prior holds the total
// for each year offset (1 = a year earlier); usual is the non-seasonal
// baseline the rule compared with.
func seasonalMonth(cur string, current, usual int64, month, first time.Time, prior map[int]int64) seasonCheck {
	years := yearsCovered(first, month)
	if years == 0 {
		return insufficient(first, month)
	}
	var best int64
	bestMonth := ""
	months := make([]string, 0, years)
	for y := 1; y <= years; y++ {
		m := month.AddDate(-y, 0, 0).Format("2006-01")
		months = append(months, m)
		if v := prior[y]; v > best {
			best, bestMonth = v, m
		}
	}
	params := map[string]any{"years_compared": years, "reference_months": months, "tolerance_percent": seasonalTolerancePct,
		"reference": moneyOf(best, cur), "compared": moneyOf(current, cur), "month": month.Format("2006-01")}
	if bestMonth != "" {
		params["reference_month"] = bestMonth
	}
	switch {
	case withinTolerance(current, best):
		return seasonCheck{seasonal: true, note: &SeasonalityDTO{Code: SeasonalPattern, Params: params}}
	case best*100 > usual*(100+seasonalTolerancePct):
		// Earlier years were also clearly higher than usual at this time.
		return seasonCheck{note: &SeasonalityDTO{Code: AboveSeasonalPattern, Params: params}}
	}
	return seasonCheck{note: &SeasonalityDTO{Code: NoSeasonalPattern, Params: params}}
}

// priorTxn is an earlier expense in the same category and currency.
type priorTxn struct {
	id     uuid.UUID
	date   time.Time
	amount int64
}

// seasonalTransaction judges one expense against expenses in the same
// category within 30 days of the same date in earlier years. high is the
// level above which an earlier expense was itself large (the 95th
// percentile of the recent baseline).
func seasonalTransaction(cur string, amount, high int64, date, first time.Time, prior []priorTxn) seasonCheck {
	years := yearsCovered(first, date)
	if years == 0 {
		return insufficient(first, date)
	}
	var comparable, large []uuid.UUID
	var best int64
	for y := 1; y <= years; y++ {
		ann := date.AddDate(-y, 0, 0)
		from, to := ann.AddDate(0, 0, -seasonalWindowDays), ann.AddDate(0, 0, seasonalWindowDays)
		for _, p := range prior {
			if p.date.Before(from) || p.date.After(to) {
				continue
			}
			switch {
			case withinTolerance(amount, p.amount):
				comparable = append(comparable, p.id)
			case p.amount > high:
				large = append(large, p.id)
			default:
				continue
			}
			best = max(best, p.amount)
		}
	}
	params := map[string]any{"years_compared": years, "window_days": seasonalWindowDays, "tolerance_percent": seasonalTolerancePct,
		"compared": moneyOf(amount, cur), "local_date": finance.LocalDateString(date)}
	switch {
	case len(comparable) > 0:
		params["reference"] = moneyOf(best, cur)
		params["reference_transaction_ids"] = comparable
		return seasonCheck{seasonal: true, note: &SeasonalityDTO{Code: SeasonalPattern, Params: params}}
	case len(large) > 0:
		params["reference"] = moneyOf(best, cur)
		params["reference_transaction_ids"] = large
		return seasonCheck{note: &SeasonalityDTO{Code: AboveSeasonalPattern, Params: params}}
	}
	return seasonCheck{note: &SeasonalityDTO{Code: NoSeasonalPattern, Params: params}}
}

// firstActivity is the date of the user's earliest posted transaction in
// each currency (the start of their history).
func firstActivity(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (map[string]time.Time, error) {
	rows, err := tx.Query(ctx, `select currency, min(local_date) from transactions where user_id = $1 and status = 'posted' and deleted_at is null
		group by currency`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var cur string
		var d time.Time
		if err := rows.Scan(&cur, &d); err != nil {
			return nil, err
		}
		out[cur] = d
	}
	return out, rows.Err()
}

// sameMonthEarlierYears returns net spending (refunds subtracted) in the
// same calendar month of up to three earlier years, keyed by year offset,
// for one currency and optionally one category.
func sameMonthEarlierYears(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cur string, category *uuid.UUID, month time.Time) (map[int]int64, error) {
	months := make([]time.Time, 0, seasonalMaxYears)
	for y := 1; y <= seasonalMaxYears; y++ {
		months = append(months, month.AddDate(-y, 0, 0))
	}
	rows, err := tx.Query(ctx, `select date_trunc('month', t.local_date)::date, sum(`+expenseExpr+`)::bigint from `+finance.SQLCategoryLines+` t
		where t.user_id = $1 and t.currency = $2 and t.status = 'posted' and t.deleted_at is null and ($3::uuid is null or t.category_id = $3)
		and date_trunc('month', t.local_date)::date = any($4::date[]) group by 1`, uid, cur, category, months)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]int64{}
	for rows.Next() {
		var m time.Time
		var v int64
		if err := rows.Scan(&m, &v); err != nil {
			return nil, err
		}
		out[month.Year()-m.Year()] = v
	}
	return out, rows.Err()
}

// earlierCategoryExpenses lists expenses in a category and currency in the
// windows around the same date in up to three earlier years.
func earlierCategoryExpenses(ctx context.Context, tx pgx.Tx, uid, category uuid.UUID, cur string, date time.Time) ([]priorTxn, error) {
	from := date.AddDate(-seasonalMaxYears, 0, -seasonalWindowDays)
	to := date.AddDate(-1, 0, seasonalWindowDays)
	rows, err := tx.Query(ctx, `select id, local_date, amount_minor from `+finance.SQLCategoryLines+` t where user_id = $1 and category_id = $2 and currency = $3
		and type = 'expense' and status = 'posted' and deleted_at is null and local_date between $4 and $5 order by local_date, id`, uid, category, cur, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []priorTxn
	for rows.Next() {
		var p priorTxn
		if err := rows.Scan(&p.id, &p.date, &p.amount); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
