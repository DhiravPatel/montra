package claims

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/claimcalc"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// ClaimPaymentInput records money received for an approved claim (idempotent
// per key; the claim's version guards against a stale screen).
type ClaimPaymentInput struct {
	Version            int32      `json:"version" minimum:"1"`
	TransactionID      *uuid.UUID `json:"transaction_id,omitempty" doc:"Link an incoming transaction you already have (for example one imported from a statement): a posted income, or a claim reimbursement with something not applied yet, in the claim currency. An income becomes a reimbursement (never income or spending for the part that settles claims)"`
	AccountID          *uuid.UUID `json:"account_id,omitempty" doc:"Or record the money received into this account (claim currency): Montra records a reimbursement"`
	Amount             string     `json:"amount,omitempty" doc:"The amount received for this claim (claim currency). Required when recording; linking defaults to what of the transaction is not applied yet"`
	ReceivedOn         string     `json:"received_on,omitempty" doc:"Recording: the date received (default today)"`
	ExtraAsOtherIncome bool       `json:"extra_as_other_income,omitempty" doc:"The part above what is still owed is other income (counted as income); without it such a payment answers 422 claim_overpaid"`
	Note               string     `json:"note,omitempty" maxLength:"500"`
}

// RecordPayment records or links a payment, shares the claim's payments
// between its approved items and moves the claim to paid when they reach
// the approved total.
func (s *Service) RecordPayment(ctx context.Context, key string, id uuid.UUID, in ClaimPaymentInput) (*ClaimDTO, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	if (in.TransactionID == nil) == (in.AccountID == nil) {
		return nil, false, apperr.FieldError("body.transaction_id", "Choose a transaction to link or an account to record the payment in.")
	}
	note, err := cleanText("body.note", in.Note, 500)
	if err != nil {
		return nil, false, err
	}
	var out ClaimDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "claims.payment", struct {
			ID uuid.UUID
			In ClaimPaymentInput
		}{id, in}, func() (ClaimDTO, error) {
			c, err := lockForChange(ctx, tx, uid, id, in.Version)
			if err != nil {
				return ClaimDTO{}, err
			}
			if err := s.recordPayment(ctx, tx, uid, c, in, note); err != nil {
				return ClaimDTO{}, err
			}
			if err := bump(ctx, tx, c.ID); err != nil {
				return ClaimDTO{}, err
			}
			if c, err = loadClaim(ctx, tx, uid, id, false); err != nil {
				return ClaimDTO{}, err
			}
			d, err := s.detail(ctx, tx, uid, c)
			if err != nil {
				return ClaimDTO{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func errOverpaid(outstanding int64, cur string) error {
	return apperr.Rule("claim_overpaid", "This is more than the claim still has owed. Mark the extra as other income, or record less.",
		map[string]string{"outstanding": money.Format(outstanding, cur), "currency": cur})
}

func (s *Service) recordPayment(ctx context.Context, tx pgx.Tx, uid uuid.UUID, c *claimRow, in ClaimPaymentInput, note *string) error {
	if c.Status != claimcalc.StatusApproved && c.Status != claimcalc.StatusPaid {
		return apperr.Rule("claim_not_approved", "Record payments once the claim is approved.", map[string]string{"status": c.Status})
	}
	t, err := s.totals(ctx, tx, c)
	if err != nil {
		return err
	}
	var amount int64
	if in.Amount != "" {
		if amount, err = money.Parse(in.Amount, c.Currency, money.ParseOptions{}); err != nil || amount <= 0 {
			return apperr.FieldError("body.amount", "Enter a positive amount in "+c.Currency+".")
		}
	}
	var txID uuid.UUID
	var applied, other int64
	var received time.Time
	origin, retyped := "linked", (*string)(nil)
	if in.TransactionID != nil {
		p, ok, err := finance.LoadClaimPaymentTxInTx(ctx, tx, uid, *in.TransactionID)
		if err != nil {
			return err
		}
		if !ok {
			return apperr.Rule("payment_ineligible", "This transaction cannot pay a claim: choose a posted income (or a claim payment with something left) that is not part of a transfer, a group record, a refund, a subscription, goal or recurring payment.", nil)
		}
		if p.Currency != c.Currency {
			return apperr.Rule("payment_currency_mismatch", "The payment must be in the claim's currency.", map[string]string{"currency": c.Currency})
		}
		if amount == 0 {
			amount = p.Unapplied()
		}
		if amount > p.Unapplied() {
			return apperr.FieldError("body.amount", "This is more than the transaction has left to apply.")
		}
		if applied, other, err = applyPayment(t.Outstanding, amount, in.ExtraAsOtherIncome, c.Currency); err != nil {
			return err
		}
		if err := finance.ApplyClaimPaymentInTx(ctx, tx, uid, p, applied); err != nil {
			return err
		}
		if p.Type == "income" {
			v := "income"
			retyped = &v
		}
		txID, received = p.ID, claimcalc.Day(p.LocalDate)
	} else {
		if amount == 0 {
			return apperr.FieldError("body.amount", "Enter the amount received.")
		}
		if received, err = s.dayOr(ctx, tx, uid, "body.received_on", in.ReceivedOn); err != nil {
			return err
		}
		if applied, other, err = applyPayment(t.Outstanding, amount, in.ExtraAsOtherIncome, c.Currency); err != nil {
			return err
		}
		desc := "Reimbursement: " + c.Title
		if txID, err = s.Finance.CreateClaimPaymentInTx(ctx, tx, uid, finance.NewClaimPayment{AccountID: *in.AccountID, AmountMinor: amount,
			Settled: applied, Currency: c.Currency, LocalDate: received, Description: desc}, "body.account_id"); err != nil {
			return err
		}
		origin = "recorded"
	}
	var pid uuid.UUID
	if err := tx.QueryRow(ctx, `insert into reimbursement_claim_payments (claim_id, user_id, transaction_id, amount_minor, other_income_minor,
		received_on, origin, retyped_from, note) values ($1,$2,$3,$4,$5,$6,$7,$8,$9) returning id`,
		c.ID, uid, txID, applied, other, received, origin, retyped, note).Scan(&pid); err != nil {
		return err
	}
	if err := event(ctx, tx, uid, c.ID, "payment_recorded", "", "", &received, &pid); err != nil {
		return err
	}
	if err := s.audit(ctx, tx, uid, "reimbursement_claim", c.ID, "payment_recorded", map[string]any{"payment_id": pid, "origin": origin,
		"transaction_id": txID}); err != nil {
		return err
	}
	return s.sync(ctx, tx, uid, c)
}

// applyPayment maps claimcalc.ApplyPayment to API errors.
func applyPayment(outstanding, amount int64, extra bool, cur string) (int64, int64, error) {
	applied, other, err := claimcalc.ApplyPayment(outstanding, amount, extra)
	switch {
	case errors.Is(err, claimcalc.ErrOverpaid), errors.Is(err, claimcalc.ErrNothingOwed):
		return 0, 0, errOverpaid(outstanding, cur)
	case err != nil:
		return 0, 0, apperr.FieldError("body.amount", "Enter a positive amount.")
	}
	return applied, other, nil
}

// ClaimRemovePaymentInput removes a payment (versioned).
type ClaimRemovePaymentInput struct {
	Version         int32 `query:"version" required:"true" minimum:"1" doc:"The claim's current version"`
	VoidTransaction bool  `query:"void_transaction" doc:"A payment Montra recorded: also void its transaction (the money never arrived). Otherwise the transaction stays in your account as an income"`
}

// RemovePayment takes a payment off a claim: it stays as history, its
// transaction stops settling the claim (an income again once nothing
// settles claims, or voided on request) and the claim moves back from
// paid to approved when payments no longer reach the approved total.
func (s *Service) RemovePayment(ctx context.Context, id, paymentID uuid.UUID, in ClaimRemovePaymentInput) (*ClaimDTO, error) {
	return s.change(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, c *claimRow) error {
		if c.Status != claimcalc.StatusApproved && c.Status != claimcalc.StatusPaid {
			return apperr.Rule("claim_payment_locked", "Payments of a closed or cancelled claim cannot change.", map[string]string{"status": c.Status})
		}
		var txID *uuid.UUID
		var applied int64
		var origin string
		var removed *time.Time
		err := tx.QueryRow(ctx, `select transaction_id, amount_minor, origin, removed_at from reimbursement_claim_payments where id = $1 and claim_id = $2
			for update`, paymentID, c.ID).Scan(&txID, &applied, &origin, &removed)
		if database.IsNoRows(err) {
			return apperr.NotFound("claim payment")
		}
		if err != nil {
			return err
		}
		if removed != nil {
			return apperr.NotFound("claim payment")
		}
		if _, err := tx.Exec(ctx, `update reimbursement_claim_payments set removed_at = now() where id = $1`, paymentID); err != nil {
			return err
		}
		if txID != nil {
			if err := finance.ReleaseClaimPaymentInTx(ctx, tx, uid, *txID, applied); err != nil {
				return err
			}
			if in.VoidTransaction && origin == "recorded" {
				if err := s.Finance.VoidInTx(ctx, tx, uid, *txID); err != nil {
					return err
				}
			}
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		on := s.today(u.Loc)
		if err := event(ctx, tx, uid, c.ID, "payment_removed", "", "", &on, &paymentID); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, uid, "reimbursement_claim", c.ID, "payment_removed", map[string]any{"payment_id": paymentID,
			"voided": in.VoidTransaction && origin == "recorded"}); err != nil {
			return err
		}
		return s.sync(ctx, tx, uid, c)
	})
}

// ClaimPaymentCandidate is an incoming transaction that could pay a claim.
type ClaimPaymentCandidate struct {
	TransactionID uuid.UUID      `json:"transaction_id"`
	AccountID     uuid.UUID      `json:"account_id"`
	AccountName   string         `json:"account_name"`
	Type          string         `json:"type" enum:"income,reimbursement" doc:"income becomes a reimbursement when linked"`
	Amount        apitypes.Money `json:"amount"`
	Unapplied     apitypes.Money `json:"unapplied" doc:"What of it does not settle claims yet"`
	LocalDate     string         `json:"local_date"`
	Description   *string        `json:"description,omitempty"`
	Source        string         `json:"source"`
}

// PaymentCandidates lists the caller's incoming transactions in the claim
// currency that could pay it, within 60 days of its approval (or today).
func (s *Service) PaymentCandidates(ctx context.Context, id uuid.UUID) ([]ClaimPaymentCandidate, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []ClaimPaymentCandidate{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := loadClaim(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		around := s.today(u.Loc)
		if c.ApprovedOn != nil && c.Status == claimcalc.StatusApproved {
			around = *c.ApprovedOn
		}
		list, err := finance.ClaimPaymentCandidatesInTx(ctx, tx, uid, c.Currency, around)
		if err != nil {
			return err
		}
		for _, p := range list {
			out = append(out, ClaimPaymentCandidate{TransactionID: p.ID, AccountID: p.AccountID, AccountName: p.AccountName, Type: p.Type,
				Amount: apitypes.M(p.AmountMinor, p.Currency), Unapplied: apitypes.M(p.Unapplied(), p.Currency), LocalDate: dateStr(p.LocalDate),
				Description: p.Description, Source: p.Source})
		}
		return nil
	})
	return out, database.MapError(err)
}
