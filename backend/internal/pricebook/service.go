// Package pricebook implements My Price Book (docs/PENDING_FEATURE.md §6,
// docs/FEATURES.md §3.39): the prices a person actually paid for the
// things they buy repeatedly, at the stores they use, and their own
// inflation rate. Prices come from reviewed receipt line items (matched by
// auto-capture rules), from transactions, or by hand as "seen, not
// bought" price checks. Every per-unit price, hint, shrinkflation flag,
// inflation figure and mileage number is computed exactly
// (domain/pricecalc) and returned with the values it was computed from,
// so it can be reproduced from the table on screen. Currencies are never
// mixed. Everything is private to its owner: anyone else gets 404. No
// outside price, product or CPI feed is ever used and nothing is decided
// by AI.
package pricebook

import (
	"context"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/pricecalc"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// Fair-use caps (GET /limits max_tracked_products, max_price_points).
// Archived products and every point count: they keep their history.
const (
	productsQ = `select count(*) from price_book_products where user_id = $1`
	pointsQ   = `select count(*) from price_book_points where user_id = $1`
)

// VehicleReadings connects Things I Own without this package depending on
// it (wired in internal/app): a fuel fill-up's odometer reading becomes a
// usage reading of the vehicle, idempotent by the fill-up's point ID.
type VehicleReadings interface {
	Add(ctx context.Context, tx pgx.Tx, uid, itemID uuid.UUID, reading int64, on time.Time, ref uuid.UUID) error
	Remove(ctx context.Context, tx pgx.Tx, uid, itemID, ref uuid.UUID) error
}

// Service implements My Price Book.
type Service struct {
	DB      *database.DB
	Finance *finance.Service
	// Vehicles feeds fuel odometer readings to Things I Own; nil leaves
	// readings out (fill-ups still work).
	Vehicles VehicleReadings
	Now      func() time.Time // injectable clock (tests)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// today is the calendar date in loc as a UTC midnight value.
func (s *Service) today(loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	n := s.now().In(loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

func parseDate(field, s string) (time.Time, error) {
	t, err := finance.ParseDate(field, s, time.UTC)
	return day(t), err
}

// ---------------------------------------------------------------- exact values

// PriceExactAmount is an exact value in minor units with its display rounding.
type PriceExactAmount struct {
	Rounded     apitypes.Money `json:"rounded" doc:"Rounded half away from zero to the currency's minor unit"`
	Numerator   string         `json:"numerator" doc:"The exact value in minor units is numerator ÷ denominator"`
	Denominator string         `json:"denominator"`
	Exact       bool           `json:"exact" doc:"True when no rounding was needed (denominator 1)"`
	Decimal     string         `json:"decimal" doc:"The exact value in major units to 6 decimal places, to show the rounding (e.g. 54.666667 → 54.67)"`
}

func exactAmount(r *big.Rat, cur string) PriceExactAmount {
	exp := currency.Exponent(cur)
	if exp < 0 {
		exp = 2
	}
	major := new(big.Rat).Quo(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exp)), nil)))
	return PriceExactAmount{Rounded: apitypes.M(pricecalc.Round(r), cur), Numerator: r.Num().String(), Denominator: r.Denom().String(),
		Exact: r.IsInt(), Decimal: major.FloatString(6)}
}

func exactAmountP(r *big.Rat, cur string) *PriceExactAmount {
	if r == nil {
		return nil
	}
	e := exactAmount(r, cur)
	return &e
}

// PriceRatio is an exact fraction shown as a percentage.
type PriceRatio struct {
	BasisPoints int64  `json:"basis_points" doc:"Rounded half away from zero: 1111 = 11.11 %"`
	Percent     string `json:"percent" doc:"basis_points as a percentage with 2 decimals, e.g. \"11.11\""`
	Numerator   string `json:"numerator" doc:"The exact ratio is numerator ÷ denominator (0.1 = 10 %)"`
	Denominator string `json:"denominator"`
}

func ratio(r *big.Rat) PriceRatio {
	bp := pricecalc.BasisPoints(r)
	return PriceRatio{BasisPoints: bp, Percent: bpString(bp), Numerator: r.Num().String(), Denominator: r.Denom().String()}
}

func ratioP(r *big.Rat) *PriceRatio {
	if r == nil {
		return nil
	}
	x := ratio(r)
	return &x
}

func bpString(bp int64) string {
	return new(big.Rat).SetFrac64(bp, 100).FloatString(2)
}

// ---------------------------------------------------------------- text

// cleanText cleans optional free text: nil when empty; card, account,
// CVV, PIN, OTP and password values are refused (contains_secret).
func cleanText(field, s string, maxRunes int) (*string, error) {
	out, err := textsafe.Clean(s, 0, maxRunes)
	if err != nil {
		code, params := textsafe.Problem(err, 0, maxRunes)
		if code == textsafe.CodeTooLong {
			return nil, apperr.FieldCode(field, code, "This is too long.", params)
		}
		return nil, apperr.FieldCode(field, code, "This text contains characters that are not allowed.", nil)
	}
	out = strings.Join(strings.Fields(out), " ")
	if out == "" {
		return nil, nil
	}
	if textsafe.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret,
			"Never store card or account numbers, CVVs, PINs, OTPs or passwords here.", nil)
	}
	return &out, nil
}

func requiredText(field, s string, maxRunes int, msg string) (string, error) {
	out, err := cleanText(field, s, maxRunes)
	if err != nil {
		return "", err
	}
	if out == nil {
		return "", apperr.FieldError(field, msg)
	}
	return *out, nil
}

func quantity(field, s, def string) (*big.Rat, error) {
	if strings.TrimSpace(s) == "" {
		s = def
	}
	q, err := pricecalc.ParseQuantity(s)
	if err != nil {
		return nil, apperr.FieldError(field, "Enter a number greater than 0 with at most 3 decimals (up to 1,000,000,000).")
	}
	return q, nil
}

func unitError(field string) error {
	return apperr.FieldCode(field, "unit_dimension", "Choose a unit of the same kind as the product's unit (g or kg, ml or L).", nil)
}

// ---------------------------------------------------------------- settings

// PriceBookSettings are the usual-price hint options.
type PriceBookSettings struct {
	HintThresholdPct int16 `json:"hint_threshold_pct" minimum:"5" maximum:"50" doc:"The hint shows when a new per-unit price is at least this many percent above the median of your last 5 bought points (3 earlier points needed). Default 15"`
	HintInsights     bool  `json:"hint_insights" doc:"Also show the hint in Insights (price_above_usual). Default true"`
	Version          int32 `json:"version" doc:"0 until you first save the settings"`
}

// PriceBookSettingsInput saves the settings.
type PriceBookSettingsInput struct {
	HintThresholdPct int16 `json:"hint_threshold_pct" minimum:"5" maximum:"50"`
	HintInsights     bool  `json:"hint_insights"`
	Version          int32 `json:"version" minimum:"0" doc:"The settings' version (0 before the first save)"`
}

func loadSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (PriceBookSettings, error) {
	st := PriceBookSettings{HintThresholdPct: pricecalc.HintDefaultPct, HintInsights: true}
	err := tx.QueryRow(ctx, `select hint_threshold_pct, hint_insights, version from price_book_settings where user_id = $1`, uid).
		Scan(&st.HintThresholdPct, &st.HintInsights, &st.Version)
	if database.IsNoRows(err) {
		return st, nil
	}
	return st, err
}

// GetSettings returns the caller's settings (defaults until saved).
func (s *Service) GetSettings(ctx context.Context) (*PriceBookSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out PriceBookSettings
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = loadSettings(ctx, tx, uid)
		return err
	})
	return &out, database.MapError(err)
}

// SaveSettings saves the settings (optimistic version; 0 before the first
// save).
func (s *Service) SaveSettings(ctx context.Context, in PriceBookSettingsInput) (*PriceBookSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if in.HintThresholdPct < pricecalc.HintMinPct || in.HintThresholdPct > pricecalc.HintMaxPct {
		return nil, apperr.FieldError("body.hint_threshold_pct", "Choose a threshold from 5 % to 50 %.")
	}
	var out PriceBookSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		if cur.Version != in.Version {
			return apperr.VersionConflict()
		}
		var tag interface{ RowsAffected() int64 }
		if in.Version == 0 {
			t, err := tx.Exec(ctx, `insert into price_book_settings (user_id, hint_threshold_pct, hint_insights) values ($1,$2,$3)
				on conflict (user_id) do nothing`, uid, in.HintThresholdPct, in.HintInsights)
			if err != nil {
				return err
			}
			tag = t
		} else {
			t, err := tx.Exec(ctx, `update price_book_settings set hint_threshold_pct = $2, hint_insights = $3, version = version + 1
				where user_id = $1 and version = $4`, uid, in.HintThresholdPct, in.HintInsights, in.Version)
			if err != nil {
				return err
			}
			tag = t
		}
		if tag.RowsAffected() == 0 {
			return apperr.VersionConflict()
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "price_book_settings", EntityID: &uid,
			Action: "updated", Changes: map[string]any{"hint_threshold_pct": in.HintThresholdPct, "hint_insights": in.HintInsights}}); err != nil {
			return err
		}
		out, err = loadSettings(ctx, tx, uid)
		return err
	})
	return &out, database.MapError(err)
}

// ---------------------------------------------------------------- helpers

func (s *Service) auditProduct(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "tracked_product", EntityID: &id, Action: action, Changes: changes})
}

func (s *Service) auditPoint(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "price_point", EntityID: &id, Action: action, Changes: changes})
}

// idem runs an idempotent create inside the caller's transaction.
func idem[T any](ctx context.Context, s *Service, key, op string, req any, fn func(tx pgx.Tx, uid uuid.UUID) (T, error)) (*T, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out T
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, op, req, func() (T, error) { return fn(tx, uid) })
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func checkProductCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	return caps.Check(ctx, tx, uid, "tracked_products", productsQ, caps.TrackedProducts)
}

func checkPointCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID, adding int) error {
	if adding <= 1 {
		return caps.Check(ctx, tx, uid, "price_points", pointsQ, caps.PricePoints)
	}
	return caps.Check(ctx, tx, uid, "price_points", `select count(*) + `+itoa(adding-1)+` from price_book_points where user_id = $1`, caps.PricePoints)
}

func itoa(n int) string { return big.NewInt(int64(n)).String() }

// storeRef resolves a store: one of the caller's merchants by ID, or a
// store name (matched to a merchant by name or alias, created when new).
func (s *Service) storeRef(ctx context.Context, tx pgx.Tx, uid uuid.UUID, merchantID *uuid.UUID, name, field string) (*uuid.UUID, *string, error) {
	n, err := cleanText(field, name, 120)
	if err != nil {
		return nil, nil, err
	}
	if merchantID != nil {
		var mname string
		err := tx.QueryRow(ctx, `select name from merchants where id = $1 and user_id = $2 and status <> 'merged'`, *merchantID, uid).Scan(&mname)
		if database.IsNoRows(err) {
			return nil, nil, apperr.FieldError("body.merchant_id", "Choose one of your merchants.")
		}
		if err != nil {
			return nil, nil, err
		}
		if n == nil {
			n = &mname
		}
		return merchantID, n, nil
	}
	if n == nil {
		return nil, nil, nil
	}
	mid, err := s.Finance.ResolveMerchantName(ctx, tx, uid, *n)
	return mid, n, err
}
