package thinktwice

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
)

// KeptTotal is Kept in one currency for a date range.
type KeptTotal struct {
	Currency string
	Minor    int64
	Items    int
}

// KeptBetweenInTx sums Kept (skipped items' kept amounts, as GET
// /think-twice/stats counts them) per currency for items decided from
// from to to (inclusive calendar dates in the person's time zone), for
// Year in Review (ADR-065). Currencies are never added together; the
// result is sorted by currency.
func (s *Service) KeptBetweenInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]KeptTotal, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select currency, coalesce(sum(kept_minor), 0)::bigint, count(*)::int from wishlist_items
		where user_id = $1 and status = 'skipped' and (decided_at at time zone $2)::date between $3::date and $4::date
		group by currency having coalesce(sum(kept_minor), 0) > 0 order by currency`, uid, u.Timezone, from.Format(time.DateOnly), to.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (KeptTotal, error) {
		var k KeptTotal
		err := r.Scan(&k.Currency, &k.Minor, &k.Items)
		return k, err
	})
}
