package cashdrawer

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cashcount"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// CashDenominationDTO is one note or coin of a person's counter.
type CashDenominationDTO struct {
	Kind    string         `json:"kind" enum:"note,coin"`
	Value   apitypes.Money `json:"value"`
	Default bool           `json:"default" doc:"Part of the currency's default set"`
	Custom  bool           `json:"custom" doc:"Added by you (for example an old note you still hold)"`
	Hidden  bool           `json:"hidden" doc:"Hidden from the counter"`
}

// CashDenominationSetDTO is the counter's denominations for one currency:
// notes first, then coins, each largest first.
type CashDenominationSetDTO struct {
	Currency      string                `json:"currency"`
	Exponent      int                   `json:"exponent" doc:"Minor-unit digits of the currency"`
	HasDefaults   bool                  `json:"has_defaults" doc:"False for currencies without a default set: add the denominations you hold"`
	Denominations []CashDenominationDTO `json:"denominations"`
}

// CashDenominationPrefInput is one denomination of a saved set.
type CashDenominationPrefInput struct {
	Kind   string `json:"kind" enum:"note,coin"`
	Value  string `json:"value" doc:"Decimal in the currency, e.g. 2000 or 0.50"`
	Hidden bool   `json:"hidden,omitempty"`
}

// CashDenominationsInput replaces a person's denominations for a currency: the
// ones they added (anything not in the default set) and which are hidden.
// A default that is left out stays shown.
type CashDenominationsInput struct {
	Denominations []CashDenominationPrefInput `json:"denominations" maxItems:"60"`
}

func parseDenomination(field, value, kind, cur string) (cashcount.Denomination, error) {
	v, err := money.Parse(value, cur, money.ParseOptions{})
	if err != nil {
		return cashcount.Denomination{}, apperr.FieldError(field+".value", "Enter a positive denomination in "+cur+" (up to "+
			strconv.Itoa(currency.Exponent(cur))+" decimal places).")
	}
	d := cashcount.Denomination{ValueMinor: v, Kind: kind}
	if err := d.Validate(); err != nil {
		if kind != cashcount.KindNote && kind != cashcount.KindCoin {
			return d, apperr.FieldError(field+".kind", "Choose note or coin.")
		}
		return d, apperr.FieldError(field+".value", "The denomination is too large.")
	}
	return d, nil
}

func checkCurrency(cur string) error {
	if !currency.Valid(cur) {
		return apperr.FieldError("currency", "Unsupported currency.")
	}
	return nil
}

// loadDenominations merges the currency's defaults with the person's
// preferences.
func loadDenominations(ctx context.Context, tx pgx.Tx, uid, cur string) (CashDenominationSetDTO, error) {
	defs, known := cashcount.Defaults(cur)
	rows, err := tx.Query(ctx, `select kind, value_minor, custom, hidden from cash_denomination_prefs where user_id = $1 and currency = $2`, uid, cur)
	if err != nil {
		return CashDenominationSetDTO{}, err
	}
	prefs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (cashcount.Pref, error) {
		var p cashcount.Pref
		err := r.Scan(&p.Kind, &p.ValueMinor, &p.Custom, &p.Hidden)
		return p, err
	})
	if err != nil {
		return CashDenominationSetDTO{}, err
	}
	out := CashDenominationSetDTO{Currency: cur, Exponent: currency.Exponent(cur), HasDefaults: known, Denominations: []CashDenominationDTO{}}
	for _, e := range cashcount.Merge(defs, prefs) {
		out.Denominations = append(out.Denominations, CashDenominationDTO{Kind: e.Kind, Value: m(e.ValueMinor, cur), Default: e.Default,
			Custom: e.Custom, Hidden: e.Hidden})
	}
	return out, nil
}

// Denominations returns the counter's denominations for a currency: the
// default set (none for currencies without one) with the caller's own
// additions and hidden ones.
func (s *Service) Denominations(ctx context.Context, cur string) (*CashDenominationSetDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkCurrency(cur); err != nil {
		return nil, apperr.FieldError("query.currency", "Unsupported currency.")
	}
	var out CashDenominationSetDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		out, err = loadDenominations(ctx, tx, uid.String(), cur)
		return err
	})
	return &out, database.MapError(err)
}

// SaveDenominations replaces the caller's denominations for a currency.
func (s *Service) SaveDenominations(ctx context.Context, cur string, in CashDenominationsInput) (*CashDenominationSetDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkCurrency(cur); err != nil {
		return nil, apperr.FieldError("path.currency", "Unsupported currency.")
	}
	defs, _ := cashcount.Defaults(cur)
	isDefault := map[cashcount.Key]bool{}
	for _, d := range defs {
		isDefault[d.Key()] = true
	}
	type pref struct {
		d              cashcount.Denomination
		custom, hidden bool
	}
	seen := map[cashcount.Key]bool{}
	var prefs []pref
	for i, p := range in.Denominations {
		field := "body.denominations[" + strconv.Itoa(i) + "]"
		d, err := parseDenomination(field, p.Value, p.Kind, cur)
		if err != nil {
			return nil, err
		}
		if seen[d.Key()] {
			return nil, apperr.FieldError(field, "This denomination is listed twice.")
		}
		seen[d.Key()] = true
		custom := !isDefault[d.Key()]
		if custom || p.Hidden {
			prefs = append(prefs, pref{d, custom, p.Hidden})
		}
	}
	var out CashDenominationSetDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		// Two saves at once (adding a note while hiding a coin) replace the
		// set one after the other instead of mixing or failing on a duplicate.
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('cash_denomination_prefs:' || $1::text || ':' || $2, 0))`, uid, cur); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from cash_denomination_prefs where user_id = $1 and currency = $2`, uid, cur); err != nil {
			return err
		}
		for _, p := range prefs {
			if _, err := tx.Exec(ctx, `insert into cash_denomination_prefs (user_id, currency, kind, value_minor, custom, hidden)
				values ($1,$2,$3,$4,$5,$6)`, uid, cur, p.d.Kind, p.d.ValueMinor, p.custom, p.hidden); err != nil {
				return err
			}
		}
		var err error
		out, err = loadDenominations(ctx, tx, uid.String(), cur)
		return err
	})
	return &out, database.MapError(err)
}
