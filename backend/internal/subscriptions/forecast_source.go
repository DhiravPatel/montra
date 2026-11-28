package subscriptions

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ForecastRenewal is one expected renewal charge of a subscription, as the
// Cash-flow Forecast reads it (docs/FEATURES.md §3.49).
type ForecastRenewal struct {
	SubscriptionID uuid.UUID
	Name           string
	Date           time.Time
	AmountMinor    int64
	Currency       string
	// AccountID is the account the subscription is paid from (nil when it
	// names none).
	AccountID *uuid.UUID
}

// ForecastInTx lists the renewal charges of uid's own trial and active
// subscriptions from today to to (inclusive, local dates at UTC midnight):
// the same dates the planning calendar shows (a trial's first charge on its
// end date is one renewal). Paused, cancelling and cancelled subscriptions
// have none.
func ForecastInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today, to time.Time) ([]ForecastRenewal, error) {
	rows, err := tx.Query(ctx, `select id, name, amount_minor, currency, billing_frequency, interval_count, interval_unit, start_date,
		next_renewal_date, payment_account_id from subscriptions
		where user_id = $1 and group_id is null and status in ('trial','active') and next_renewal_date is not null and next_renewal_date <= $2
		order by next_renewal_date, id limit 500`, uid, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ForecastRenewal{}
	for rows.Next() {
		var r ForecastRenewal
		var freq string
		var interval int16
		var unit *string
		var start, next time.Time
		if err := rows.Scan(&r.SubscriptionID, &r.Name, &r.AmountMinor, &r.Currency, &freq, &interval, &unit, &start, &next, &r.AccountID); err != nil {
			return nil, err
		}
		for _, d := range RenewalSchedule(freq, interval, unit, start, next).Between(today, to, 100) {
			x := r
			x.Date = d
			out = append(out, x)
		}
	}
	return out, rows.Err()
}
