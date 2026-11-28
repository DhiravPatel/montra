package thinktwice

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/wishlist"
	"montra/backend/internal/finance"
	"montra/backend/internal/fx"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// WishlistTier is one price tier.
type WishlistTier struct {
	MinAmount apitypes.Money `json:"min_amount" doc:"Items priced at or above this amount (rules currency) wait wait_hours; the highest matching tier applies"`
	WaitHours int            `json:"wait_hours"`
}

// WishlistCategoryWait is a category minimum wait.
type WishlistCategoryWait struct {
	CategoryID   uuid.UUID `json:"category_id"`
	CategoryName string    `json:"category_name"`
	MinWaitHours int       `json:"min_wait_hours"`
	Source       string    `json:"source" enum:"manual,regret_suggestion" doc:"regret_suggestion: added by tapping Make waits longer"`
}

// WishlistSettings are the person's cooling-off rules.
type WishlistSettings struct {
	Currency        string                 `json:"currency" doc:"Currency the tiers are written in (your base currency when first created)"`
	Tiers           []WishlistTier         `json:"tiers" doc:"Ascending; the first starts at 0"`
	CategoryWaits   []WishlistCategoryWait `json:"category_waits" doc:"Items in these categories wait at least min_wait_hours"`
	RegretCheckDays int                    `json:"regret_check_days" enum:"7,30,90" doc:"Default delay of the regret check after buying"`
	// PurchaseMatchAlerts is the opt-out of the possible-purchase alert.
	PurchaseMatchAlerts bool  `json:"purchase_match_alerts" doc:"Send \"A purchase on your Think Twice list may have been made.\" once per possible purchase found (the badge shows either way)"`
	Version             int32 `json:"version"`
}

// WishlistTierInput is one tier of a settings update.
type WishlistTierInput struct {
	MinAmount string `json:"min_amount" doc:"Decimal in the settings currency; the first tier is 0"`
	WaitHours int    `json:"wait_hours" minimum:"1" maximum:"8760"`
}

// WishlistSettingsInput replaces the tiers and the regret-check delay.
type WishlistSettingsInput struct {
	Version         int32               `json:"version" doc:"Current settings version (409 VERSION_CONFLICT when stale)"`
	Currency        string              `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Currency of the tier amounts; default unchanged"`
	Tiers           []WishlistTierInput `json:"tiers" minItems:"1" maxItems:"8"`
	RegretCheckDays int                 `json:"regret_check_days" enum:"7,30,90"`
	// PurchaseMatchAlerts turns the possible-purchase alert on or off.
	PurchaseMatchAlerts *bool `json:"purchase_match_alerts,omitempty" doc:"Default unchanged"`
}

// WishlistCategoryWaitInput sets a category minimum wait.
type WishlistCategoryWaitInput struct {
	MinWaitHours int    `json:"min_wait_hours" minimum:"1" maximum:"8760"`
	Source       string `json:"source,omitempty" enum:"manual,regret_suggestion" doc:"Default manual"`
}

// WishlistWaitBasis discloses how the rule wait was chosen. It is stored with the
// item, so the explanation stays what it was when the item was added.
type WishlistWaitBasis struct {
	RulesCurrency        string          `json:"rules_currency"`
	ComparedPrice        *apitypes.Money `json:"compared_price,omitempty" doc:"The price in the rules currency (converted when the item is in another currency)"`
	Rate                 *fx.Rate        `json:"rate,omitempty" doc:"The exchange rate used (item currency → rules currency), with its source and date"`
	TierMin              *apitypes.Money `json:"tier_min,omitempty" doc:"The tier that matched"`
	TierWaitHours        int             `json:"tier_wait_hours,omitempty"`
	CategoryMinWaitHours int             `json:"category_min_wait_hours,omitempty" doc:"The category minimum, when the category has one"`
	CategoryRaised       bool            `json:"category_raised" doc:"The category minimum is longer than the tier"`
	NoRate               bool            `json:"no_rate" doc:"No exchange rate was available: you chose the wait"`
}

type settings struct {
	currency    string
	tiers       []wishlist.Tier
	regretDays  int
	alerts      bool
	version     int32
	categoryMin map[uuid.UUID]int
}

// ensureSettings returns the caller's rules, creating the defaults (tiers
// in the base currency) the first time.
func ensureSettings(ctx context.Context, tx pgx.Tx, u finance.UserContext) (*settings, error) {
	st := &settings{categoryMin: map[uuid.UUID]int{}}
	var days int16
	err := tx.QueryRow(ctx, `select currency, regret_check_days, purchase_match_alerts, version from wishlist_settings where user_id = $1`, u.ID).
		Scan(&st.currency, &days, &st.alerts, &st.version)
	if database.IsNoRows(err) {
		st.currency, days, st.alerts, st.version = u.BaseCurrency, wishlist.DefaultRegretDays, true, 1
		if _, err := tx.Exec(ctx, `insert into wishlist_settings (user_id, currency) values ($1,$2) on conflict (user_id) do nothing`,
			u.ID, st.currency); err != nil {
			return nil, err
		}
		for _, t := range wishlist.DefaultTiers(currency.Exponent(st.currency)) {
			if _, err := tx.Exec(ctx, `insert into wishlist_wait_tiers (user_id, min_amount_minor, wait_hours) values ($1,$2,$3)
				on conflict do nothing`, u.ID, t.MinMinor, t.WaitHours); err != nil {
				return nil, err
			}
		}
	} else if err != nil {
		return nil, err
	}
	st.regretDays = int(days)
	rows, err := tx.Query(ctx, `select min_amount_minor, wait_hours from wishlist_wait_tiers where user_id = $1 order by min_amount_minor`, u.ID)
	if err != nil {
		return nil, err
	}
	st.tiers, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (wishlist.Tier, error) {
		var t wishlist.Tier
		err := r.Scan(&t.MinMinor, &t.WaitHours)
		return t, err
	})
	if err != nil {
		return nil, err
	}
	if wishlist.ValidateTiers(st.tiers) != nil {
		st.tiers = wishlist.DefaultTiers(currency.Exponent(st.currency))
	}
	crows, err := tx.Query(ctx, `select category_id, min_wait_hours from wishlist_category_waits where user_id = $1`, u.ID)
	if err != nil {
		return nil, err
	}
	defer crows.Close()
	for crows.Next() {
		var id uuid.UUID
		var h int
		if err := crows.Scan(&id, &h); err != nil {
			return nil, err
		}
		st.categoryMin[id] = h
	}
	return st, crows.Err()
}

// ruleWait computes the wait the person's rules give a price. rule is nil
// when the item's currency has no exchange rate into the rules currency
// (the person then chooses the wait).
func ruleWait(ctx context.Context, tx pgx.Tx, uid uuid.UUID, st *settings, price int64, cur string, category *uuid.UUID) (*int, WishlistWaitBasis, error) {
	b := WishlistWaitBasis{RulesCurrency: st.currency}
	override := 0
	if category != nil {
		override = st.categoryMin[*category]
	}
	b.CategoryMinWaitHours = override
	compared := price
	if cur != st.currency {
		r, ok, err := fx.Lookup(ctx, tx, uid, cur, st.currency, time.Time{})
		if err != nil {
			return nil, b, err
		}
		if !ok {
			b.NoRate = true
			return nil, b, nil
		}
		c, err := money.Convert(price, cur, st.currency, r.Value())
		if err != nil {
			return nil, b, apperr.FieldError("body.price", "The price is out of range.")
		}
		compared, b.Rate = c.ToMinor, r
	}
	cp := apitypes.M(compared, st.currency)
	b.ComparedPrice = &cp
	h, basis := wishlist.RuleWait(compared, st.tiers, override)
	tm := apitypes.M(basis.TierMinMinor, st.currency)
	b.TierMin, b.TierWaitHours, b.CategoryRaised = &tm, basis.TierWaitHours, basis.OverrideRaised
	return &h, b, nil
}

func (s *Service) settingsDTO(ctx context.Context, tx pgx.Tx, uid uuid.UUID, st *settings) (*WishlistSettings, error) {
	out := &WishlistSettings{Currency: st.currency, RegretCheckDays: st.regretDays, PurchaseMatchAlerts: st.alerts, Version: st.version,
		Tiers: []WishlistTier{}, CategoryWaits: []WishlistCategoryWait{}}
	for _, t := range st.tiers {
		out.Tiers = append(out.Tiers, WishlistTier{MinAmount: apitypes.M(t.MinMinor, st.currency), WaitHours: t.WaitHours})
	}
	rows, err := tx.Query(ctx, `select w.category_id, c.name, w.min_wait_hours, w.source from wishlist_category_waits w
		join categories c on c.id = w.category_id where w.user_id = $1 order by c.name, w.category_id`, uid)
	if err != nil {
		return nil, err
	}
	out.CategoryWaits, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (WishlistCategoryWait, error) {
		var c WishlistCategoryWait
		err := r.Scan(&c.CategoryID, &c.CategoryName, &c.MinWaitHours, &c.Source)
		return c, err
	})
	return out, err
}

// GetSettings returns the cooling-off rules (defaults on first use).
func (s *Service) GetSettings(ctx context.Context) (*WishlistSettings, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *WishlistSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		st, err := ensureSettings(ctx, tx, u)
		if err != nil {
			return err
		}
		out, err = s.settingsDTO(ctx, tx, uid, st)
		return err
	})
	return out, database.MapError(err)
}

func tierError(err error) error {
	msgs := map[error]string{
		wishlist.ErrTiersEmpty:     "Add at least one tier.",
		wishlist.ErrTiersTooMany:   "Use at most 8 tiers.",
		wishlist.ErrTiersStart:     "The first tier must start at 0.",
		wishlist.ErrTiersOrder:     "Tier amounts must increase.",
		wishlist.ErrTiersWait:      "Each wait must be between 1 hour and 1 year.",
		wishlist.ErrTiersShortened: "A higher price cannot wait less than a lower one.",
	}
	for e, m := range msgs {
		if errors.Is(err, e) {
			return apperr.Validation(m, apperr.Detail{Field: "body.tiers", Code: e.Error(), Message: m})
		}
	}
	return err
}

// UpdateSettings replaces the tiers and the regret-check delay.
func (s *Service) UpdateSettings(ctx context.Context, in WishlistSettingsInput) (*WishlistSettings, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *WishlistSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		st, err := ensureSettings(ctx, tx, u)
		if err != nil {
			return err
		}
		if in.Version != st.version {
			return apperr.VersionConflict()
		}
		cur := st.currency
		if in.Currency != "" {
			if !currency.Valid(in.Currency) {
				return apperr.FieldError("body.currency", "Unsupported currency.")
			}
			cur = in.Currency
		}
		if !wishlist.ValidRegretDays(in.RegretCheckDays) {
			return apperr.FieldError("body.regret_check_days", "Choose 7, 30 or 90 days.")
		}
		tiers := make([]wishlist.Tier, 0, len(in.Tiers))
		for _, t := range in.Tiers {
			m, err := money.Parse(t.MinAmount, cur, money.ParseOptions{AllowZero: true})
			if err != nil {
				return apperr.FieldError("body.tiers", "Enter tier amounts in "+cur+" precision.")
			}
			tiers = append(tiers, wishlist.Tier{MinMinor: m, WaitHours: t.WaitHours})
		}
		if err := wishlist.ValidateTiers(tiers); err != nil {
			return tierError(err)
		}
		alerts := st.alerts
		if in.PurchaseMatchAlerts != nil {
			alerts = *in.PurchaseMatchAlerts
		}
		if _, err := tx.Exec(ctx, `update wishlist_settings set currency = $2, regret_check_days = $3, purchase_match_alerts = $4,
			version = version + 1 where user_id = $1`, uid, cur, in.RegretCheckDays, alerts); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from wishlist_wait_tiers where user_id = $1`, uid); err != nil {
			return err
		}
		for _, t := range tiers {
			if _, err := tx.Exec(ctx, `insert into wishlist_wait_tiers (user_id, min_amount_minor, wait_hours) values ($1,$2,$3)`,
				uid, t.MinMinor, t.WaitHours); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "wishlist_settings", EntityID: &uid, Action: "updated",
			Changes: map[string]any{"currency": cur, "tiers": len(tiers), "regret_check_days": in.RegretCheckDays, "purchase_match_alerts": alerts}}); err != nil {
			return err
		}
		st, err = ensureSettings(ctx, tx, u)
		if err != nil {
			return err
		}
		out, err = s.settingsDTO(ctx, tx, uid, st)
		return err
	})
	return out, database.MapError(err)
}

// SetCategoryWait adds or changes a category minimum wait. It is only ever
// written by the person (by hand or by tapping the regret suggestion).
func (s *Service) SetCategoryWait(ctx context.Context, categoryID uuid.UUID, in WishlistCategoryWaitInput) (*WishlistSettings, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	source := in.Source
	if source == "" {
		source = "manual"
	}
	var out *WishlistSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		if _, err := ensureSettings(ctx, tx, u); err != nil {
			return err
		}
		if err := checkCategory(ctx, tx, uid, categoryID, "path.categoryId"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into wishlist_category_waits (user_id, category_id, min_wait_hours, source) values ($1,$2,$3,$4)
			on conflict (user_id, category_id) do update set min_wait_hours = excluded.min_wait_hours, source = excluded.source`,
			uid, categoryID, in.MinWaitHours, source); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update wishlist_settings set version = version + 1 where user_id = $1`, uid); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "wishlist_category_wait", EntityID: &categoryID,
			Action: "set", Changes: map[string]any{"min_wait_hours": in.MinWaitHours, "source": source}}); err != nil {
			return err
		}
		st, err := ensureSettings(ctx, tx, u)
		if err != nil {
			return err
		}
		out, err = s.settingsDTO(ctx, tx, uid, st)
		return err
	})
	return out, database.MapError(err)
}

// DeleteCategoryWait removes a category minimum wait.
func (s *Service) DeleteCategoryWait(ctx context.Context, categoryID uuid.UUID) (*WishlistSettings, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *WishlistSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `delete from wishlist_category_waits where user_id = $1 and category_id = $2`, uid, categoryID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFound("category wait")
		}
		if _, err := tx.Exec(ctx, `update wishlist_settings set version = version + 1 where user_id = $1`, uid); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "wishlist_category_wait", EntityID: &categoryID,
			Action: "removed"}); err != nil {
			return err
		}
		st, err := ensureSettings(ctx, tx, u)
		if err != nil {
			return err
		}
		out, err = s.settingsDTO(ctx, tx, uid, st)
		return err
	})
	return out, database.MapError(err)
}

// WishlistWaitPreview is the wait a price would get, before adding the item.
type WishlistWaitPreview struct {
	RuleHours *int              `json:"rule_hours,omitempty" doc:"Omitted when there is no exchange rate into the rules currency: choose the wait yourself"`
	DecideAt  *string           `json:"decide_at,omitempty" doc:"When you would decide if added now (RFC 3339), with the rule wait"`
	Basis     WishlistWaitBasis `json:"basis"`
}

// PreviewWait computes the rule wait for a prospective item.
func (s *Service) PreviewWait(ctx context.Context, price, cur string, category *uuid.UUID) (*WishlistWaitPreview, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out WishlistWaitPreview
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		if cur == "" {
			cur = u.BaseCurrency
		}
		if !currency.Valid(cur) {
			return apperr.FieldError("query.currency", "Unsupported currency.")
		}
		p, err := finance.ParseAmount("query.price", price, cur)
		if err != nil {
			return err
		}
		if category != nil {
			if err := checkCategory(ctx, tx, uid, *category, "query.category_id"); err != nil {
				return err
			}
		}
		st, err := ensureSettings(ctx, tx, u)
		if err != nil {
			return err
		}
		rule, basis, err := ruleWait(ctx, tx, uid, st, p, cur, category)
		if err != nil {
			return err
		}
		out.RuleHours, out.Basis = rule, basis
		if rule != nil {
			d := s.now().Add(time.Duration(*rule) * time.Hour).UTC().Format(time.RFC3339)
			out.DecideAt = &d
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// checkCategory requires one of the caller's active expense categories.
func checkCategory(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, field string) error {
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from categories where id = $1 and user_id = $2 and status = 'active'
		and kind in ('expense','both'))`, id, uid).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return apperr.FieldError(field, "Choose one of your expense categories.")
	}
	return nil
}

func basisJSON(b WishlistWaitBasis) []byte {
	out, err := json.Marshal(b)
	if err != nil {
		return []byte("{}")
	}
	return out
}
