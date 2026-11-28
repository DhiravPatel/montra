package giftregister

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/giftcalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
)

// GiftRule is a suggestion rule.
type GiftRule struct {
	Kind           string `json:"kind" enum:"match_last,last_plus_percent,relation_table,average" doc:"match_last: what they last gave (default); last_plus_percent: that + percent %; relation_table: the amount for their relation; average: the average of what they gave"`
	Percent        int    `json:"percent" minimum:"0" maximum:"100" doc:"Used by last_plus_percent"`
	ShagunRounding bool   `json:"shagun_rounding" doc:"Round to the nearest hundred, then add 1 so it ends in 1 (₹500 → ₹501)"`
}

func ruleDTO(r giftcalc.Rule) GiftRule {
	return GiftRule{Kind: r.Kind, Percent: r.Percent, ShagunRounding: r.Rounding}
}

// GiftRelationAmount is one row of the "fixed by relation" table.
type GiftRelationAmount struct {
	Relation string         `json:"relation" enum:"close_family,relative,friend,colleague,neighbour,other"`
	Amount   apitypes.Money `json:"amount"`
}

// GiftPerson is the register owner or co-editor.
type GiftPerson struct {
	UserID      uuid.UUID `json:"user_id"`
	DisplayName *string   `json:"display_name,omitempty" doc:"Omitted when their profile is not visible to you"`
}

// GiftCoEditor is the register's one co-editor.
type GiftCoEditor struct {
	GiftPerson
	Since time.Time `json:"since"`
}

// GiftRegister is a register's settings.
type GiftRegister struct {
	ID              uuid.UUID            `json:"id"`
	Role            string               `json:"role" enum:"owner,co_editor" doc:"Your role: the co-editor sees and edits everything except who the co-editor is"`
	Owner           GiftPerson           `json:"owner"`
	CoEditor        *GiftCoEditor        `json:"co_editor,omitempty"`
	Invitation      *GiftOwnerInvitation `json:"invitation,omitempty" doc:"Owner only: the pending co-editor invitation (access starts when they accept)"`
	DefaultCurrency string               `json:"default_currency"`
	Rule            GiftRule             `json:"rule"`
	RelationAmounts []GiftRelationAmount `json:"relation_amounts" doc:"Used by relation_table and as the fallback when there is no history"`
	FamilyCount     int                  `json:"family_count"`
	GiftCount       int                  `json:"gift_count"`
	MaxFamilies     int                  `json:"max_families" doc:"Fair use: family cards per register"`
	MaxGifts        int                  `json:"max_gifts" doc:"Fair use: gifts per register"`
	Notice          string               `json:"notice" doc:"\"This is a record, not money owed.\""`
	NoticeCode      string               `json:"notice_code" enum:"record_not_money_owed"`
	Version         int32                `json:"version"`
	CreatedAt       time.Time            `json:"created_at"`
	UpdatedAt       time.Time            `json:"updated_at"`
}

func (s *Service) registerDTO(ctx context.Context, tx pgx.Tx, me uuid.UUID, r *register) (*GiftRegister, error) {
	p := newPeople(me, r)
	if err := p.load(ctx, tx); err != nil {
		return nil, err
	}
	out := &GiftRegister{ID: r.ID, Role: r.role(me), Owner: GiftPerson{UserID: r.Owner, DisplayName: p.names[r.Owner]},
		DefaultCurrency: r.Currency, Rule: ruleDTO(r.Rule), RelationAmounts: []GiftRelationAmount{}, MaxFamilies: MaxFamilies,
		MaxGifts: MaxGifts, Notice: Notice, NoticeCode: NoticeCode, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if r.CoEditor != nil && r.CoEditorSince != nil {
		out.CoEditor = &GiftCoEditor{GiftPerson: GiftPerson{UserID: *r.CoEditor, DisplayName: p.names[*r.CoEditor]}, Since: *r.CoEditorSince}
	}
	if r.Owner == me {
		inv, err := pendingInvitation(ctx, tx, r.ID)
		if err != nil {
			return nil, err
		}
		out.Invitation = inv
	}
	rows, err := tx.Query(ctx, `select relation, currency, amount_minor from gift_relation_amounts where register_id = $1
		order by array_position(array['close_family','relative','friend','colleague','neighbour','other'], relation), currency`, r.ID)
	if err != nil {
		return nil, err
	}
	out.RelationAmounts, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (GiftRelationAmount, error) {
		var a GiftRelationAmount
		var m int64
		var c string
		err := row.Scan(&a.Relation, &c, &m)
		a.Amount = money(m, c)
		return a, err
	})
	if err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `select (select count(*) from gift_families where register_id = $1), (select count(*) from gifts where register_id = $1)`,
		r.ID).Scan(&out.FamilyCount, &out.GiftCount)
	return out, err
}

// GiftRegisterSummary is one register the caller can open.
type GiftRegisterSummary struct {
	ID    uuid.UUID  `json:"id"`
	Role  string     `json:"role" enum:"owner,co_editor"`
	Owner GiftPerson `json:"owner"`
}

// Registers lists the caller's own register (created on first use) and the
// one they co-edit, if any.
func (s *Service) Registers(ctx context.Context) ([]GiftRegisterSummary, error) {
	out := []GiftRegisterSummary{}
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		own, err := ensureOwn(ctx, tx, me)
		if err != nil {
			return err
		}
		out = append(out, GiftRegisterSummary{ID: own.ID, Role: "owner", Owner: GiftPerson{UserID: me}})
		rows, err := tx.Query(ctx, `select r.id, r.owner_user_id, p.display_name from gift_registers r
			left join lateral montra.minimal_profile(r.owner_user_id) p on true
			where r.co_editor_user_id = $1 and montra.can_access_gift_register(r.id) order by r.co_editor_since`, me)
		if err != nil {
			return err
		}
		shared, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (GiftRegisterSummary, error) {
			x := GiftRegisterSummary{Role: "co_editor"}
			err := row.Scan(&x.ID, &x.Owner.UserID, &x.Owner.DisplayName)
			return x, err
		})
		out = append(out, shared...)
		return err
	})
	return out, err
}

// Get returns a register's settings.
func (s *Service) Get(ctx context.Context, registerID *uuid.UUID) (*GiftRegister, error) {
	var out *GiftRegister
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := resolve(ctx, tx, me, registerID)
		if err != nil {
			return err
		}
		out, err = s.registerDTO(ctx, tx, me, r)
		return err
	})
	return out, err
}

// GiftRegisterPatch changes the settings (owner or co-editor).
type GiftRegisterPatch struct {
	RegisterID      *uuid.UUID                `json:"register_id,omitempty" doc:"Default: your own register"`
	Version         int32                     `json:"version" doc:"Current version (409 VERSION_CONFLICT when stale)"`
	DefaultCurrency *string                   `json:"default_currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Currency for new entries and suggestions"`
	Rule            *GiftRule                 `json:"rule,omitempty"`
	RelationAmounts *[]GiftRelationAmountItem `json:"relation_amounts,omitempty" maxItems:"60" doc:"Replaces the whole table"`
}

// GiftRelationAmountItem sets one relation amount.
type GiftRelationAmountItem struct {
	Relation string `json:"relation" enum:"close_family,relative,friend,colleague,neighbour,other"`
	Amount   string `json:"amount" doc:"Decimal in currency"`
	Currency string `json:"currency" pattern:"^[A-Z]{3}$"`
}

// Update changes the register's settings.
func (s *Service) Update(ctx context.Context, p GiftRegisterPatch) (*GiftRegister, error) {
	var out *GiftRegister
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := resolve(ctx, tx, me, p.RegisterID)
		if err != nil {
			return err
		}
		if r, err = loadRegister(ctx, tx, r.ID, true); err != nil {
			return err
		}
		if p.Version != r.Version {
			return apperr.VersionConflict()
		}
		cur, rule := r.Currency, r.Rule
		if p.DefaultCurrency != nil {
			if cur, err = checkCurrency("body.default_currency", *p.DefaultCurrency, r); err != nil {
				return err
			}
		}
		if p.Rule != nil {
			rule = giftcalc.Rule{Kind: p.Rule.Kind, Percent: p.Rule.Percent, Rounding: p.Rule.ShagunRounding}
			if err := rule.Validate(); err != nil {
				return apperr.FieldError("body.rule", "Choose a rule and a percent between 0 and 100.")
			}
		}
		if _, err := tx.Exec(ctx, `update gift_registers set default_currency = $2, rule_kind = $3, rule_percent = $4, shagun_rounding = $5,
			version = version + 1 where id = $1`, r.ID, cur, rule.Kind, rule.Percent, rule.Rounding); err != nil {
			return err
		}
		if p.RelationAmounts != nil {
			seen := map[string]bool{}
			if _, err := tx.Exec(ctx, `delete from gift_relation_amounts where register_id = $1`, r.ID); err != nil {
				return err
			}
			for i, a := range *p.RelationAmounts {
				field := "body.relation_amounts[" + strconv.Itoa(i) + "]"
				if !validRelation(a.Relation) {
					return apperr.FieldError(field+".relation", "Unknown relation.")
				}
				c, err := checkCurrency(field+".currency", a.Currency, r)
				if err != nil {
					return err
				}
				if seen[a.Relation+c] {
					return apperr.FieldError(field, "Each relation can have one amount per currency.")
				}
				seen[a.Relation+c] = true
				amt, err := finance.ParseAmount(field+".amount", a.Amount, c)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `insert into gift_relation_amounts (register_id, relation, currency, amount_minor) values ($1,$2,$3,$4)`,
					r.ID, a.Relation, c, amt); err != nil {
					return err
				}
			}
		}
		if err := record(ctx, tx, me, r, "gift_register", r.ID, "settings_updated", map[string]any{"rule": rule.Kind,
			"relation_amounts_replaced": p.RelationAmounts != nil}); err != nil {
			return err
		}
		if r, err = loadRegister(ctx, tx, r.ID, false); err != nil {
			return err
		}
		out, err = s.registerDTO(ctx, tx, me, r)
		return err
	})
	return out, err
}
