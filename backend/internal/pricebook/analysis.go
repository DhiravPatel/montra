package pricebook

import (
	"context"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/pricecalc"
)

// pointRow is a stored price point.
type pointRow struct {
	id, productID     uuid.UUID
	kind              string
	on                time.Time
	merchantID        *uuid.UUID // the merchant (merged merchants followed)
	storeName         *string    // the merchant's name, else the name entered
	cur               string
	paid              int64
	qty, pack         *big.Rat
	packUnit          string
	mrp               *int64
	source            string
	txID, receiptID   *uuid.UUID
	lineID            *uuid.UUID
	note              *string
	version           int32
	createdAt         time.Time
	updatedAt         time.Time
	odometer          *int64
	fullTank          *bool
	perLitre          *int64
	vehicle           *uuid.UUID
	perUnit           *big.Rat // exact, in the product's unit
	packInProductUnit *big.Rat
}

const pointCols = `p.id, p.product_id, p.kind, p.observed_on, coalesce(m.merged_into_id, p.merchant_id), coalesce(mm.name, m.name, p.store_name),
	p.currency, p.paid_minor, p.quantity::text, p.pack_size::text, p.pack_unit, p.mrp_minor, p.source, p.transaction_id, p.receipt_id,
	p.receipt_line_item_id, p.note, p.version, p.created_at, p.updated_at, f.odometer_km, f.full_tank, f.price_per_litre_minor, f.vehicle_item_id`

const pointFrom = ` from price_book_points p left join merchants m on m.id = p.merchant_id left join merchants mm on mm.id = m.merged_into_id
	left join price_book_fuel_fills f on f.point_id = p.id`

func scanPoint(r pgx.Row) (*pointRow, error) {
	var x pointRow
	var q, pk string
	if err := r.Scan(&x.id, &x.productID, &x.kind, &x.on, &x.merchantID, &x.storeName, &x.cur, &x.paid, &q, &pk, &x.packUnit, &x.mrp,
		&x.source, &x.txID, &x.receiptID, &x.lineID, &x.note, &x.version, &x.createdAt, &x.updatedAt, &x.odometer, &x.fullTank, &x.perLitre,
		&x.vehicle); err != nil {
		return nil, err
	}
	x.on = day(x.on)
	x.qty, _ = new(big.Rat).SetString(q)
	x.pack, _ = new(big.Rat).SetString(pk)
	return &x, nil
}

// loadPoints reads points (where is appended to the query; its parameters
// follow) ordered by date and creation.
func loadPoints(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]*pointRow, error) {
	rows, err := tx.Query(ctx, `select `+pointCols+pointFrom+` where `+where+` order by p.observed_on, p.created_at, p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*pointRow
	for rows.Next() {
		x, err := scanPoint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// compute fills the exact per-unit price in the product's unit.
func (x *pointRow) compute(unit string) {
	f, err := pricecalc.Factor(x.packUnit, unit)
	if err != nil { // cannot happen: the pack unit is checked on write
		f = big.NewRat(1, 1)
	}
	x.packInProductUnit = new(big.Rat).Mul(x.pack, f)
	units := new(big.Rat).Mul(x.qty, x.packInProductUnit)
	if units.Sign() > 0 {
		x.perUnit = new(big.Rat).Quo(new(big.Rat).SetInt64(x.paid), units)
	} else {
		x.perUnit = new(big.Rat)
	}
}

func (x *pointRow) storeKey() string {
	if x.merchantID != nil {
		return x.merchantID.String()
	}
	if x.storeName != nil {
		return "name:" + strings.ToLower(*x.storeName)
	}
	return ""
}

func (x *pointRow) domain() pricecalc.Point {
	return pricecalc.Point{ID: x.id, Date: x.on, Seq: x.createdAt.UnixNano(), Kind: x.kind, Store: x.storeKey(), Paid: x.paid, Quantity: x.qty,
		Pack: x.packInProductUnit, PerUnit: x.perUnit}
}

// ---------------------------------------------------------------- DTOs

// PriceStore is where a price was seen or paid.
type PriceStore struct {
	MerchantID *uuid.UUID `json:"merchant_id,omitempty" doc:"Your merchant; prices at the same merchant are one store"`
	Name       string     `json:"name"`
}

// PriceHintBasis is one earlier point the usual-price hint used.
type PriceHintBasis struct {
	PointID    uuid.UUID      `json:"point_id"`
	ObservedOn string         `json:"observed_on"`
	PerUnit    apitypes.Money `json:"per_unit"`
	Store      *string        `json:"store,omitempty"`
}

// UsualPrice compares a point with what you usually pay.
type UsualPrice struct {
	Usual        PriceExactAmount `json:"usual" doc:"Median per-unit price of the basis points"`
	Change       PriceRatio       `json:"change" doc:"This point's per-unit price ÷ usual − 1"`
	Triggered    bool             `json:"triggered" doc:"change is at least threshold_pct: show \"You usually pay …\""`
	ThresholdPct int              `json:"threshold_pct"`
	Basis        []PriceHintBasis `json:"basis" doc:"The earlier bought points used (the last 5 before this one, all stores, same currency; at least 3), oldest first"`
}

// PricePackSize is a pack size in a unit.
type PricePackSize struct {
	Size string `json:"size" doc:"Up to 3 decimals"`
	Unit string `json:"unit" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month"`
}

// PricePackChange is a pack-size change between consecutive points at one store.
type PricePackChange struct {
	Currency      string           `json:"currency"`
	Store         PriceStore       `json:"store"`
	FromPointID   uuid.UUID        `json:"from_point_id"`
	ToPointID     uuid.UUID        `json:"to_point_id"`
	FromOn        string           `json:"from_on"`
	ToOn          string           `json:"to_on"`
	FromPack      PricePackSize    `json:"from_pack" doc:"In the product's unit"`
	ToPack        PricePackSize    `json:"to_pack"`
	FromPerPack   PriceExactAmount `json:"from_per_pack" doc:"Price of one pack: paid ÷ quantity"`
	ToPerPack     PriceExactAmount `json:"to_per_pack"`
	PerPackChange PriceRatio       `json:"per_pack_change"`
	PerUnitChange PriceRatio       `json:"per_unit_change" doc:"The per-unit increase (or decrease) the pack change made"`
	Shrinkflation bool             `json:"shrinkflation" doc:"The pack got smaller while the pack price stayed within ±2 % of the last point at this store"`
}

// FuelDetails are a fuel fill-up's extras.
type FuelDetails struct {
	OdometerKm    int64           `json:"odometer_km"`
	FullTank      bool            `json:"full_tank"`
	PricePerLitre *apitypes.Money `json:"price_per_litre,omitempty" doc:"Set when you entered the price per litre (the total is litres × price, rounded)"`
	VehicleItemID *uuid.UUID      `json:"vehicle_item_id,omitempty"`
}

// PricePoint is one price point with everything its per-unit price is
// computed from.
type PricePoint struct {
	ID                uuid.UUID        `json:"id"`
	ProductID         uuid.UUID        `json:"product_id"`
	Kind              string           `json:"kind" enum:"bought,seen" doc:"seen: a price check without buying (shown hollow; never in My inflation or its weights)"`
	ObservedOn        string           `json:"observed_on"`
	Store             *PriceStore      `json:"store,omitempty"`
	Paid              apitypes.Money   `json:"paid" doc:"What was actually paid (after any discount); for a price check, the price seen"`
	Quantity          string           `json:"quantity" doc:"Packs bought"`
	Pack              PricePackSize    `json:"pack" doc:"Pack size as entered"`
	UnitFactor        string           `json:"unit_factor" doc:"Product units per pack unit, e.g. \"1/1000\" for g → kg"`
	TotalUnits        string           `json:"total_units" doc:"quantity × pack size × unit_factor, in the product's unit (exact)"`
	PerUnit           PriceExactAmount `json:"per_unit" doc:"paid ÷ total_units, per product unit"`
	PerPack           PriceExactAmount `json:"per_pack" doc:"paid ÷ quantity"`
	MRP               *apitypes.Money  `json:"mrp,omitempty" doc:"Label price per pack"`
	Discount          *apitypes.Money  `json:"discount,omitempty" doc:"MRP × quantity (rounded) − paid; negative when you paid above MRP"`
	Source            string           `json:"source" enum:"manual,transaction,receipt,fuel,shopping_list" doc:"shopping_list: the price paid entered when a shopping list was finished"`
	TransactionID     *uuid.UUID       `json:"transaction_id,omitempty"`
	ReceiptID         *uuid.UUID       `json:"receipt_id,omitempty"`
	ReceiptLineItemID *uuid.UUID       `json:"receipt_line_item_id,omitempty"`
	Note              *string          `json:"note,omitempty"`
	Fuel              *FuelDetails     `json:"fuel,omitempty"`
	Usual             *UsualPrice      `json:"usual,omitempty" doc:"Absent until 3 earlier bought points exist in this currency"`
	PackChange        *PricePackChange `json:"pack_change,omitempty" doc:"Set when the pack size differs from the last point at the same store"`
	Version           int32            `json:"version"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
}

// PriceSeriesPoint is one dot on the per-store chart.
type PriceSeriesPoint struct {
	PointID    uuid.UUID      `json:"point_id"`
	ObservedOn string         `json:"observed_on"`
	PerUnit    apitypes.Money `json:"per_unit"`
	Kind       string         `json:"kind" enum:"bought,seen" doc:"seen points are drawn hollow"`
}

// PriceStoreSeries is one line of the per-unit price chart.
type PriceStoreSeries struct {
	Currency string             `json:"currency"`
	Store    *PriceStore        `json:"store,omitempty" doc:"Absent for points without a store"`
	Points   []PriceSeriesPoint `json:"points"`
}

// CheapestStore is the store where you paid least in the last 90 days.
type CheapestStore struct {
	Currency   string           `json:"currency"`
	Store      PriceStore       `json:"store"`
	PointID    uuid.UUID        `json:"point_id"`
	ObservedOn string           `json:"observed_on"`
	PerUnit    PriceExactAmount `json:"per_unit"`
	Considered int              `json:"considered" doc:"Bought points with a store in the last 90 days that were compared"`
	Stores     int              `json:"stores" doc:"Stores compared"`
}

// PriceChange is the 12-month change of a product's average per-unit price.
type PriceChange struct {
	Currency      string           `json:"currency"`
	OldAverage    PriceExactAmount `json:"old_average" doc:"Average per-unit price of bought points in the 12 months before the last 12"`
	NewAverage    PriceExactAmount `json:"new_average" doc:"Average per-unit price of bought points in the last 12 months"`
	Change        PriceRatio       `json:"change" doc:"new_average ÷ old_average − 1"`
	EarlierPoints int              `json:"earlier_points"`
	RecentPoints  int              `json:"recent_points"`
}

// Payload bounds of the product page: the newest points (the rest page
// through GET /price-book/products/{id}/points) and the newest points of
// each chart line. Every figure is still computed over all points.
const (
	DetailPoints        = 200
	SeriesPointsPerLine = 500
)

// analysis is everything computed from a product's points.
type analysis struct {
	points      []PricePoint // newest first
	latest      *PricePoint
	changes     []PriceChange
	cheapest    []CheapestStore
	packChanges []PricePackChange
	series      []PriceStoreSeries
	flags       []string
	currencies  []string
}

func storeOf(x *pointRow) *PriceStore {
	if x.storeName == nil {
		return nil
	}
	return &PriceStore{MerchantID: x.merchantID, Name: *x.storeName}
}

func ratString(r *big.Rat) string {
	if r.IsInt() {
		return r.Num().String()
	}
	return r.Num().String() + "/" + r.Denom().String()
}

func decString(r *big.Rat) string {
	return pricecalc.FormatQuantity9(r)
}

// pointDTO builds the API view of a point (without hint or pack change).
func pointDTO(x *pointRow, unit string) PricePoint {
	f, _ := pricecalc.Factor(x.packUnit, unit)
	if f == nil {
		f = big.NewRat(1, 1)
	}
	units := new(big.Rat).Mul(x.qty, x.packInProductUnit)
	p := PricePoint{ID: x.id, ProductID: x.productID, Kind: x.kind, ObservedOn: dateStr(x.on), Store: storeOf(x), Paid: apitypes.M(x.paid, x.cur),
		Quantity: pricecalc.FormatQuantity(x.qty), Pack: PricePackSize{Size: pricecalc.FormatQuantity(x.pack), Unit: x.packUnit},
		UnitFactor: ratString(f), TotalUnits: decString(units), PerUnit: exactAmount(x.perUnit, x.cur),
		PerPack: exactAmount(new(big.Rat).Quo(new(big.Rat).SetInt64(x.paid), x.qty), x.cur), Source: x.source, TransactionID: x.txID,
		ReceiptID: x.receiptID, ReceiptLineItemID: x.lineID, Note: x.note, Version: x.version, CreatedAt: x.createdAt, UpdatedAt: x.updatedAt}
	if x.mrp != nil {
		p.MRP = apitypes.MP(x.mrp, x.cur)
		full := pricecalc.Round(new(big.Rat).Mul(new(big.Rat).SetInt64(*x.mrp), x.qty))
		d := apitypes.M(full-x.paid, x.cur)
		p.Discount = &d
	}
	if x.odometer != nil && x.fullTank != nil {
		p.Fuel = &FuelDetails{OdometerKm: *x.odometer, FullTank: *x.fullTank, PricePerLitre: apitypes.MP(x.perLitre, x.cur), VehicleItemID: x.vehicle}
	}
	return p
}

func usualDTO(h *pricecalc.Hint, byID map[uuid.UUID]*pointRow, cur string) *UsualPrice {
	if h == nil {
		return nil
	}
	u := &UsualPrice{Usual: exactAmount(h.Usual, cur), Change: ratio(h.Change), Triggered: h.Triggered, ThresholdPct: h.Threshold, Basis: []PriceHintBasis{}}
	for _, id := range h.Basis {
		b := byID[id]
		u.Basis = append(u.Basis, PriceHintBasis{PointID: id, ObservedOn: dateStr(b.on), PerUnit: apitypes.M(pricecalc.Round(b.perUnit), cur), Store: b.storeName})
	}
	return u
}

func packChangeDTO(c pricecalc.PackChange, byID map[uuid.UUID]*pointRow, unit, cur string) PricePackChange {
	from, to := byID[c.From.ID], byID[c.To.ID]
	st := PriceStore{Name: ""}
	if s := storeOf(to); s != nil {
		st = *s
	}
	return PricePackChange{Currency: cur, Store: st, FromPointID: from.id, ToPointID: to.id, FromOn: dateStr(from.on), ToOn: dateStr(to.on),
		FromPack: PricePackSize{Size: decString(from.packInProductUnit), Unit: unit}, ToPack: PricePackSize{Size: decString(to.packInProductUnit), Unit: unit},
		FromPerPack: exactAmount(c.From.PerPack(), cur), ToPerPack: exactAmount(c.To.PerPack(), cur), PerPackChange: ratio(c.PerPackChange),
		PerUnitChange: ratio(c.PerUnitChange), Shrinkflation: c.Shrinkflation}
}

// analyze computes a product's history: per-point hints and pack changes,
// the per-store chart, the 12-month change per currency, the cheapest
// store in the last 90 days, and flags. Currencies are never mixed.
func analyze(points []*pointRow, unit string, threshold int, today time.Time) analysis {
	var a analysis
	byCur := map[string][]*pointRow{}
	var curs []string
	byID := map[uuid.UUID]*pointRow{}
	for _, x := range points {
		x.compute(unit)
		if _, ok := byCur[x.cur]; !ok {
			curs = append(curs, x.cur)
		}
		byCur[x.cur] = append(byCur[x.cur], x)
		byID[x.id] = x
	}
	sort.Strings(curs)
	a.currencies = curs
	dto := map[uuid.UUID]*PricePoint{}
	var all []*PricePoint
	shrinkRecently, aboveUsual := false, false
	for _, cur := range curs {
		ps := byCur[cur]
		dom := make([]pricecalc.Point, len(ps))
		for i, x := range ps {
			dom[i] = x.domain()
		}
		pricecalc.Sort(dom)
		for _, d := range dom {
			x := byID[d.ID]
			p := pointDTO(x, unit)
			p.Usual = usualDTO(pricecalc.UsualHint(d, dom, threshold), byID, cur)
			dto[x.id] = &p
			all = append(all, &p)
		}
		for _, c := range pricecalc.PackChanges(dom) {
			pc := packChangeDTO(c, byID, unit, cur)
			a.packChanges = append(a.packChanges, pc)
			cp := pc
			dto[c.To.ID].PackChange = &cp
			if c.Shrinkflation && c.To.Date.After(today.AddDate(-1, 0, 0)) {
				shrinkRecently = true
			}
		}
		// Per-store chart lines.
		lines := map[string]*PriceStoreSeries{}
		var order []string
		for _, d := range dom {
			x := byID[d.ID]
			k := x.storeKey()
			if lines[k] == nil {
				lines[k] = &PriceStoreSeries{Currency: cur, Store: storeOf(x), Points: []PriceSeriesPoint{}}
				order = append(order, k)
			}
			lines[k].Points = append(lines[k].Points, PriceSeriesPoint{PointID: x.id, ObservedOn: dateStr(x.on), PerUnit: apitypes.M(pricecalc.Round(x.perUnit), cur), Kind: x.kind})
		}
		for _, k := range order {
			l := *lines[k]
			if n := len(l.Points); n > SeriesPointsPerLine {
				l.Points = l.Points[n-SeriesPointsPerLine:]
			}
			a.series = append(a.series, l)
		}
		// 12-month change.
		recent, earlier := pricecalc.Periods(dom, today)
		if oldAvg, newAvg, ch := pricecalc.Change(recent, earlier); ch != nil {
			a.changes = append(a.changes, PriceChange{Currency: cur, OldAverage: exactAmount(oldAvg, cur), NewAverage: exactAmount(newAvg, cur),
				Change: ratio(ch), EarlierPoints: len(earlier), RecentPoints: len(recent)})
		}
		// Cheapest store in the last 90 days (bought points with a store).
		since := today.AddDate(0, 0, -90)
		var best *pointRow
		considered := 0
		stores := map[string]bool{}
		for _, d := range dom {
			x := byID[d.ID]
			if x.kind != pricecalc.KindBought || x.storeName == nil || !x.on.After(since) || x.on.After(today) {
				continue
			}
			considered++
			stores[x.storeKey()] = true
			if best == nil || x.perUnit.Cmp(best.perUnit) < 0 {
				best = x
			}
		}
		if best != nil {
			a.cheapest = append(a.cheapest, CheapestStore{Currency: cur, Store: *storeOf(best), PointID: best.id, ObservedOn: dateStr(best.on),
				PerUnit: exactAmount(best.perUnit, cur), Considered: considered, Stores: len(stores)})
		}
	}
	// Newest first.
	sort.SliceStable(all, func(i, j int) bool {
		xi, xj := byID[all[i].ID], byID[all[j].ID]
		if !xi.on.Equal(xj.on) {
			return xi.on.After(xj.on)
		}
		return xi.createdAt.After(xj.createdAt)
	})
	a.points = make([]PricePoint, 0, len(all))
	for _, p := range all {
		a.points = append(a.points, *p)
	}
	if len(a.points) > 0 {
		l := a.points[0]
		a.latest = &l
		aboveUsual = l.Usual != nil && l.Usual.Triggered
	}
	a.flags = []string{}
	if shrinkRecently {
		a.flags = append(a.flags, "shrinkflation")
	}
	if aboveUsual {
		a.flags = append(a.flags, "price_above_usual")
	}
	if a.changes == nil {
		a.changes = []PriceChange{}
	}
	if a.cheapest == nil {
		a.cheapest = []CheapestStore{}
	}
	if a.packChanges == nil {
		a.packChanges = []PricePackChange{}
	}
	if a.series == nil {
		a.series = []PriceStoreSeries{}
	}
	if a.currencies == nil {
		a.currencies = []string{}
	}
	return a
}
