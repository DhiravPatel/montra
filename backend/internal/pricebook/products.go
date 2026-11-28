package pricebook

import (
	"context"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/pricecalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
)

// PriceCaptureRule auto-captures receipt line items for a product.
type PriceCaptureRule struct {
	MatchType     string      `json:"match_type" enum:"contains,starts_with,equals" doc:"Case-insensitive, as category rules"`
	Pattern       string      `json:"pattern"`
	MerchantIDs   []uuid.UUID `json:"merchant_ids" doc:"Stores the rule applies to; empty = any store"`
	MerchantNames []string    `json:"merchant_names" doc:"Names of merchant_ids, in the same order"`
}

// PriceCaptureRuleInput is an auto-capture rule.
type PriceCaptureRuleInput struct {
	MatchType   string      `json:"match_type" enum:"contains,starts_with,equals"`
	Pattern     string      `json:"pattern" minLength:"1" maxLength:"120"`
	MerchantIDs []uuid.UUID `json:"merchant_ids,omitempty" maxItems:"20" doc:"Your merchants; empty = any store"`
}

// LatestPrice is a product's most recent point.
type LatestPrice struct {
	PointID    uuid.UUID        `json:"point_id"`
	ObservedOn string           `json:"observed_on"`
	Kind       string           `json:"kind" enum:"bought,seen"`
	PerUnit    PriceExactAmount `json:"per_unit"`
	Store      *PriceStore      `json:"store,omitempty"`
}

// TrackedProduct is one product in the list.
type TrackedProduct struct {
	ID              uuid.UUID          `json:"id"`
	Name            string             `json:"name"`
	Group           *string            `json:"group,omitempty" doc:"Products in one group (\"Milk\") are compared side by side"`
	Unit            string             `json:"unit" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month"`
	DefaultPack     PricePackSize      `json:"default_pack"`
	IsFuel          bool               `json:"is_fuel"`
	VehicleItemID   *uuid.UUID         `json:"vehicle_item_id,omitempty" doc:"The vehicle in Things I Own its fill-ups belong to"`
	VehicleName     *string            `json:"vehicle_name,omitempty"`
	Notes           *string            `json:"notes,omitempty"`
	CaptureRules    []PriceCaptureRule `json:"capture_rules"`
	Archived        bool               `json:"archived"`
	ArchivedAt      *time.Time         `json:"archived_at,omitempty"`
	PointCount      int                `json:"point_count"`
	UnitLocked      bool               `json:"unit_locked" doc:"The unit cannot change any more: the product has price points"`
	Latest          *LatestPrice       `json:"latest,omitempty"`
	Change12m       *PriceChange       `json:"change_12m,omitempty" doc:"The 12-month change chip, in the latest point's currency; absent without bought points in both periods"`
	Flags           []string           `json:"flags" enum:"shrinkflation,price_above_usual" doc:"shrinkflation: a pack got smaller at the same price in the last 12 months; price_above_usual: the latest point triggered the usual-price hint"`
	Currencies      []string           `json:"currencies" doc:"Currencies of its points (histories are per currency)"`
	Version         int32              `json:"version"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	normalizedGroup string
}

// TrackedProductDetail is the product page.
type TrackedProductDetail struct {
	TrackedProduct
	Points           []PricePoint       `json:"points" doc:"The newest 200 points, every currency (point_count has the total; GET /price-book/products/{id}/points pages through all of them)"`
	Series           []PriceStoreSeries `json:"series" doc:"Per-unit price chart: one line per store and currency"`
	Changes          []PriceChange      `json:"changes" doc:"12-month change per currency"`
	Cheapest90d      []CheapestStore    `json:"cheapest_90d" doc:"Where you paid least per unit in the last 90 days (bought points with a store), per currency"`
	PackChanges      []PricePackChange  `json:"pack_changes" doc:"Pack-size changes at the same store, oldest first"`
	HintThresholdPct int16              `json:"hint_threshold_pct"`
}

// TrackedProductInput creates or replaces a product.
type TrackedProductInput struct {
	Name            string                  `json:"name" minLength:"1" maxLength:"120"`
	Group           string                  `json:"group,omitempty" maxLength:"60" doc:"e.g. Milk, so brands can be compared"`
	Unit            string                  `json:"unit" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month"`
	DefaultPackSize string                  `json:"default_pack_size" pattern:"^[0-9]{1,10}(\\.[0-9]{1,3})?$" doc:"e.g. 500 (with default_pack_unit ml)"`
	DefaultPackUnit string                  `json:"default_pack_unit,omitempty" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month," doc:"Same dimension as unit (g or kg, ml or L); default unit"`
	IsFuel          bool                    `json:"is_fuel,omitempty" doc:"Fuel mode: unit must be L"`
	VehicleItemID   *uuid.UUID              `json:"vehicle_item_id,omitempty" doc:"Fuel: one of your vehicles in Things I Own measured in km"`
	Notes           string                  `json:"notes,omitempty" maxLength:"500"`
	CaptureRules    []PriceCaptureRuleInput `json:"capture_rules,omitempty" maxItems:"10"`
}

// TrackedProductUpdate replaces a product's fields.
type TrackedProductUpdate struct {
	TrackedProductInput
	Version int32 `json:"version" minimum:"1"`
}

// productRow is a stored product.
type productRow struct {
	TrackedProduct
	packSize *big.Rat
	packUnit string
}

const productCols = `p.id, p.name, p.group_name, p.unit, p.default_pack_size::text, p.default_pack_unit, p.is_fuel, p.vehicle_item_id, o.name,
	p.notes, p.archived_at, p.version, p.created_at, p.updated_at`

const productFrom = ` from price_book_products p left join owned_items o on o.id = p.vehicle_item_id`

func scanProduct(r pgx.Row) (*productRow, error) {
	var x productRow
	var pack string
	if err := r.Scan(&x.ID, &x.Name, &x.Group, &x.Unit, &pack, &x.packUnit, &x.IsFuel, &x.VehicleItemID, &x.VehicleName, &x.Notes,
		&x.ArchivedAt, &x.Version, &x.CreatedAt, &x.UpdatedAt); err != nil {
		return nil, err
	}
	x.packSize, _ = new(big.Rat).SetString(pack)
	x.DefaultPack = PricePackSize{Size: pricecalc.FormatQuantity(x.packSize), Unit: x.packUnit}
	x.Archived = x.ArchivedAt != nil
	x.CaptureRules = []PriceCaptureRule{}
	if x.Group != nil {
		x.normalizedGroup = strings.ToLower(*x.Group)
	}
	return &x, nil
}

// loadProduct reads one of the caller's products (404 for anyone else's).
func loadProduct(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (*productRow, error) {
	q := `select ` + productCols + productFrom + ` where p.id = $1 and p.user_id = $2`
	if lock {
		q += ` for update of p`
	}
	x, err := scanProduct(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("tracked product")
	}
	if err != nil {
		return nil, err
	}
	return x, attachRules(ctx, tx, []*productRow{x})
}

func lockProduct(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, version int32) (*productRow, error) {
	x, err := loadProduct(ctx, tx, uid, id, true)
	if err != nil {
		return nil, err
	}
	if x.Version != version {
		return nil, apperr.VersionConflict()
	}
	return x, nil
}

func bumpProduct(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `update price_book_products set version = version + 1 where id = $1`, id)
	return err
}

func attachRules(ctx context.Context, tx pgx.Tx, ps []*productRow) error {
	if len(ps) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(ps))
	by := map[uuid.UUID]*productRow{}
	for i, p := range ps {
		ids[i], by[p.ID] = p.ID, p
	}
	rows, err := tx.Query(ctx, `select r.product_id, r.match_type, r.pattern, r.merchant_ids,
		coalesce((select array_agg(m.name order by u.ord) from unnest(r.merchant_ids) with ordinality u(id, ord) join merchants m on m.id = u.id), '{}')
		from price_book_capture_rules r where r.product_id = any($1) order by r.product_id, r.position`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid uuid.UUID
		var r PriceCaptureRule
		if err := rows.Scan(&pid, &r.MatchType, &r.Pattern, &r.MerchantIDs, &r.MerchantNames); err != nil {
			return err
		}
		if r.MerchantIDs == nil {
			r.MerchantIDs = []uuid.UUID{}
		}
		if r.MerchantNames == nil {
			r.MerchantNames = []string{}
		}
		by[pid].CaptureRules = append(by[pid].CaptureRules, r)
	}
	return rows.Err()
}

// productValues are validated product fields.
type productValues struct {
	name, normalized string
	group, notes     *string
	unit, packUnit   string
	pack             *big.Rat
	fuel             bool
	vehicle          *uuid.UUID
	rules            []PriceCaptureRuleInput
}

func (s *Service) productValues(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in TrackedProductInput) (*productValues, error) {
	var v productValues
	var err error
	if v.name, err = requiredText("body.name", in.Name, 120, "Name the product."); err != nil {
		return nil, err
	}
	v.normalized = finance.NormalizeName(v.name)
	if v.group, err = cleanText("body.group", in.Group, 60); err != nil {
		return nil, err
	}
	if v.notes, err = cleanText("body.notes", in.Notes, 500); err != nil {
		return nil, err
	}
	if !pricecalc.ValidUnit(in.Unit) {
		return nil, apperr.FieldError("body.unit", "Choose a unit.")
	}
	v.unit, v.packUnit = in.Unit, in.DefaultPackUnit
	if v.packUnit == "" {
		v.packUnit = v.unit
	}
	if _, err := pricecalc.Factor(v.packUnit, v.unit); err != nil {
		return nil, unitError("body.default_pack_unit")
	}
	if v.pack, err = quantity("body.default_pack_size", in.DefaultPackSize, ""); err != nil {
		return nil, err
	}
	v.fuel = in.IsFuel
	if v.fuel && v.unit != pricecalc.UnitL {
		return nil, apperr.FieldCode("body.unit", "fuel_unit", "Fuel is tracked in litres (L).", nil)
	}
	if in.VehicleItemID != nil {
		if !v.fuel {
			return nil, apperr.FieldError("body.vehicle_item_id", "Only fuel products link to a vehicle.")
		}
		if err := checkVehicle(ctx, tx, uid, *in.VehicleItemID); err != nil {
			return nil, err
		}
		v.vehicle = in.VehicleItemID
	}
	for i, r := range in.CaptureRules {
		field := "body.capture_rules[" + itoa(i) + "]"
		switch r.MatchType {
		case "contains", "starts_with", "equals":
		default:
			return nil, apperr.FieldError(field+".match_type", "Choose contains, starts with or equals.")
		}
		p, err := requiredText(field+".pattern", r.Pattern, 120, "Enter the text to match.")
		if err != nil {
			return nil, err
		}
		r.Pattern = p
		if len(r.MerchantIDs) > 20 {
			return nil, apperr.FieldError(field+".merchant_ids", "Choose at most 20 stores.")
		}
		seen := map[uuid.UUID]bool{}
		var ids []uuid.UUID
		for _, m := range r.MerchantIDs {
			if seen[m] {
				continue
			}
			seen[m] = true
			var ok bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from merchants where id = $1 and user_id = $2 and status <> 'merged')`, m, uid).Scan(&ok); err != nil {
				return nil, err
			}
			if !ok {
				return nil, apperr.FieldError(field+".merchant_ids", "Choose your own merchants.")
			}
			ids = append(ids, m)
		}
		r.MerchantIDs = ids
		v.rules = append(v.rules, r)
	}
	return &v, nil
}

// checkVehicle requires one of the caller's Things I Own items, still in
// their life and measured in km (its fill-ups' odometer readings become
// the item's usage readings).
func checkVehicle(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) error {
	var status string
	var unit *string
	err := tx.QueryRow(ctx, `select status, usage_unit from owned_items where id = $1 and user_id = $2`, id, uid).Scan(&status, &unit)
	if database.IsNoRows(err) {
		return apperr.FieldError("body.vehicle_item_id", "Choose one of your items in Things I Own.")
	}
	if err != nil {
		return err
	}
	switch status {
	case "sold", "given_away", "discarded", "lost", "stolen":
		return apperr.FieldCode("body.vehicle_item_id", "vehicle_ended", "This vehicle's life has ended in Things I Own.", nil)
	}
	if unit == nil || *unit != "km" {
		return apperr.Rule("vehicle_needs_km", "Set this vehicle's usage to readings in km in Things I Own first.", nil)
	}
	return nil
}

func writeRules(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, rules []PriceCaptureRuleInput) error {
	if _, err := tx.Exec(ctx, `delete from price_book_capture_rules where product_id = $1`, id); err != nil {
		return err
	}
	for i, r := range rules {
		ids := r.MerchantIDs
		if ids == nil {
			ids = []uuid.UUID{}
		}
		if _, err := tx.Exec(ctx, `insert into price_book_capture_rules (product_id, user_id, position, match_type, pattern, merchant_ids)
			values ($1,$2,$3,$4,$5,$6)`, id, uid, i+1, r.MatchType, r.Pattern, ids); err != nil {
			return err
		}
	}
	return nil
}

func nameTaken() error {
	return apperr.ConflictCode("product_name_taken", "You already track a product with this name.", nil)
}

// CreateProduct starts tracking a product (idempotent per key).
func (s *Service) CreateProduct(ctx context.Context, key string, in TrackedProductInput) (*TrackedProductDetail, bool, error) {
	return idem(ctx, s, key, "price_book.products.create", in, func(tx pgx.Tx, uid uuid.UUID) (TrackedProductDetail, error) {
		if err := checkProductCap(ctx, tx, uid); err != nil {
			return TrackedProductDetail{}, err
		}
		v, err := s.productValues(ctx, tx, uid, in)
		if err != nil {
			return TrackedProductDetail{}, err
		}
		var taken bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from price_book_products where user_id = $1 and name_normalized = $2)`, uid, v.normalized).
			Scan(&taken); err != nil {
			return TrackedProductDetail{}, err
		}
		if taken {
			return TrackedProductDetail{}, nameTaken()
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `insert into price_book_products (user_id, name, name_normalized, group_name, unit, default_pack_size,
			default_pack_unit, is_fuel, vehicle_item_id, notes) values ($1,$2,$3,$4,$5,$6::numeric,$7,$8,$9,$10) returning id`,
			uid, v.name, v.normalized, v.group, v.unit, v.pack.FloatString(3), v.packUnit, v.fuel, v.vehicle, v.notes).Scan(&id); err != nil {
			return TrackedProductDetail{}, err
		}
		if err := writeRules(ctx, tx, uid, id, v.rules); err != nil {
			return TrackedProductDetail{}, err
		}
		if err := s.auditProduct(ctx, tx, uid, id, "created", map[string]any{"unit": v.unit, "is_fuel": v.fuel, "rules": len(v.rules)}); err != nil {
			return TrackedProductDetail{}, err
		}
		d, err := s.detail(ctx, tx, uid, id)
		if err != nil {
			return TrackedProductDetail{}, err
		}
		return *d, nil
	})
}

// UpdateProduct replaces a product's fields. Its unit cannot change once
// it has price points (unit_locked).
func (s *Service) UpdateProduct(ctx context.Context, id uuid.UUID, in TrackedProductUpdate) (*TrackedProductDetail, error) {
	return s.mutateProduct(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, x *productRow) (string, map[string]any, error) {
		v, err := s.productValues(ctx, tx, uid, in.TrackedProductInput)
		if err != nil {
			return "", nil, err
		}
		var points int
		if err := tx.QueryRow(ctx, `select count(*) from price_book_points where product_id = $1`, x.ID).Scan(&points); err != nil {
			return "", nil, err
		}
		if err := pricecalc.CanChangeUnit(x.Unit, v.unit, points); err != nil {
			return "", nil, apperr.Rule("unit_locked", "The unit cannot change once the product has price points.", map[string]string{"unit": x.Unit})
		}
		if !v.fuel && points > 0 {
			var fills int
			if err := tx.QueryRow(ctx, `select count(*) from price_book_fuel_fills f join price_book_points p on p.id = f.point_id
				where p.product_id = $1`, x.ID).Scan(&fills); err != nil {
				return "", nil, err
			}
			if fills > 0 && x.IsFuel {
				return "", nil, apperr.Rule("fuel_has_fills", "This product has fuel fill-ups, so it stays in fuel mode.", nil)
			}
		}
		var taken bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from price_book_products where user_id = $1 and name_normalized = $2 and id <> $3)`,
			uid, v.normalized, x.ID).Scan(&taken); err != nil {
			return "", nil, err
		}
		if taken {
			return "", nil, nameTaken()
		}
		if _, err := tx.Exec(ctx, `update price_book_products set name = $2, name_normalized = $3, group_name = $4, unit = $5,
			default_pack_size = $6::numeric, default_pack_unit = $7, is_fuel = $8, vehicle_item_id = $9, notes = $10 where id = $1`,
			x.ID, v.name, v.normalized, v.group, v.unit, v.pack.FloatString(3), v.packUnit, v.fuel, v.vehicle, v.notes); err != nil {
			return "", nil, err
		}
		if err := writeRules(ctx, tx, uid, x.ID, v.rules); err != nil {
			return "", nil, err
		}
		return "updated", map[string]any{"unit": v.unit, "is_fuel": v.fuel, "rules": len(v.rules)}, nil
	})
}

// ArchiveProduct hides a product from the list; its points are kept.
func (s *Service) ArchiveProduct(ctx context.Context, id uuid.UUID, version int32) (*TrackedProductDetail, error) {
	return s.mutateProduct(ctx, id, version, func(tx pgx.Tx, _ uuid.UUID, x *productRow) (string, map[string]any, error) {
		if x.Archived {
			return "", nil, apperr.ConflictCode("product_already_archived", "This product is already archived.", nil)
		}
		_, err := tx.Exec(ctx, `update price_book_products set archived_at = now() where id = $1`, x.ID)
		return "archived", nil, err
	})
}

// RestoreProduct brings an archived product back.
func (s *Service) RestoreProduct(ctx context.Context, id uuid.UUID, version int32) (*TrackedProductDetail, error) {
	return s.mutateProduct(ctx, id, version, func(tx pgx.Tx, _ uuid.UUID, x *productRow) (string, map[string]any, error) {
		if !x.Archived {
			return "", nil, apperr.ConflictCode("product_not_archived", "This product is not archived.", nil)
		}
		_, err := tx.Exec(ctx, `update price_book_products set archived_at = null where id = $1`, x.ID)
		return "restored", nil, err
	})
}

func (s *Service) mutateProduct(ctx context.Context, id uuid.UUID, version int32,
	fn func(tx pgx.Tx, uid uuid.UUID, x *productRow) (string, map[string]any, error)) (*TrackedProductDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *TrackedProductDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := lockProduct(ctx, tx, uid, id, version)
		if err != nil {
			return err
		}
		action, changes, err := fn(tx, uid, x)
		if err != nil {
			return err
		}
		if err := bumpProduct(ctx, tx, x.ID); err != nil {
			return err
		}
		if err := s.auditProduct(ctx, tx, uid, x.ID, action, changes); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, x.ID)
		return err
	})
	return out, database.MapError(err)
}

// fill sets the computed list fields from an analysis.
func (x *productRow) fill(a analysis, pointCount int) {
	x.PointCount = pointCount
	x.UnitLocked = pointCount > 0
	x.Flags, x.Currencies = a.flags, a.currencies
	if a.latest != nil {
		l := a.latest
		x.Latest = &LatestPrice{PointID: l.ID, ObservedOn: l.ObservedOn, Kind: l.Kind, PerUnit: l.PerUnit, Store: l.Store}
		for i := range a.changes {
			if a.changes[i].Currency == l.Paid.Currency {
				c := a.changes[i]
				x.Change12m = &c
			}
		}
	}
}

func (s *Service) detail(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*TrackedProductDetail, error) {
	d, _, err := s.detailAll(ctx, tx, uid, id)
	return d, err
}

// detailAll is the product page plus every point (newest first).
func (s *Service) detailAll(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*TrackedProductDetail, []PricePoint, error) {
	x, err := loadProduct(ctx, tx, uid, id, false)
	if err != nil {
		return nil, nil, err
	}
	st, err := loadSettings(ctx, tx, uid)
	if err != nil {
		return nil, nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, nil, err
	}
	pts, err := loadPoints(ctx, tx, `p.product_id = $1`, x.ID)
	if err != nil {
		return nil, nil, err
	}
	a := analyze(pts, x.Unit, int(st.HintThresholdPct), s.today(u.Loc))
	x.fill(a, len(pts))
	shown := a.points
	if len(shown) > DetailPoints {
		shown = shown[:DetailPoints]
	}
	return &TrackedProductDetail{TrackedProduct: x.TrackedProduct, Points: shown, Series: a.series, Changes: a.changes, Cheapest90d: a.cheapest,
		PackChanges: a.packChanges, HintThresholdPct: st.HintThresholdPct}, a.points, nil
}

type pointsCursor struct {
	Offset int `json:"o"`
}

// ListPoints pages through a product's points, newest first, each with
// its hint and pack change (computed over all points).
func (s *Service) ListPoints(ctx context.Context, id uuid.UUID, cursor string, limit int) ([]PricePoint, string, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, "", err
	}
	var c pointsCursor
	if err := httpx.DecodeCursor(cursor, &c); err != nil || c.Offset < 0 {
		return nil, "", apperr.FieldError("query.cursor", "Invalid cursor.")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var out []PricePoint
	next := ""
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := loadProduct(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		st, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		pts, err := loadPoints(ctx, tx, `p.product_id = $1`, x.ID)
		if err != nil {
			return err
		}
		all := analyze(pts, x.Unit, int(st.HintThresholdPct), s.today(u.Loc)).points
		if c.Offset > len(all) {
			c.Offset = len(all)
		}
		end := c.Offset + limit
		if end < len(all) {
			if next, err = httpx.EncodeCursor(pointsCursor{Offset: end}); err != nil {
				return err
			}
		} else {
			end = len(all)
		}
		out = all[c.Offset:end]
		return nil
	})
	return out, next, database.MapError(err)
}

// GetProduct returns the product page.
func (s *Service) GetProduct(ctx context.Context, id uuid.UUID) (*TrackedProductDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *TrackedProductDetail
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.detail(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// TrackedProductFilter filters the list.
type TrackedProductFilter struct {
	Q      string `query:"q" maxLength:"100" doc:"Name or group contains"`
	Group  string `query:"group" maxLength:"60" doc:"Exact group (case-insensitive)"`
	Status string `query:"status" enum:"active,archived,all," doc:"Default active"`
	Fuel   string `query:"fuel" enum:"true,false," doc:"Only fuel products (true) or none (false)"`
}

// ListProducts lists the caller's products by group and name (at most
// 500, so the list is not paged).
func (s *Service) ListProducts(ctx context.Context, f TrackedProductFilter) ([]TrackedProduct, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []TrackedProduct{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		ps, err := s.products(ctx, tx, uid, f)
		if err != nil {
			return err
		}
		for _, p := range ps {
			out = append(out, p.TrackedProduct)
		}
		return nil
	})
	return out, database.MapError(err)
}

// products loads and analyzes the caller's products.
func (s *Service) products(ctx context.Context, tx pgx.Tx, uid uuid.UUID, f TrackedProductFilter) ([]*productRow, error) {
	q := `select ` + productCols + productFrom + ` where p.user_id = $1`
	args := []any{uid}
	switch f.Status {
	case "archived":
		q += ` and p.archived_at is not null`
	case "all":
	default:
		q += ` and p.archived_at is null`
	}
	if t := strings.TrimSpace(f.Q); t != "" {
		args = append(args, likePattern(t))
		q += ` and (p.name ilike $` + itoa(len(args)) + ` escape '\' or p.group_name ilike $` + itoa(len(args)) + ` escape '\')`
	}
	if g := strings.TrimSpace(f.Group); g != "" {
		args = append(args, strings.ToLower(g))
		q += ` and lower(p.group_name) = $` + itoa(len(args))
	}
	switch f.Fuel {
	case "true":
		q += ` and p.is_fuel`
	case "false":
		q += ` and not p.is_fuel`
	}
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	var ps []*productRow
	for rows.Next() {
		x, err := scanProduct(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		ps = append(ps, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := attachRules(ctx, tx, ps); err != nil {
		return nil, err
	}
	st, err := loadSettings(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	today := s.today(u.Loc)
	ids := make([]uuid.UUID, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	pts, err := loadPoints(ctx, tx, `p.product_id = any($1)`, ids)
	if err != nil {
		return nil, err
	}
	by := map[uuid.UUID][]*pointRow{}
	for _, x := range pts {
		by[x.productID] = append(by[x.productID], x)
	}
	for _, p := range ps {
		p.fill(analyze(by[p.ID], p.Unit, int(st.HintThresholdPct), today), len(by[p.ID]))
	}
	sort.SliceStable(ps, func(i, j int) bool {
		gi, gj := ps[i].normalizedGroup, ps[j].normalizedGroup
		if (gi == "") != (gj == "") {
			return gi != ""
		}
		if gi != gj {
			return gi < gj
		}
		return strings.ToLower(ps[i].Name) < strings.ToLower(ps[j].Name)
	})
	return ps, nil
}

// likePattern escapes LIKE wildcards so input matches literally.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}
