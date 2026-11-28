package analytics

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/finance"
)

// WeekCurrency is one currency of "the week in numbers" (Weekly Review,
// docs/FEATURES.md §3.54): the cash-flow totals of the week and of the
// week before (the /analytics/cash-flow rules: posted transactions,
// transfers excluded, refunds reduce spending), its three largest
// spending categories (the /analytics/categories rules, subcategories
// rolled up) and its largest spending transaction. Currencies are never
// added together.
type WeekCurrency struct {
	Currency      string
	Current       CashFlowTotals
	Previous      CashFlowTotals
	TopCategories []CategorySlice
	Largest       *WeekLargest
}

// WeekLargest is the largest spending transaction of a week in one
// currency (an expense, or the person's share of a group expense).
type WeekLargest struct {
	TransactionID uuid.UUID
	LocalDate     string
	Description   *string
	MerchantName  *string
	CategoryName  *string
	Amount        apitypes.Money
}

// weekTopCategories is how many categories the week in numbers shows.
const weekTopCategories = 3

// WeekNumbersInTx computes the week in numbers for uid inside tx (their
// RLS transaction) for the week from..to and the week before
// prevFrom..prevTo (local dates), reusing the analytics scope, cash-flow
// and category code paths so every figure matches the analytics screens
// for the same dates. It saves nothing.
func (s *Service) WeekNumbersInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to, prevFrom, prevTo time.Time) ([]WeekCurrency, error) {
	cur, err := s.newScope(ctx, tx, uid, Filter{From: finance.LocalDateString(from), To: finance.LocalDateString(to)})
	if err != nil {
		return nil, err
	}
	prev, err := s.newScope(ctx, tx, uid, Filter{From: finance.LocalDateString(prevFrom), To: finance.LocalDateString(prevTo)})
	if err != nil {
		return nil, err
	}
	a, err := s.cashFlow(ctx, tx, cur)
	if err != nil {
		return nil, err
	}
	b, err := s.cashFlow(ctx, tx, prev)
	if err != nil {
		return nil, err
	}
	cats, err := s.categories(ctx, tx, cur, true, weekTopCategories, KindExpense)
	if err != nil {
		return nil, err
	}
	largest, err := s.weekLargest(ctx, tx, cur)
	if err != nil {
		return nil, err
	}
	byCur := map[string]*WeekCurrency{}
	get := func(c string) *WeekCurrency {
		x, ok := byCur[c]
		if !ok {
			x = &WeekCurrency{Currency: c, Current: totalsFrom(c, 0, 0, 0, 0), Previous: totalsFrom(c, 0, 0, 0, 0), TopCategories: []CategorySlice{}}
			byCur[c] = x
		}
		return x
	}
	for _, t := range a {
		get(t.Currency).Current = t
	}
	for _, t := range b {
		get(t.Currency).Previous = t
	}
	for _, c := range cats {
		x := get(c.Currency)
		x.TopCategories = append(x.TopCategories, c)
	}
	for c, l := range largest {
		l := l
		get(c).Largest = &l
	}
	out := make([]WeekCurrency, 0, len(byCur))
	for _, x := range byCur {
		out = append(out, *x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out, nil
}

// weekLargest is the largest spending transaction per currency in the
// scope (ties: the latest, then the ID).
func (s *Service) weekLargest(ctx context.Context, tx pgx.Tx, sc *scope) (map[string]WeekLargest, error) {
	rows, err := tx.Query(ctx, `select distinct on (t.currency) t.currency, t.id, t.local_date, t.description, mer.name, c.name, (`+sqlExpense+`)::bigint
		from transactions t join financial_accounts a on a.id = t.account_id left join merchants mer on mer.id = t.merchant_id
		left join categories c on c.id = t.category_id
		where `+sc.clause()+` and t.type in ('expense','group_expense') and (`+sqlExpense+`) > 0
		order by t.currency, (`+sqlExpense+`) desc, t.local_date desc, t.id`, sc.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]WeekLargest{}
	for rows.Next() {
		var cur string
		var l WeekLargest
		var d time.Time
		var amt int64
		if err := rows.Scan(&cur, &l.TransactionID, &d, &l.Description, &l.MerchantName, &l.CategoryName, &amt); err != nil {
			return nil, err
		}
		l.LocalDate, l.Amount = finance.LocalDateString(d), apitypes.M(amt, cur)
		out[cur] = l
	}
	return out, rows.Err()
}
