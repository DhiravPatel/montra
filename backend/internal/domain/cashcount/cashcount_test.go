package cashcount

import (
	"errors"
	"reflect"
	"testing"
)

func TestINRDefaultsMatchTheSpec(t *testing.T) {
	d, ok := Defaults("INR")
	if !ok {
		t.Fatal("INR has no default set")
	}
	var notes, coins []int64
	for _, x := range d {
		if err := x.Validate(); err != nil {
			t.Fatalf("%v: %v", x, err)
		}
		if x.Kind == KindNote {
			notes = append(notes, x.ValueMinor/100)
		} else {
			coins = append(coins, x.ValueMinor/100)
		}
	}
	if !reflect.DeepEqual(notes, []int64{500, 200, 100, 50, 20, 10}) || !reflect.DeepEqual(coins, []int64{20, 10, 5, 2, 1}) {
		t.Fatalf("INR notes %v coins %v", notes, coins)
	}
	if d, ok := Defaults("XAF"); ok || len(d) != 0 {
		t.Fatalf("unknown currency got defaults %v", d)
	}
	jpy, _ := Defaults("JPY")
	if jpy[0].ValueMinor != 10000 { // exponent 0: minor units are yen
		t.Fatalf("JPY = %v", jpy[0])
	}
	usd, _ := Defaults("USD")
	if last := usd[len(usd)-1]; last.ValueMinor != 1 || last.Kind != KindCoin {
		t.Fatalf("USD smallest = %v", last)
	}
	// Defaults are copies: callers cannot change the table.
	d[0].ValueMinor = 1
	if again, _ := Defaults("INR"); again[0].ValueMinor != 50000 {
		t.Fatal("Defaults leaked its table")
	}
}

func TestMergeAddsCustomAndHides(t *testing.T) {
	defs, _ := Defaults("INR")
	got := Merge(defs, []Pref{
		{Denomination: Denomination{ValueMinor: 200000, Kind: KindNote}, Custom: true},              // an old ₹2000 note still held
		{Denomination: Denomination{ValueMinor: 1000, Kind: KindCoin}, Hidden: true},                // hide the ₹10 coin
		{Denomination: Denomination{ValueMinor: 50, Kind: KindCoin}, Custom: true, Hidden: true},    // 50 paise, added then hidden
		{Denomination: Denomination{ValueMinor: 700, Kind: KindNote}},                               // not custom, not a default: ignored
		{Denomination: Denomination{ValueMinor: 1000, Kind: KindNote}, Custom: true, Hidden: false}, // a default marked custom stays a default
	})
	if len(got) != 13 {
		t.Fatalf("merged %d entries: %+v", len(got), got)
	}
	if got[0].ValueMinor != 200000 || !got[0].Custom || got[0].Default {
		t.Fatalf("largest note first and custom: %+v", got[0])
	}
	if last := got[len(got)-1]; last.ValueMinor != 50 || last.Kind != KindCoin || !last.Hidden || !last.Custom {
		t.Fatalf("smallest coin last: %+v", last)
	}
	for _, e := range got {
		if e.Kind == KindCoin && e.ValueMinor == 1000 && !e.Hidden {
			t.Fatal("₹10 coin not hidden")
		}
		if e.Kind == KindNote && e.ValueMinor == 1000 && (!e.Default || e.Custom) {
			t.Fatalf("₹10 note = %+v", e)
		}
	}
	// Unknown currency: only what the person added.
	free := Merge(nil, []Pref{{Denomination: Denomination{ValueMinor: 5, Kind: KindCoin}, Custom: true},
		{Denomination: Denomination{ValueMinor: 1000, Kind: KindNote}, Custom: true}})
	if len(free) != 2 || free[0].Kind != KindNote {
		t.Fatalf("free-form = %+v", free)
	}
}

func TestTotalIsExactSumOfValueTimesQuantity(t *testing.T) {
	lines := []Line{
		{Denomination{50000, KindNote}, 3}, // 1500.00
		{Denomination{20000, KindNote}, 1}, // 200.00
		{Denomination{2000, KindNote}, 2},  // 40.00
		{Denomination{2000, KindCoin}, 1},  // 20.00 (coin and note of the same value are different lines)
		{Denomination{100, KindCoin}, 7},   // 7.00
		{Denomination{50, KindCoin}, 3},    // 1.50
		{Denomination{1000, KindNote}, 0},  // nothing
	}
	got, err := Total(lines)
	if err != nil || got != 176850 {
		t.Fatalf("total = %d, %v", got, err)
	}
	var want int64
	for _, l := range lines {
		s, err := l.Subtotal()
		if err != nil {
			t.Fatal(err)
		}
		want += s
	}
	if got != want {
		t.Fatalf("total %d != sum of subtotals %d", got, want)
	}
	if n := NonZero(lines); len(n) != 6 {
		t.Fatalf("non-zero lines = %d", len(n))
	}
	if got, err := Total(nil); err != nil || got != 0 {
		t.Fatalf("empty count = %d, %v", got, err)
	}
}

func TestTotalRejectsBadLines(t *testing.T) {
	cases := []struct {
		name  string
		lines []Line
		want  error
		index int
	}{
		{"duplicate", []Line{{Denomination{100, KindNote}, 1}, {Denomination{100, KindNote}, 2}}, ErrDuplicate, 1},
		{"negative quantity", []Line{{Denomination{100, KindNote}, -1}}, ErrInvalidQuantity, 0},
		{"too many pieces", []Line{{Denomination{100, KindNote}, MaxQuantity + 1}}, ErrInvalidQuantity, 0},
		{"zero value", []Line{{Denomination{0, KindNote}, 1}}, ErrInvalidValue, 0},
		{"value too large", []Line{{Denomination{MaxValueMinor + 1, KindNote}, 1}}, ErrInvalidValue, 0},
		{"bad kind", []Line{{Denomination{100, "bill"}, 1}}, ErrInvalidKind, 0},
		{"line out of range", []Line{{Denomination{MaxValueMinor, KindNote}, MaxQuantity}}, ErrTotalOutOfRange, 0},
		{"sum out of range", []Line{{Denomination{MaxValueMinor, KindNote}, 1000}, {Denomination{MaxValueMinor, KindCoin}, 1}}, ErrTotalOutOfRange, 1},
	}
	for _, c := range cases {
		_, err := Total(c.lines)
		var le *LineError
		if !errors.Is(err, c.want) || !errors.As(err, &le) || le.Index != c.index {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	many := make([]Line, MaxLines+1)
	if _, err := Total(many); !errors.Is(err, ErrTooMany) {
		t.Errorf("too many lines: %v", err)
	}
}

func TestCompareAndRemaining(t *testing.T) {
	c, err := Compare(66000, 100000) // ₹660 counted, ₹1000 tracked
	if err != nil || c.Difference != -34000 || c.Status != StatusOpen {
		t.Fatalf("compare = %+v, %v", c, err)
	}
	if c, _ := Compare(500, 500); c.Status != StatusMatched || c.Difference != 0 {
		t.Fatalf("match = %+v", c)
	}
	// ₹340 less: a ₹120 chai+snacks and a ₹200 auto explain all but ₹20.
	r, err := Remaining(66000, 100000, []Item{{AmountMinor: 12000}, {AmountMinor: 20000}})
	if err != nil || r != -2000 {
		t.Fatalf("remaining = %d, %v", r, err)
	}
	// Adding the last ₹20 makes it exact; a forgotten income works the other way.
	if r, _ := Remaining(66000, 100000, []Item{{AmountMinor: 12000}, {AmountMinor: 20000}, {AmountMinor: 2000}}); r != 0 {
		t.Fatalf("exact = %d", r)
	}
	if r, _ := Remaining(150000, 100000, []Item{{Income: true, AmountMinor: 50000}}); r != 0 {
		t.Fatalf("income = %d", r)
	}
	// Over-explained: the sign flips.
	if r, _ := Remaining(66000, 100000, []Item{{AmountMinor: 40000}}); r != 6000 {
		t.Fatalf("over-explained = %d", r)
	}
	if _, err := Remaining(1, 1, []Item{{AmountMinor: 0}}); !errors.Is(err, ErrInvalidValue) {
		t.Fatalf("zero item: %v", err)
	}
}

func TestEnvelopeSplitAlwaysAddsUp(t *testing.T) {
	u, err := Unassigned(100000, []int64{30000, 25000, -5000})
	if err != nil || u != 50000 {
		t.Fatalf("unassigned = %d, %v", u, err)
	}
	if u+30000+25000-5000 != 100000 {
		t.Fatal("parts do not add up")
	}
	if err := CheckSplit(100000, []int64{30000, 20000}, 50000); err != nil {
		t.Fatalf("exact split: %v", err)
	}
	if err := CheckSplit(100000, []int64{30000, 20000}, 49999); !errors.Is(err, ErrSumMismatch) {
		t.Fatalf("mismatch: %v", err)
	}
	if err := CheckSplit(100000, []int64{-1, 1}, 100000); !errors.Is(err, ErrNegativeShare) {
		t.Fatalf("negative: %v", err)
	}
	// Overdrawn drawer: Unassigned may be negative, but the split is exact.
	if err := CheckSplit(-1000, []int64{0}, -1000); err != nil {
		t.Fatalf("negative balance: %v", err)
	}
}

func TestPlanFillMovesThroughUnassigned(t *testing.T) {
	moves, err := PlanFill(map[string]int64{"a": 1000, "b": 5000, "c": 0}, map[string]int64{"a": 3000, "b": 2000, "c": 0, "": 99})
	if err != nil {
		t.Fatal(err)
	}
	want := []Move{{From: "", To: "a", AmountMinor: 2000}, {From: "b", To: "", AmountMinor: 3000}}
	if !reflect.DeepEqual(moves, want) {
		t.Fatalf("moves = %+v", moves)
	}
	// Applying the moves gives the targets, and the total never changes.
	bal := map[string]int64{"": 4000, "a": 1000, "b": 5000}
	for _, m := range moves {
		bal[m.From] -= m.AmountMinor
		bal[m.To] += m.AmountMinor
	}
	if bal["a"] != 3000 || bal["b"] != 2000 || bal[""] != 5000 || bal[""]+bal["a"]+bal["b"] != 10000 {
		t.Fatalf("after = %v", bal)
	}
}

func TestMoveAndShortfall(t *testing.T) {
	if err := CheckMove("a", "b", 500, 500); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		from, to    string
		amount, has int64
		want        error
	}{{"a", "b", 0, 10, ErrNotPositive}, {"a", "a", 1, 10, ErrSameEnvelope}, {"a", "", 11, 10, ErrInsufficient}, {"", "a", 1, -5, ErrInsufficient}} {
		if err := CheckMove(c.from, c.to, c.amount, c.has); !errors.Is(err, c.want) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if s := Shortfall(30000, 34000); s != 4000 {
		t.Fatalf("shortfall = %d", s)
	}
	if s := Shortfall(30000, 30000); s != 0 {
		t.Fatalf("exact = %d", s)
	}
	if s := Shortfall(-100, 500); s != 500 {
		t.Fatalf("already negative = %d", s)
	}
}

func TestPlanReset(t *testing.T) {
	cases := []struct {
		name                        string
		balance, target, unassigned int64
		leftover                    string
		want                        Reset
	}{
		{"return leftover then fill to target", 1200, 5000, 10000, LeftoverReturn, Reset{Return: 1200, Fill: 5000}},
		{"keep leftover, add target", 1200, 5000, 10000, LeftoverKeep, Reset{Fill: 5000}},
		{"fill limited by unassigned", 0, 5000, 3000, LeftoverKeep, Reset{Fill: 3000}},
		{"returned leftover can refill", 4000, 5000, 0, LeftoverReturn, Reset{Return: 4000, Fill: 4000}},
		{"no target: return only", 800, 0, 0, LeftoverReturn, Reset{Return: 800}},
		{"no target, keep: nothing", 800, 0, 100, LeftoverKeep, Reset{}},
		{"overspent envelope starts at target", -500, 2000, 10000, LeftoverReturn, Reset{Fill: 2500}},
		{"nothing unassigned", 0, 2000, -100, LeftoverKeep, Reset{}},
	}
	for _, c := range cases {
		got, err := PlanReset(c.balance, c.target, c.unassigned, c.leftover)
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v, %v; want %+v", c.name, got, err, c.want)
		}
	}
}
