package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/analytics"
	"montra/backend/internal/cards"
	"montra/backend/internal/finance"
	"montra/backend/internal/forecast"
	"montra/backend/internal/healthcheck"
)

// wireHealthCheck builds the Money Health Check (§3.53, ADR-073) and
// connects it to every feature a measure reads, without it depending on
// any of them: each input arrives through a healthcheck.Sources hook that
// adapts that feature's own read-only reader, inside the caller's RLS
// transaction. It runs after all of them are built; each hook is
// nil-guarded, so a missing feature makes its measures "not enough data"
// (source_unavailable) instead of failing.
//
//   - Accounts and liquid balances: finance.AccountBalancesInTx (tracked
//     balances of active accounts).
//   - Essential categories: finance.SpendingCategoriesInTx.
//   - Income and spending by month: analytics.CashFlowInTx, the
//     /analytics/cash-flow logic (posted only, transfers and adjustments
//     excluded, refunds reduce spending, the person's reimbursement view).
//   - Budgets kept: budgets.RecentOutcomes (closed periods of active
//     personal budgets with the canonical budget calculation).
//   - Bills on time: recurring.BillDuesInTx.
//   - Debt load: loans.OpenLoansInTx (current EMIs) and
//     cards.HealthCardsInTx (the minimum due of each card's latest
//     recorded statement). A loan on a credit card account is a card EMI:
//     it is billed on that card's statement, so it is counted once, in the
//     card's minimum due, exactly as the forecast and the loans planner do
//     (forecast.CardAccountsInTx decides).
//   - Card utilization: cards.HealthCardsInTx (outstanding and limits).
//   - Cover on record: insurance.CoverOnRecordInTx.
//   - Records up to date: finance.RecordsActivityInTx.
//
// Outgoing: the dashboard widget health_check (GET /health-check/summary).
func wireHealthCheck(s *Services, d Deps) {
	hc := &healthcheck.Service{DB: d.DB}
	// The worker computes each person's measures as that person: the
	// RLS-enforcing pool (the API's own pool is already the app role).
	if d.AppDB != nil {
		hc.ReadDB = d.AppDB
	} else if !d.Worker {
		hc.ReadDB = d.DB
	}
	src := &hc.Sources
	src.Accounts = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]healthcheck.Account, error) {
		list, err := finance.AccountBalancesInTx(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		out := make([]healthcheck.Account, 0, len(list))
		for _, a := range list {
			out = append(out, healthcheck.Account{ID: a.ID, Name: a.Name, Type: a.Type, Currency: a.Currency, Liability: a.Liability, Balance: a.Balance})
		}
		return out, nil
	}
	src.Categories = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]healthcheck.Category, error) {
		list, err := finance.SpendingCategoriesInTx(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		out := make([]healthcheck.Category, 0, len(list))
		for _, c := range list {
			out = append(out, healthcheck.Category{ID: c.ID, ParentID: c.ParentID, Name: c.Name})
		}
		return out, nil
	}
	src.Activity = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) (healthcheck.Activity, error) {
		a, err := finance.RecordsActivityInTx(ctx, tx, uid, from, to)
		return healthcheck.Activity{LastOn: a.LastOn, Categorizable: a.Categorizable, Uncategorized: a.Uncategorized}, err
	}
	if s.Analytics != nil {
		an := s.Analytics
		src.CashFlow = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time, cats []uuid.UUID) ([]healthcheck.Flow, string, error) {
			totals, view, err := an.CashFlowInTx(ctx, tx, uid, from, to, cats)
			if err != nil {
				return nil, "", err
			}
			out := make([]healthcheck.Flow, 0, len(totals))
			for _, t := range totals {
				out = append(out, healthcheck.Flow{Currency: t.Currency, Income: t.Income.AmountMinor, Spending: t.NetExpense.AmountMinor,
					Counted: t.TransactionCount})
			}
			return out, view, nil
		}
	}
	if s.Budgets != nil {
		b := s.Budgets
		src.Budgets = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, n int) ([]healthcheck.BudgetPeriod, error) {
			list, err := b.RecentOutcomes(ctx, tx, uid, n)
			if err != nil {
				return nil, err
			}
			out := make([]healthcheck.BudgetPeriod, 0, len(list))
			for _, p := range list {
				out = append(out, healthcheck.BudgetPeriod{BudgetID: p.BudgetID, Currency: p.Currency, Start: p.Start, End: p.End, Limit: p.Limit,
					Spent: p.Spent})
			}
			return out, nil
		}
	}
	if s.Recurring != nil {
		rc := s.Recurring
		src.Bills = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]healthcheck.BillDue, error) {
			list, err := rc.BillDuesInTx(ctx, tx, uid, from, to)
			if err != nil {
				return nil, err
			}
			out := make([]healthcheck.BillDue, 0, len(list))
			for _, d := range list {
				out = append(out, healthcheck.BillDue{BillID: d.BillID, Currency: d.Currency, DueOn: d.DueOn, Paid: d.Paid, PaidOn: d.PaidOn})
			}
			return out, nil
		}
	}
	if s.Loans != nil {
		ln := s.Loans
		src.Loans = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]healthcheck.Loan, error) {
			open, err := ln.OpenLoansInTx(ctx, tx, uid)
			if err != nil || len(open) == 0 {
				return nil, err
			}
			onCard, err := forecast.CardAccountsInTx(ctx, tx, uid)
			if err != nil {
				return nil, err
			}
			out := make([]healthcheck.Loan, 0, len(open))
			for _, l := range open {
				out = append(out, healthcheck.Loan{ID: l.ID, Label: l.LenderLabel, Currency: l.Currency, EMI: l.EMI, OnCard: onCard[l.AccountID], Paused: l.Paused})
			}
			return out, nil
		}
	}
	if s.Cards != nil {
		src.Cards = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]healthcheck.Card, error) {
			list, err := cards.HealthCardsInTx(ctx, tx, uid)
			if err != nil {
				return nil, err
			}
			out := make([]healthcheck.Card, 0, len(list))
			for _, c := range list {
				x := healthcheck.Card{ID: c.AccountID, Name: c.Name, Currency: c.Currency, Outstanding: c.Outstanding, Limit: c.Limit}
				if c.LatestStatement != nil {
					m := c.LatestStatement.MinimumDue
					x.MinimumDue = &m
				}
				out = append(out, x)
			}
			return out, nil
		}
	}
	if s.Insurance != nil {
		ins := s.Insurance
		src.Cover = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*healthcheck.Cover, error) {
			c, err := ins.CoverOnRecordInTx(ctx, tx, uid)
			if err != nil {
				return nil, err
			}
			return &healthcheck.Cover{HasHealth: c.HasActiveHealth, HasLife: c.HasActiveLife}, nil
		}
	}
	s.HealthCheck = hc
	analytics.RegisterWidget("health_check")
}
