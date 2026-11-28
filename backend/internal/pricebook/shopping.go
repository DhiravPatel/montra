package pricebook

import (
	"context"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/pricecalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// Shopping Lists (docs/FEATURES.md §3.52, ADR-072) read "estimate, last
// price" from the Price Book and add the prices paid at the end of a shop
// to it. The app wires these functions into the shopping package, which
// never imports this one. They run inside the caller's transaction, which
// must run as uid (RLS): a person only ever reads and writes their own
// Price Book.

// SourceShoppingList marks a price point added when a shopping list was
// finished.
const SourceShoppingList = "shopping_list"

// Reasons a product has no last price in a currency.
const (
	NoPriceReasonNone          = "no_price"       // no bought price point yet
	NoPriceReasonOtherCurrency = "other_currency" // bought only in other currencies (never converted)
)

// LastPrice is a product's latest bought price in one currency. Found is
// false when the product is not one of the caller's. PerUnit is nil when
// there is no such price (Reason says why).
type LastPrice struct {
	ProductID uuid.UUID
	Found     bool
	Name      string
	Unit      string // the product's unit
	Archived  bool
	Reason    string
	PointID   uuid.UUID
	Date      time.Time
	PerUnit   *big.Rat // exact minor units per product unit: paid ÷ (quantity × pack size × unit factor)
	Pack      *big.Rat // the pack size of that purchase, in the product's unit
}

// LastPricesInTx answers the latest bought price point of each of the
// caller's products in cur (price checks never count; another currency is
// never converted), with the exact per-unit price by the Price Book's own
// rule. Products that are not the caller's are left out.
func (s *Service) LastPricesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cur string, ids []uuid.UUID) (map[uuid.UUID]LastPrice, error) {
	out := map[uuid.UUID]LastPrice{}
	if len(ids) == 0 {
		return out, nil
	}
	other := map[uuid.UUID]bool{}
	latest := map[uuid.UUID]*pointRow{}
	rows, err := tx.Query(ctx, `select id, name, unit, archived_at is not null from price_book_products where user_id = $1 and id = any($2)`, uid, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		p := LastPrice{Found: true}
		if err := rows.Scan(&p.ProductID, &p.Name, &p.Unit, &p.Archived); err != nil {
			rows.Close()
			return nil, err
		}
		out[p.ProductID] = p
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Ordered by date and creation, so the last bought point per product in
	// cur wins.
	pts, err := loadPoints(ctx, tx, `p.user_id = $1 and p.product_id = any($2) and p.kind = 'bought'`, uid, ids)
	if err != nil {
		return nil, err
	}
	for _, x := range pts {
		p, ok := out[x.productID]
		if !ok {
			continue
		}
		if x.cur != cur {
			other[x.productID] = true
			continue
		}
		x.compute(p.Unit)
		if x.perUnit.Sign() > 0 {
			latest[x.productID] = x
		}
	}
	for id, p := range out {
		switch x := latest[id]; {
		case x != nil:
			p.PointID, p.Date, p.PerUnit, p.Pack = x.id, x.on, x.perUnit, x.packInProductUnit
		case other[id]:
			p.Reason = NoPriceReasonOtherCurrency
		default:
			p.Reason = NoPriceReasonNone
		}
		out[id] = p
	}
	return out, nil
}

// ProductRef is a product offered while typing a shopping item.
type ProductRef struct {
	ID    uuid.UUID
	Name  string
	Group *string
	Unit  string
}

// SearchProductsInTx lists the caller's active products whose name or group
// contains q (all of them, by name, when q is empty), at most limit.
func (s *Service) SearchProductsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, q string, limit int) ([]ProductRef, error) {
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	rows, err := tx.Query(ctx, `select id, name, group_name, unit from price_book_products
		where user_id = $1 and archived_at is null and ($2 = '' or name ilike $3 escape '\' or group_name ilike $3 escape '\')
		order by lower(name), id limit $4`, uid, q, likePattern(q), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProductRef{}
	for rows.Next() {
		var p ProductRef
		if err := rows.Scan(&p.ID, &p.Name, &p.Group, &p.Unit); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ShoppingPurchase is the price paid for one line of a finished shopping
// list.
type ShoppingPurchase struct {
	ProductID uuid.UUID
	PaidMinor int64 // total paid for the line
	Currency  string
	On        time.Time // the purchase date
	Quantity  *big.Rat  // the line's quantity
	Unit      string    // its unit: empty for the product's unit, "pack" for packs of the size last bought
	Store     string    // store name (matched to a merchant like any price point)
	// Field prefixes field errors, so the calling feature's request names
	// the field.
	Field string
}

// AddShoppingPointInTx adds a bought price point for a line of a finished
// shopping list through the same checks and insert as a price added by
// hand (fair-use cap, archived and fuel-with-vehicle products refused,
// store matched to a merchant, audit entry), marked with source
// shopping_list. The per-unit price follows from the line's quantity and
// unit exactly as for any point. It returns the point's ID.
func (s *Service) AddShoppingPointInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in ShoppingPurchase) (uuid.UUID, error) {
	field := in.Field
	if field == "" {
		field = "body."
	}
	x, err := loadProduct(ctx, tx, uid, in.ProductID, true)
	if err != nil {
		return uuid.Nil, err
	}
	if x.Archived {
		return uuid.Nil, errArchived()
	}
	if fillsOnly(x) {
		return uuid.Nil, errFillRequired(x)
	}
	if err := checkPointCap(ctx, tx, uid, 1); err != nil {
		return uuid.Nil, err
	}
	if in.PaidMinor <= 0 || !currency.Valid(in.Currency) {
		return uuid.Nil, apperr.FieldError(field+"paid", "Enter the price paid.")
	}
	if in.Quantity == nil || in.Quantity.Sign() <= 0 || in.Quantity.Cmp(pricecalc.MaxQuantity) > 0 {
		return uuid.Nil, apperr.FieldError(field+"quantity", "Enter a quantity greater than 0.")
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return uuid.Nil, err
	}
	v := pointValues{kind: pricecalc.KindBought, source: SourceShoppingList, cur: in.Currency, paid: in.PaidMinor, on: day(in.On)}
	if today := s.today(u.Loc); in.On.IsZero() || v.on.After(today) {
		v.on = today
	}
	// A line is "quantity unit" of the product: that many packs when it
	// counts packs, otherwise one pack of that size in that unit.
	switch {
	case in.Unit == pricecalc.UnitPack && x.Unit != pricecalc.UnitPack:
		// The same pack the estimate assumed: the size last bought in this
		// currency, else the product's default pack.
		v.qty, v.pack, v.packUnit = in.Quantity, x.packSize, x.packUnit
		var size, unit string
		err := tx.QueryRow(ctx, `select pack_size::text, pack_unit from price_book_points where product_id = $1 and user_id = $2
			and kind = 'bought' and currency = $3 order by observed_on desc, created_at desc, id desc limit 1`, x.ID, uid, in.Currency).Scan(&size, &unit)
		if err != nil && !database.IsNoRows(err) {
			return uuid.Nil, err
		}
		if r, ok := new(big.Rat).SetString(size); err == nil && ok && r.Sign() > 0 {
			v.pack, v.packUnit = r, unit
		}
	default:
		unit := in.Unit
		if unit == "" {
			unit = x.Unit
		}
		if _, err := pricecalc.Factor(unit, x.Unit); err != nil {
			return uuid.Nil, unitError(field + "unit")
		}
		v.qty, v.pack, v.packUnit = big.NewRat(1, 1), in.Quantity, unit
	}
	if v.merchant, v.store, err = s.storeRef(ctx, tx, uid, nil, in.Store, field+"store"); err != nil {
		return uuid.Nil, err
	}
	id, err := insertPoint(ctx, tx, uid, x, &v)
	if err != nil {
		return uuid.Nil, database.MapError(err)
	}
	if err := bumpProduct(ctx, tx, x.ID); err != nil {
		return uuid.Nil, err
	}
	if err := s.auditPoint(ctx, tx, uid, id, "created", map[string]any{"product_id": x.ID, "kind": v.kind, "source": v.source}); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}
