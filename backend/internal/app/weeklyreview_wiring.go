package app

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/analytics"
	"montra/backend/internal/apitypes"
	"montra/backend/internal/budgets"
	"montra/backend/internal/claims"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/forecast"
	"montra/backend/internal/goals"
	"montra/backend/internal/insights"
	"montra/backend/internal/privacy"
	"montra/backend/internal/receipts"
	"montra/backend/internal/recurring"
	"montra/backend/internal/subscriptions"
	"montra/backend/internal/weeklyreview"
)

// wireWeeklyReview builds the Weekly Review (§3.54, ADR-074) and connects
// it to every feature it lists, without depending on any of them. Each
// task is a provider that reuses the read path of the screen its link
// opens, with the same filter, inside the person's RLS transaction, so the
// count is exactly what that screen shows (acceptance criterion):
//
//   - uncategorized_transactions: finance.CountTransactionsInTx, the
//     GET /transactions filter uncategorized=true&type=expense,income;
//   - old_pending_transactions: the same with status=pending&to=(today − 7);
//   - receipts_to_review: receipts.CountInTx, GET /receipts?status=needs_review;
//   - possible_transfers: finance.TransferSuggestionCountInTx, every
//     suggestion of GET /transactions/transfer-suggestions;
//   - possible_duplicates: insights.CountInTx, GET /insights?subtype=possible_duplicate;
//   - bills_due: Recurring.BillCountInTx, GET /bills?due_within_days=7;
//   - budgets_near_limit: Budgets.CountInTx, GET /budgets?near_limit=true;
//   - subscriptions_renewing: Subs.CountInTx, GET /subscriptions with
//     renews_from/renews_to set to the review week;
//   - goals_behind: Goals.CountInTx, GET /goals?pace=behind;
//   - ious_waiting: LendBorrow.WaitingForMeInTx, the waiting_for_me of
//     GET /lend-borrow/summary shown on the Lend & Borrow home;
//   - claim_drafts: claims.CountInTx, GET /claims?view=open (the Claims
//     screen's default view);
//   - planned_past_due and forecast_low_days: Forecast.SummaryInTx
//     (OpenPlannedPastDue, the "did this happen?" section of the planned
//     items; LowDays, the low days of the forecast), computed once per
//     review.
//
// A feature that is not built adds no task (nil-guarded), so wiring order
// never matters; it runs after every feature it reads. The week in
// numbers comes from analytics.WeekNumbersInTx (in the app only). The data
// export gets the reviews, task marks and settings; account deletion
// removes them.
func wireWeeklyReview(s *Services, d Deps) {
	wr := &weeklyreview.Service{DB: d.DB}
	add := func(code string, fn func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, w weeklyreview.Week) (weeklyreview.TaskCount, error)) {
		wr.Tasks = append(wr.Tasks, weeklyreview.TaskProvider{Code: code, Count: fn})
	}
	if fin := s.Finance; fin != nil {
		add(weeklyreview.TaskUncategorized, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			n, err := fin.CountTransactionsInTx(ctx, tx, uid, finance.ListFilter{Uncategorized: true, Types: []string{"expense", "income"}})
			return weeklyreview.TaskCount{Count: n, Link: "/transactions?type=expense,income&uncategorized=true"}, err
		})
		add(weeklyreview.TaskOldPending, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, w weeklyreview.Week) (weeklyreview.TaskCount, error) {
			to := finance.LocalDateString(w.Today.AddDate(0, 0, -weeklyreview.PendingAgeDays))
			n, err := fin.CountTransactionsInTx(ctx, tx, uid, finance.ListFilter{Status: "pending", To: to})
			return weeklyreview.TaskCount{Count: n, Link: "/transactions?status=pending&to=" + to}, err
		})
	}
	if s.Receipts != nil {
		add(weeklyreview.TaskReceipts, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			n, err := receipts.CountInTx(ctx, tx, uid, "needs_review")
			return weeklyreview.TaskCount{Count: n, Link: "/receipts?status=needs_review"}, err
		})
	}
	if s.Finance != nil {
		add(weeklyreview.TaskTransfers, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			n, err := finance.TransferSuggestionCountInTx(ctx, tx, uid)
			return weeklyreview.TaskCount{Count: n, Link: "/transactions/transfer-suggestions"}, err
		})
	}
	if s.Insights != nil {
		add(weeklyreview.TaskDuplicates, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			n, err := insights.CountInTx(ctx, tx, uid, false, "", "possible_duplicate")
			return weeklyreview.TaskCount{Count: n, Link: "/insights?subtype=possible_duplicate"}, err
		})
	}
	if rs := s.Recurring; rs != nil {
		add(weeklyreview.TaskBillsDue, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			days := weeklyreview.BillsDueWithinDays
			n, err := rs.BillCountInTx(ctx, tx, uid, recurring.BillListFilter{DueWithinDays: &days})
			return weeklyreview.TaskCount{Count: n, Link: "/planning/bills?due_within_days=" + strconv.Itoa(days)}, err
		})
	}
	if bs := s.Budgets; bs != nil {
		add(weeklyreview.TaskBudgets, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			n, err := bs.CountInTx(ctx, tx, uid, budgets.BudgetListFilter{NearLimit: true})
			return weeklyreview.TaskCount{Count: n, Link: "/budgets?near_limit=true"}, err
		})
	}
	if ss := s.Subs; ss != nil {
		add(weeklyreview.TaskRenewals, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, w weeklyreview.Week) (weeklyreview.TaskCount, error) {
			from, to := w.Start, w.End
			n, err := ss.CountInTx(ctx, tx, uid, subscriptions.SubscriptionListFilter{RenewsFrom: &from, RenewsTo: &to})
			q := url.Values{"renews_from": {finance.LocalDateString(from)}, "renews_to": {finance.LocalDateString(to)}}
			return weeklyreview.TaskCount{Count: n, Link: "/subscriptions?" + q.Encode()}, err
		})
	}
	if gs := s.Goals; gs != nil {
		add(weeklyreview.TaskGoalsBehind, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			n, err := gs.CountInTx(ctx, tx, uid, goals.GoalListFilter{Behind: true})
			return weeklyreview.TaskCount{Count: n, Link: "/goals?pace=behind"}, err
		})
	}
	if lb := s.LendBorrow; lb != nil {
		add(weeklyreview.TaskIOUs, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			n, err := lb.WaitingForMeInTx(ctx, tx, uid)
			return weeklyreview.TaskCount{Count: n, Link: "/lend-borrow"}, err
		})
	}
	if s.Claims != nil {
		add(weeklyreview.TaskClaimDrafts, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			n, err := claims.CountInTx(ctx, tx, uid, "open")
			return weeklyreview.TaskCount{Count: n, Link: "/claims"}, err
		})
	}
	if fc := s.Forecast; fc != nil {
		summary := func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (forecast.Summary, error) {
			return weeklyreview.Memo(ctx, "forecast.summary", func() (forecast.Summary, error) { return fc.SummaryInTx(ctx, tx, uid) })
		}
		add(weeklyreview.TaskPlannedPastDue, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			sum, err := summary(ctx, tx, uid)
			return weeklyreview.TaskCount{Count: sum.OpenPlannedPastDue, Link: "/forecast/planned"}, err
		})
		add(weeklyreview.TaskForecastLowDays, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, _ weeklyreview.Week) (weeklyreview.TaskCount, error) {
			sum, err := summary(ctx, tx, uid)
			return weeklyreview.TaskCount{Count: sum.LowDays, Link: "/forecast"}, err
		})
	}
	if an := s.Analytics; an != nil {
		wr.Numbers = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, w weeklyreview.Week) ([]weeklyreview.WeekCurrencyNumbers, error) {
			prevFrom, prevTo := w.Start.AddDate(0, 0, -7), w.Start.AddDate(0, 0, -1)
			cs, err := an.WeekNumbersInTx(ctx, tx, uid, w.Start, w.End, prevFrom, prevTo)
			if err != nil {
				return nil, err
			}
			return weekNumbers(cs), nil
		}
	}
	s.WeeklyReview = wr
	analytics.RegisterWidget("weekly_review")
	if s.Privacy != nil {
		for _, table := range weeklyreview.ExportTables {
			table := table
			s.Privacy.ExportExtra = append(s.Privacy.ExportExtra, privacy.ExportSection{Name: table,
				Rows: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]json.RawMessage, error) {
					return weeklyreview.ExportInTx(ctx, tx, uid, table)
				}})
		}
		s.Privacy.DeletionSteps = append(s.Privacy.DeletionSteps, privacy.DeletionStep{Name: "weekly_review", Run: weeklyreview.DeleteForAccountInTx})
	}
}

// weekNumbers adapts the analytics figures to the review's week in numbers.
func weekNumbers(cs []analytics.WeekCurrency) []weeklyreview.WeekCurrencyNumbers {
	out := make([]weeklyreview.WeekCurrencyNumbers, 0, len(cs))
	for _, c := range cs {
		x := weeklyreview.WeekCurrencyNumbers{Currency: c.Currency, Spending: c.Current.NetExpense, PreviousSpending: c.Previous.NetExpense,
			Income: c.Current.Income, PreviousIncome: c.Previous.Income,
			SpendingChange: moneyDiff(c.Current.NetExpense.AmountMinor, c.Previous.NetExpense.AmountMinor, c.Currency),
			IncomeChange:   moneyDiff(c.Current.Income.AmountMinor, c.Previous.Income.AmountMinor, c.Currency),
			TopCategories:  make([]weeklyreview.WeekCategoryNumbers, 0, len(c.TopCategories))}
		for _, cat := range c.TopCategories {
			x.TopCategories = append(x.TopCategories, weeklyreview.WeekCategoryNumbers{CategoryID: cat.CategoryID, Name: cat.Name, SystemKey: cat.SystemKey,
				Amount: cat.Amount, ShareBP: cat.ShareBP, Link: cat.DrillDownURL})
		}
		if l := c.Largest; l != nil {
			x.Largest = &weeklyreview.WeekLargestTransaction{TransactionID: l.TransactionID, LocalDate: l.LocalDate, Description: l.Description,
				MerchantName: l.MerchantName, CategoryName: l.CategoryName, Amount: l.Amount, Link: "/transactions/" + l.TransactionID.String()}
		}
		out = append(out, x)
	}
	return out
}

// moneyDiff is a − b in cur (amounts of one week are far below the int64
// range; an overflow would be a bug upstream, so it saturates).
func moneyDiff(a, b int64, cur string) apitypes.Money {
	d, err := money.Sub(a, b)
	if err != nil {
		if a > b {
			d = math.MaxInt64
		} else {
			d = math.MinInt64
		}
	}
	return apitypes.M(d, cur)
}
