package subscriptions

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PeriodCost is what the person's subscriptions cost in one currency over
// a date range: the linked payments dated in it.
type PeriodCost struct {
	Currency      string
	Minor         int64
	Payments      int
	Subscriptions int
}

// PeriodCostInTx returns, for Year in Review (ADR-065), what uid's own
// subscriptions cost from from to to (inclusive local dates): the posted
// payments linked to them (subscription_payments, as the subscription's
// payment history shows them) per currency, and how many subscriptions
// were cancelled with a cancellation date in the range.
func PeriodCostInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]PeriodCost, int, error) {
	f, t := from.Format(time.DateOnly), to.Format(time.DateOnly)
	rows, err := tx.Query(ctx, `select x.currency, coalesce(sum(x.amount_minor), 0)::bigint, count(*)::int, count(distinct s.id)::int
		from subscription_payments p join subscriptions s on s.id = p.subscription_id join transactions x on x.id = p.transaction_id
		where s.user_id = $1 and x.user_id = $1 and x.deleted_at is null and x.status = 'posted' and x.local_date between $2::date and $3::date
		group by x.currency order by x.currency`, uid, f, t)
	if err != nil {
		return nil, 0, err
	}
	costs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (PeriodCost, error) {
		var c PeriodCost
		err := r.Scan(&c.Currency, &c.Minor, &c.Payments, &c.Subscriptions)
		return c, err
	})
	if err != nil {
		return nil, 0, err
	}
	var cancelled int
	err = tx.QueryRow(ctx, `select count(*)::int from subscriptions where user_id = $1 and status = 'cancelled' and cancelled_at is not null
		and (cancelled_at at time zone 'UTC')::date between $2::date and $3::date`, uid, f, t).Scan(&cancelled)
	return costs, cancelled, err
}
