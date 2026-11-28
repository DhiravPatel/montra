package investments

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// HoldingContribution is what was put into one holding between two dates:
// the sum of its live (not voided) invest and SIP flows, in the holding's
// currency's minor units. Redemptions, payouts and fees are not
// contributions and are left out.
type HoldingContribution struct {
	HoldingID   uuid.UUID
	HoldingType string // ppf, nps or mutual_fund
	Label       string
	Currency    string
	AmountMinor int64
}

// ContributionTypes are the holding types whose contributions the Tax Saver
// reads (PPF, NPS, and mutual funds: a holding has no ELSS marker, so a
// mutual fund counts only once the person confirms it is ELSS there).
var ContributionTypes = []string{"ppf", "nps", "mutual_fund"}

// ContributionsInTx sums uid's invest and SIP flows dated from..to
// (inclusive calendar dates) per holding of the ContributionTypes, inside
// the caller's RLS transaction. Holdings with nothing in the range are left
// out; archived and ended holdings are included (the money was still put
// in). Ordered by label.
func (s *Service) ContributionsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]HoldingContribution, error) {
	rows, err := tx.Query(ctx, `select h.id, h.holding_type, h.label, h.currency, sum(f.amount_minor)::bigint
		from investment_holdings h join investment_flows f on f.holding_id = h.id and f.user_id = h.user_id
		where h.user_id = $1 and h.holding_type = any($2) and f.kind in ('invest','sip') and f.voided_at is null
		  and f.flow_date between $3::date and $4::date
		group by h.id, h.holding_type, h.label, h.currency
		having sum(f.amount_minor) > 0
		order by h.label, h.id`, uid, ContributionTypes, from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (HoldingContribution, error) {
		var c HoldingContribution
		err := r.Scan(&c.HoldingID, &c.HoldingType, &c.Label, &c.Currency, &c.AmountMinor)
		return c, err
	})
}
