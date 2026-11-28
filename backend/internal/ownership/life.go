package ownership

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/owned"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// OwnedDisposal is the end of an item's life.
type OwnedDisposal struct {
	Kind                string          `json:"kind" enum:"sold,given_away,discarded,lost,stolen"`
	On                  string          `json:"on"`
	SalePrice           *apitypes.Money `json:"sale_price,omitempty" doc:"Sold: reduces the cost of ownership (net)"`
	BuyerLabel          *string         `json:"buyer_label,omitempty"`
	IncomeTransactionID *uuid.UUID      `json:"income_transaction_id,omitempty"`
	Notes               *string         `json:"notes,omitempty"`
	InsuranceClaimID    *uuid.UUID      `json:"insurance_claim_id,omitempty"`
	GiftID              *uuid.UUID      `json:"gift_id,omitempty" doc:"Given away: the gift given recording it in your Gift Register (record_gift)"`
	ItemLoanID          *uuid.UUID      `json:"item_loan_id,omitempty" doc:"Ended through Lend & Borrow"`
	CreatedAt           time.Time       `json:"created_at"`
}

func loadDisposal(ctx context.Context, tx pgx.Tx, itemID uuid.UUID) (*OwnedDisposal, error) {
	var d OwnedDisposal
	var on time.Time
	var sale *int64
	var cur *string
	err := tx.QueryRow(ctx, `select kind, disposed_on, sale_price_minor, sale_currency, buyer_label, income_transaction_id, notes, insurance_claim_id,
		gift_id, item_loan_id, created_at from owned_item_disposals where item_id = $1`, itemID).Scan(&d.Kind, &on, &sale, &cur, &d.BuyerLabel,
		&d.IncomeTransactionID, &d.Notes, &d.InsuranceClaimID, &d.GiftID, &d.ItemLoanID, &d.CreatedAt)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d.On = dateStr(on)
	if sale != nil && cur != nil {
		d.SalePrice = apitypes.MP(sale, *cur)
	}
	return &d, nil
}

// OwnedVersionInput carries the item's version.
type OwnedVersionInput struct {
	Version int32 `json:"version"`
}

func errTransition(from, action string) error {
	if from == owned.StatusLent {
		return apperr.Rule("item_on_loan", "This item is lent through Lend & Borrow. Record it returned there first.", map[string]string{"from": from, "action": action})
	}
	if owned.Terminal(from) {
		return errEnded(from)
	}
	return apperr.Rule("invalid_status_transition", "This item cannot do that in its current status.", map[string]string{"from": from, "action": action})
}

// setStatus moves an item through the state machine and records the event.
func (s *Service) setStatus(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *itemRow, action, end string, ref *uuid.UUID) (string, error) {
	to, err := owned.Next(x.Status, action, end)
	if err != nil {
		return "", errTransition(x.Status, action)
	}
	var ended *time.Time
	if owned.Terminal(to) {
		now := s.now()
		ended = &now
	}
	if _, err := tx.Exec(ctx, `update owned_items set status = $2, ended_at = $3, version = version + 1 where id = $1`, x.ID, to, ended); err != nil {
		return "", err
	}
	kind := to
	switch action {
	case owned.ActionReturned:
		kind = "returned"
	case owned.ActionBack:
		kind = "back"
	}
	if _, err := tx.Exec(ctx, `insert into owned_item_events (item_id, user_id, kind, from_status, to_status, ref_id, at) values ($1,$2,$3,$4,$5,$6,$7)`,
		x.ID, uid, kind, x.Status, to, ref, s.now()); err != nil {
		return "", err
	}
	return to, s.audit(ctx, tx, uid, x.ID, "status_"+kind, map[string]any{"from": x.Status, "to": to})
}

// statusAction runs one manual status change (repair, back).
func (s *Service) statusAction(ctx context.Context, id uuid.UUID, version int32, action string) (*OwnedItemDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *OwnedItemDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := s.lock(ctx, tx, uid, id, version)
		if err != nil {
			return err
		}
		if _, err := s.setStatus(ctx, tx, uid, x, action, "", nil); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// SendToRepair marks an owned item in repair.
func (s *Service) SendToRepair(ctx context.Context, id uuid.UUID, version int32) (*OwnedItemDetail, error) {
	return s.statusAction(ctx, id, version, owned.ActionRepair)
}

// BackFromRepair marks an item back from repair.
func (s *Service) BackFromRepair(ctx context.Context, id uuid.UUID, version int32) (*OwnedItemDetail, error) {
	return s.statusAction(ctx, id, version, owned.ActionBack)
}

// OwnedEndInput records the end of an item's life.
type OwnedEndInput struct {
	Version             int32      `json:"version"`
	Kind                string     `json:"kind" enum:"sold,given_away,discarded,lost,stolen"`
	On                  string     `json:"on,omitempty" doc:"YYYY-MM-DD; default today"`
	SalePrice           string     `json:"sale_price,omitempty" doc:"Sold: required"`
	SaleCurrency        string     `json:"sale_currency,omitempty" pattern:"^([A-Z]{3})?$" doc:"Default the item's currency"`
	BuyerLabel          string     `json:"buyer_label,omitempty" maxLength:"80" doc:"Sold: who bought it (a label, not contact details)"`
	IncomeTransactionID *uuid.UUID `json:"income_transaction_id,omitempty" doc:"Sold: link one of your income transactions"`
	CreateIncome        *struct {
		AccountID uuid.UUID `json:"account_id" doc:"One of your accounts in the sale currency"`
	} `json:"create_income,omitempty" doc:"Sold: record the sale as income (category \"Sale of personal items\")"`
	Notes            string        `json:"notes,omitempty" maxLength:"1000"`
	InsuranceClaimID *uuid.UUID    `json:"insurance_claim_id,omitempty" doc:"Lost, stolen or discarded: one of this item's claims"`
	RecordGift       *OwnedEndGift `json:"record_gift,omitempty" doc:"Given away: also record it as a gift given (an item) in your Gift Register, linked both ways"`
}

// OwnedEndGift records a given-away item in the Gift Register.
type OwnedEndGift struct {
	FamilyID       *uuid.UUID `json:"family_id,omitempty" doc:"A family card of your own Gift Register"`
	FamilyName     string     `json:"family_name,omitempty" maxLength:"120" doc:"Or a name: the one active card with this name, or a new card"`
	EstimatedValue string     `json:"estimated_value,omitempty" doc:"The item's estimated value (default: its purchase price, in the item's currency)"`
	Currency       string     `json:"currency,omitempty" pattern:"^([A-Z]{3})?$" doc:"Default the item's currency"`
	Note           string     `json:"note,omitempty" maxLength:"500" doc:"Shown on the gift"`
}

// giftValue is the estimated value of a given-away item: the value typed,
// or the purchase price in the item's currency.
func giftValue(x *itemRow, g *OwnedEndGift) (int64, string, error) {
	cur := g.Currency
	if cur == "" {
		cur = x.cur
	}
	if !currency.Valid(cur) {
		return 0, "", apperr.FieldError("body.record_gift.currency", "Unsupported currency.")
	}
	if g.EstimatedValue == "" {
		if cur != x.cur || x.price <= 0 {
			return 0, "", apperr.FieldError("body.record_gift.estimated_value", "Enter the item's estimated value.")
		}
		return x.price, cur, nil
	}
	amt, err := finance.ParseSignedAmount("body.record_gift.estimated_value", g.EstimatedValue, cur)
	if err != nil {
		return 0, "", err
	}
	if amt <= 0 {
		return 0, "", apperr.FieldError("body.record_gift.estimated_value", "Enter an estimated value above zero.")
	}
	return amt, cur, nil
}

// SaleCategoryKey is the system key of the income category sales go to.
const SaleCategoryKey = "sale_of_personal_items"

// saleCategory finds (or creates) the "Sale of personal items" income
// category.
func saleCategory(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `select id from categories where user_id = $1 and status = 'active' and kind in ('income','both')
		and (system_key = $2 or (parent_id is null and lower(name) = 'sale of personal items')) order by (system_key = $2) desc nulls last limit 1`,
		uid, SaleCategoryKey).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !database.IsNoRows(err) {
		return uuid.Nil, err
	}
	err = tx.QueryRow(ctx, `insert into categories (user_id, name, kind, icon, color, system_key, sort_order)
		values ($1,'Sale of personal items','income','sell','#2A9D8F',$2,1000) on conflict do nothing returning id`, uid, SaleCategoryKey).Scan(&id)
	if database.IsNoRows(err) {
		// A merged or archived category holds the key; use a plain one.
		err = tx.QueryRow(ctx, `insert into categories (user_id, name, kind, icon, color, sort_order)
			values ($1,'Sale of personal items','income','sell','#2A9D8F',1000) returning id`, uid).Scan(&id)
	}
	return id, err
}

// End records the end of an item's life (idempotent per key: it may
// create an income transaction). Reminders stop; history is kept.
func (s *Service) End(ctx context.Context, key string, id uuid.UUID, in OwnedEndInput) (*OwnedItemDetail, bool, error) {
	return s.idem(ctx, key, "owned_items.end", struct {
		ID uuid.UUID
		In OwnedEndInput
	}{id, in}, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		x, err := s.lock(ctx, tx, uid, id, in.Version)
		if err != nil {
			return uuid.Nil, err
		}
		if !owned.Terminal(in.Kind) {
			return uuid.Nil, apperr.FieldError("body.kind", "Choose sold, given_away, discarded, lost or stolen.")
		}
		if _, err := owned.Next(x.Status, owned.ActionEnd, in.Kind); err != nil {
			return uuid.Nil, errTransition(x.Status, owned.ActionEnd)
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return uuid.Nil, err
		}
		today := s.today(u.Loc)
		on := today
		if in.On != "" {
			if on, err = parseDate("body.on", in.On); err != nil {
				return uuid.Nil, err
			}
			if on.After(today) || on.Before(x.purchased) {
				return uuid.Nil, apperr.FieldError("body.on", "Choose a date between the purchase and today.")
			}
		}
		notes, err := cleanText("body.notes", in.Notes, 1000)
		if err != nil {
			return uuid.Nil, err
		}
		var sale *int64
		var saleCur, buyer *string
		var income *uuid.UUID
		if in.Kind == owned.StatusSold {
			cur := in.SaleCurrency
			if cur == "" {
				cur = x.cur
			}
			if !currency.Valid(cur) {
				return uuid.Nil, apperr.FieldError("body.sale_currency", "Unsupported currency.")
			}
			if in.SalePrice == "" {
				return uuid.Nil, apperr.FieldError("body.sale_price", "Enter the sale price.")
			}
			amt, err := finance.ParseSignedAmount("body.sale_price", in.SalePrice, cur)
			if err != nil {
				return uuid.Nil, err
			}
			if amt < 0 {
				return uuid.Nil, apperr.FieldError("body.sale_price", "Amount cannot be negative.")
			}
			sale, saleCur = &amt, &cur
			if buyer, err = cleanText("body.buyer_label", in.BuyerLabel, 80); err != nil {
				return uuid.Nil, err
			}
			switch {
			case in.IncomeTransactionID != nil && in.CreateIncome != nil:
				return uuid.Nil, apperr.FieldError("body.create_income", "Link an income or create one, not both.")
			case in.IncomeTransactionID != nil:
				var typ, status string
				err := tx.QueryRow(ctx, `select type, status from transactions where id = $1 and user_id = $2 and deleted_at is null`,
					*in.IncomeTransactionID, uid).Scan(&typ, &status)
				if database.IsNoRows(err) || (err == nil && (typ != "income" || status == "voided")) {
					return uuid.Nil, apperr.FieldError("body.income_transaction_id", "Choose one of your income transactions.")
				}
				if err != nil {
					return uuid.Nil, err
				}
				income = in.IncomeTransactionID
			case in.CreateIncome != nil:
				if amt == 0 {
					return uuid.Nil, apperr.FieldError("body.sale_price", "A sale for nothing has no income to record.")
				}
				cat, err := saleCategory(ctx, tx, uid)
				if err != nil {
					return uuid.Nil, err
				}
				tid, err := s.Finance.CreateInTx(ctx, tx, uid, finance.TransactionInput{Type: "income", AccountID: in.CreateIncome.AccountID,
					Amount: money.Format(amt, cur), Currency: cur, LocalDate: dateStr(on), CategoryID: &cat, Description: clip("Sold: "+x.Name, 500)},
					"manual", nil)
				if err != nil {
					return uuid.Nil, err
				}
				income = &tid
			}
		} else if in.SalePrice != "" || in.BuyerLabel != "" || in.IncomeTransactionID != nil || in.CreateIncome != nil {
			return uuid.Nil, apperr.FieldError("body.sale_price", "A sale price, buyer and income apply to sold items only.")
		}
		if in.InsuranceClaimID != nil {
			if in.Kind != owned.StatusLost && in.Kind != owned.StatusStolen && in.Kind != owned.StatusDiscarded {
				return uuid.Nil, apperr.FieldError("body.insurance_claim_id", "A claim can be linked when the item was lost, stolen or discarded.")
			}
			var ok bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from owned_item_claims where id = $1 and item_id = $2)`, *in.InsuranceClaimID, x.ID).Scan(&ok); err != nil {
				return uuid.Nil, err
			}
			if !ok {
				return uuid.Nil, apperr.FieldError("body.insurance_claim_id", "Choose a claim of this item.")
			}
		}
		var giftVal int64
		var giftCur, giftNote string
		if g := in.RecordGift; g != nil {
			if in.Kind != owned.StatusGivenAway {
				return uuid.Nil, apperr.FieldError("body.record_gift", "Only an item given away can be recorded as a gift.")
			}
			if s.Gifts == nil {
				return uuid.Nil, apperr.FieldError("body.record_gift", "The Gift Register is not available.")
			}
			if giftVal, giftCur, err = giftValue(x, g); err != nil {
				return uuid.Nil, err
			}
			n, err := cleanText("body.record_gift.note", g.Note, 500)
			if err != nil {
				return uuid.Nil, err
			}
			if n != nil {
				giftNote = *n
			}
		}
		if _, err := s.setStatus(ctx, tx, uid, x, owned.ActionEnd, in.Kind, nil); err != nil {
			return uuid.Nil, err
		}
		var giftID *uuid.UUID
		if g := in.RecordGift; g != nil {
			id, err := s.Gifts(ctx, tx, uid, GivenAwayGift{OwnedItemID: x.ID, FamilyID: g.FamilyID, FamilyName: g.FamilyName, ValueMinor: giftVal,
				Currency: giftCur, On: on, ItemName: x.Name, Note: giftNote, Field: "body.record_gift."})
			if err != nil {
				return uuid.Nil, err
			}
			giftID = &id
			if err := s.audit(ctx, tx, uid, x.ID, "recorded_as_gift", map[string]any{"gift_id": id}); err != nil {
				return uuid.Nil, err
			}
		}
		_, err = tx.Exec(ctx, `insert into owned_item_disposals (item_id, user_id, kind, disposed_on, sale_price_minor, sale_currency, buyer_label,
			income_transaction_id, notes, insurance_claim_id, gift_id) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, x.ID, uid, in.Kind, on, sale, saleCur,
			buyer, income, notes, in.InsuranceClaimID, giftID)
		return x.ID, err
	})
}

// ---------------------------------------------------------------- Lend & Borrow

// LendInTx puts an owned item in lent for a Lend & Borrow item loan (inside
// that loan's transaction, as its owner). Only an owned item of the caller
// can be lent (422 otherwise).
func (s *Service) LendInTx(ctx context.Context, tx pgx.Tx, uid, itemID, loanID uuid.UUID) (string, error) {
	x, err := s.load(ctx, tx, uid, itemID, true)
	if isNotFound(err) {
		return "", apperr.FieldError("body.owned_item_id", "Choose one of your items.")
	}
	if err != nil {
		return "", err
	}
	if x.Status != owned.StatusOwned {
		return "", apperr.Rule("owned_item_not_available", "This item cannot be lent now (it is "+x.Status+").", map[string]string{"status": x.Status})
	}
	ref := loanID
	if _, err := s.setStatus(ctx, tx, uid, x, owned.ActionLend, "", &ref); err != nil {
		return "", err
	}
	return x.Name, nil
}

// Loan outcomes.
const (
	LoanReturned  = "returned"
	LoanLost      = "lost"       // lost or damaged
	LoanGivenAway = "given_away" // the borrower kept it
)

// LoanEndedInTx follows a Lend & Borrow loan closing: returned puts the
// item back to owned; lost or damaged sets lost; given away sets
// given_away (with an end-of-life record). An item that is no longer lent
// (or not the caller's) is left as it is.
func (s *Service) LoanEndedInTx(ctx context.Context, tx pgx.Tx, uid, itemID, loanID uuid.UUID, outcome, note string) error {
	x, err := s.load(ctx, tx, uid, itemID, true)
	if isNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if x.Status != owned.StatusLent {
		return nil
	}
	action := map[string]string{LoanReturned: owned.ActionReturned, LoanLost: owned.ActionLoanLost, LoanGivenAway: owned.ActionLoanGift}[outcome]
	if action == "" {
		return nil
	}
	ref := loanID
	to, err := s.setStatus(ctx, tx, uid, x, action, "", &ref)
	if err != nil {
		return err
	}
	if !owned.Terminal(to) {
		return nil
	}
	var notes *string
	if n, err := cleanText("note", note, 1000); err == nil {
		notes = n
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into owned_item_disposals (item_id, user_id, kind, disposed_on, notes, item_loan_id) values ($1,$2,$3,$4,$5,$6)
		on conflict (item_id) do nothing`, x.ID, uid, to, s.today(u.Loc), notes, loanID)
	return err
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	ae := apperr.From(err)
	return ae != nil && ae.Status == 404
}
