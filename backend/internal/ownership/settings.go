package ownership

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
)

// DefaultPromptMinor is the default "Track warranty?" threshold (₹5,000
// in the person's base currency, as minor units).
const DefaultPromptMinor = 500000

// DefaultPromptCategories are the category names the prompt applies to
// until the person picks their own (with their subcategories; English and
// Hindi names).
var DefaultPromptCategories = []string{"Electronics", "Appliances", "Furniture", "Vehicles"}

var defaultPromptNames = map[string]bool{"electronics": true, "appliances": true, "furniture": true, "vehicles": true, "vehicle": true,
	"इलेक्ट्रॉनिक्स": true, "उपकरण": true, "फ़र्नीचर": true, "फर्नीचर": true, "वाहन": true}

// OwnershipSettings are the "Track warranty?" prompt settings.
type OwnershipSettings struct {
	PromptEnabled     bool           `json:"prompt_enabled" doc:"Show \"Track warranty?\" on large purchases"`
	PromptThreshold   apitypes.Money `json:"prompt_threshold" doc:"Expenses at or above this amount (in this currency only; never converted)"`
	CategoryRule      string         `json:"category_rule" enum:"default_names,chosen" doc:"default_names: categories named Electronics, Appliances, Furniture or Vehicles (and their subcategories)"`
	DefaultCategories []string       `json:"default_categories" doc:"The names the default rule matches"`
	CategoryIDs       []uuid.UUID    `json:"category_ids" doc:"chosen: your categories (and their subcategories)"`
	Version           int32          `json:"version"`
}

type settingsRow struct {
	enabled   bool
	threshold int64
	cur       string
	cats      []uuid.UUID
	version   int32
}

func ensureSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*settingsRow, error) {
	var st settingsRow
	err := tx.QueryRow(ctx, `select prompt_enabled, prompt_threshold_minor, prompt_currency, prompt_category_ids, version from ownership_settings
		where user_id = $1`, uid).Scan(&st.enabled, &st.threshold, &st.cur, &st.cats, &st.version)
	if err == nil {
		return &st, nil
	}
	if !database.IsNoRows(err) {
		return nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into ownership_settings (user_id, prompt_currency, prompt_threshold_minor) values ($1,$2,$3) on conflict do nothing`,
		uid, u.BaseCurrency, DefaultPromptMinor); err != nil {
		return nil, err
	}
	return &settingsRow{enabled: true, threshold: DefaultPromptMinor, cur: u.BaseCurrency, version: 1}, nil
}

func (st *settingsRow) dto() OwnershipSettings {
	o := OwnershipSettings{PromptEnabled: st.enabled, PromptThreshold: apitypes.M(st.threshold, st.cur), CategoryRule: "default_names",
		DefaultCategories: DefaultPromptCategories, CategoryIDs: []uuid.UUID{}, Version: st.version}
	if st.cats != nil {
		o.CategoryRule, o.CategoryIDs = "chosen", st.cats
	}
	return o
}

// Settings returns the caller's settings (created with defaults).
func (s *Service) Settings(ctx context.Context) (*OwnershipSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out OwnershipSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		st, err := ensureSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		out = st.dto()
		return nil
	})
	return &out, database.MapError(err)
}

// OwnershipSettingsInput replaces the settings.
type OwnershipSettingsInput struct {
	Version         int32       `json:"version"`
	PromptEnabled   bool        `json:"prompt_enabled"`
	PromptThreshold string      `json:"prompt_threshold" doc:"Decimal in prompt_currency"`
	PromptCurrency  string      `json:"prompt_currency,omitempty" pattern:"^([A-Z]{3})?$" doc:"Default: unchanged"`
	CategoryRule    string      `json:"category_rule" enum:"default_names,chosen"`
	CategoryIDs     []uuid.UUID `json:"category_ids,omitempty" maxItems:"50" doc:"chosen: your categories"`
}

// UpdateSettings replaces the settings (versioned).
func (s *Service) UpdateSettings(ctx context.Context, in OwnershipSettingsInput) (*OwnershipSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out OwnershipSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		st, err := ensureSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		if in.Version != st.version {
			return apperr.VersionConflict()
		}
		cur := st.cur
		if in.PromptCurrency != "" {
			cur = in.PromptCurrency
		}
		th, err := finance.ParseAmount("body.prompt_threshold", in.PromptThreshold, cur)
		if err != nil {
			return err
		}
		var cats []uuid.UUID
		switch in.CategoryRule {
		case "default_names":
		case "chosen":
			cats = []uuid.UUID{}
			seen := map[uuid.UUID]bool{}
			for _, c := range in.CategoryIDs {
				if seen[c] {
					continue
				}
				seen[c] = true
				if err := checkCategory(ctx, tx, uid, c, "body.category_ids"); err != nil {
					return err
				}
				cats = append(cats, c)
			}
		default:
			return apperr.FieldError("body.category_rule", "Choose default_names or chosen.")
		}
		if _, err := tx.Exec(ctx, `update ownership_settings set prompt_enabled = $2, prompt_threshold_minor = $3, prompt_currency = $4,
			prompt_category_ids = $5, version = version + 1 where user_id = $1`, uid, in.PromptEnabled, th, cur, cats); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "ownership_settings", EntityID: &uid, Action: "updated",
			Changes: map[string]any{"prompt_enabled": in.PromptEnabled, "category_rule": in.CategoryRule}}); err != nil {
			return err
		}
		st, err = ensureSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		out = st.dto()
		return nil
	})
	return &out, database.MapError(err)
}

// TrackPrompt says whether a transaction shows "Track warranty?" and why.
type TrackPrompt struct {
	Show          bool            `json:"show"`
	Reason        string          `json:"reason" enum:"eligible,disabled,not_expense,below_threshold,other_currency,category_not_included,dismissed,already_tracked" doc:"Why am I seeing this (or not)"`
	Threshold     apitypes.Money  `json:"threshold"`
	CategoryName  *string         `json:"category_name,omitempty" doc:"The transaction's category that matched"`
	ExistingItems []OwnedItemRef  `json:"existing_items" doc:"Items already tracked from this transaction"`
	Remaining     *apitypes.Money `json:"remaining,omitempty" doc:"What is left of the transaction for more items"`
}

// Prompt evaluates the "Track warranty?" rule for one of the caller's
// transactions: an expense at or above the threshold (same currency), in
// a chosen category (or one named Electronics, Appliances, Furniture or
// Vehicles, or a subcategory of one), not dismissed and not yet tracked.
func (s *Service) Prompt(ctx context.Context, txID uuid.UUID) (*TrackPrompt, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out TrackPrompt
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		st, err := ensureSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		out = TrackPrompt{Threshold: apitypes.M(st.threshold, st.cur), ExistingItems: []OwnedItemRef{}}
		var typ, status, cur string
		var amount int64
		var cat, parent *uuid.UUID
		var catName, parentName *string
		err = tx.QueryRow(ctx, `select t.type, t.status, case when t.type = 'group_expense' then coalesce(t.personal_share_minor, t.amount_minor) else t.amount_minor end,
			t.currency, t.category_id, c.name, c.parent_id, p.name from transactions t left join categories c on c.id = t.category_id
			left join categories p on p.id = c.parent_id where t.id = $1 and t.user_id = $2 and t.deleted_at is null`, txID, uid).
			Scan(&typ, &status, &amount, &cur, &cat, &catName, &parent, &parentName)
		if database.IsNoRows(err) {
			return apperr.NotFound("transaction")
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select id, name, status, purchase_price_minor, currency from owned_items where transaction_id = $1 and user_id = $2
			order by created_at`, txID, uid)
		if err != nil {
			return err
		}
		var others []int64
		out.ExistingItems, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (OwnedItemRef, error) {
			var o OwnedItemRef
			var pm int64
			var c string
			err := r.Scan(&o.ID, &o.Name, &o.Status, &pm, &c)
			o.Price = apitypes.M(pm, c)
			others = append(others, pm)
			return o, err
		})
		if err != nil {
			return err
		}
		if out.ExistingItems == nil {
			out.ExistingItems = []OwnedItemRef{}
		}
		left := amount
		for _, o := range others {
			left -= o
		}
		out.Remaining = ptr(apitypes.M(max(left, 0), cur))
		var dismissed bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from owned_item_prompt_dismissals where user_id = $1 and transaction_id = $2)`, uid, txID).
			Scan(&dismissed); err != nil {
			return err
		}
		matched := (*string)(nil)
		inCategory := false
		if cat != nil {
			if st.cats != nil {
				for _, c := range st.cats {
					if c == *cat {
						inCategory, matched = true, catName
					} else if parent != nil && c == *parent {
						inCategory, matched = true, parentName
					}
				}
			} else {
				if catName != nil && defaultPromptNames[strings.ToLower(strings.TrimSpace(*catName))] {
					inCategory, matched = true, catName
				} else if parentName != nil && defaultPromptNames[strings.ToLower(strings.TrimSpace(*parentName))] {
					inCategory, matched = true, parentName
				}
			}
		}
		out.CategoryName = matched
		switch {
		case !st.enabled:
			out.Reason = "disabled"
		case (typ != "expense" && typ != "group_expense") || status == "voided":
			out.Reason = "not_expense"
		case len(out.ExistingItems) > 0:
			out.Reason = "already_tracked"
		case dismissed:
			out.Reason = "dismissed"
		case cur != st.cur:
			out.Reason = "other_currency"
		case amount < st.threshold:
			out.Reason = "below_threshold"
		case !inCategory:
			out.Reason = "category_not_included"
		default:
			out.Show, out.Reason = true, "eligible"
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// DismissPrompt hides "Track warranty?" on a transaction for good.
func (s *Service) DismissPrompt(ctx context.Context, txID uuid.UUID) error {
	uid, err := userCtx(ctx)
	if err != nil {
		return err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from transactions where id = $1 and user_id = $2)`, txID, uid).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return apperr.NotFound("transaction")
		}
		_, err := tx.Exec(ctx, `insert into owned_item_prompt_dismissals (user_id, transaction_id) values ($1,$2) on conflict do nothing`, uid, txID)
		return err
	})
	return database.MapError(err)
}
