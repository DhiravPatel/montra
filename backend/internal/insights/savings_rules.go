package insights

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
)

// Savings opportunities grounded only in the user's own records (SAV-001).
// Each one cites the records it is based on, shows its arithmetic and never
// mentions investments.

// Thresholds of the savings opportunities.
const (
	categoryRisePct      = 30   // last month at least 30% above the usual month
	minSavingMinor       = 1000 // ignore opportunities under 1000 minor units a month
	billRisePct          = 5    // a bill at least 5% above the previous payment
	minFeePayments       = 2    // fee payments in the 3 months before a suggestion
	savingsMonths        = 3    // months compared by the category and fee rules
	maxEvidenceTxns      = 10   // transactions cited per suggestion
	overlapMinSubs       = 2    // renewing subscriptions in one category
	recentPaymentDays    = 35   // the latest bill payment is this recent
	feeCategoryPattern   = `\m(fee|fees|charge|charges|penalty|penalties)\M`
	notFeeCategoryPrefix = `\mtax`
)

func horizonParams(sv SavingsDTO, params map[string]any) map[string]any {
	params["monthly"] = sv.Monthly
	params["six_months"] = sv.Horizon[1].Amount
	params["twelve_months"] = sv.Horizon[2].Amount
	return params
}

// overlappingSubscriptions: two or more renewing subscriptions in the same
// category and currency may do the same job. The saving claimed is only
// the cheapest one's monthly equivalent (cancelling even one of them).
func overlappingSubscriptions(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ time.Time) ([]candidate, error) {
	subs, err := activeSubscriptions(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	type key struct {
		cat uuid.UUID
		cur string
	}
	groups := map[key][]subscriptionRow{}
	var order []key
	for _, x := range subs {
		if x.category == nil {
			continue
		}
		k := key{*x.category, x.cur}
		if groups[k] == nil {
			order = append(order, k)
		}
		groups[k] = append(groups[k], x)
	}
	var out []candidate
	for _, k := range order {
		list := groups[k]
		if len(list) < overlapMinSubs {
			continue
		}
		c, err := overlapCandidate(k.cat, k.cur, list)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func overlapCandidate(cat uuid.UUID, cur string, list []subscriptionRow) (candidate, error) {
	b := newSavings(cur, ProjectionSaving)
	monthlies := make([]int64, 0, len(list))
	ids := make([]string, 0, len(list))
	cheapest := -1
	for i, x := range list {
		num, den := x.monthlyRatio()
		b.input("subscription_price", x.amount, ref("subscription", x.id), x.inputParams())
		m, err := b.ratio("monthly_equivalent", x.amount, num, den, map[string]any{"name": x.name, "subscription_id": x.id})
		if err != nil {
			return candidate{}, err
		}
		if cheapest < 0 || m < monthlies[cheapest] {
			cheapest = i
		}
		monthlies = append(monthlies, m)
		ids = append(ids, x.id.String())
	}
	total := b.sum("monthly_total", monthlies)
	b.minimum("saving", monthlies)
	low := list[cheapest]
	num, den := low.monthlyRatio()
	b.rate(low.amount, num, den, ref("subscription", low.id))
	catName := low.categoryName
	b.assume("overlap_by_category_only", map[string]any{"category_name": catName, "category_id": cat}).
		assume("cancel_cheapest_only", map[string]any{"name": low.name, "subscription_id": low.id}).
		assume("monthly_equivalent_from_billing_frequency", nil).assume("prices_as_recorded", nil).assume("no_price_changes", nil)
	b.tradeOff("services_may_differ", nil).tradeOff("lose_access_to_service", map[string]any{"name": low.name}).
		tradeOff("shared_plan_unknown", nil).tradeOff("cancellation_fees_unknown", nil).tradeOff("stops_future_renewals_only", nil)
	sv, err := b.build()
	if err != nil {
		return candidate{}, err
	}
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	sum := sha256.Sum256([]byte(strings.Join(sorted, ",")))
	params := horizonParams(sv, map[string]any{"category_id": cat, "category_name": catName, "count": len(list), "monthly_total": moneyOf(total, cur),
		"cheapest_name": low.name, "cheapest_subscription_id": low.id})
	return candidate{kind: "savings", subtype: "overlapping_subscriptions", severity: "info", confidence: 0.6, scope: cat.String(),
		title: fmt.Sprintf("%d %s subscriptions may overlap", len(list), catName),
		body: fmt.Sprintf("You have %d renewing subscriptions in %s costing %s a month together. If they do the same job, cancelling even the cheapest "+
			"(%s) would save about %s a month, %s over 12 months. Only you know whether they overlap; Montra does not cancel anything for you.",
			len(list), catName, fmtMoney(total, cur), low.name, fmtMoney(sv.Monthly.AmountMinor, cur), fmtMoney(sv.Horizon[2].Amount.AmountMinor, cur)),
		evidence: map[string]any{"category_id": cat, "subscription_ids": ids, "count": len(list), "monthly_total": fmtMoney(total, cur),
			"monthly": fmtMoney(sv.Monthly.AmountMinor, cur), "rule": "at least 2 renewing subscriptions in the same category and currency", "savings": sv},
		params:      params,
		fingerprint: "overlapping_subscriptions:" + cat.String() + ":" + hex.EncodeToString(sum[:12])}, nil
}

// monthTotals is net spending (refunds subtracted) per category and
// currency in each month of a range.
type monthTotals map[string]int64 // "YYYY-MM" → total

type catCur struct {
	cat  uuid.UUID
	cur  string
	name string
}

// categoryMonths loads net spending per category, currency and month for
// months [from, to] (first days), optionally only some categories.
func categoryMonths(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time, only []uuid.UUID) ([]catCur, map[catCur]monthTotals, error) {
	rows, err := tx.Query(ctx, `select t.category_id, t.currency, c.name, to_char(date_trunc('month', t.local_date), 'YYYY-MM'), sum(`+expenseExpr+`)::bigint
		from `+finance.SQLCategoryLines+` t join categories c on c.id = t.category_id
		where t.user_id = $1 and t.status = 'posted' and t.deleted_at is null and t.category_id is not null
		and t.local_date >= $2::date and t.local_date < ($3::date + interval '1 month')::date
		and ($4::uuid[] is null or t.category_id = any($4))
		group by 1, 2, 3, 4 order by 2, 3, 1, 4`, uid, from, to, only)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var order []catCur
	out := map[catCur]monthTotals{}
	for rows.Next() {
		var k catCur
		var m string
		var v int64
		if err := rows.Scan(&k.cat, &k.cur, &k.name, &m, &v); err != nil {
			return nil, nil, err
		}
		if out[k] == nil {
			out[k] = monthTotals{}
			order = append(order, k)
		}
		out[k][m] = v
	}
	return order, out, rows.Err()
}

// monthTransactions cites the largest expenses of a category and currency
// in a range of days.
func monthTransactions(ctx context.Context, tx pgx.Tx, uid, cat uuid.UUID, cur string, from, to time.Time) ([]string, int, error) {
	rows, err := tx.Query(ctx, `select id from `+finance.SQLCategoryLines+` t where user_id = $1 and category_id = $2 and currency = $3 and type = 'expense'
		and status = 'posted' and deleted_at is null and local_date between $4 and $5 order by amount_minor desc, local_date desc, id`, uid, cat, cur, from, to)
	if err != nil {
		return nil, 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, 0, err
	}
	out := make([]string, 0, min(len(ids), maxEvidenceTxns))
	for i, id := range ids {
		if i == maxEvidenceTxns {
			break
		}
		out = append(out, id.String())
	}
	return out, len(ids), nil
}

// aboveMedian decides whether last month is well above the usual month
// (the median of the three before, each with spending), returning the
// usual month and the excess.
func aboveMedian(last int64, prior []int64) (usual, excess int64, ok bool) {
	for _, v := range prior {
		if v <= 0 {
			return 0, 0, false
		}
	}
	usual = medianOf(prior)
	excess = last - usual
	if usual <= 0 || last*100 < usual*(100+categoryRisePct) || excess < minSavingMinor {
		return usual, excess, false
	}
	return usual, excess, true
}

// categoryAboveMedian: a category whose last full month was at least 30%
// above its own usual month (the median of the 3 months before). The
// saving is returning to the usual month. A month that is normal for the
// time of year (seasonality) is skipped.
func categoryAboveMedian(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today time.Time) ([]candidate, error) {
	first, err := firstActivity(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	last := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	order, totals, err := categoryMonths(ctx, tx, uid, last.AddDate(0, -savingsMonths, 0), last, nil)
	if err != nil {
		return nil, err
	}
	lastKey := last.Format("2006-01")
	var out []candidate
	for _, k := range order {
		t := totals[k]
		priorMonths := make([]string, 0, savingsMonths)
		prior := make([]int64, 0, savingsMonths)
		for i := savingsMonths; i >= 1; i-- {
			m := last.AddDate(0, -i, 0).Format("2006-01")
			priorMonths = append(priorMonths, m)
			prior = append(prior, t[m])
		}
		usual, excess, ok := aboveMedian(t[lastKey], prior)
		if !ok {
			continue
		}
		cat := k.cat
		season := insufficient(first[k.cur], last)
		if yearsCovered(first[k.cur], last) > 0 {
			earlier, err := sameMonthEarlierYears(ctx, tx, uid, k.cur, &cat, last)
			if err != nil {
				return nil, err
			}
			season = seasonalMonth(k.cur, t[lastKey], usual, last, first[k.cur], earlier)
		}
		if season.seasonal {
			continue
		}
		end := last.AddDate(0, 1, -1)
		ids, n, err := monthTransactions(ctx, tx, uid, cat, k.cur, last, end)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			continue // never suggest without a transaction to show
		}
		b := newSavings(k.cur, ProjectionSaving)
		catRef := ref("category", cat)
		b.input("month_total", t[lastKey], catRef, map[string]any{"month": lastKey, "category_name": k.name})
		for i, m := range priorMonths {
			b.input("usual_month_total", prior[i], catRef, map[string]any{"month": m, "category_name": k.name})
		}
		b.median("usual_month", prior)
		b.subtract("saving", t[lastKey], usual)
		b.rate(excess, 1, 1, catRef)
		b.assume("usual_is_median_of_months", map[string]any{"months": savingsMonths}).assume("spending_returns_to_usual", nil)
		b.tradeOff("spending_less_means_doing_without", nil).tradeOff("one_off_costs_may_explain", map[string]any{"month": lastKey})
		sv, err := b.build()
		if err != nil {
			return nil, err
		}
		bp := money.PercentBasisPoints(excess, usual)
		start := last
		params := horizonParams(sv, map[string]any{"category_id": cat, "category_name": k.name, "month": lastKey, "month_total": moneyOf(t[lastKey], k.cur),
			"usual_month": moneyOf(usual, k.cur), "months_compared": savingsMonths, "percent": money.FormatExp(bp, 2), "percent_bp": bp})
		out = append(out, candidate{kind: "savings", subtype: "category_above_median", severity: "info", confidence: 0.6, scope: cat.String(),
			title: k.name + " spending rose above your usual month",
			body: fmt.Sprintf("In %s you spent %s on %s, %s%% above your usual %s (median of the %d months before). Spending your usual amount "+
				"would mean about %s less a month, %s over 12 months. Based on past months only; one-off costs may explain it.",
				last.Format("January 2006"), fmtMoney(t[lastKey], k.cur), k.name, money.FormatExp(bp, 2), fmtMoney(usual, k.cur), savingsMonths,
				fmtMoney(sv.Monthly.AmountMinor, k.cur), fmtMoney(sv.Horizon[2].Amount.AmountMinor, k.cur)),
			evidence: map[string]any{"category_id": cat, "transaction_ids": ids, "transaction_count": n, "month_total": fmtMoney(t[lastKey], k.cur),
				"usual_month": fmtMoney(usual, k.cur), "months_compared": savingsMonths, "rule": "last month at least 30% above the median of the 3 months before",
				"savings": sv, "seasonality": season.note},
			params:      params,
			fingerprint: "category_above_median:" + cat.String() + ":" + k.cur + ":" + lastKey, start: &start, end: &end})
	}
	return out, nil
}

// recurringMonthlyFactor converts one occurrence of a recurring rule to a month.
func recurringMonthlyFactor(freq string, n int64, unit string) (int64, int64) {
	switch freq {
	case "daily":
		return 365, 12
	case "biweekly":
		return 26, 12
	case "bimonthly":
		return 1, 2
	case "custom":
		return monthlyFactor("", n, unit)
	}
	return monthlyFactor(freq, n, unit)
}

// recurringBillIncrease: the latest payment of a fixed-amount bill or
// recurring expense is at least 5% above the payment before it. The saving
// is the increase as a monthly figure, if the earlier amount can be had
// again (a plan or provider change); variable bills are skipped.
func recurringBillIncrease(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today time.Time) ([]candidate, error) {
	rows, err := tx.Query(ctx, `with linked as (
			select t.recurring_rule_id rid, t.id, t.amount_minor, t.currency, t.local_date,
				row_number() over (partition by t.recurring_rule_id order by t.local_date desc, t.created_at desc) rn
			from transactions t join recurring_rules r on r.id = t.recurring_rule_id
			where t.user_id = $1 and r.user_id = $1 and r.group_id is null and r.status = 'active' and not r.amount_is_variable
			and r.kind in ('expense','bill') and t.deleted_at is null and t.status = 'posted' and t.type = 'expense'
			and t.local_date >= $2::date - 400)
		select l.rid, r.name, r.frequency, r.interval_count, coalesce(r.interval_unit, ''), l.id, l.amount_minor, l.currency, l.local_date,
			p.id, p.amount_minor, p.local_date
		from linked l join linked p on p.rid = l.rid and p.rn = 2 and p.currency = l.currency join recurring_rules r on r.id = l.rid
		where l.rn = 1 and l.local_date >= $2::date - $3::int
		order by l.local_date, l.id`, uid, today, recentPaymentDays)
	if err != nil {
		return nil, err
	}
	type found struct {
		rid, latest, previous uuid.UUID
		name, freq, unit, cur string
		count                 int16
		amt, prev             int64
		d, pd                 time.Time
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (found, error) {
		var f found
		err := r.Scan(&f.rid, &f.name, &f.freq, &f.count, &f.unit, &f.latest, &f.amt, &f.cur, &f.d, &f.previous, &f.prev, &f.pd)
		return f, err
	})
	if err != nil {
		return nil, err
	}
	var out []candidate
	for _, f := range list {
		if f.prev <= 0 || f.amt <= f.prev || (f.amt-f.prev)*100 < f.prev*billRisePct {
			continue
		}
		c, err := billIncreaseCandidate(f.rid, f.latest, f.previous, f.name, f.freq, f.unit, f.cur, int64(max(f.count, 1)), f.amt, f.prev, f.d, f.pd)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func billIncreaseCandidate(rid, latest, previous uuid.UUID, name, freq, unit, cur string, count, amt, prev int64, d, pd time.Time) (candidate, error) {
	b := newSavings(cur, ProjectionSaving)
	b.input("payment", amt, ref("transaction", latest), map[string]any{"local_date": finance.LocalDateString(d), "name": name})
	b.input("previous_payment", prev, ref("transaction", previous), map[string]any{"local_date": finance.LocalDateString(pd), "name": name})
	increase := b.subtract("increase", amt, prev)
	num, den := recurringMonthlyFactor(freq, count, unit)
	params := map[string]any{"frequency": freq}
	if freq == "custom" {
		params["interval_count"], params["interval_unit"] = count, unit
	}
	if _, err := b.ratio("monthly_equivalent", increase, num, den, params); err != nil {
		return candidate{}, err
	}
	b.rate(increase, num, den, ref("recurring_rule", rid))
	b.assume("earlier_amount_obtainable", nil).assume("increase_continues", nil).assume("monthly_equivalent_from_frequency", params)
	b.tradeOff("switching_provider_effort", nil).tradeOff("lower_plan_fewer_features", nil).tradeOff("cancellation_fees_unknown", nil)
	sv, err := b.build()
	if err != nil {
		return candidate{}, err
	}
	bp := money.PercentBasisPoints(increase, prev)
	p := horizonParams(sv, map[string]any{"recurring_rule_id": rid, "name": name, "transaction_id": latest, "amount": moneyOf(amt, cur),
		"previous_amount": moneyOf(prev, cur), "local_date": finance.LocalDateString(d), "previous_date": finance.LocalDateString(pd),
		"increase": moneyOf(increase, cur), "percent": money.FormatExp(bp, 2), "percent_bp": bp})
	return candidate{kind: "savings", subtype: "recurring_bill_increase", severity: "info", confidence: 0.7, scope: rid.String(),
		title: name + " went up",
		body: fmt.Sprintf("%s was %s on %s, up from %s on %s (%s%% more). If you can get the earlier amount again, for example by changing plan "+
			"or provider, that is about %s a month, %s over 12 months.", name, fmtMoney(amt, cur), finance.LocalDateString(d), fmtMoney(prev, cur),
			finance.LocalDateString(pd), money.FormatExp(bp, 2), fmtMoney(sv.Monthly.AmountMinor, cur), fmtMoney(sv.Horizon[2].Amount.AmountMinor, cur)),
		evidence: map[string]any{"recurring_rule_id": rid, "transaction_ids": []string{previous.String(), latest.String()}, "amount": fmtMoney(amt, cur),
			"previous_amount": fmtMoney(prev, cur), "increase": fmtMoney(increase, cur), "rule": "latest payment at least 5% above the previous one",
			"savings": sv},
		params:      p,
		fingerprint: "recurring_bill_increase:" + latest.String(), start: &pd, end: &d}, nil
}

// feeCategories are the user's active expense categories named for fees
// or charges (never taxes).
func feeCategories(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `select id from categories where user_id = $1 and status = 'active' and kind in ('expense','both')
		and lower(name) ~ $2 and lower(name) !~ $3 order by name, id`, uid, feeCategoryPattern, notFeeCategoryPrefix)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// feesPaid: fees recorded in a fees category over the last 3 full months.
// The projection is an upper bound (saving_up_to): some fees cannot be
// avoided.
func feesPaid(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today time.Time) ([]candidate, error) {
	cats, err := feeCategories(ctx, tx, uid)
	if err != nil || len(cats) == 0 {
		return nil, err
	}
	last := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	from := last.AddDate(0, -(savingsMonths - 1), 0)
	order, totals, err := categoryMonths(ctx, tx, uid, from, last, cats)
	if err != nil {
		return nil, err
	}
	end := last.AddDate(0, 1, -1)
	var out []candidate
	for _, k := range order {
		ids, n, err := monthTransactions(ctx, tx, uid, k.cat, k.cur, from, end)
		if err != nil {
			return nil, err
		}
		b := newSavings(k.cur, ProjectionSavingUpTo)
		catRef := ref("category", k.cat)
		vals := make([]int64, 0, savingsMonths)
		for i := 0; i < savingsMonths; i++ {
			m := from.AddDate(0, i, 0).Format("2006-01")
			b.input("month_total", totals[k][m], catRef, map[string]any{"month": m, "category_name": k.name})
			vals = append(vals, totals[k][m])
		}
		var total int64
		for _, v := range vals {
			total += v
		}
		if n < minFeePayments || total <= 0 || len(ids) == 0 {
			continue
		}
		b.sum("total", vals)
		if _, err := b.ratio("monthly_average", total, 1, savingsMonths, map[string]any{"months": savingsMonths}); err != nil {
			return nil, err
		}
		b.rate(total, 1, savingsMonths, catRef)
		b.assume("fees_continue_at_average", map[string]any{"months": savingsMonths}).assume("fees_avoidable_unknown", nil)
		b.tradeOff("some_fees_unavoidable", nil).tradeOff("may_need_balance_or_plan_change", nil)
		sv, err := b.build()
		if err != nil {
			return nil, err
		}
		start := from
		lastKey := last.Format("2006-01")
		params := horizonParams(sv, map[string]any{"category_id": k.cat, "category_name": k.name, "count": n, "total": moneyOf(total, k.cur),
			"months_compared": savingsMonths, "from_month": from.Format("2006-01"), "to_month": lastKey})
		out = append(out, candidate{kind: "savings", subtype: "fees_paid", severity: "info", confidence: 0.8, scope: k.cat.String(),
			title: fmt.Sprintf("You paid %s in %s over 3 months", fmtMoney(total, k.cur), k.name),
			body: fmt.Sprintf("%d payments in %s came to %s over the last %d full months, about %s a month. If some can be avoided (for example late "+
				"or ATM fees), you could save up to %s over 12 months; some fees cannot be avoided.", n, k.name, fmtMoney(total, k.cur), savingsMonths,
				fmtMoney(sv.Monthly.AmountMinor, k.cur), fmtMoney(sv.Horizon[2].Amount.AmountMinor, k.cur)),
			evidence: map[string]any{"category_id": k.cat, "transaction_ids": ids, "transaction_count": n, "total": fmtMoney(total, k.cur),
				"months_compared": savingsMonths, "rule": "fees recorded in a fees category over the last 3 full months", "savings": sv},
			params:      params,
			fingerprint: "fees_paid:" + k.cat.String() + ":" + k.cur + ":" + lastKey, start: &start, end: &end})
	}
	return out, nil
}
