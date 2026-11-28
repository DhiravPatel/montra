package investments

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/invcalc"
)

// Kinds of a ForecastEntry.
const (
	ForecastSIP      = "sip"              // a SIP's or RD's installment still to be recorded (money out)
	ForecastMaturity = "deposit_maturity" // an FD's, RD's or PPF's maturity (money in)
)

// ForecastEntry is a SIP or RD installment, or a deposit maturity, as the
// Cash-flow Forecast reads it (docs/FEATURES.md §3.49): labels and figures
// only, never ref_last4 or notes.
type ForecastEntry struct {
	HoldingID uuid.UUID
	Kind      string
	Label     string
	Date      time.Time
	// AmountMinor is nil when a maturity has no figure (a PPF, or terms
	// that do not compute).
	AmountMinor *int64
	Currency    string
	// AccountID is the holding's linked account (nil when it has none, or
	// when that account's balance already stands for the holding).
	AccountID *uuid.UUID
}

// ForecastInTx lists, for uid's active holdings that are not archived, the
// SIP and RD installments due from today to to (inclusive, local dates at
// UTC midnight) that have no recorded flow yet, and the deposit maturities
// in that range (the bank's figure when entered, else as per the terms).
// A holding whose linked account already stands for it (counted_in_account)
// has no maturity entry: nothing moves in that account when it matures.
func (s *Service) ForecastInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today, to time.Time) ([]ForecastEntry, error) {
	today, to = invcalc.Day(today), invcalc.Day(to)
	rows, err := tx.Query(ctx, `select `+holdingCols+holdingFrom+` where h.user_id = $1 and h.archived_at is null and h.status = 'active'
		and (h.sip_amount_minor is not null or h.holding_type = 'rd' or h.maturity_date between $2 and $3)
		order by h.created_at, h.id limit 500`, uid, today, to)
	if err != nil {
		return nil, err
	}
	var hs []*holding
	for rows.Next() {
		h, err := scanHolding(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		hs = append(hs, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	recorded := map[uuid.UUID]map[string]bool{}
	frows, err := tx.Query(ctx, `select holding_id, sip_due_on from investment_flows where user_id = $1 and sip_due_on between $2 and $3
		and voided_at is null`, uid, today, to)
	if err != nil {
		return nil, err
	}
	for frows.Next() {
		var id uuid.UUID
		var d time.Time
		if err := frows.Scan(&id, &d); err != nil {
			frows.Close()
			return nil, err
		}
		if recorded[id] == nil {
			recorded[id] = map[string]bool{}
		}
		recorded[id][dateStr(d)] = true
	}
	frows.Close()
	if err := frows.Err(); err != nil {
		return nil, err
	}
	out := []ForecastEntry{}
	for _, h := range hs {
		account := h.AccountID
		if h.CountedInAccount {
			account = nil
		}
		if sip := sipDTO(h); sip != nil {
			amt := sip.Amount.AmountMinor
			for _, d := range dueDates(h, to) {
				if d.Before(today) || recorded[h.ID][dateStr(d)] {
					continue
				}
				a := amt
				out = append(out, ForecastEntry{HoldingID: h.ID, Kind: ForecastSIP, Label: h.Label, Date: d, AmountMinor: &a, Currency: h.Currency,
					AccountID: account})
			}
		}
		if h.CountedInAccount || h.MaturityDate == nil || h.MaturityDate.Before(today) || h.MaturityDate.After(to) {
			continue
		}
		switch h.Type {
		case invcalc.TypeFD, invcalc.TypeRD, invcalc.TypePPF:
		default:
			continue
		}
		e := ForecastEntry{HoldingID: h.ID, Kind: ForecastMaturity, Label: h.Label, Date: invcalc.Day(*h.MaturityDate), Currency: h.Currency,
			AccountID: account}
		if m := maturityOf(h); m != nil {
			v := m.Value.AmountMinor
			e.AmountMinor = &v
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out, nil
}
