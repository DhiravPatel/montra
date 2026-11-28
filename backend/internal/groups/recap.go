package groups

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// RecapCounts are uid's group activity in a date range.
type RecapCounts struct {
	// ExpensesSplit counts group expenses dated in the range that are not
	// deleted and in which uid has a share or paid.
	ExpensesSplit int
	// SettleUps counts confirmed settlements dated in the range that uid
	// paid or received.
	SettleUps int
}

// RecapCountsInTx counts uid's group expenses split and settle-ups done
// from from to to (inclusive dates), for Year in Review (ADR-065). Only
// groups uid can still read count (RLS).
func RecapCountsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) (RecapCounts, error) {
	var c RecapCounts
	f, t := from.Format(time.DateOnly), to.Format(time.DateOnly)
	err := tx.QueryRow(ctx, `select
		(select count(*)::int from group_expenses e where e.deleted_at is null and e.status <> 'deleted' and e.expense_date between $2::date and $3::date
			and (exists (select 1 from group_expense_shares s where s.expense_id = e.id and s.user_id = $1 and s.share_minor > 0)
				or exists (select 1 from group_expense_payers p where p.expense_id = e.id and p.user_id = $1))),
		(select count(*)::int from settlements x where x.status = 'confirmed' and x.settled_on between $2::date and $3::date
			and (x.payer_user_id = $1 or x.payee_user_id = $1))`, uid, f, t).Scan(&c.ExpensesSplit, &c.SettleUps)
	return c, err
}
