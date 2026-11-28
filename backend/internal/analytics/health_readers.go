package analytics

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
)

// CashFlowInTx is the /analytics/cash-flow totals logic for one window of
// local dates (from and to inclusive, at UTC midnight), optionally limited
// to categories (a parent includes its subcategories), inside the caller's
// RLS transaction: posted transactions only, transfers, adjustments,
// opening balances and settlements excluded, refunds reducing spending, and
// the person's reimbursement view (net unless they turned it off). It
// returns one row per currency (never added together) and the view used.
// Read-only; used by the Money Health Check (§3.53).
func (s *Service) CashFlowInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time, categoryIDs []uuid.UUID) ([]CashFlowTotals, string, error) {
	f := Filter{From: finance.LocalDateString(from), To: finance.LocalDateString(to), CategoryIDs: categoryIDs}
	sc, err := s.newScope(ctx, tx, uid, f)
	if err != nil {
		return nil, "", err
	}
	out, err := s.cashFlow(ctx, tx, sc)
	return out, sc.view(), err
}
