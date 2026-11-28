// Package pricecalc holds the pure rules of My Price Book
// (docs/PENDING_FEATURE.md §6): units and the conversions allowed within a
// dimension, exact per-unit prices, the usual-price hint (median of the
// last 5 bought points), the shrinkflation flag, the personal inflation
// basket and full-to-full fuel mileage.
//
// Every number is exact: amounts are integer minor units, quantities and
// pack sizes are decimals with at most 3 places, and every derived value
// (per-unit prices, medians, weights, changes, mileage) is a big.Rat.
// Rounding happens only for display, half away from zero, and callers show
// both the exact fraction and the rounded value. Currencies are never mixed:
// every function here works on points of one currency. Nothing reads the
// clock: callers pass the dates.
package pricecalc

import (
	"errors"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Units a tracked product can be measured in.
const (
	UnitKg     = "kg"
	UnitG      = "g"
	UnitL      = "L"
	UnitML     = "ml"
	UnitPiece  = "piece"
	UnitPack   = "pack"
	UnitKm     = "km"
	UnitHour   = "hour"
	UnitVisit  = "visit"
	UnitMonth  = "month"
	DimMass    = "mass"
	DimVolume  = "volume"
	DimCount   = "count"
	DimPack    = "pack"
	DimLength  = "distance"
	DimTime    = "time"
	DimVisit   = "visit"
	DimPeriod  = "month"
	KindBought = "bought"
	KindSeen   = "seen"
)

// Units lists every unit in display order.
var Units = []string{UnitKg, UnitG, UnitL, UnitML, UnitPiece, UnitPack, UnitKm, UnitHour, UnitVisit, UnitMonth}

// unitInfo is a unit's dimension and its size in the dimension's base unit.
var unitInfo = map[string]struct {
	dim  string
	base int64
}{
	UnitKg: {DimMass, 1000}, UnitG: {DimMass, 1},
	UnitL: {DimVolume, 1000}, UnitML: {DimVolume, 1},
	UnitPiece: {DimCount, 1}, UnitPack: {DimPack, 1},
	UnitKm: {DimLength, 1}, UnitHour: {DimTime, 1}, UnitVisit: {DimVisit, 1}, UnitMonth: {DimPeriod, 1},
}

// Errors.
var (
	ErrUnit        = errors.New("unknown unit")
	ErrDimension   = errors.New("units are in different dimensions")
	ErrQuantity    = errors.New("invalid quantity")
	ErrUnitLocked  = errors.New("unit cannot change once the product has price points")
	ErrNoPoints    = errors.New("no points")
	ErrNotPositive = errors.New("must be positive")
	ErrOdometer    = errors.New("odometer readings must increase with the date")
)

// ValidUnit reports whether u is a supported unit.
func ValidUnit(u string) bool { _, ok := unitInfo[u]; return ok }

// Dimension returns the unit's dimension ("" when unknown).
func Dimension(u string) string { return unitInfo[u].dim }

// Factor returns how many `to` units one `from` unit is (500 g → kg is
// 1/1000 per g). Units convert only within the same dimension (g↔kg,
// ml↔L); anything else is ErrDimension.
func Factor(from, to string) (*big.Rat, error) {
	f, ok1 := unitInfo[from]
	t, ok2 := unitInfo[to]
	if !ok1 || !ok2 {
		return nil, ErrUnit
	}
	if f.dim != t.dim {
		return nil, ErrDimension
	}
	return big.NewRat(f.base, t.base), nil
}

// CanChangeUnit enforces the unit lock: a product's unit can change only
// while it has no price points (and never across dimensions is irrelevant
// then: with no points there is nothing to convert).
func CanChangeUnit(from, to string, points int) error {
	if !ValidUnit(to) {
		return ErrUnit
	}
	if from != to && points > 0 {
		return ErrUnitLocked
	}
	return nil
}

// MaxQuantity bounds quantities and pack sizes (1,000,000,000 units).
var MaxQuantity = big.NewRat(1_000_000_000, 1)

// ParseQuantity parses a positive decimal with at most 3 decimal places
// ("0.5", "500", "1.250").
func ParseQuantity(s string) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 16 {
		return nil, ErrQuantity
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" || !digits(whole) || (hasDot && (frac == "" || !digits(frac) || len(frac) > 3)) {
		return nil, ErrQuantity
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() <= 0 || r.Cmp(MaxQuantity) > 0 {
		return nil, ErrQuantity
	}
	return r, nil
}

func digits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// FormatQuantity renders a quantity with up to 3 decimals, trimming zeros.
func FormatQuantity(r *big.Rat) string {
	s := r.FloatString(3)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// FormatQuantity9 renders an exact quantity with up to 9 decimals,
// trimming zeros (products of quantities, pack sizes and unit factors have
// at most 9 decimal places, so the result is exact).
func FormatQuantity9(r *big.Rat) string {
	s := r.FloatString(9)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// Round rounds a rational half away from zero (Montra's rounding policy).
func Round(r *big.Rat) int64 {
	num := new(big.Int).Set(r.Num())
	den := r.Denom()
	neg := num.Sign() < 0
	if neg {
		num.Neg(num)
	}
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	if !q.IsInt64() {
		return 0
	}
	return q.Int64()
}

// BasisPoints is round(r × 10,000): 0.1111… → 1111 (11.11 %).
func BasisPoints(r *big.Rat) int64 {
	return Round(new(big.Rat).Mul(r, big.NewRat(10000, 1)))
}

// TotalUnits returns the number of product units a point bought:
// quantity × pack size × factor(pack unit → product unit).
func TotalUnits(quantity, packSize *big.Rat, packUnit, productUnit string) (*big.Rat, error) {
	f, err := Factor(packUnit, productUnit)
	if err != nil {
		return nil, err
	}
	out := new(big.Rat).Mul(quantity, packSize)
	return out.Mul(out, f), nil
}

// PerUnit is the exact price per product unit in minor units:
// paid ÷ (quantity × pack size × factor). A discount is already in paid
// (the per-unit price uses what was actually paid).
func PerUnit(paidMinor int64, quantity, packSize *big.Rat, packUnit, productUnit string) (*big.Rat, error) {
	units, err := TotalUnits(quantity, packSize, packUnit, productUnit)
	if err != nil {
		return nil, err
	}
	if units.Sign() <= 0 || paidMinor <= 0 {
		return nil, ErrNotPositive
	}
	return new(big.Rat).Quo(new(big.Rat).SetInt64(paidMinor), units), nil
}

// Point is one price point in a product's unit, in one currency.
type Point struct {
	ID       uuid.UUID
	Date     time.Time // calendar date
	Seq      int64     // tie-break for points on the same date (creation order)
	Kind     string    // bought or seen
	Store    string    // store key ("" = no store)
	Paid     int64     // total paid, minor units
	Quantity *big.Rat  // packs bought
	Pack     *big.Rat  // pack size in the product's unit
	PerUnit  *big.Rat  // exact minor units per product unit
}

// PerPack is paid ÷ quantity (the price of one pack).
func (p Point) PerPack() *big.Rat {
	return new(big.Rat).Quo(new(big.Rat).SetInt64(p.Paid), p.Quantity)
}

// Before orders points by date, then creation.
func (p Point) Before(q Point) bool {
	if !p.Date.Equal(q.Date) {
		return p.Date.Before(q.Date)
	}
	return p.Seq < q.Seq
}

// Sort orders points by date, then creation.
func Sort(ps []Point) {
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Before(ps[j]) })
}

// Median of exact values (the mean of the two middle values for an even
// count). It does not change its argument.
func Median(vs []*big.Rat) *big.Rat {
	if len(vs) == 0 {
		return nil
	}
	s := append([]*big.Rat(nil), vs...)
	sort.Slice(s, func(i, j int) bool { return s[i].Cmp(s[j]) < 0 })
	n := len(s)
	if n%2 == 1 {
		return new(big.Rat).Set(s[n/2])
	}
	m := new(big.Rat).Add(s[n/2-1], s[n/2])
	return m.Quo(m, big.NewRat(2, 1))
}

// Usual-price hint rules.
const (
	HintWindow      = 5  // the last 5 earlier bought points
	HintMinHistory  = 3  // at least 3 earlier bought points
	HintDefaultPct  = 15 // default threshold (percent above the median)
	HintMinPct      = 5
	HintMaxPct      = 50
	ShrinkTolerance = 2 // price per pack within ±2 %
)

// Hint is the usual-price comparison for one point.
type Hint struct {
	Usual     *big.Rat    // median per-unit price of the basis points
	Change    *big.Rat    // per-unit ÷ usual − 1
	Triggered bool        // change ≥ threshold
	Basis     []uuid.UUID // the earlier points used, oldest first
	Threshold int
}

// UsualHint compares p with the median per-unit price of the last 5 bought
// points before it (all stores, same currency: history is the product's
// other points in p's currency). It returns nil when there are fewer than
// 3 earlier bought points. Triggered means p is at least threshold percent
// above the median (exact: perUnit × 100 ≥ median × (100 + threshold)).
func UsualHint(p Point, history []Point, threshold int) *Hint {
	var earlier []Point
	for _, h := range history {
		if h.ID != p.ID && h.Kind == KindBought && h.Before(p) {
			earlier = append(earlier, h)
		}
	}
	if len(earlier) < HintMinHistory {
		return nil
	}
	Sort(earlier)
	if len(earlier) > HintWindow {
		earlier = earlier[len(earlier)-HintWindow:]
	}
	vals := make([]*big.Rat, len(earlier))
	ids := make([]uuid.UUID, len(earlier))
	for i, e := range earlier {
		vals[i], ids[i] = e.PerUnit, e.ID
	}
	med := Median(vals)
	ch := new(big.Rat).Quo(p.PerUnit, med)
	ch.Sub(ch, big.NewRat(1, 1))
	lhs := new(big.Rat).Mul(p.PerUnit, big.NewRat(100, 1))
	rhs := new(big.Rat).Mul(med, big.NewRat(int64(100+threshold), 1))
	return &Hint{Usual: med, Change: ch, Triggered: lhs.Cmp(rhs) >= 0, Basis: ids, Threshold: threshold}
}

// PackChange is a change of pack size between two consecutive points at
// the same store.
type PackChange struct {
	From, To      Point
	PerPackChange *big.Rat // to.PerPack ÷ from.PerPack − 1
	PerUnitChange *big.Rat // to.PerUnit ÷ from.PerUnit − 1
	Shrinkflation bool     // the pack got smaller and the pack price stayed within ±2 %
}

// IsShrinkflation reports whether cur shrank against prev while the price
// per pack stayed within ±2 % (exact: |cur − prev| × 100 ≤ 2 × prev).
func IsShrinkflation(prev, cur Point) bool {
	if cur.Pack.Cmp(prev.Pack) >= 0 {
		return false
	}
	pp, cp := prev.PerPack(), cur.PerPack()
	diff := new(big.Rat).Sub(cp, pp)
	diff.Abs(diff)
	diff.Mul(diff, big.NewRat(100, 1))
	return diff.Cmp(new(big.Rat).Mul(pp, big.NewRat(ShrinkTolerance, 1))) <= 0
}

// PackChanges lists every pack-size change between consecutive points at
// the same store (points without a store are skipped; one currency). The
// shrinkflation flag needs one earlier point at the same store.
func PackChanges(points []Point) []PackChange {
	ps := append([]Point(nil), points...)
	Sort(ps)
	last := map[string]Point{}
	var out []PackChange
	for _, p := range ps {
		if p.Store == "" {
			continue
		}
		if prev, ok := last[p.Store]; ok && prev.Pack.Cmp(p.Pack) != 0 {
			ppc := new(big.Rat).Quo(p.PerPack(), prev.PerPack())
			ppc.Sub(ppc, big.NewRat(1, 1))
			puc := new(big.Rat).Quo(p.PerUnit, prev.PerUnit)
			puc.Sub(puc, big.NewRat(1, 1))
			out = append(out, PackChange{From: prev, To: p, PerPackChange: ppc, PerUnitChange: puc, Shrinkflation: IsShrinkflation(prev, p)})
		}
		last[p.Store] = p
	}
	return out
}

// Average is the mean of the points' per-unit prices.
func Average(ps []Point) *big.Rat {
	if len(ps) == 0 {
		return nil
	}
	sum := new(big.Rat)
	for _, p := range ps {
		sum.Add(sum, p.PerUnit)
	}
	return sum.Quo(sum, big.NewRat(int64(len(ps)), 1))
}

// Periods splits a product's bought points into the last 12 months
// (after today − 12 months, up to today) and the 12 months before that.
// Seen points never count.
func Periods(ps []Point, today time.Time) (recent, earlier []Point) {
	recentStart := today.AddDate(-1, 0, 0)  // exclusive
	earlierStart := today.AddDate(-2, 0, 0) // exclusive
	for _, p := range ps {
		if p.Kind != KindBought || p.Date.After(today) {
			continue
		}
		switch {
		case p.Date.After(recentStart):
			recent = append(recent, p)
		case p.Date.After(earlierStart):
			earlier = append(earlier, p)
		}
	}
	return recent, earlier
}

// Change is avg(recent) ÷ avg(earlier) − 1, nil without points in both.
func Change(recent, earlier []Point) (oldAvg, newAvg, change *big.Rat) {
	if len(recent) == 0 || len(earlier) == 0 {
		return nil, nil, nil
	}
	oldAvg, newAvg = Average(earlier), Average(recent)
	change = new(big.Rat).Quo(newAvg, oldAvg)
	change.Sub(change, big.NewRat(1, 1))
	return oldAvg, newAvg, change
}

// BasketInput is one product's points in one currency.
type BasketInput struct {
	ProductID uuid.UUID
	Points    []Point
}

// BasketRow is one product in My inflation.
type BasketRow struct {
	ProductID     uuid.UUID
	EarlierSpend  int64    // what was paid in the earlier 12 months (the weight's numerator)
	RecentSpend   int64    // what was paid in the last 12 months (coverage)
	Weight        *big.Rat // EarlierSpend ÷ total earlier spend of the basket
	OldAvg        *big.Rat // average per-unit price, earlier 12 months
	NewAvg        *big.Rat // average per-unit price, last 12 months
	Change        *big.Rat // NewAvg ÷ OldAvg − 1
	Contribution  *big.Rat // Weight × Change
	EarlierPoints int
	RecentPoints  int
}

// Basket is My inflation for one currency.
type Basket struct {
	Rows         []BasketRow // basket products, by weight (largest first)
	EarlierTotal int64       // basket spend in the earlier 12 months (weights' denominator)
	RecentTotal  int64       // basket spend in the last 12 months (coverage numerator)
	Rate         *big.Rat    // Σ weight × change (nil for an empty basket)
}

// Inflation computes My inflation for one currency: the basket is every
// product with at least one bought point in both the last 12 months and
// the 12 months before; each product is weighted by its share of what was
// spent on the basket in the earlier period; the change per product is
// avg per-unit now ÷ avg before − 1; the rate is the weighted average of
// the changes. Seen points never count.
func Inflation(products []BasketInput, today time.Time) Basket {
	var b Basket
	for _, in := range products {
		recent, earlier := Periods(in.Points, today)
		oldAvg, newAvg, ch := Change(recent, earlier)
		if ch == nil {
			continue
		}
		row := BasketRow{ProductID: in.ProductID, OldAvg: oldAvg, NewAvg: newAvg, Change: ch, EarlierPoints: len(earlier), RecentPoints: len(recent)}
		for _, p := range earlier {
			row.EarlierSpend += p.Paid
		}
		for _, p := range recent {
			row.RecentSpend += p.Paid
		}
		b.EarlierTotal += row.EarlierSpend
		b.RecentTotal += row.RecentSpend
		b.Rows = append(b.Rows, row)
	}
	if len(b.Rows) == 0 || b.EarlierTotal <= 0 {
		b.Rows = nil
		return b
	}
	b.Rate = new(big.Rat)
	for i := range b.Rows {
		r := &b.Rows[i]
		r.Weight = big.NewRat(r.EarlierSpend, b.EarlierTotal)
		r.Contribution = new(big.Rat).Mul(r.Weight, r.Change)
		b.Rate.Add(b.Rate, r.Contribution)
	}
	sort.SliceStable(b.Rows, func(i, j int) bool { return b.Rows[i].EarlierSpend > b.Rows[j].EarlierSpend })
	return b
}

// LowCoverageBP is the coverage below which My inflation carries a note
// (10 % of spending).
const LowCoverageBP = 1000

// Coverage is basket spend ÷ all spending in the same period (nil when
// there was no spending), capped at 1.
func Coverage(basketSpend, totalSpend int64) *big.Rat {
	if totalSpend <= 0 {
		return nil
	}
	if basketSpend >= totalSpend {
		return big.NewRat(1, 1)
	}
	return big.NewRat(basketSpend, totalSpend)
}

// Fill is one fuel fill-up of a vehicle.
type Fill struct {
	ID       uuid.UUID
	Date     time.Time
	Seq      int64
	Odometer int64    // km
	Litres   *big.Rat // litres filled
	Paid     int64    // minor units
	Currency string
	Full     bool // the tank was filled to full
}

// Segment is a full-to-full mileage calculation: from one full fill to the
// next, with every fill after the first (partial fills carried forward)
// counted in the litres and the cost.
type Segment struct {
	From, To   Fill
	Fills      []uuid.UUID // fills counted (after From, up to and including To)
	DistanceKm int64
	Litres     *big.Rat
	KmPerLitre *big.Rat
	Cost       int64    // minor units; only when every fill is in one currency
	Currency   string   // "" when the fills mix currencies (no cost per km)
	CostPerKm  *big.Rat // minor units per km
}

// SortFills orders fills by odometer, then date and creation.
func SortFills(fs []Fill) {
	sort.SliceStable(fs, func(i, j int) bool {
		if fs[i].Odometer != fs[j].Odometer {
			return fs[i].Odometer < fs[j].Odometer
		}
		if !fs[i].Date.Equal(fs[j].Date) {
			return fs[i].Date.Before(fs[j].Date)
		}
		return fs[i].Seq < fs[j].Seq
	})
}

// CheckOdometer refuses a fill whose reading does not fit between the
// fills before and after it by date: readings must strictly increase with
// the date (same-day fills by reading).
func CheckOdometer(existing []Fill, f Fill) error {
	for _, e := range existing {
		if e.ID == f.ID {
			continue
		}
		switch {
		case e.Odometer == f.Odometer:
			return ErrOdometer
		case e.Date.Before(f.Date) && e.Odometer > f.Odometer:
			return ErrOdometer
		case e.Date.After(f.Date) && e.Odometer < f.Odometer:
			return ErrOdometer
		}
	}
	return nil
}

// Mileage computes full-to-full segments. Fills before the first full fill
// cannot be measured (the tank level is unknown); partial fills after the
// last full fill wait for the next full one.
func Mileage(fills []Fill) (segs []Segment, pending []uuid.UUID) {
	fs := append([]Fill(nil), fills...)
	SortFills(fs)
	start := -1
	for i, f := range fs {
		if !f.Full {
			continue
		}
		if start >= 0 {
			seg := Segment{From: fs[start], To: f, DistanceKm: f.Odometer - fs[start].Odometer, Litres: new(big.Rat), Currency: f.Currency}
			for _, x := range fs[start+1 : i+1] {
				seg.Fills = append(seg.Fills, x.ID)
				seg.Litres.Add(seg.Litres, x.Litres)
				seg.Cost += x.Paid
				if x.Currency != seg.Currency {
					seg.Currency = ""
				}
			}
			if seg.DistanceKm > 0 && seg.Litres.Sign() > 0 {
				seg.KmPerLitre = new(big.Rat).Quo(big.NewRat(seg.DistanceKm, 1), seg.Litres)
				if seg.Currency != "" {
					seg.CostPerKm = big.NewRat(seg.Cost, seg.DistanceKm)
				} else {
					seg.Cost = 0
				}
				segs = append(segs, seg)
			}
		}
		start = i
	}
	from := start + 1
	if start < 0 {
		from = len(fs) // nothing measured; fills before a first full fill are not pending
	}
	for _, f := range fs[from:] {
		pending = append(pending, f.ID)
	}
	return segs, pending
}

// MileageTotals adds up segments: total distance ÷ total litres, and per
// currency cost ÷ distance over the segments in that currency.
type MileageTotals struct {
	DistanceKm int64
	Litres     *big.Rat
	KmPerLitre *big.Rat
	CostPerKm  map[string]*big.Rat
	Cost       map[string]int64
	Distance   map[string]int64 // distance of the segments costed in each currency
}

// Totals sums the segments.
func Totals(segs []Segment) MileageTotals {
	t := MileageTotals{Litres: new(big.Rat), CostPerKm: map[string]*big.Rat{}, Cost: map[string]int64{}, Distance: map[string]int64{}}
	for _, s := range segs {
		t.DistanceKm += s.DistanceKm
		t.Litres.Add(t.Litres, s.Litres)
		if s.Currency != "" {
			t.Cost[s.Currency] += s.Cost
			t.Distance[s.Currency] += s.DistanceKm
		}
	}
	if t.DistanceKm > 0 && t.Litres.Sign() > 0 {
		t.KmPerLitre = new(big.Rat).Quo(big.NewRat(t.DistanceKm, 1), t.Litres)
	}
	for c, cost := range t.Cost {
		if d := t.Distance[c]; d > 0 {
			t.CostPerKm[c] = big.NewRat(cost, d)
		}
	}
	return t
}

// FillPaid is litres × price per litre, rounded half away from zero (the
// exact value is returned too, to show the rounding).
func FillPaid(litres *big.Rat, perLitreMinor int64) (int64, *big.Rat) {
	exact := new(big.Rat).Mul(litres, big.NewRat(perLitreMinor, 1))
	return Round(exact), exact
}
