package goals

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ReachedBetweenInTx counts uid's own goals reached (achieved_at, in the
// person's time zone tz) from from to to (inclusive local dates), for Year
// in Review (ADR-065). A reached goal that was archived later still
// counts; a cancelled one does not.
func ReachedBetweenInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, tz string, from, to time.Time) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `select count(*)::int from goals where owner_user_id = $1 and achieved_at is not null and status <> 'cancelled'
		and (achieved_at at time zone $2)::date between $3::date and $4::date`, uid, tz, from.Format(time.DateOnly), to.Format(time.DateOnly)).Scan(&n)
	return n, err
}
