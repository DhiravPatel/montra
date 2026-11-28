package shopping

import (
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"
)

func rat(s string) *big.Rat {
	r, _ := new(big.Rat).SetString(s)
	return r
}

func strp(s string) *string { return &s }

// "Estimate, last price" is the per-unit price × the quantity in the
// product's unit, by the Price Book's unit rules, rounded once half away
// from zero with the exact figures kept.
func TestSnapshotOf(t *testing.T) {
	on := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	price := func(perUnit, unit, pack string) Price {
		return Price{Found: true, Unit: unit, PointID: uuid.New(), Date: on, PerUnit: rat(perUnit), Pack: rat(pack)}
	}
	for _, c := range []struct {
		name     string
		qty      string
		unit     *string
		p        Price
		want     int64
		units    string
		exact    string
		reason   string
		perMinor int64
	}{
		{"product unit", "2", nil, price("6600", "L", "1"), 13200, "2", "132.000000", "", 6600},
		{"same unit named", "2", strp("L"), price("6600", "L", "1"), 13200, "2", "132.000000", "", 6600},
		{"ml to L", "500", strp("ml"), price("6600", "L", "1"), 3300, "0.5", "33.000000", "", 6600},
		{"kg to g", "0.25", strp("kg"), price("50", "g", "200"), 12500, "250", "125.000000", "", 50},
		{"packs of the size last bought", "2", strp("pack"), price("8000", "kg", "5"), 80000, "10", "800.000000", "", 8000},
		{"repeating fraction, rounded once", "2", strp("kg"), price("10000/3", "kg", "3"), 6667, "2", "66.666667", "", 3333},
		{"half rounds away from zero", "1", nil, price("1001/2", "piece", "1"), 501, "1", "5.005000", "", 501},
		{"another kind of unit", "1", strp("kg"), price("6600", "L", "1"), 0, "", "", ReasonUnitMismatch, 6600},
		{"pack of a product counted in packs", "3", strp("pack"), price("4500", "pack", "1"), 13500, "3", "135.000000", "", 4500},
	} {
		x := &item{Quantity: rat(c.qty), Unit: c.unit}
		got := snapshotOf(x, c.p, "INR")
		if c.reason != "" {
			if got.Auto != nil || got.Reason == nil || *got.Reason != c.reason || got.Detail == nil || got.Detail.PerUnitMinor != c.perMinor {
				t.Errorf("%s: %+v, want no estimate (%s) with the price kept", c.name, got, c.reason)
			}
			continue
		}
		if got.Auto == nil || *got.Auto != c.want || got.Reason != nil || got.Detail.Units != c.units || got.Detail.TotalDecimal != c.exact ||
			got.Detail.PerUnitMinor != c.perMinor || got.On == nil || !got.On.Equal(on) {
			t.Errorf("%s: %+v (detail %+v), want %d from %s units", c.name, got, got.Detail, c.want, c.units)
		}
	}
	// No price, another currency, or not the caller's product: no estimate.
	x := &item{Quantity: rat("1")}
	for reason, p := range map[string]Price{
		ReasonNoPrice:       {Found: true, Unit: "L", Reason: ReasonNoPrice},
		ReasonOtherCurrency: {Found: true, Unit: "L", Reason: ReasonOtherCurrency},
	} {
		if got := snapshotOf(x, p, "INR"); got.Auto != nil || got.Detail != nil || got.Reason == nil || *got.Reason != reason {
			t.Errorf("%s: %+v", reason, got)
		}
	}
	if got := snapshotOf(x, Price{}, "INR"); got.Auto != nil || *got.Reason != ReasonNoPrice {
		t.Errorf("not found: %+v", got)
	}
}

// A stored estimate follows a new quantity or unit exactly, from the
// stored per-unit fraction, without reading anyone's Price Book again.
func TestComputeFromStoredDetail(t *testing.T) {
	on := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	x := &item{Quantity: rat("2"), Unit: strp("kg")}
	first := snapshotOf(x, Price{Found: true, Unit: "kg", PointID: uuid.New(), Date: on, PerUnit: rat("10000/3"), Pack: rat("3")}, "INR")
	if *first.Auto != 6667 {
		t.Fatalf("first = %d", *first.Auto)
	}
	// 3 kg is exactly ₹100 again: nothing was lost to the earlier rounding.
	x.Quantity = rat("3")
	if got := compute(x, *first.Detail, first.On, "INR"); *got.Auto != 10000 || got.Detail.TotalDecimal != "100.000000" || got.Detail.Units != "3" {
		t.Fatalf("3 kg = %+v", got.Detail)
	}
	// 750 g.
	x.Quantity, x.Unit = rat("750"), strp("g")
	if got := compute(x, *first.Detail, first.On, "INR"); *got.Auto != 2500 || got.Detail.Units != "0.75" {
		t.Fatalf("750 g = %+v", got.Detail)
	}
	// A unit of another kind: no estimate, the price is kept for later.
	x.Unit = strp("L")
	miss := compute(x, *first.Detail, first.On, "INR")
	if miss.Auto != nil || *miss.Reason != ReasonUnitMismatch || miss.Detail.PerUnitNum != "10000" || miss.Detail.PerUnitDen != "3" {
		t.Fatalf("mismatch = %+v", miss)
	}
	x.Quantity, x.Unit = rat("1"), strp("pack")
	if got := compute(x, *miss.Detail, miss.On, "INR"); *got.Auto != 10000 || got.Detail.Units != "3" {
		t.Fatalf("1 pack after a mismatch = %+v", got.Detail)
	}
}

// Totals are integer sums that say how many items they leave out.
func TestTotalsOf(t *testing.T) {
	now := time.Now()
	i64 := func(v int64) *int64 { return &v }
	items := []*item{
		{Estimate: i64(4550)},                    // typed
		{Auto: i64(13200), TickedAt: &now},       // last price, ticked
		{Estimate: i64(15000), Auto: i64(13200)}, // typed wins
		{},                                       // no estimate
		{TickedAt: &now},                         // ticked without an estimate
		{Auto: i64(1), Estimate: nil, TickedAt: &now}, // one paisa counts
	}
	got := totalsOf(items, "INR")
	if got.ItemCount != 6 || got.TickedCount != 3 || got.Estimated.AmountMinor != 32751 || got.ItemsWithoutEstimate != 2 ||
		got.Ticked.AmountMinor != 13201 || got.TickedWithoutEstimate != 1 || got.Remaining.AmountMinor != 19550 || got.RemainingWithoutEstimate != 1 {
		t.Fatalf("totals = %+v", got)
	}
	if got.Estimated.AmountMinor != got.Ticked.AmountMinor+got.Remaining.AmountMinor {
		t.Fatal("ticked + remaining must equal the estimated total")
	}
	if z := totalsFrom("INR", 6, 3, 32751, 2, 13201, 1); z != got {
		t.Fatalf("the SQL totals differ: %+v vs %+v", z, got)
	}
}
