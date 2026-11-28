package pricecalc

import (
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func q(s string) *big.Rat {
	r, err := ParseQuantity(s)
	if err != nil {
		panic(s)
	}
	return r
}

func rat(a, b int64) *big.Rat { return big.NewRat(a, b) }

var seq int64

// pt builds a bought point paying paid for qty packs of pack product units.
func pt(date string, kind, store string, paid int64, qty, pack string) Point {
	seq++
	p := Point{ID: uuid.New(), Date: day(date), Seq: seq, Kind: kind, Store: store, Paid: paid, Quantity: q(qty), Pack: q(pack)}
	pu, err := PerUnit(paid, p.Quantity, p.Pack, UnitKg, UnitKg)
	if err != nil {
		panic(err)
	}
	p.PerUnit = pu
	return p
}

func TestUnitConversionWithinDimension(t *testing.T) {
	cases := []struct {
		from, to string
		want     *big.Rat
	}{
		{UnitG, UnitKg, rat(1, 1000)},
		{UnitKg, UnitG, rat(1000, 1)},
		{UnitML, UnitL, rat(1, 1000)},
		{UnitL, UnitML, rat(1000, 1)},
		{UnitKg, UnitKg, rat(1, 1)},
		{UnitVisit, UnitVisit, rat(1, 1)},
	}
	for _, c := range cases {
		f, err := Factor(c.from, c.to)
		if err != nil || f.Cmp(c.want) != 0 {
			t.Fatalf("%s→%s = %v, %v", c.from, c.to, f, err)
		}
	}
	for _, bad := range [][2]string{{UnitG, UnitL}, {UnitKg, UnitPiece}, {UnitPiece, UnitPack}, {UnitKm, UnitHour}, {UnitMonth, UnitVisit}} {
		if _, err := Factor(bad[0], bad[1]); !errors.Is(err, ErrDimension) {
			t.Fatalf("%s→%s converted: %v", bad[0], bad[1], err)
		}
	}
	if _, err := Factor("lb", UnitKg); !errors.Is(err, ErrUnit) {
		t.Fatalf("unknown unit: %v", err)
	}
	if len(Units) != 10 {
		t.Fatalf("units = %v", Units)
	}
}

func TestUnitLock(t *testing.T) {
	if err := CanChangeUnit(UnitKg, UnitG, 0); err != nil {
		t.Fatalf("no points: %v", err)
	}
	if err := CanChangeUnit(UnitKg, UnitL, 0); err != nil {
		t.Fatalf("no points, other dimension: %v", err)
	}
	if err := CanChangeUnit(UnitKg, UnitKg, 5); err != nil {
		t.Fatalf("same unit: %v", err)
	}
	if err := CanChangeUnit(UnitKg, UnitG, 1); !errors.Is(err, ErrUnitLocked) {
		t.Fatalf("locked: %v", err)
	}
	if err := CanChangeUnit(UnitKg, "oz", 0); !errors.Is(err, ErrUnit) {
		t.Fatalf("bad unit: %v", err)
	}
}

func TestParseQuantity(t *testing.T) {
	for _, ok := range []string{"1", "0.5", "500", "1.250", "35.123", "1000000000"} {
		if _, err := ParseQuantity(ok); err != nil {
			t.Fatalf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "0", "0.000", "-1", "1.2345", "1e3", ".5", "5.", "1,5", "1000000000.001", "abc"} {
		if _, err := ParseQuantity(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	if s := FormatQuantity(q("1.250")); s != "1.25" {
		t.Fatalf("format = %s", s)
	}
	if s := FormatQuantity(q("500")); s != "500" {
		t.Fatalf("format = %s", s)
	}
}

func TestPerUnitExactAndRounding(t *testing.T) {
	// ₹164.00 for 3 × 1 L: 16400/3 paise per L = 5466.666…, rounded 5467.
	pu, err := PerUnit(16400, q("3"), q("1"), UnitL, UnitL)
	if err != nil || pu.Cmp(rat(16400, 3)) != 0 || Round(pu) != 5467 {
		t.Fatalf("per unit = %v (%d), %v", pu, Round(pu), err)
	}
	// ₹30.00 for a 500 ml pack of a product measured in L: ₹60.00/L exactly.
	pu, _ = PerUnit(3000, q("1"), q("500"), UnitML, UnitL)
	if pu.Cmp(rat(6000, 1)) != 0 {
		t.Fatalf("ml→L = %v", pu)
	}
	// 450 g for ₹99: per kg = 9900 / 0.45 = 22000 paise.
	pu, _ = PerUnit(9900, q("1"), q("450"), UnitG, UnitKg)
	if pu.Cmp(rat(22000, 1)) != 0 {
		t.Fatalf("g→kg = %v", pu)
	}
	// Half away from zero: 2.5 → 3; 2.4999 → 2.
	if Round(rat(5, 2)) != 3 || Round(rat(24999, 10000)) != 2 || Round(rat(-5, 2)) != -3 {
		t.Fatal("rounding policy")
	}
	if _, err := PerUnit(100, q("1"), q("1"), UnitG, UnitL); !errors.Is(err, ErrDimension) {
		t.Fatalf("cross-dimension: %v", err)
	}
	if _, err := PerUnit(0, q("1"), q("1"), UnitG, UnitG); !errors.Is(err, ErrNotPositive) {
		t.Fatalf("zero paid: %v", err)
	}
	if bp := BasisPoints(rat(1, 9)); bp != 1111 {
		t.Fatalf("bp = %d", bp)
	}
	paid, exact := FillPaid(q("35.123"), 10540)
	if paid != 370196 || exact.Cmp(rat(37019642, 100)) != 0 {
		t.Fatalf("fill paid = %d %v", paid, exact)
	}
}

func TestMedian(t *testing.T) {
	if m := Median([]*big.Rat{rat(5, 1), rat(1, 1), rat(3, 1)}); m.Cmp(rat(3, 1)) != 0 {
		t.Fatalf("odd = %v", m)
	}
	if m := Median([]*big.Rat{rat(4, 1), rat(1, 1), rat(3, 1), rat(10, 1)}); m.Cmp(rat(7, 2)) != 0 {
		t.Fatalf("even = %v", m)
	}
	if Median(nil) != nil {
		t.Fatal("empty")
	}
}

func TestUsualHintThresholdsAndMinimumHistory(t *testing.T) {
	a := pt("2026-01-01", KindBought, "A", 5000, "1", "1")
	b := pt("2026-02-01", KindBought, "B", 5400, "1", "1")
	seen := pt("2026-02-15", KindSeen, "C", 9000, "1", "1") // a price check: never in the basis
	// Two earlier bought points are not enough.
	p := pt("2026-03-01", KindBought, "A", 9000, "1", "1")
	if h := UsualHint(p, []Point{a, b, seen, p}, 15); h != nil {
		t.Fatalf("hint with 2 earlier points: %+v", h)
	}
	c := pt("2026-02-20", KindBought, "A", 5600, "1", "1")
	hist := []Point{a, b, seen, c}
	// Median of 50, 54, 56 = 54. 62.10 is exactly +15 %: triggered.
	at := pt("2026-03-01", KindBought, "A", 6210, "1", "1")
	h := UsualHint(at, hist, 15)
	if h == nil || !h.Triggered || h.Usual.Cmp(rat(5400, 1)) != 0 || BasisPoints(h.Change) != 1500 || len(h.Basis) != 3 ||
		h.Basis[0] != a.ID || h.Basis[2] != c.ID {
		t.Fatalf("at threshold = %+v", h)
	}
	// One paisa below the threshold: not triggered.
	below := pt("2026-03-01", KindBought, "A", 6209, "1", "1")
	if h := UsualHint(below, hist, 15); h == nil || h.Triggered {
		t.Fatalf("below = %+v", h)
	}
	// A lower threshold (5 %) triggers it; a higher one (50 %) does not.
	if h := UsualHint(below, hist, 5); !h.Triggered {
		t.Fatal("5 % threshold")
	}
	if h := UsualHint(below, hist, 50); h.Triggered {
		t.Fatal("50 % threshold")
	}
	// Only the last 5 earlier points count, and later points never do.
	var many []Point
	for i, paid := range []int64{100000, 100000, 5000, 5000, 5000, 5000, 5000} {
		many = append(many, pt("2025-0"+string(rune('1'+i))+"-01", KindBought, "A", paid, "1", "1"))
	}
	later := pt("2027-01-01", KindBought, "A", 1, "1", "1")
	h = UsualHint(pt("2026-06-01", KindBought, "A", 5750, "1", "1"), append(many, later), 15)
	if h == nil || h.Usual.Cmp(rat(5000, 1)) != 0 || len(h.Basis) != 5 || !h.Triggered {
		t.Fatalf("window = %+v", h)
	}
	// A seen point can be compared too (the basis stays bought points).
	if h := UsualHint(pt("2026-03-02", KindSeen, "D", 7000, "1", "1"), hist, 15); h == nil || !h.Triggered {
		t.Fatalf("seen compared = %+v", h)
	}
}

func TestShrinkflation(t *testing.T) {
	// 500 g → 450 g at ₹99 at the same store: an 11.11 % per-unit increase.
	prev := pt("2026-01-01", KindBought, "S", 9900, "1", "0.5")
	cur := pt("2026-02-01", KindBought, "S", 9900, "1", "0.45")
	if !IsShrinkflation(prev, cur) {
		t.Fatal("same price smaller pack")
	}
	ch := PackChanges([]Point{cur, prev})
	if len(ch) != 1 || !ch[0].Shrinkflation || BasisPoints(ch[0].PerUnitChange) != 1111 || ch[0].From.ID != prev.ID {
		t.Fatalf("changes = %+v", ch)
	}
	// Within ±2 %: ₹100.98 (+2 %) still counts, ₹101.00 does not.
	if !IsShrinkflation(prev, pt("2026-02-01", KindBought, "S", 10098, "1", "0.45")) {
		t.Fatal("+2 % edge")
	}
	if IsShrinkflation(prev, pt("2026-02-01", KindBought, "S", 10099, "1", "0.45")) {
		t.Fatal("above +2 %")
	}
	if !IsShrinkflation(prev, pt("2026-02-01", KindBought, "S", 9702, "1", "0.45")) {
		t.Fatal("-2 % edge")
	}
	// The price per pack is paid ÷ quantity: 2 packs for ₹198 is ₹99 a pack.
	if !IsShrinkflation(prev, pt("2026-02-01", KindBought, "S", 19800, "2", "0.45")) {
		t.Fatal("per pack uses quantity")
	}
	// A bigger pack is a change but not shrinkflation; another store is not compared.
	bigger := pt("2026-03-01", KindBought, "S", 9900, "1", "0.6")
	other := pt("2026-02-15", KindBought, "T", 9900, "1", "0.4")
	none := pt("2026-02-16", KindBought, "", 9900, "1", "0.3")
	ch = PackChanges([]Point{prev, cur, bigger, other, none})
	if len(ch) != 2 || ch[1].Shrinkflation || ch[1].To.ID != bigger.ID {
		t.Fatalf("changes = %+v", ch)
	}
	// The first point at a store has nothing to compare with.
	if len(PackChanges([]Point{other})) != 0 {
		t.Fatal("needs an earlier point at the same store")
	}
}

func TestInflationBasketWeightsAndCoverage(t *testing.T) {
	today := day("2026-11-17")
	milk, rice, onlyNew, onlySeen := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	in := []BasketInput{
		// Milk: earlier avg 50, now avg (55+65)/2 = 60 → +20 %. Earlier spend 100.
		{milk, []Point{
			pt("2025-03-01", KindBought, "A", 5000, "1", "1"), pt("2025-06-01", KindBought, "A", 5000, "1", "1"),
			pt("2026-01-01", KindBought, "A", 5500, "1", "1"), pt("2026-06-01", KindBought, "A", 6500, "1", "1"),
			pt("2026-07-01", KindSeen, "A", 99999, "1", "1"), // seen: never counts
			pt("2024-01-01", KindBought, "A", 1, "1", "1"),   // older than 24 months: ignored
		}},
		// Rice: earlier 300 for 5 kg = 60/kg; now 66/kg → +10 %. Earlier spend 300.
		{rice, []Point{pt("2025-08-01", KindBought, "B", 30000, "1", "5"), pt("2026-08-01", KindBought, "B", 33000, "1", "5")}},
		// Only recent points: not in the basket.
		{onlyNew, []Point{pt("2026-09-01", KindBought, "B", 1000, "1", "1")}},
		// Only seen points in the earlier period: not in the basket.
		{onlySeen, []Point{pt("2025-09-01", KindSeen, "B", 1000, "1", "1"), pt("2026-09-01", KindBought, "B", 1000, "1", "1")}},
	}
	b := Inflation(in, today)
	if len(b.Rows) != 2 || b.EarlierTotal != 40000 || b.RecentTotal != 45000 {
		t.Fatalf("basket = %+v", b)
	}
	if b.Rows[0].ProductID != rice || b.Rows[0].Weight.Cmp(rat(3, 4)) != 0 || b.Rows[0].Change.Cmp(rat(1, 10)) != 0 {
		t.Fatalf("rice = %+v", b.Rows[0])
	}
	m := b.Rows[1]
	if m.Weight.Cmp(rat(1, 4)) != 0 || m.OldAvg.Cmp(rat(5000, 1)) != 0 || m.NewAvg.Cmp(rat(6000, 1)) != 0 || m.Change.Cmp(rat(1, 5)) != 0 ||
		m.EarlierPoints != 2 || m.RecentPoints != 2 {
		t.Fatalf("milk = %+v", m)
	}
	// 3/4 × 10 % + 1/4 × 20 % = 12.5 %, reproducible from the table.
	if b.Rate.Cmp(rat(1, 8)) != 0 || BasisPoints(b.Rate) != 1250 {
		t.Fatalf("rate = %v", b.Rate)
	}
	sum := new(big.Rat)
	for _, r := range b.Rows {
		sum.Add(sum, new(big.Rat).Mul(big.NewRat(r.EarlierSpend, b.EarlierTotal), r.Change))
	}
	if sum.Cmp(b.Rate) != 0 {
		t.Fatal("not reproducible from the rows")
	}
	// Boundaries: today − 12 months exactly belongs to the earlier period.
	edge := Inflation([]BasketInput{{milk, []Point{pt("2025-11-17", KindBought, "A", 100, "1", "1"), pt("2025-11-18", KindBought, "A", 200, "1", "1")}}}, today)
	if len(edge.Rows) != 1 || edge.Rows[0].Change.Cmp(rat(1, 1)) != 0 {
		t.Fatalf("edge = %+v", edge)
	}
	// An empty basket has no rate.
	if e := Inflation(in[2:], today); e.Rate != nil || len(e.Rows) != 0 {
		t.Fatalf("empty = %+v", e)
	}
	// Coverage: basket spend ÷ all spending; low under 10 %.
	if c := Coverage(45000, 900000); c.Cmp(rat(1, 20)) != 0 || BasisPoints(c) >= LowCoverageBP {
		t.Fatalf("coverage = %v", c)
	}
	if Coverage(1, 0) != nil || Coverage(10, 5).Cmp(rat(1, 1)) != 0 {
		t.Fatal("coverage edges")
	}
}

func fill(date string, odo int64, litres string, paid int64, full bool) Fill {
	seq++
	return Fill{ID: uuid.New(), Date: day(date), Seq: seq, Odometer: odo, Litres: q(litres), Paid: paid, Currency: "INR", Full: full}
}

func TestMileageFullToFullWithPartialFills(t *testing.T) {
	first := fill("2026-01-01", 10000, "30", 300000, true)
	partial := fill("2026-01-10", 10200, "10", 100000, false)
	full2 := fill("2026-01-20", 10500, "20", 200000, true)
	beforeFirst := fill("2025-12-20", 9800, "5", 50000, false)
	tail := fill("2026-02-01", 10700, "8", 80000, false)
	segs, pending := Mileage([]Fill{tail, full2, partial, first, beforeFirst})
	if len(segs) != 1 {
		t.Fatalf("segments = %+v", segs)
	}
	s := segs[0]
	// 500 km on 10 + 20 L (the partial fill carried in) = 50/3 km/L; ₹3,000 / 500 km = ₹6/km.
	if s.From.ID != first.ID || s.To.ID != full2.ID || s.DistanceKm != 500 || s.Litres.Cmp(rat(30, 1)) != 0 ||
		s.KmPerLitre.Cmp(rat(50, 3)) != 0 || s.Cost != 300000 || s.CostPerKm.Cmp(rat(600, 1)) != 0 || len(s.Fills) != 2 {
		t.Fatalf("segment = %+v", s)
	}
	if len(pending) != 1 || pending[0] != tail.ID {
		t.Fatalf("pending = %v", pending)
	}
	// Without two full fills there is no mileage at all.
	if segs, _ := Mileage([]Fill{first, partial}); len(segs) != 0 {
		t.Fatal("one full fill measured")
	}
	if segs, pending := Mileage([]Fill{partial, tail}); len(segs) != 0 || len(pending) != 0 {
		t.Fatal("partials only")
	}
	// Totals over several segments.
	full3 := fill("2026-02-10", 11000, "25", 250000, true)
	segs, _ = Mileage([]Fill{first, partial, full2, tail, full3})
	tot := Totals(segs)
	if len(segs) != 2 || tot.DistanceKm != 1000 || tot.Litres.Cmp(rat(63, 1)) != 0 || tot.CostPerKm["INR"].Cmp(rat(630000, 1000)) != 0 {
		t.Fatalf("totals = %+v", tot)
	}
	// Mixed currencies in a segment: no cost per km for it.
	usd := fill("2026-03-01", 11500, "20", 5000, true)
	usd.Currency = "USD"
	usdPartial := fill("2026-02-20", 11200, "5", 5000, false)
	usdPartial.Currency = "USD"
	segs, _ = Mileage([]Fill{full3, usdPartial, usd})
	if len(segs) != 1 || segs[0].Currency != "USD" || segs[0].Cost != 10000 || segs[0].CostPerKm.Cmp(rat(20, 1)) != 0 {
		t.Fatalf("usd = %+v", segs)
	}
	mixed := fill("2026-02-20", 11200, "5", 5000, false)
	mixed.Currency = "EUR"
	segs, _ = Mileage([]Fill{full3, mixed, usd})
	if segs[0].Currency != "" || segs[0].CostPerKm != nil || segs[0].KmPerLitre == nil {
		t.Fatalf("mixed = %+v", segs[0])
	}
}

func TestOdometerOrder(t *testing.T) {
	a := fill("2026-01-01", 10000, "30", 1, true)
	b := fill("2026-02-01", 11000, "30", 1, true)
	if err := CheckOdometer([]Fill{a, b}, fill("2026-01-15", 10500, "1", 1, false)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Fill{
		fill("2026-01-15", 11500, "1", 1, false), // more than a later fill
		fill("2026-03-01", 10900, "1", 1, false), // less than an earlier fill
		fill("2026-03-01", 11000, "1", 1, false), // the same reading twice
	} {
		if err := CheckOdometer([]Fill{a, b}, bad); !errors.Is(err, ErrOdometer) {
			t.Fatalf("%+v accepted", bad)
		}
	}
}
