package splitwise

import (
	"math/big"
	"reflect"
	"testing"
)

// Realistic synthetic exports (testdata/*.csv, made-up people and amounts),
// in the layout Splitwise's "Export as spreadsheet" writes: header, blank
// line, one row per expense or payment holding each member's net (paid −
// owed), blank line, a Total balance row per currency. For each one the
// rebuilt records must reproduce the Total balance row exactly, per
// currency, and in the group currency every member's change must equal
// the group-currency Total plus the converted rows.

type fixtureWant struct {
	file                     string
	rates                    map[string]string
	expenses, nets, payments int
	skipped                  []string // reasons, in file order
	members                  []string // when the header is unusual
	kinds                    []string // record kinds in file order (optional)
	groupNets                []int64  // group-currency change per member (optional)
}

var fixtures = []fixtureWant{
	{file: "payer_only.csv", expenses: 5, kinds: []string{RecordExpense, RecordExpense, RecordExpense, RecordExpense, RecordExpense},
		groupNets: []int64{88047, -56523, -31524}},
	{file: "unequal.csv", expenses: 4, groupNets: []int64{329949, -174949, -155000}},
	{file: "multi_payer.csv", nets: 3, groupNets: []int64{553334, 428333, -981667}},
	{file: "payments.csv", expenses: 1, payments: 4, groupNets: []int64{142475, -40000, -102475}},
	{file: "refunds.csv", expenses: 1, nets: 4, kinds: []string{RecordExpense, RecordNetExpense, RecordNetExpense, RecordNetExpense, RecordNetExpense},
		groupNets: []int64{-37000, 8000, 29000}},
	{file: "other_currency.csv", rates: map[string]string{"USD": "83.4567", "JPY": "0.5612"}, expenses: 4, payments: 1},
	{file: "zero_rows.csv", expenses: 1, skipped: []string{SkipZero, SkipZero, SkipZero}, groupNets: []int64{20000, -10000, -10000}},
	{file: "member_left.csv", expenses: 2, payments: 1, members: []string{"Asha Rao", "Bilal Khan", "Chen Wei", "Dev Patel"},
		groupNets: []int64{385000, -185000, -200000, 0}},
	{file: "quoted_names.csv", expenses: 2, payments: 1, members: []string{"Rao, Asha", `Bilal "BK" Khan`, "Chen Wei"},
		groupNets: []int64{108000, -56000, -52000}},
	{file: "net_exceeds_cost.csv", expenses: 1, nets: 2, kinds: []string{RecordNetExpense, RecordNetExpense, RecordExpense},
		groupNets: []int64{24000, -11500, -12500}},
}

func TestFixturesReproduceTotalBalanceRow(t *testing.T) {
	for _, fx := range fixtures {
		t.Run(fx.file, func(t *testing.T) {
			f := load(t, fx.file)
			if fx.members != nil && !reflect.DeepEqual(f.Members, fx.members) {
				t.Fatalf("members %q, want %q", f.Members, fx.members)
			}
			rates := map[string]*big.Rat{}
			for c, r := range fx.rates {
				rates[c] = rat(r)
			}
			p := BuildPlan(f, "INR", rates, nil)
			if !p.Balanced || len(p.MissingRates) != 0 {
				t.Fatalf("balanced %v missing rates %v checks %+v", p.Balanced, p.MissingRates, p.Checks)
			}
			if p.Expenses != fx.expenses || p.NetExpenses != fx.nets || p.Payments != fx.payments {
				t.Fatalf("expenses %d nets %d payments %d, want %d %d %d", p.Expenses, p.NetExpenses, p.Payments, fx.expenses, fx.nets, fx.payments)
			}
			var reasons []string
			for _, s := range p.Skipped {
				reasons = append(reasons, s.Reason)
			}
			if !reflect.DeepEqual(reasons, fx.skipped) {
				t.Fatalf("skipped %v, want %v", reasons, fx.skipped)
			}
			if fx.kinds != nil {
				var kinds []string
				for _, r := range p.Records {
					kinds = append(kinds, r.Kind)
				}
				if !reflect.DeepEqual(kinds, fx.kinds) {
					t.Fatalf("kinds %v, want %v", kinds, fx.kinds)
				}
			}

			// Independently of BuildPlan's own check: rebuild every row in
			// its own currency and add the nets up per currency.
			rebuilt := map[string][]int64{}
			for i, r := range f.Rows {
				if r.Skip != "" {
					continue
				}
				rec, err := Reconstruct(f, i)
				if err != nil {
					t.Fatal(err)
				}
				checkRecord(t, rec)
				if rebuilt[rec.Currency] == nil {
					rebuilt[rec.Currency] = make([]int64, len(f.Members))
				}
				for m, n := range rec.Nets(len(f.Members)) {
					rebuilt[rec.Currency][m] += n
				}
				if r.Kind == KindExpense && rec.Kind == RecordNetExpense && rec.Cost != r.Cost {
					t.Fatalf("net entry lost the full cost: %+v", rec)
				}
			}
			for _, tot := range f.Totals {
				if !reflect.DeepEqual(rebuilt[tot.Currency], tot.Nets) {
					t.Fatalf("%s rebuilt %v, Total balance row %v", tot.Currency, rebuilt[tot.Currency], tot.Nets)
				}
			}
			if len(rebuilt) != len(f.Totals) {
				t.Fatalf("currencies rebuilt %d, totals %d", len(rebuilt), len(f.Totals))
			}

			// In the group currency: the group-currency Total plus every
			// converted record (each still adding up exactly).
			want := make([]int64, len(f.Members))
			for _, tot := range f.Totals {
				if tot.Currency == "INR" {
					copy(want, tot.Nets)
				}
			}
			for _, r := range p.Records {
				checkRecord(t, r)
				if r.Currency != "INR" {
					t.Fatalf("record left in %s", r.Currency)
				}
				if r.OriginalCurrency != "" {
					for m, n := range r.Nets(len(f.Members)) {
						want[m] += n
					}
				}
			}
			if !reflect.DeepEqual(p.GroupNets, want) {
				t.Fatalf("group nets %v, want %v", p.GroupNets, want)
			}
			if fx.groupNets != nil && !reflect.DeepEqual(p.GroupNets, fx.groupNets) {
				t.Fatalf("group nets %v, want %v", p.GroupNets, fx.groupNets)
			}
		})
	}
}

// Exact splits keep Splitwise's minor-unit rounding: the payer pays the
// full cost, everyone else owes −net to the paisa and the payer's own share
// is what is left, so nothing is re-rounded.
func TestFixtureExactSplitRounding(t *testing.T) {
	f := load(t, "payer_only.csv")
	cases := []struct {
		row            int
		payer          Alloc
		shares         []Alloc
		amount, ownPay int64
	}{
		{0, Alloc{0, 10000}, []Alloc{{0, 3333}, {1, 3334}, {2, 3333}}, 10000, 3333},
		{2, Alloc{2, 125000}, []Alloc{{0, 41667}, {1, 41666}, {2, 41667}}, 125000, 41667},
		{3, Alloc{0, 3}, []Alloc{{0, 1}, {1, 1}, {2, 1}}, 3, 1},
	}
	for _, c := range cases {
		r, err := Reconstruct(f, c.row)
		if err != nil {
			t.Fatal(err)
		}
		if r.Kind != RecordExpense || r.Amount != c.amount || !reflect.DeepEqual(r.Payers, []Alloc{c.payer}) || !reflect.DeepEqual(r.Shares, c.shares) {
			t.Fatalf("row %d: %+v", c.row, r)
		}
	}
	// The payer paid exactly their net: no own share is invented.
	n := load(t, "net_exceeds_cost.csv")
	r, _ := Reconstruct(n, 2)
	if r.Kind != RecordExpense || !reflect.DeepEqual(r.Shares, []Alloc{{1, 5000}, {2, 5000}}) {
		t.Fatalf("exact cost: %+v", r)
	}
	// One positive member whose net exceeds the cost (or a zero cost): a
	// balance-preserving entry for the net, the cost kept for the note.
	r, _ = Reconstruct(n, 0)
	if r.Kind != RecordNetExpense || r.Amount != 15000 || r.Cost != 10000 || !reflect.DeepEqual(r.Payers, []Alloc{{0, 15000}}) ||
		!reflect.DeepEqual(r.Shares, []Alloc{{1, 7500}, {2, 7500}}) {
		t.Fatalf("net above cost: %+v", r)
	}
	r, _ = Reconstruct(n, 1)
	if r.Kind != RecordNetExpense || r.Amount != 1000 || r.Cost != 0 {
		t.Fatalf("zero cost: %+v", r)
	}
	// A refund (negative cost) is imported, not skipped.
	rf := load(t, "refunds.csv")
	r, _ = Reconstruct(rf, 1)
	if rf.Rows[1].Skip != "" || rf.Rows[1].Cost != -300000 || r.Kind != RecordNetExpense || r.Amount != 200000 ||
		!reflect.DeepEqual(r.Payers, []Alloc{{1, 100000}, {2, 100000}}) || !reflect.DeepEqual(r.Shares, []Alloc{{0, 200000}}) {
		t.Fatalf("refund: %+v (row %+v)", r, rf.Rows[1])
	}
}

// Rows in another currency need one rate per currency; without it the
// plan names them and nothing converts silently.
func TestFixtureOtherCurrencyNeedsRates(t *testing.T) {
	f := load(t, "other_currency.csv")
	p := BuildPlan(f, "INR", nil, nil)
	if !reflect.DeepEqual(p.MissingRates, []string{"JPY", "USD"}) || !p.Balanced {
		t.Fatalf("missing rates %v balanced %v", p.MissingRates, p.Balanced)
	}
	p = BuildPlan(f, "INR", map[string]*big.Rat{"USD": rat("83.4567"), "JPY": rat("0.5612")}, nil)
	for _, r := range p.Records {
		switch r.OriginalCurrency {
		case "USD":
			if r.Rate != "83.4567" {
				t.Fatalf("rate %+v", r)
			}
		case "JPY":
			// Bilal paid the full 4500 JPY × 0.5612 = 2525.40 INR
			if r.Amount != 252540 || r.OriginalAmount != 4500 {
				t.Fatalf("JPY %+v", r)
			}
		}
	}
}
