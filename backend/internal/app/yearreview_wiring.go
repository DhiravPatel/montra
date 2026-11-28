package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/analytics"
	"montra/backend/internal/claims"
	"montra/backend/internal/goals"
	"montra/backend/internal/groups"
	"montra/backend/internal/subscriptions"
	"montra/backend/internal/yearreview"
)

// wireYearReview builds Year in Review (§3.48, ADR-065) and connects it to
// every feature it summarizes without any of them depending on it (or it
// on them):
//   - money in and out, the savings rate, top categories and merchants,
//     the monthly series, unexplained cash and the days with spending come
//     from the Analytics service functions behind /analytics/cash-flow,
//     /analytics/categories and /analytics/merchants (yearReviewLedger),
//     so the recap equals Analytics for the same dates and currency;
//   - subscriptions, goals, Think Twice Kept, groups, loan interest
//     (loans.InterestPaidInTx), net worth (investments.NetWorthChangeInTx)
//     and reimbursements recovered are each feature's own read function.
//
// Credit Card Manager's interest is cardInterest (cards_wiring.go): the
// finance charges tagged as card fees per card and date range; the
// card-interest section stays hidden when there are none. Export and
// deletion are in internal/privacy. Run it after Analytics, Loans,
// Investments, Think Twice and Claims are built.
func wireYearReview(s *Services, d Deps) {
	yr := &yearreview.Service{DB: d.DB, Ledger: yearReviewLedger{an: s.Analytics}, CardInterest: cardInterest{}}
	ln, inv, tt := s.Loans, s.Investments, s.ThinkTwice
	yr.Sources = yearreview.Sources{
		Subscriptions: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]yearreview.CountedFigure, int, error) {
			cs, cancelled, err := subscriptions.PeriodCostInTx(ctx, tx, uid, from, to)
			if err != nil {
				return nil, 0, err
			}
			out := make([]yearreview.CountedFigure, 0, len(cs))
			for _, c := range cs {
				out = append(out, yearreview.CountedFigure{Currency: c.Currency, Minor: c.Minor, Count: c.Payments, Extra: c.Subscriptions})
			}
			return out, cancelled, nil
		},
		GoalsReached: goals.ReachedBetweenInTx,
		Kept: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]yearreview.CountedFigure, error) {
			ks, err := tt.KeptBetweenInTx(ctx, tx, uid, from, to)
			if err != nil {
				return nil, err
			}
			out := make([]yearreview.CountedFigure, 0, len(ks))
			for _, k := range ks {
				out = append(out, yearreview.CountedFigure{Currency: k.Currency, Minor: k.Minor, Count: k.Items})
			}
			return out, nil
		},
		Groups: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) (yearreview.GroupFigures, error) {
			c, err := groups.RecapCountsInTx(ctx, tx, uid, from, to)
			return yearreview.GroupFigures{ExpensesSplit: c.ExpensesSplit, SettleUps: c.SettleUps}, err
		},
		LoanInterest: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]yearreview.CountedFigure, error) {
			ls, err := ln.InterestPaidInTx(ctx, tx, uid, from, to)
			if err != nil {
				return nil, err
			}
			out := make([]yearreview.CountedFigure, 0, len(ls))
			for _, l := range ls {
				out = append(out, yearreview.CountedFigure{Currency: l.Currency, Minor: l.InterestPaid, Count: 1})
			}
			return out, nil
		},
		NetWorth: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) (*yearreview.NetWorthPoint, *yearreview.NetWorthPoint, error) {
			a, b, err := inv.NetWorthChangeInTx(ctx, tx, uid, from, to)
			if err != nil || a == nil || b == nil {
				return nil, nil, err
			}
			return &yearreview.NetWorthPoint{Date: a.Date, Live: a.Live, Totals: a.Totals}, &yearreview.NetWorthPoint{Date: b.Date, Live: b.Live, Totals: b.Totals}, nil
		},
		Recovered: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]yearreview.CountedFigure, error) {
			rs, err := claims.RecoveredBetweenInTx(ctx, tx, uid, from, to)
			if err != nil {
				return nil, err
			}
			out := make([]yearreview.CountedFigure, 0, len(rs))
			for _, r := range rs {
				out = append(out, yearreview.CountedFigure{Currency: r.Currency, Minor: r.Minor, Count: r.Claims})
			}
			return out, nil
		},
	}
	s.YearReview = yr
}

// yearReviewLedger reads Year in Review's Analytics figures through the
// same service functions as the /analytics endpoints, as the caller (the
// identity in ctx), for a custom range in the caller's calendar and the
// caller's reimbursement view (no other filter).
type yearReviewLedger struct{ an *analytics.Service }

var _ yearreview.Ledger = yearReviewLedger{}

func yrFilter(from, to time.Time) analytics.Filter {
	return analytics.Filter{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly)}
}

// CashFlow implements yearreview.Ledger (/analytics/cash-flow with monthly
// buckets).
func (l yearReviewLedger) CashFlow(ctx context.Context, from, to time.Time) (*yearreview.CashFlowFigures, error) {
	r, err := l.an.CashFlow(ctx, yrFilter(from, to), "month")
	if err != nil {
		return nil, err
	}
	out := &yearreview.CashFlowFigures{View: r.ReimbursementView}
	for _, t := range r.Totals {
		x := yearreview.CurrencyTotals{Currency: t.Currency, Income: t.Income.AmountMinor, NetExpense: t.NetExpense.AmountMinor,
			NetCashFlow: t.NetCashFlow.AmountMinor, SavingsRateBP: t.SavingsRateBP, Count: t.TransactionCount}
		if t.UnexplainedCash != nil {
			x.Unexplained = t.UnexplainedCash.AmountMinor
		}
		out.Totals = append(out.Totals, x)
	}
	for _, p := range r.Series {
		m, err := time.Parse(time.DateOnly, p.Bucket)
		if err != nil {
			return nil, err
		}
		out.Months = append(out.Months, yearreview.MonthFigure{Month: m, Currency: p.Currency, NetExpense: p.NetExpense.AmountMinor})
	}
	return out, nil
}

// TopCategories implements yearreview.Ledger (/analytics/categories,
// spending, rolled up to parents).
func (l yearReviewLedger) TopCategories(ctx context.Context, from, to time.Time) ([]yearreview.RankedFigure, error) {
	r, err := l.an.CategoryBreakdown(ctx, yrFilter(from, to), analytics.CategoryOptions{Rollup: true, Kind: analytics.KindExpense})
	if err != nil {
		return nil, err
	}
	out := make([]yearreview.RankedFigure, 0, len(r.Categories))
	for _, c := range r.Categories {
		out = append(out, yearreview.RankedFigure{ID: c.CategoryID, Name: c.Name, SystemKey: c.SystemKey, Color: c.Color, Currency: c.Currency,
			Minor: c.Amount.AmountMinor, Count: c.Count, ShareBP: c.ShareBP})
	}
	return out, nil
}

// TopMerchants implements yearreview.Ledger (/analytics/merchants).
func (l yearReviewLedger) TopMerchants(ctx context.Context, from, to time.Time, limit int) ([]yearreview.RankedFigure, error) {
	r, err := l.an.Merchants(ctx, yrFilter(from, to), limit)
	if err != nil {
		return nil, err
	}
	out := make([]yearreview.RankedFigure, 0, len(r.Merchants))
	for _, m := range r.Merchants {
		out = append(out, yearreview.RankedFigure{ID: m.MerchantID, Name: m.Name, Currency: m.Currency, Minor: m.NetExpense.AmountMinor, Count: m.Count})
	}
	return out, nil
}

// SpendDays implements yearreview.Ledger (analytics.SpendDays: the days
// with gross spending in the cash-flow scope).
func (l yearReviewLedger) SpendDays(ctx context.Context, from, to time.Time) (*yearreview.SpendFigures, error) {
	r, err := l.an.SpendDays(ctx, yrFilter(from, to))
	if err != nil {
		return nil, err
	}
	out := &yearreview.SpendFigures{}
	for _, d := range r.Days {
		t, err := time.Parse(time.DateOnly, d)
		if err != nil {
			return nil, err
		}
		out.Days = append(out.Days, t)
	}
	if r.FirstTracked != nil {
		t, err := time.Parse(time.DateOnly, *r.FirstTracked)
		if err != nil {
			return nil, err
		}
		out.FirstTracked = &t
	}
	return out, nil
}
