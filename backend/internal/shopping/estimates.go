package shopping

import (
	"context"
	"encoding/json"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/pricecalc"
)

// maxAmountMinor bounds a stored estimate (the column's check).
const maxAmountMinor = 1_000_000_000_000_000

// autoDetail is what a stored last-price estimate is computed from: the
// Price Book's exact per-unit price of the linked product (a fraction, so
// nothing is lost), the product's unit and the pack size last bought. With
// it, anyone on the list can change the quantity or unit and the estimate
// follows exactly, without reading the product owner's Price Book.
type autoDetail struct {
	PointID        uuid.UUID `json:"point_id"`
	PerUnitNum     string    `json:"per_unit_num"`
	PerUnitDen     string    `json:"per_unit_den"`
	PerUnitMinor   int64     `json:"per_unit_minor"`
	PerUnitDecimal string    `json:"per_unit_decimal"`
	Unit           string    `json:"unit"`
	Pack           string    `json:"pack"`
	Units          string    `json:"units,omitempty"`
	TotalDecimal   string    `json:"total_decimal,omitempty"`
}

func (d *autoDetail) perUnit() *big.Rat {
	num, ok1 := new(big.Int).SetString(d.PerUnitNum, 10)
	den, ok2 := new(big.Int).SetString(d.PerUnitDen, 10)
	if !ok1 || !ok2 || den.Sign() <= 0 || num.Sign() <= 0 {
		return nil
	}
	return new(big.Rat).SetFrac(num, den)
}

// snapshot is the stored last-price estimate of a linked item.
type snapshot struct {
	Auto   *int64
	On     *time.Time
	Detail *autoDetail
	Reason *string
}

func noEstimate(reason string) snapshot { return snapshot{Reason: &reason} }

// unitsOf converts an item's quantity into the product's unit by the Price
// Book's unit rules (domain/pricecalc): no unit means the product's own
// unit; "pack" means packs of the size last bought; any other unit
// converts only within its dimension (g ↔ kg, ml ↔ L).
func unitsOf(qty *big.Rat, unit *string, productUnit string, pack *big.Rat) (*big.Rat, bool) {
	switch {
	case qty == nil || qty.Sign() <= 0:
		return nil, false
	case unit == nil || *unit == productUnit:
		return new(big.Rat).Set(qty), true
	case *unit == pricecalc.UnitPack:
		if pack == nil || pack.Sign() <= 0 {
			return nil, false
		}
		return new(big.Rat).Mul(qty, pack), true
	}
	f, err := pricecalc.Factor(*unit, productUnit)
	if err != nil {
		return nil, false
	}
	return new(big.Rat).Mul(qty, f), true
}

// compute is "estimate, last price" for an item: the per-unit price × the
// item's quantity in the product's unit, rounded once, half away from
// zero. A unit of another kind gives no estimate (unit_mismatch) but keeps
// the price, so a later change of unit can use it.
func compute(x *item, d autoDetail, on *time.Time, cur string) snapshot {
	perUnit := d.perUnit()
	if perUnit == nil || on == nil {
		return noEstimate(ReasonNoPrice)
	}
	pack, _ := new(big.Rat).SetString(d.Pack)
	d.Units, d.TotalDecimal = "", ""
	units, ok := unitsOf(x.Quantity, x.Unit, d.Unit, pack)
	if !ok {
		reason := ReasonUnitMismatch
		return snapshot{On: on, Detail: &d, Reason: &reason}
	}
	exact := new(big.Rat).Mul(perUnit, units)
	total := pricecalc.Round(exact)
	if total < 0 || total > maxAmountMinor {
		return noEstimate(ReasonNoPrice) // beyond what a list can hold: no estimate rather than a wrong one
	}
	d.Units, d.TotalDecimal = pricecalc.FormatQuantity9(units), majorDecimal(exact, cur)
	return snapshot{Auto: &total, On: on, Detail: &d}
}

// snapshotOf turns the Price Book's answer into the item's stored estimate.
func snapshotOf(x *item, p Price, cur string) snapshot {
	if !p.Found || p.PerUnit == nil || p.PerUnit.Sign() <= 0 {
		if p.Reason == ReasonOtherCurrency {
			return noEstimate(ReasonOtherCurrency)
		}
		return noEstimate(ReasonNoPrice)
	}
	d := autoDetail{PointID: p.PointID, PerUnitNum: p.PerUnit.Num().String(), PerUnitDen: p.PerUnit.Denom().String(),
		PerUnitMinor: pricecalc.Round(p.PerUnit), PerUnitDecimal: majorDecimal(p.PerUnit, cur), Unit: p.Unit}
	if p.Pack != nil {
		d.Pack = pricecalc.FormatQuantity9(p.Pack)
	}
	on := p.Date
	return compute(x, d, &on, cur)
}

func (x *item) stored() snapshot {
	return snapshot{Auto: x.Auto, On: x.AutoOn, Detail: x.AutoDetail, Reason: x.AutoReason}
}

func (x *item) sameSnapshot(n snapshot) bool {
	eqInt := (x.Auto == nil) == (n.Auto == nil) && (x.Auto == nil || *x.Auto == *n.Auto)
	eqOn := (x.AutoOn == nil) == (n.On == nil) && (x.AutoOn == nil || dateStr(*x.AutoOn) == dateStr(*n.On))
	eqReason := (x.AutoReason == nil) == (n.Reason == nil) && (x.AutoReason == nil || *x.AutoReason == *n.Reason)
	eqDetail := (x.AutoDetail == nil) == (n.Detail == nil) && (x.AutoDetail == nil || *x.AutoDetail == *n.Detail)
	return eqInt && eqOn && eqReason && eqDetail
}

// storeSnapshot writes an item's stored estimate. It is derived data, so
// the item's version does not change.
func storeSnapshot(ctx context.Context, tx pgx.Tx, id uuid.UUID, n snapshot) error {
	var detail []byte
	if n.Detail != nil {
		b, err := json.Marshal(n.Detail)
		if err != nil {
			return err
		}
		detail = b
	}
	_, err := tx.Exec(ctx, `update shopping_list_items set auto_estimate_minor = $2, auto_price_on = $3, auto_detail = $4, auto_reason = $5
		where id = $1`, id, n.Auto, n.On, detail, n.Reason)
	return err
}

// lastPrices asks the Price Book for the last prices of my linked items'
// products.
func (s *Service) lastPrices(ctx context.Context, tx pgx.Tx, me uuid.UUID, cur string, items []*item) (map[uuid.UUID]Price, error) {
	seen := map[uuid.UUID]bool{}
	var ids []uuid.UUID
	for _, x := range items {
		if x.ProductID != nil && !seen[*x.ProductID] {
			seen[*x.ProductID] = true
			ids = append(ids, *x.ProductID)
		}
	}
	if len(ids) == 0 || s.Prices == nil {
		return map[uuid.UUID]Price{}, nil
	}
	return s.Prices.LastPrices(ctx, tx, me, cur, ids)
}

// refreshEstimates brings the stored estimates of active lists up to date
// for the person reading them. A link whose owner can no longer open the
// list is dropped (its last price stays as a plain estimate, so the totals
// do not jump). The reader's own linked items are re-read from their Price
// Book: a newer price, or a price in another currency, shows at once.
// Other people's links keep the price stored when their owner last read or
// changed the list: nobody reads anyone else's Price Book.
func (s *Service) refreshEstimates(ctx context.Context, tx pgx.Tx, me uuid.UUID, listIDs []uuid.UUID) error {
	if len(listIDs) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `update shopping_list_items i set product_id = null, product_owner_user_id = null,
		estimate_minor = coalesce(i.estimate_minor, i.auto_estimate_minor), auto_estimate_minor = null, auto_price_on = null,
		auto_detail = null, auto_reason = null
		where i.list_id = any($1) and i.product_owner_user_id is not null and i.product_owner_user_id <> $2
		  and not montra.shopping_list_access(i.list_id, i.product_owner_user_id)`, listIDs, me); err != nil {
		return err
	}
	if s.Prices == nil {
		return nil
	}
	rows, err := tx.Query(ctx, `select `+itemCols+`, l.currency from shopping_list_items i join shopping_lists l on l.id = i.list_id
		where i.list_id = any($1) and i.product_owner_user_id = $2 and l.status in ('open','shopping') order by i.created_at, i.id`, listIDs, me)
	if err != nil {
		return err
	}
	by := map[string][]*item{}
	var order []string
	for rows.Next() {
		var cur string
		x, err := scanItemWith(rows, &cur)
		if err != nil {
			rows.Close()
			return err
		}
		if _, ok := by[cur]; !ok {
			order = append(order, cur)
		}
		by[cur] = append(by[cur], x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, cur := range order {
		items := by[cur]
		prices, err := s.lastPrices(ctx, tx, me, cur, items)
		if err != nil {
			return err
		}
		for _, x := range items {
			if n := snapshotOf(x, prices[*x.ProductID], cur); !x.sameSnapshot(n) {
				if err := storeSnapshot(ctx, tx, x.ID, n); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// myProducts names the reader's own linked products (other people's stay
// unnamed: only the estimate is shared).
func (s *Service) myProducts(ctx context.Context, tx pgx.Tx, me uuid.UUID, cur string, items []*item) (map[uuid.UUID]ProductRef, error) {
	out := map[uuid.UUID]ProductRef{}
	var mine []*item
	for _, x := range items {
		if x.ProductID != nil && x.ProductOwner != nil && *x.ProductOwner == me {
			mine = append(mine, x)
		}
	}
	prices, err := s.lastPrices(ctx, tx, me, cur, mine)
	if err != nil {
		return nil, err
	}
	for id, p := range prices {
		if p.Found {
			out[id] = ProductRef{ID: id, Name: p.Name, Unit: p.Unit}
		}
	}
	return out, nil
}
