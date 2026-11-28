package claims

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Recovered is what payers paid back on uid's claims in one currency.
type Recovered struct {
	Currency string
	Minor    int64
	Claims   int
}

// RecoveredBetweenInTx sums the claim payments received from from to to
// (inclusive dates; removed payments do not count) per claim currency, as
// each claim's payments list shows them, for Year in Review (ADR-065).
func RecoveredBetweenInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]Recovered, error) {
	rows, err := tx.Query(ctx, `select c.currency, coalesce(sum(p.amount_minor), 0)::bigint, count(distinct c.id)::int
		from reimbursement_claim_payments p join reimbursement_claims c on c.id = p.claim_id
		where p.user_id = $1 and c.user_id = $1 and p.removed_at is null and p.received_on between $2::date and $3::date
		group by c.currency order by c.currency`, uid, from.Format(time.DateOnly), to.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Recovered, error) {
		var x Recovered
		err := r.Scan(&x.Currency, &x.Minor, &x.Claims)
		return x, err
	})
}
