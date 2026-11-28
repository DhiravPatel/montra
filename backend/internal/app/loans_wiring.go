package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/finance"
	"montra/backend/internal/moneymap"
	"montra/backend/internal/recurring"
)

// wireLoans connects Loans & EMI Planner (§3.42, ADR-059) to the planning
// calendar (EMI due dates, kind emi_due) without either depending on the
// other. Search reads the loans table directly; the dashboard widget
// "loans" is in the analytics widget registry and reads GET
// /loans/summary. The debt-free planner reads credit-card liability
// accounts through loans.AccountCards until Credit Card Manager sets
// s.Loans.Revolving to its own source. Tax Saver reads
// Loans.FinancialYearInTx. Money Map includes open loans in "Loans and
// liabilities" (labels and figures only, masked in every copy like any
// pulled record) through Loans.OpenLoansInTx.
func wireLoans(s *Services) {
	ln := s.Loans
	if s.MoneyMap != nil {
		s.MoneyMap.Sources.OpenLoans = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]moneymap.Loan, error) {
			list, err := ln.OpenLoansInTx(ctx, tx, uid)
			if err != nil {
				return nil, err
			}
			out := make([]moneymap.Loan, 0, len(list))
			for _, x := range list {
				out = append(out, moneymap.Loan{ID: x.ID, Label: x.LenderLabel, LoanType: x.LoanType, Outstanding: apitypes.M(x.Outstanding, x.Currency),
					NextDueOn: x.NextDueOn, Paused: x.Paused})
			}
			return out, nil
		}
	}
	s.Recurring.CalendarSources = append(s.Recurring.CalendarSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]recurring.CalendarItem, error) {
		es, err := ln.CalendarInTx(ctx, tx, uid, from, to)
		if err != nil {
			return nil, err
		}
		out := make([]recurring.CalendarItem, 0, len(es))
		for _, e := range es {
			amount := e.Amount
			out = append(out, recurring.CalendarItem{Date: finance.LocalDateString(e.Date), Kind: "emi_due", Title: e.Title, Amount: &amount,
				Status: e.Status, EntityType: "loan", EntityID: e.LoanID})
		}
		return out, nil
	})
}
