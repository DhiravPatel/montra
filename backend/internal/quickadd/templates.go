package quickadd

import (
	"context"
	"slices"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
)

// QuickAddTemplateInput creates a template.
type QuickAddTemplateInput struct {
	Name            string      `json:"name" minLength:"1" maxLength:"80" doc:"1 to 40 characters after trimming; shown on the favourite"`
	Type            string      `json:"type" enum:"expense,income,transfer"`
	AccountID       uuid.UUID   `json:"account_id" doc:"One of your active accounts (the source account of a transfer)"`
	ToAccountID     *uuid.UUID  `json:"to_account_id,omitempty" doc:"Transfers only: the destination account"`
	CategoryID      *uuid.UUID  `json:"category_id,omitempty" doc:"Expense and income only"`
	MerchantID      *uuid.UUID  `json:"merchant_id,omitempty" doc:"Expense and income only"`
	MerchantName    string      `json:"merchant_name,omitempty" maxLength:"120" doc:"Instead of merchant_id: resolved to an existing merchant or alias, or created, as a transaction does"`
	PaymentMethodID *uuid.UUID  `json:"payment_method_id,omitempty" doc:"Expense and income only"`
	TagIDs          []uuid.UUID `json:"tag_ids,omitempty" maxItems:"20" doc:"Expense and income only"`
	Description     string      `json:"description,omitempty" maxLength:"500"`
	Notes           string      `json:"notes,omitempty" maxLength:"4000"`
	Amount          string      `json:"amount,omitempty" doc:"Optional decimal in the (source) account's currency; without it the amount is asked at use time"`
	Pin             bool        `json:"pin,omitempty" doc:"Also add it at the end of the favourites (422 pin_limit_reached when 8 are pinned)"`
}

// QuickAddTemplatePatch edits a template: only the fields sent change.
type QuickAddTemplatePatch struct {
	Version         int32        `json:"version"`
	Name            *string      `json:"name,omitempty" maxLength:"80"`
	AccountID       *uuid.UUID   `json:"account_id,omitempty"`
	ToAccountID     *uuid.UUID   `json:"to_account_id,omitempty" doc:"Transfers only"`
	CategoryID      *uuid.UUID   `json:"category_id,omitempty"`
	MerchantID      *uuid.UUID   `json:"merchant_id,omitempty"`
	MerchantName    *string      `json:"merchant_name,omitempty" maxLength:"120" doc:"Instead of merchant_id"`
	PaymentMethodID *uuid.UUID   `json:"payment_method_id,omitempty"`
	TagIDs          *[]uuid.UUID `json:"tag_ids,omitempty" maxItems:"20" doc:"Replaces the whole list ([] empties it)"`
	Description     *string      `json:"description,omitempty" maxLength:"500" doc:"\"\" clears it"`
	Notes           *string      `json:"notes,omitempty" maxLength:"4000" doc:"\"\" clears it"`
	Amount          *string      `json:"amount,omitempty" doc:"Required again when the account's currency changes"`
	Clear           []string     `json:"clear,omitempty" enum:"category_id,merchant_id,payment_method_id,amount" doc:"Optional fields to empty; a field cannot be both sent and cleared"`
}

// QuickAddFromTransactionInput saves one of the caller's transactions as a template.
type QuickAddFromTransactionInput struct {
	TransactionID uuid.UUID `json:"transaction_id" doc:"An expense, an income, or either side of a transfer"`
	Name          string    `json:"name" minLength:"1" maxLength:"80" doc:"1 to 40 characters after trimming"`
	IncludeAmount *bool     `json:"include_amount,omitempty" doc:"Keep the transaction's amount (default true)"`
	Pin           bool      `json:"pin,omitempty" doc:"Also add it at the end of the favourites (422 pin_limit_reached when 8 are pinned)"`
}

// QuickAddListInput filters GET /quick-add/templates.
type QuickAddListInput struct {
	Sort string `query:"sort" enum:"pinned,most_used,recent,name," doc:"pinned (default): favourites in their order, then by name; most_used: by usage count; recent: last used first; name"`
}

// row is what a template stores.
type row struct {
	name            string
	typ             string
	accountID       uuid.UUID
	toAccountID     *uuid.UUID
	categoryID      *uuid.UUID
	merchantID      *uuid.UUID
	paymentMethodID *uuid.UUID
	tagIDs          []uuid.UUID
	description     *string
	notes           *string
	amountMinor     *int64
	currency        string
}

// List returns every template of the caller.
func (s *Service) List(ctx context.Context, in QuickAddListInput) (*QuickAddTemplateList, error) {
	return read(ctx, s, func(tx pgx.Tx, uid uuid.UUID) (QuickAddTemplateList, error) {
		return listAll(ctx, tx, uid, in.Sort)
	})
}

func listAll(ctx context.Context, tx pgx.Tx, uid uuid.UUID, sort string) (QuickAddTemplateList, error) {
	out := QuickAddTemplateList{MaxPins: MaxPins, MaxTemplates: caps.QuickAddTemplates}
	var err error
	if out.PinsVersion, err = pinsVersion(ctx, tx, uid); err != nil {
		return out, err
	}
	out.Templates, err = listTemplates(ctx, tx, uid, "", listOrders[sort])
	return out, err
}

// Get returns one template.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*QuickAddTemplate, error) {
	return read(ctx, s, func(tx pgx.Tx, uid uuid.UUID) (QuickAddTemplate, error) {
		t, err := getTemplate(ctx, tx, uid, id, false)
		if err != nil {
			return QuickAddTemplate{}, err
		}
		return t.dto, nil
	})
}

// Create saves a new template (idempotent).
func (s *Service) Create(ctx context.Context, key string, in QuickAddTemplateInput) (*QuickAddTemplate, bool, error) {
	return idem(ctx, s, key, "quick_add.template.create", in, func(tx pgx.Tx, uid uuid.UUID) (QuickAddTemplate, error) {
		name, err := nameText(in.Name)
		if err != nil {
			return QuickAddTemplate{}, err
		}
		r := row{name: name, typ: in.Type, accountID: in.AccountID, toAccountID: in.ToAccountID, categoryID: in.CategoryID,
			merchantID: in.MerchantID, paymentMethodID: in.PaymentMethodID, tagIDs: in.TagIDs}
		if r.description, err = cleanText("body.description", in.Description, 500); err != nil {
			return QuickAddTemplate{}, err
		}
		if r.notes, err = cleanText("body.notes", in.Notes, 4000); err != nil {
			return QuickAddTemplate{}, err
		}
		if err := s.merchantByName(ctx, tx, uid, &r, in.MerchantID != nil, in.MerchantName); err != nil {
			return QuickAddTemplate{}, err
		}
		if err := checkRefs(ctx, tx, uid, &r); err != nil {
			return QuickAddTemplate{}, err
		}
		if in.Amount != "" {
			a, err := finance.ParseAmount("body.amount", in.Amount, r.currency)
			if err != nil {
				return QuickAddTemplate{}, err
			}
			r.amountMinor = &a
		}
		return insertTemplate(ctx, tx, uid, r, in.Pin, "manual")
	})
}

// merchantByName resolves merchant_name into r.merchantID.
func (s *Service) merchantByName(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r *row, hasID bool, name string) error {
	if finance.NormalizeName(name) == "" {
		return nil
	}
	if hasID {
		return apperr.FieldError("body.merchant_name", "Send merchant_id or merchant_name, not both.")
	}
	if r.typ == TypeTransfer {
		return apperr.FieldError("body.merchant_name", "A transfer has no merchant.")
	}
	if s.ResolveMerchant == nil {
		return notConfigured()
	}
	id, err := s.ResolveMerchant(ctx, tx, uid, name)
	if err != nil {
		return err
	}
	r.merchantID = id
	return nil
}

// checkRefs verifies that every reference of r is the caller's own and can
// be used by a new transaction today, follows merges, de-duplicates the
// tags and sets r.currency to the (source) account's currency.
func checkRefs(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r *row) error {
	account := func(field string, id uuid.UUID) (string, error) {
		var cur, status string
		err := tx.QueryRow(ctx, `select currency, status from financial_accounts where id = $1 and user_id = $2`, id, uid).Scan(&cur, &status)
		if database.IsNoRows(err) {
			return "", apperr.FieldError(field, "Choose one of your accounts.")
		}
		if err != nil {
			return "", err
		}
		if status != "active" {
			return "", apperr.Rule("account_inactive", "This account is archived or closed. Restore it to add transactions.", nil)
		}
		return cur, nil
	}
	cur, err := account("body.account_id", r.accountID)
	if err != nil {
		return err
	}
	r.currency = cur
	if r.typ == TypeTransfer {
		switch {
		case r.toAccountID == nil:
			return apperr.FieldError("body.to_account_id", "Choose the account the money goes to.")
		case *r.toAccountID == r.accountID:
			return apperr.FieldError("body.to_account_id", "Choose two different accounts.")
		case r.categoryID != nil:
			return apperr.FieldError("body.category_id", "A transfer has no category.")
		case r.merchantID != nil:
			return apperr.FieldError("body.merchant_id", "A transfer has no merchant.")
		case r.paymentMethodID != nil:
			return apperr.FieldError("body.payment_method_id", "A transfer has no payment method.")
		case len(r.tagIDs) > 0:
			return apperr.FieldError("body.tag_ids", "A transfer has no tags.")
		}
		if _, err := account("body.to_account_id", *r.toAccountID); err != nil {
			return err
		}
		return nil
	}
	if r.toAccountID != nil {
		return apperr.FieldError("body.to_account_id", "Only a transfer has a destination account.")
	}
	if r.categoryID != nil {
		var id uuid.UUID
		var kind, status string
		err := tx.QueryRow(ctx, `select c.id, c.kind, c.status from categories c0
			join categories c on c.id = case when c0.status = 'merged' then c0.merged_into_id else c0.id end
			where c0.id = $1 and c0.user_id = $2`, *r.categoryID, uid).Scan(&id, &kind, &status)
		if database.IsNoRows(err) {
			return apperr.FieldError("body.category_id", "Category not found.")
		}
		if err != nil {
			return err
		}
		if status != "active" {
			return apperr.FieldError("body.category_id", "This category is archived.")
		}
		if !categoryFits(kind, r.typ) {
			return apperr.FieldError("body.category_id", "Choose a category that matches the transaction type.")
		}
		r.categoryID = &id
	}
	if r.merchantID != nil {
		var id uuid.UUID
		var status string
		err := tx.QueryRow(ctx, `select m.id, m.status from merchants m0
			join merchants m on m.id = case when m0.status = 'merged' then m0.merged_into_id else m0.id end
			where m0.id = $1 and m0.user_id = $2`, *r.merchantID, uid).Scan(&id, &status)
		if database.IsNoRows(err) || (err == nil && status != "active") {
			return apperr.FieldError("body.merchant_id", "Merchant not found.")
		}
		if err != nil {
			return err
		}
		r.merchantID = &id
	}
	if r.paymentMethodID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from payment_methods where id = $1 and user_id = $2 and archived_at is null)`,
			*r.paymentMethodID, uid).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return apperr.FieldError("body.payment_method_id", "Payment method not found.")
		}
	}
	tags := make([]uuid.UUID, 0, len(r.tagIDs))
	for _, id := range r.tagIDs {
		if !slices.Contains(tags, id) {
			tags = append(tags, id)
		}
	}
	r.tagIDs = tags
	if len(tags) > 0 {
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from tags where id = any($1) and user_id = $2 and archived_at is null`, tags, uid).Scan(&n); err != nil {
			return err
		}
		if n != len(tags) {
			return apperr.FieldError("body.tag_ids", "Tag not found.")
		}
	}
	return nil
}

func pinLimit() error {
	return apperr.Rule("pin_limit_reached", "You can pin up to 8 favourites. Unpin one first.", map[string]string{"limit": strconv.Itoa(MaxPins)})
}

// insertTemplate stores r under the pinned-list lock: the cap and the pin
// limit are checked and the position assigned one edit at a time.
func insertTemplate(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r row, pin bool, source string) (QuickAddTemplate, error) {
	if _, err := lockPins(ctx, tx, uid); err != nil {
		return QuickAddTemplate{}, err
	}
	if err := checkCap(ctx, tx, uid); err != nil {
		return QuickAddTemplate{}, err
	}
	var position *int32
	if pin {
		var pinned int32
		if err := tx.QueryRow(ctx, `select count(*) from quick_add_templates where user_id = $1 and pinned_position is not null`, uid).Scan(&pinned); err != nil {
			return QuickAddTemplate{}, err
		}
		if pinned >= MaxPins {
			return QuickAddTemplate{}, pinLimit()
		}
		pinned++
		position = &pinned
	}
	if r.tagIDs == nil {
		r.tagIDs = []uuid.UUID{}
	}
	id := uuid.New()
	if _, err := tx.Exec(ctx, `insert into quick_add_templates (id, user_id, name, type, account_id, to_account_id, category_id, merchant_id,
		payment_method_id, tag_ids, description, notes, amount_minor, currency, pinned_position)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		id, uid, r.name, r.typ, r.accountID, r.toAccountID, r.categoryID, r.merchantID, r.paymentMethodID, r.tagIDs,
		r.description, r.notes, r.amountMinor, r.currency, position); err != nil {
		return QuickAddTemplate{}, err
	}
	if pin {
		if err := bumpPins(ctx, tx, uid); err != nil {
			return QuickAddTemplate{}, err
		}
	}
	if err := record(ctx, tx, uid, id, "created", map[string]any{"type": r.typ, "source": source, "pinned": pin}); err != nil {
		return QuickAddTemplate{}, err
	}
	t, err := getTemplate(ctx, tx, uid, id, false)
	if err != nil {
		return QuickAddTemplate{}, err
	}
	return t.dto, nil
}

// CreateFromTransaction saves one of the caller's transactions as a
// template (idempotent). The references are the transaction's own, so the
// template stores nothing a transaction could not; when one of them has
// since been archived the new template says "needs fixing".
func (s *Service) CreateFromTransaction(ctx context.Context, key string, in QuickAddFromTransactionInput) (*QuickAddTemplate, bool, error) {
	return idem(ctx, s, key, "quick_add.template.from_transaction", in, func(tx pgx.Tx, uid uuid.UUID) (QuickAddTemplate, error) {
		name, err := nameText(in.Name)
		if err != nil {
			return QuickAddTemplate{}, err
		}
		r := row{name: name}
		var transferID *uuid.UUID
		var amount int64
		err = tx.QueryRow(ctx, `select t.type, t.account_id, t.category_id, t.merchant_id, t.payment_method_id, t.description, t.notes,
			t.amount_minor, t.currency, t.transfer_id,
			coalesce((select array_agg(tt.tag_id order by tt.tag_id) from transaction_tags tt where tt.transaction_id = t.id), '{}')
			from transactions t where t.id = $1 and t.user_id = $2`, in.TransactionID, uid).Scan(&r.typ, &r.accountID, &r.categoryID, &r.merchantID,
			&r.paymentMethodID, &r.description, &r.notes, &amount, &r.currency, &transferID, &r.tagIDs)
		if database.IsNoRows(err) {
			return QuickAddTemplate{}, apperr.NotFound("transaction")
		}
		if err != nil {
			return QuickAddTemplate{}, err
		}
		switch r.typ {
		case TypeExpense, TypeIncome:
		case TypeTransfer:
			if transferID == nil {
				return QuickAddTemplate{}, unsupportedType(r.typ)
			}
			// Either side of a transfer gives the same template: both accounts
			// and the amount that left the source account.
			var to uuid.UUID
			if err := tx.QueryRow(ctx, `select from_account_id, to_account_id, from_amount_minor, from_currency from transfers
				where id = $1 and user_id = $2`, *transferID, uid).Scan(&r.accountID, &to, &amount, &r.currency); err != nil {
				if database.IsNoRows(err) {
					return QuickAddTemplate{}, unsupportedType(r.typ)
				}
				return QuickAddTemplate{}, err
			}
			r.toAccountID, r.categoryID, r.merchantID, r.paymentMethodID, r.tagIDs = &to, nil, nil, nil, nil
		default:
			return QuickAddTemplate{}, unsupportedType(r.typ)
		}
		// Text a transaction already holds was accepted there; a template
		// still never keeps a card number, PIN or OTP.
		if r.description, err = cleanText("body.description", deref(r.description), 500); err != nil {
			r.description = nil
		}
		if r.notes, err = cleanText("body.notes", deref(r.notes), 4000); err != nil {
			r.notes = nil
		}
		if len(r.tagIDs) > 20 {
			r.tagIDs = r.tagIDs[:20]
		}
		if in.IncludeAmount == nil || *in.IncludeAmount {
			r.amountMinor = &amount
		}
		return insertTemplate(ctx, tx, uid, r, in.Pin, "transaction")
	})
}

func unsupportedType(typ string) error {
	return apperr.Rule("template_type_unsupported", "Only an expense, an income or a transfer can be saved as a template.",
		map[string]string{"type": typ})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Update edits a template (versioned). An edit must leave every reference
// usable: that is how a template that needs fixing is fixed.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in QuickAddTemplatePatch) (*QuickAddTemplate, error) {
	return write(ctx, s, func(tx pgx.Tx, uid uuid.UUID) (QuickAddTemplate, error) {
		t, err := getTemplate(ctx, tx, uid, id, true)
		if err != nil {
			return QuickAddTemplate{}, err
		}
		if in.Version != t.dto.Version {
			return QuickAddTemplate{}, apperr.VersionConflict()
		}
		cleared := func(f string) bool { return slices.Contains(in.Clear, f) }
		for _, f := range []struct {
			name string
			sent bool
		}{
			{"category_id", in.CategoryID != nil},
			{"merchant_id", in.MerchantID != nil || (in.MerchantName != nil && finance.NormalizeName(*in.MerchantName) != "")},
			{"payment_method_id", in.PaymentMethodID != nil},
			{"amount", in.Amount != nil && *in.Amount != ""},
		} {
			if f.sent && cleared(f.name) {
				return QuickAddTemplate{}, apperr.FieldError("body.clear", "A field cannot be both sent and cleared: "+f.name+".")
			}
		}
		r := row{name: t.dto.Name, typ: t.dto.Type, accountID: t.dto.Account.ID, categoryID: t.categoryID, merchantID: t.merchantID,
			paymentMethodID: t.paymentMethodID, tagIDs: t.tagIDs, description: t.dto.Description, notes: t.dto.Notes, amountMinor: t.amountMinor}
		if t.dto.ToAccount != nil {
			r.toAccountID = &t.dto.ToAccount.ID
		}
		if in.Name != nil {
			if r.name, err = nameText(*in.Name); err != nil {
				return QuickAddTemplate{}, err
			}
		}
		if in.AccountID != nil {
			r.accountID = *in.AccountID
		}
		if in.ToAccountID != nil {
			r.toAccountID = in.ToAccountID
		}
		if in.CategoryID != nil {
			r.categoryID = in.CategoryID
		} else if cleared("category_id") {
			r.categoryID = nil
		}
		if in.MerchantID != nil {
			r.merchantID = in.MerchantID
		} else if cleared("merchant_id") {
			r.merchantID = nil
		}
		if in.MerchantName != nil {
			if err := s.merchantByName(ctx, tx, uid, &r, in.MerchantID != nil, *in.MerchantName); err != nil {
				return QuickAddTemplate{}, err
			}
		}
		if in.PaymentMethodID != nil {
			r.paymentMethodID = in.PaymentMethodID
		} else if cleared("payment_method_id") {
			r.paymentMethodID = nil
		}
		if in.TagIDs != nil {
			r.tagIDs = *in.TagIDs
		}
		if in.Description != nil {
			if r.description, err = cleanText("body.description", *in.Description, 500); err != nil {
				return QuickAddTemplate{}, err
			}
		}
		if in.Notes != nil {
			if r.notes, err = cleanText("body.notes", *in.Notes, 4000); err != nil {
				return QuickAddTemplate{}, err
			}
		}
		if err := checkRefs(ctx, tx, uid, &r); err != nil {
			return QuickAddTemplate{}, err
		}
		switch {
		case cleared("amount"):
			r.amountMinor = nil
		case in.Amount != nil && *in.Amount != "":
			a, err := finance.ParseAmount("body.amount", *in.Amount, r.currency)
			if err != nil {
				return QuickAddTemplate{}, err
			}
			r.amountMinor = &a
		case r.amountMinor != nil && r.currency != t.dto.Currency:
			// The stored minor units are in the old currency.
			return QuickAddTemplate{}, apperr.FieldCode("body.amount", "amount_currency_changed",
				"Enter the amount again in the account's currency ("+r.currency+").", map[string]string{"currency": r.currency})
		}
		if r.tagIDs == nil {
			r.tagIDs = []uuid.UUID{}
		}
		if _, err := tx.Exec(ctx, `update quick_add_templates set name = $3, account_id = $4, to_account_id = $5, category_id = $6, merchant_id = $7,
			payment_method_id = $8, tag_ids = $9, description = $10, notes = $11, amount_minor = $12, currency = $13, version = version + 1
			where id = $1 and user_id = $2`, id, uid, r.name, r.accountID, r.toAccountID, r.categoryID, r.merchantID, r.paymentMethodID,
			r.tagIDs, r.description, r.notes, r.amountMinor, r.currency); err != nil {
			return QuickAddTemplate{}, err
		}
		if err := record(ctx, tx, uid, id, "updated", map[string]any{"was_state": t.dto.State}); err != nil {
			return QuickAddTemplate{}, err
		}
		out, err := getTemplate(ctx, tx, uid, id, false)
		if err != nil {
			return QuickAddTemplate{}, err
		}
		return out.dto, nil
	})
}

// Delete removes a template; the favourites after it move up.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := write(ctx, s, func(tx pgx.Tx, uid uuid.UUID) (struct{}, error) {
		if _, err := lockPins(ctx, tx, uid); err != nil {
			return struct{}{}, err
		}
		var position *int32
		err := tx.QueryRow(ctx, `delete from quick_add_templates where id = $1 and user_id = $2 returning pinned_position`, id, uid).Scan(&position)
		if database.IsNoRows(err) {
			return struct{}{}, apperr.NotFound("template")
		}
		if err != nil {
			return struct{}{}, err
		}
		if position != nil {
			if err := closePinGaps(ctx, tx, uid); err != nil {
				return struct{}{}, err
			}
			if err := bumpPins(ctx, tx, uid); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, record(ctx, tx, uid, id, "deleted", map[string]any{"was_pinned": position != nil})
	})
	return err
}
