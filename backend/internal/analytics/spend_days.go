package analytics

import (
	"context"

	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// SpendDaysReport lists the days with spending in a window (Year in
// Review's no-spend days, ADR-065).
type SpendDaysReport struct {
	Window Window
	// Days are the local dates (YYYY-MM-DD, ascending) with at least one
	// counted expense: an expense or the person's share of a group expense
	// (the gross spending of /analytics/cash-flow, sqlExpense) in any
	// currency, matching the filters. Transfers, adjustments, opening
	// balances, settlements and refunds are never spending.
	Days []string
	// FirstTracked is the date of the person's first posted transaction of
	// any kind except an opening balance (nil when there is none): days
	// before it were not tracked.
	FirstTracked *string
}

// SpendDays returns the days of the filter's window with spending, using
// the same scope (dates, posted status, accounts, currency) and the same
// expense classification as the cash-flow figures.
func (s *Service) SpendDays(ctx context.Context, f Filter) (*SpendDaysReport, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := &SpendDaysReport{Days: []string{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		sc, err := s.newScope(ctx, tx, uid, f)
		if err != nil {
			return err
		}
		out.Window = sc.window
		rows, err := tx.Query(ctx, `select distinct t.local_date::text from transactions t join financial_accounts a on a.id = t.account_id
			where `+sc.clause()+` and (`+sqlExpense+`) > 0 order by 1`, sc.args...)
		if err != nil {
			return err
		}
		if out.Days, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `select min(local_date)::text from transactions where user_id = $1 and deleted_at is null
			and status = 'posted' and type <> 'opening_balance'`, uid).Scan(&out.FirstTracked)
	})
	return out, database.MapError(err)
}
