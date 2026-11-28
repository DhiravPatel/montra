package quickadd

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// Template types.
const (
	TypeExpense  = "expense"
	TypeIncome   = "income"
	TypeTransfer = "transfer"
)

// Template states.
const (
	StateReady       = "ready"
	StateNeedsFixing = "needs_fixing"
)

// Inputs a use may need from the person.
const (
	InputAmount   = "amount"
	InputToAmount = "to_amount"
)

// QuickAddAccountRef is the account a template points at.
type QuickAddAccountRef struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Currency    string    `json:"currency"`
	AccountType string    `json:"account_type"`
}

// QuickAddPaymentMethodRef is the payment method a template points at.
type QuickAddPaymentMethodRef struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
	Kind  string    `json:"kind"`
}

// QuickAddProblem is one reference that can no longer be used.
type QuickAddProblem struct {
	Field string `json:"field" enum:"account,to_account,category,merchant,payment_method,tags"`
	Code  string `json:"code" enum:"account_inactive,currency_changed,category_unavailable,category_mismatch,merchant_unavailable,payment_method_unavailable,tag_unavailable" doc:"account_inactive: the account is archived or closed; currency_changed: the account's currency is no longer the template's; category_unavailable: archived or deleted; category_mismatch: the category no longer fits the type; merchant_unavailable, payment_method_unavailable, tag_unavailable: archived or deleted"`
}

// QuickAddTemplate is a Quick Add template as returned by the API.
type QuickAddTemplate struct {
	ID             uuid.UUID                 `json:"id"`
	Name           string                    `json:"name"`
	Type           string                    `json:"type" enum:"expense,income,transfer"`
	State          string                    `json:"state" enum:"ready,needs_fixing" doc:"needs_fixing: a reference is archived or deleted (see problems); it cannot be used until it is edited, but it still opens the full form with the valid parts"`
	Problems       []QuickAddProblem         `json:"problems" doc:"Empty when ready"`
	NeedsInput     []string                  `json:"needs_input" enum:"amount,to_amount" doc:"What must be entered at use time: amount when the template has none; to_amount (the amount received) for a transfer between accounts in different currencies"`
	OneTap         bool                      `json:"one_tap" doc:"True when a use needs nothing more: ready and needs_input is empty"`
	Account        QuickAddAccountRef        `json:"account" doc:"The account (the source account of a transfer). Present even when it is archived or closed"`
	ToAccount      *QuickAddAccountRef       `json:"to_account,omitempty" doc:"Transfers: the destination account"`
	Category       *finance.CategoryRef      `json:"category,omitempty" doc:"Absent when none was chosen or it can no longer be used"`
	Merchant       *finance.MerchantRef      `json:"merchant,omitempty" doc:"Absent when none was chosen or it can no longer be used"`
	PaymentMethod  *QuickAddPaymentMethodRef `json:"payment_method,omitempty" doc:"Absent when none was chosen or it can no longer be used"`
	Tags           []finance.TagRef          `json:"tags" doc:"The tags that can still be used"`
	Description    *string                   `json:"description,omitempty"`
	Notes          *string                   `json:"notes,omitempty"`
	Amount         *apitypes.Money           `json:"amount,omitempty" doc:"Optional; in the (source) account's currency"`
	Currency       string                    `json:"currency" doc:"The currency of amount: the (source) account's currency when the template was saved"`
	Pinned         bool                      `json:"pinned"`
	PinnedPosition *int32                    `json:"pinned_position,omitempty" doc:"1 to 8 among the favourites"`
	UsageCount     int32                     `json:"usage_count" doc:"How many times it recorded a transaction (an Undo does not lower it)"`
	LastUsedAt     *time.Time                `json:"last_used_at,omitempty"`
	Version        int32                     `json:"version"`
	CreatedAt      time.Time                 `json:"created_at"`
	UpdatedAt      time.Time                 `json:"updated_at"`
}

// QuickAddTemplateList is every template with the pinned list's version.
type QuickAddTemplateList struct {
	PinsVersion  int32              `json:"pins_version" doc:"Send it with pin, unpin and reorder; a stale one answers 409 VERSION_CONFLICT"`
	MaxPins      int                `json:"max_pins"`
	MaxTemplates int                `json:"max_templates"`
	Templates    []QuickAddTemplate `json:"templates"`
}

// template is a stored template with its references resolved.
type template struct {
	dto QuickAddTemplate
	// The stored references (the DTO shows only the usable ones).
	accountStatus   string
	accountCurrency string
	toStatus        *string
	toCurrency      *string
	categoryID      *uuid.UUID
	merchantID      *uuid.UUID
	paymentMethodID *uuid.UUID
	tagIDs          []uuid.UUID
	amountMinor     *int64
}

// templateSelect resolves every reference in one statement. A merged
// category or merchant resolves to what it was merged into (merging is not
// deleting); payment methods and tags must exist and not be archived.
const templateSelect = `select t.id, t.name, t.type, t.account_id, a.name, a.currency, a.status, a.account_type,
	t.to_account_id, ta.name, ta.currency, ta.status, ta.account_type,
	t.category_id, c.id, c.name, c.icon, c.color, c.parent_id, c.system_key, c.kind, c.status,
	t.merchant_id, m.id, m.name, m.status,
	t.payment_method_id, pm.id, pm.label, pm.kind, pm.archived_at,
	t.tag_ids,
	coalesce((select jsonb_agg(jsonb_build_object('id', g.id, 'name', g.name, 'color', g.color) order by g.name)
	   from tags g where g.id = any(t.tag_ids) and g.user_id = t.user_id and g.archived_at is null), '[]'::jsonb),
	t.description, t.notes, t.amount_minor, t.currency, t.pinned_position, t.usage_count, t.last_used_at,
	t.version, t.created_at, t.updated_at
	from quick_add_templates t
	join financial_accounts a on a.id = t.account_id
	left join financial_accounts ta on ta.id = t.to_account_id
	left join categories c0 on c0.id = t.category_id and c0.user_id = t.user_id
	left join categories c on c.id = case when c0.status = 'merged' then c0.merged_into_id else c0.id end
	left join merchants m0 on m0.id = t.merchant_id and m0.user_id = t.user_id
	left join merchants m on m.id = case when m0.status = 'merged' then m0.merged_into_id else m0.id end
	left join payment_methods pm on pm.id = t.payment_method_id and pm.user_id = t.user_id`

func scanTemplate(r pgx.Row) (*template, error) {
	var t template
	d := &t.dto
	var toID *uuid.UUID
	var toName, toType *string
	var catID, catParent, merID, pmID *uuid.UUID
	var catName, catIcon, catColor, catKey, catKind, catStatus, merName, merStatus, pmLabel, pmKind *string
	var pmArchived *time.Time
	var tagsJSON []byte
	if err := r.Scan(&d.ID, &d.Name, &d.Type, &d.Account.ID, &d.Account.Name, &t.accountCurrency, &t.accountStatus, &d.Account.AccountType,
		&toID, &toName, &t.toCurrency, &t.toStatus, &toType,
		&t.categoryID, &catID, &catName, &catIcon, &catColor, &catParent, &catKey, &catKind, &catStatus,
		&t.merchantID, &merID, &merName, &merStatus,
		&t.paymentMethodID, &pmID, &pmLabel, &pmKind, &pmArchived,
		&t.tagIDs, &tagsJSON,
		&d.Description, &d.Notes, &t.amountMinor, &d.Currency, &d.PinnedPosition, &d.UsageCount, &d.LastUsedAt,
		&d.Version, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return nil, err
	}
	d.Account.Currency = t.accountCurrency
	d.Amount = apitypes.MP(t.amountMinor, d.Currency)
	d.Pinned = d.PinnedPosition != nil
	d.Problems = []QuickAddProblem{}
	problem := func(field, code string) { d.Problems = append(d.Problems, QuickAddProblem{Field: field, Code: code}) }

	if t.accountStatus != "active" {
		problem("account", "account_inactive")
	} else if t.accountCurrency != d.Currency {
		problem("account", "currency_changed")
	}
	if toID != nil && toName != nil && t.toCurrency != nil && t.toStatus != nil && toType != nil {
		d.ToAccount = &QuickAddAccountRef{ID: *toID, Name: *toName, Currency: *t.toCurrency, AccountType: *toType}
		if *t.toStatus != "active" {
			problem("to_account", "account_inactive")
		}
	}
	if t.categoryID != nil {
		switch {
		case catID == nil || catStatus == nil || *catStatus != "active":
			problem("category", "category_unavailable")
		case !categoryFits(*catKind, d.Type):
			problem("category", "category_mismatch")
		default:
			d.Category = &finance.CategoryRef{ID: *catID, Name: *catName, Icon: catIcon, Color: catColor, ParentID: catParent, SystemKey: catKey}
		}
	}
	if t.merchantID != nil {
		if merID == nil || merStatus == nil || *merStatus != "active" {
			problem("merchant", "merchant_unavailable")
		} else {
			d.Merchant = &finance.MerchantRef{ID: *merID, Name: *merName}
		}
	}
	if t.paymentMethodID != nil {
		if pmID == nil || pmArchived != nil {
			problem("payment_method", "payment_method_unavailable")
		} else {
			d.PaymentMethod = &QuickAddPaymentMethodRef{ID: *pmID, Label: *pmLabel, Kind: *pmKind}
		}
	}
	d.Tags = []finance.TagRef{}
	_ = json.Unmarshal(tagsJSON, &d.Tags)
	if len(d.Tags) != len(t.tagIDs) {
		problem("tags", "tag_unavailable")
	}

	d.State = StateReady
	if len(d.Problems) > 0 {
		d.State = StateNeedsFixing
	}
	d.NeedsInput = []string{}
	if t.amountMinor == nil {
		d.NeedsInput = append(d.NeedsInput, InputAmount)
	}
	if t.crossCurrency() {
		d.NeedsInput = append(d.NeedsInput, InputToAmount)
	}
	d.OneTap = d.State == StateReady && len(d.NeedsInput) == 0
	return &t, nil
}

// crossCurrency reports a transfer between accounts in different
// currencies: the amount received is entered at use time.
func (t *template) crossCurrency() bool {
	return t.dto.Type == TypeTransfer && t.toCurrency != nil && *t.toCurrency != t.accountCurrency
}

// categoryFits mirrors the transaction rule: an expense cannot take an
// income-only category and an income cannot take an expense-only one.
func categoryFits(kind, typ string) bool {
	if typ == TypeExpense {
		return kind != "income"
	}
	return typ != TypeIncome || kind != "expense"
}

// getTemplate loads one of the caller's templates; forUpdate locks it.
func getTemplate(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, forUpdate bool) (*template, error) {
	q := templateSelect + ` where t.id = $1 and t.user_id = $2`
	if forUpdate {
		q += ` for update of t`
	}
	t, err := scanTemplate(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("template")
	}
	return t, err
}

// listOrders are the sorts of GET /quick-add/templates. Every one ends in
// the ID so the order is total.
var listOrders = map[string]string{
	"":          `t.pinned_position nulls last, lower(t.name), t.id`,
	"pinned":    `t.pinned_position nulls last, lower(t.name), t.id`,
	"most_used": `t.usage_count desc, t.last_used_at desc nulls last, lower(t.name), t.id`,
	"recent":    `t.last_used_at desc nulls last, t.created_at desc, t.id`,
	"name":      `lower(t.name), t.id`,
}

func listTemplates(ctx context.Context, tx pgx.Tx, uid uuid.UUID, where, order string) ([]QuickAddTemplate, error) {
	rows, err := tx.Query(ctx, templateSelect+` where t.user_id = $1`+where+` order by `+order, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QuickAddTemplate{}
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t.dto)
	}
	return out, rows.Err()
}
