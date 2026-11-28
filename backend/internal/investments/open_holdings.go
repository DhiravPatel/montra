package investments

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/invcalc"
	"montra/backend/internal/finance"
)

// OpenHolding is an active holding as other features read it (Money Map's
// Investments section): labels and figures only. It never carries the
// holding's ref_last4, notes or linked account, so no account or folio
// identifier leaves this package through it.
type OpenHolding struct {
	ID          uuid.UUID
	Type        string  // fd, rd, ppf, epf, nps, mutual_fund, stock, gold, real_estate, other
	Label       string  // the holding's label
	Institution *string // the institution or platform label
	Currency    string
	// Value is the latest recorded value on or before today (ValueSource
	// "recorded", with ValueAsOf and Stale), else the net invested amount,
	// not below 0 (ValueSource "cost": "at cost").
	Value       int64
	ValueSource string // recorded | cost
	ValueAsOf   *time.Time
	Stale       bool
	// MaturityDate is set for deposits (FD, RD and PPF: the ones with
	// maturity reminders and calendar entries), nil otherwise.
	MaturityDate *time.Time
}

// OpenHoldingsInTx lists uid's active holdings (not archived; matured,
// closed and renewed ones are left out) inside tx, valued as of today in
// the person's time zone. At most 500, by maturity date then newest. The
// holding has no nominee field, so none is returned.
func (s *Service) OpenHoldingsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]OpenHolding, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	// Only the columns Money Map may show (and what valuing needs): never
	// ref_last4, notes or the linked account.
	rows, err := tx.Query(ctx, `select id, holding_type, label, institution_label, currency, started_on, maturity_date, closed_on
		from investment_holdings where user_id = $1 and status = 'active' and archived_at is null
		order by maturity_date nulls last, created_at desc, id limit 500`, uid)
	if err != nil {
		return nil, err
	}
	hs := []*holding{}
	ids := []uuid.UUID{}
	for rows.Next() {
		var h holding
		if err := rows.Scan(&h.ID, &h.Type, &h.Label, &h.Institution, &h.Currency, &h.StartedOn, &h.MaturityDate, &h.ClosedOn); err != nil {
			rows.Close()
			return nil, err
		}
		h.Status = StatusActive
		hs = append(hs, &h)
		ids = append(ids, h.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]OpenHolding, 0, len(hs))
	if len(hs) == 0 {
		return out, nil
	}
	today := s.today(u.Loc)
	b, err := loadBookWith(ctx, tx, uid, ids, bookOpts{valuesAsOf: &today, flowTotalsAsOf: &today})
	if err != nil {
		return nil, err
	}
	for _, h := range hs {
		v := b.valueAt(h, today)
		o := OpenHolding{ID: h.ID, Type: h.Type, Label: h.Label, Institution: h.Institution, Currency: h.Currency, Value: v.Value,
			ValueSource: "cost"}
		// A holding that starts later in the person's plan has no value yet:
		// it is shown at cost (0), like one without a recorded value.
		if v.Source == "recorded" && v.AsOf != nil {
			at := *v.AsOf
			o.ValueSource, o.ValueAsOf, o.Stale = "recorded", &at, invcalc.Stale(at, today)
		}
		if remindable(h.Type) && h.MaturityDate != nil {
			m := *h.MaturityDate
			o.MaturityDate = &m
		}
		out = append(out, o)
	}
	return out, nil
}
