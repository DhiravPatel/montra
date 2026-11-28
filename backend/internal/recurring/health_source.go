package recurring

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// BillDue is one occurrence of a personal bill that fell due, as the Money
// Health Check reads it (Bills on time, §3.53).
type BillDue struct {
	BillID   uuid.UUID
	Currency string
	// DueOn is when it was due (the postponed date when it was moved).
	DueOn time.Time
	// Paid: the occurrence is paid or posted. PaidOn is the local date of
	// the transaction that paid it (nil when that transaction is no longer
	// linked, so the payment date is unknown).
	Paid   bool
	PaidOn *time.Time
}

// maxBillDues bounds one person's rows (bills are capped at 200 and the
// window is three months).
const maxBillDues = 5000

// BillDuesInTx lists the occurrences of uid's own bills (not a group's)
// due from..to (local dates at UTC midnight, inclusive) inside tx, oldest
// first. Skipped and cancelled occurrences were never due and are left
// out; scheduled and overdue ones are due and unpaid. Read-only.
func (s *Service) BillDuesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]BillDue, error) {
	rows, err := tx.Query(ctx, `select b.id, b.currency, coalesce(o.postponed_to, o.occurrence_date), o.status in ('paid','posted'),
		(select t.local_date from transactions t where t.id = o.transaction_id and t.user_id = $1 and t.deleted_at is null
			and t.status in ('posted','pending'))
		from recurring_occurrences o join bills b on b.recurring_rule_id = o.rule_id
		where b.user_id = $1 and b.group_id is null and o.user_id = $1 and o.status not in ('skipped','cancelled')
		and coalesce(o.postponed_to, o.occurrence_date) between $2::date and $3::date
		order by coalesce(o.postponed_to, o.occurrence_date), b.id limit $4`, uid, from.Format("2006-01-02"), to.Format("2006-01-02"), maxBillDues)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (BillDue, error) {
		var d BillDue
		var paidOn *time.Time
		if err := r.Scan(&d.BillID, &d.Currency, &d.DueOn, &d.Paid, &paidOn); err != nil {
			return d, err
		}
		d.DueOn = utcDay(d.DueOn)
		if paidOn != nil {
			p := utcDay(*paidOn)
			d.PaidOn = &p
		}
		return d, nil
	})
}

func utcDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
