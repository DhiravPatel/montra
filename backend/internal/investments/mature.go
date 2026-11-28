package investments

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/invcalc"
	moneyfmt "montra/backend/internal/domain/money"
	"montra/backend/internal/platform/apperr"
)

// HoldingRenewalInput are the next deposit's terms.
type HoldingRenewalInput struct {
	Label        string `json:"label,omitempty" maxLength:"200" doc:"Default: the same label"`
	Amount       string `json:"amount,omitempty" doc:"FD: the new principal (default: the maturity amount received); RD: the new monthly installment (required)"`
	RatePercent  string `json:"rate_percent" doc:"Annual rate in percent"`
	Compounding  string `json:"compounding,omitempty" enum:"monthly,quarterly,half_yearly,yearly,simple," doc:"FD (default: the same)"`
	TenureMonths int    `json:"tenure_months" minimum:"0" maximum:"1200"`
	TenureDays   int    `json:"tenure_days,omitempty" minimum:"0" maximum:"365"`
	BankMaturity string `json:"bank_maturity,omitempty"`
}

// HoldingMatureInput records what happened at maturity (versioned).
type HoldingMatureInput struct {
	Version       int32                `json:"version"`
	Action        string               `json:"action" enum:"payout,renewal" doc:"payout: the deposit was paid out (it ends as matured); renewal: it continues as a new deposit linked to this one (it ends as renewed)"`
	Date          string               `json:"date,omitempty" doc:"YYYY-MM-DD, default the maturity date (not in the future)"`
	Amount        string               `json:"amount,omitempty" doc:"What the deposit paid at maturity (default: the maturity figure shown, as per bank when entered). Recorded as a payout flow"`
	TransactionID *uuid.UUID           `json:"transaction_id,omitempty" doc:"payout: your money-in transaction of the same amount"`
	Renewal       *HoldingRenewalInput `json:"renewal,omitempty" doc:"Required for renewal"`
}

// Mature records a payout or a renewal at maturity. Both end this holding
// with a payout flow of the amount received (source maturity), so its
// XIRR closes. A renewal creates the next deposit (renewed_from_id = this
// one); for an FD it opens with an invest flow of its principal on the
// same date.
func (s *Service) Mature(ctx context.Context, id uuid.UUID, in HoldingMatureInput) (*HoldingDetailDTO, error) {
	if in.Action != "payout" && in.Action != "renewal" {
		return nil, apperr.FieldError("body.action", "Choose payout or renewal.")
	}
	if in.Action == "renewal" && in.Renewal == nil {
		return nil, apperr.FieldError("body.renewal", "Enter the next deposit's terms.")
	}
	if in.Action == "renewal" && in.TransactionID != nil {
		return nil, apperr.FieldError("body.transaction_id", "A renewal keeps the money in the deposit; no transaction is linked.")
	}
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, h *holding) error {
		if h.MaturityDate == nil {
			return apperr.Rule("no_maturity_date", "This holding has no maturity date.", nil)
		}
		if in.Action == "renewal" && !invcalc.IsDeposit(h.Type) {
			return apperr.Rule("renewal_not_supported", "Only an FD or RD can be renewed.", nil)
		}
		date := *h.MaturityDate
		if in.Date != "" {
			d, err := parseDate("body.date", in.Date)
			if err != nil {
				return err
			}
			date = d
		}
		if err := s.checkEndDate(ctx, tx, uid, h, date); err != nil {
			return err
		}
		var paid int64
		if in.Amount != "" {
			p, err := amount("body.amount", in.Amount, h.Currency)
			if err != nil {
				return err
			}
			paid = p
		} else if m := maturityOf(h); m != nil {
			paid = m.Value.AmountMinor
		} else {
			return apperr.FieldError("body.amount", "Enter the amount paid at maturity.")
		}
		f := flowRow{HoldingID: h.ID, Kind: invcalc.FlowPayout, Date: date, Amount: paid, TxID: in.TransactionID, Source: "maturity"}
		if err := insertFlow(ctx, tx, uid, h, &f, "body.transaction_id"); err != nil {
			return err
		}
		status := StatusMatured
		var nextID *uuid.UUID
		if in.Action == "renewal" {
			status = StatusRenewed
			next, err := s.renew(ctx, tx, uid, h, date, paid, in.Renewal)
			if err != nil {
				return err
			}
			nextID = &next
		}
		if _, err := tx.Exec(ctx, `update investment_holdings set status = $2, closed_on = $3, maturity_action = $4, version = version + 1 where id = $1`,
			h.ID, status, date, in.Action); err != nil {
			return err
		}
		changes := map[string]any{"action": in.Action, "date": dateStr(date)}
		if nextID != nil {
			changes["renewed_to_id"] = *nextID
		}
		return record(ctx, tx, uid, "investment_holding", h.ID, "matured", changes)
	})
}

// renew creates the next deposit of a renewal chain.
func (s *Service) renew(ctx context.Context, tx pgx.Tx, uid uuid.UUID, old *holding, date time.Time, paid int64, in *HoldingRenewalInput) (uuid.UUID, error) {
	next := &holding{UserID: uid, Type: old.Type, Label: old.Label, Institution: old.Institution, RefLast4: old.RefLast4, Currency: old.Currency,
		AccountID: old.AccountID, CountedInAccount: old.CountedInAccount, StartedOn: date, Status: StatusActive, RenewedFromID: &old.ID, Notes: old.Notes}
	if in.Label != "" {
		lbl, err := labelText("body.renewal.label", in.Label, 120)
		if err != nil {
			return uuid.Nil, err
		}
		if lbl != nil {
			next.Label = *lbl
		}
	}
	amt := in.Amount
	if amt == "" {
		if old.Type == invcalc.TypeRD {
			return uuid.Nil, apperr.FieldError("body.renewal.amount", "Enter the new monthly installment.")
		}
		amt = moneyfmt.Format(paid, old.Currency)
	}
	comp := in.Compounding
	if comp == "" && old.Compounding != nil && old.Type == invcalc.TypeFD {
		comp = *old.Compounding
	}
	if err := termsFromInput(next, amt, in.RatePercent, comp, in.TenureMonths, in.TenureDays); err != nil {
		return uuid.Nil, renewalField(err)
	}
	if err := bankFromInput(next, in.BankMaturity); err != nil {
		return uuid.Nil, renewalField(err)
	}
	if next.AccountID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from financial_accounts where id = $1 and user_id = $2 and status <> 'closed')`,
			*next.AccountID, uid).Scan(&ok); err != nil {
			return uuid.Nil, err
		}
		if !ok {
			next.AccountID, next.CountedInAccount = nil, false
		}
	}
	id, err := insertHolding(ctx, tx, next)
	if err != nil {
		return uuid.Nil, err
	}
	next.ID = id
	if next.Type == invcalc.TypeFD {
		f := flowRow{HoldingID: id, Kind: invcalc.FlowInvest, Date: date, Amount: *next.Principal, Source: "opening"}
		if err := insertFlow(ctx, tx, uid, next, &f, "body.renewal"); err != nil {
			return uuid.Nil, err
		}
	}
	return id, record(ctx, tx, uid, "investment_holding", id, "created", map[string]any{"holding_type": next.Type, "renewed_from_id": old.ID})
}

// renewalField moves a field error under body.renewal.
func renewalField(err error) error {
	var e *apperr.Error
	if errors.As(err, &e) {
		for i := range e.Details {
			if strings.HasPrefix(e.Details[i].Field, "body.") && !strings.HasPrefix(e.Details[i].Field, "body.renewal.") {
				e.Details[i].Field = "body.renewal." + strings.TrimPrefix(e.Details[i].Field, "body.")
			}
		}
	}
	return err
}
