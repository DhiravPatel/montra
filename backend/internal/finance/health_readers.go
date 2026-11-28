package finance

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Read-only helpers for the Money Health Check (§3.53), used inside the
// caller's RLS transaction through hooks wired in internal/app.

// AccountBalance is one of the person's active accounts with its tracked
// balance (the ledger: posted and pending transactions).
type AccountBalance struct {
	ID        uuid.UUID
	Name      string
	Type      string
	Currency  string
	Liability bool
	Balance   int64
}

// AccountBalancesInTx lists uid's active accounts in display order with
// their tracked balances.
func AccountBalancesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]AccountBalance, error) {
	rows, err := tx.Query(ctx, `select a.id, a.name, a.account_type, a.currency, a.is_liability,
		coalesce((select sum(l.amount_minor) from account_ledger_entries l where l.account_id = a.id), 0)::bigint
		from financial_accounts a where a.user_id = $1 and a.status = 'active' order by a.display_order, a.created_at, a.id limit 500`, uid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AccountBalance, error) {
		var a AccountBalance
		err := r.Scan(&a.ID, &a.Name, &a.Type, &a.Currency, &a.Liability, &a.Balance)
		return a, err
	})
}

// SpendingCategory is one of the person's active categories that can hold
// spending (kind expense or both).
type SpendingCategory struct {
	ID       uuid.UUID
	ParentID *uuid.UUID
	Name     string
}

// SpendingCategoriesInTx lists uid's active expense (and both) categories,
// parents first, by sort order and name.
func SpendingCategoriesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]SpendingCategory, error) {
	rows, err := tx.Query(ctx, `select c.id, c.parent_id, c.name from categories c
		where c.user_id = $1 and c.status = 'active' and c.kind in ('expense','both')
		order by (c.parent_id is not null), c.sort_order, lower(c.name), c.id limit 1000`, uid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (SpendingCategory, error) {
		var c SpendingCategory
		err := r.Scan(&c.ID, &c.ParentID, &c.Name)
		return c, err
	})
}

// RecordsActivity is how up to date the person's records are.
type RecordsActivity struct {
	// LastOn is the local date of the latest posted or pending transaction
	// dated on or before the day asked for (nil when there is none).
	LastOn *time.Time
	// Categorizable counts the posted and pending income, expense and refund
	// transactions dated in the window; Uncategorized those of them without
	// a category.
	Categorizable int64
	Uncategorized int64
}

// RecordsActivityInTx reads uid's latest transaction date on or before to
// and the categorized share of the window from..to (local dates at UTC
// midnight, inclusive). Deleted, voided, reversed and draft transactions
// are not counted; transfers and adjustments never take a category.
func RecordsActivityInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) (RecordsActivity, error) {
	var out RecordsActivity
	err := tx.QueryRow(ctx, `select
		(select max(t.local_date) from transactions t where t.user_id = $1 and t.deleted_at is null and t.status in ('posted','pending')
			and t.local_date <= $3::date),
		count(*) filter (where t.type in ('income','expense','refund')),
		count(*) filter (where t.type in ('income','expense','refund') and t.category_id is null)
		from transactions t where t.user_id = $1 and t.deleted_at is null and t.status in ('posted','pending')
		and t.local_date between $2::date and $3::date`, uid, LocalDateString(from), LocalDateString(to)).
		Scan(&out.LastOn, &out.Categorizable, &out.Uncategorized)
	if out.LastOn != nil {
		d := time.Date(out.LastOn.Year(), out.LastOn.Month(), out.LastOn.Day(), 0, 0, 0, 0, time.UTC)
		out.LastOn = &d
	}
	return out, err
}
