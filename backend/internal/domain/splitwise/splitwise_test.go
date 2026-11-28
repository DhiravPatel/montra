package splitwise

import (
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"

	"montra/backend/internal/domain/money"
)

// All fixtures are synthetic (testdata/*.csv): made-up people and amounts
// in the shape of a Splitwise "Export as spreadsheet" group file.

func load(t *testing.T, name string) *File {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(data, DefaultLimits)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	return f
}

func rat(s string) *big.Rat {
	r, err := money.ParseRate(s)
	if err != nil {
		panic(err)
	}
	return r
}

func TestParseFixture(t *testing.T) {
	f := load(t, "flat.csv")
	if f.Version != ParserVersion {
		t.Fatalf("version %q", f.Version)
	}
	if want := []string{"Asha Rao", "Bilal Khan", "Chen Wei"}; !reflect.DeepEqual(f.Members, want) {
		t.Fatalf("members %v (BOM must be stripped)", f.Members)
	}
	if len(f.Rows) != 7 {
		t.Fatalf("rows %d, want 7 (blank lines dropped, totals separate)", len(f.Rows))
	}
	g := f.Rows[0]
	if g.Description != "Groceries, week 1" || g.Cost != 120000 || g.Date != "2026-01-03" || g.Kind != KindExpense || g.Line != 3 {
		t.Fatalf("quoted field / thousands separator: %+v", g)
	}
	if f.Rows[2].Nets[0] != 0 {
		t.Fatalf("negative zero: %v", f.Rows[2].Nets)
	}
	if f.Rows[4].Kind != KindPayment || f.Rows[4].Skip != "" {
		t.Fatalf("payment: %+v", f.Rows[4])
	}
	if f.Rows[5].Skip != SkipZero {
		t.Fatalf("zero row: %+v", f.Rows[5])
	}
	if len(f.Totals) != 2 || f.Totals[0].Currency != "INR" || !reflect.DeepEqual(f.Totals[0].Nets, []int64{575000, 510000, -1085000}) {
		t.Fatalf("totals %+v", f.Totals)
	}
}

func TestParseAmount(t *testing.T) {
	for in, want := range map[string]int64{
		"0": 0, "-0.00": 0, "+0": 0, "12": 1200, "12.5": 1250, "-12.50": -1250, "1,234.56": 123456, "−3.00": -300,
		"12,345,678.90": 1234567890, " 7.10 ": 710, "": 0, "1,000": 100000,
	} {
		got, err := ParseAmount(in, "INR")
		if err != nil || got != want {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"1,23.00", "12.345", "abc", "1e3", ",100", "1,,000", "--1"} {
		if _, err := ParseAmount(in, "INR"); err == nil {
			t.Errorf("ParseAmount(%q) accepted", in)
		}
	}
	if v, err := ParseAmount("1,500", "JPY"); err != nil || v != 1500 {
		t.Errorf("JPY: %d %v", v, err)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"":                            "empty",
		"\xef\xbb\xbf\r\n\r\n":        "empty",
		"Date,Amount\n2026-01-01,5\n": "not_splitwise",
		"Date,Description,Category,Cost,Currency\n":                                                           "not_splitwise",
		"Date,Description,Category,Cost,Currency,A,a\n":                                                       "duplicate_member",
		"Date,Description,Category,Cost,Currency,A,\"\",B\n":                                                  "not_splitwise",
		"Date,Description,Category,Cost,Currency,A,B\n2026-01-01,x,General,2,INR,1,-1\n":                      "no_total_row",
		"Date,Description,Category,Cost,Currency,A,B\n2026-01-01,Total balance,,,INR,x,1\n":                   "malformed",
		"Date,Description,Category,Cost,Currency,A,B\nx,Total balance,,,INR,0,0\nx,Total balance,,,INR,0,0\n": "malformed",
		"\xff\xfeD\x00": "malformed",
	}
	for in, code := range cases {
		_, err := Parse([]byte(in), DefaultLimits)
		var pe *Error
		if !errors.As(err, &pe) || pe.Code != code {
			t.Errorf("Parse(%q) = %v, want code %s", in, err, code)
		}
	}
	big := "Date,Description,Category,Cost,Currency,A,B\n" + strings.Repeat("2026-01-01,x,General,2,INR,1,-1\n", 4) + "x,Total balance,,,INR,4,-4\n"
	var pe *Error
	if _, err := Parse([]byte(big), Limits{MaxRows: 3}); !errors.As(err, &pe) || pe.Code != "too_many_rows" {
		t.Fatalf("row cap: %v", err)
	}
	if _, err := Parse([]byte(big), Limits{MaxBytes: 10}); !errors.As(err, &pe) || pe.Code != "too_large" {
		t.Fatalf("size cap: %v", err)
	}
	if _, err := Parse([]byte(big), Limits{MaxColumns: 6}); !errors.As(err, &pe) || pe.Code != "too_many_columns" {
		t.Fatalf("column cap: %v", err)
	}
	if _, err := Parse([]byte(big), Limits{MaxCellRunes: 3}); !errors.As(err, &pe) || pe.Code != "cell_too_long" {
		t.Fatalf("cell cap: %v", err)
	}
}

func TestParseSkips(t *testing.T) {
	in := "Date,Description,Category,Cost,Currency,A,B,C\n" +
		"2026-01-01,ok,General,3.00,INR,2.00,-1.00,-1.00\n" +
		"2026-01-02,zero,General,3.00,INR,0,0,0\n" +
		"2026-01-03,odd currency,General,3.00,XYZ,2.00,-1.00,-1.00\n" +
		"03/01/2026,bad date,General,3.00,INR,2.00,-1.00,-1.00\n" +
		"2026-01-04,bad amount,General,3.00,INR,2.00,-1.0x,-1.00\n" +
		"2026-01-05,unbalanced,General,3.00,INR,2.00,-1.00,-0.99\n" +
		"2026-01-06,three-way payment,Payment,3.00,INR,2.00,-1.00,-1.00\n" +
		"2026-01-07,short row,General,3.00,INR,2.00\n" +
		"2026-01-08,too precise,General,3.00,INR,2.001,-1.00,-1.00\n" +
		"2026-01-09,with time,General,3.00,INR,2.00,-1.00,-1.00,,\n" +
		"2026-01-31,Total balance, , ,INR,4.00,-2.00,-2.00\n" +
		"2026-01-31,Total balance, , ,XYZ,2.00,-1.00,-1.00\n"
	f, err := Parse([]byte(in), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"", SkipZero, SkipUnknownCurrency, SkipInvalidDate, SkipInvalidAmount, SkipUnbalanced, SkipPaymentShape, SkipMalformed,
		SkipInvalidAmount, ""}
	for i, r := range f.Rows {
		if r.Skip != want[i] {
			t.Errorf("row %d (%s): skip %q, want %q", i, r.Description, r.Skip, want[i])
		}
	}
	if !reflect.DeepEqual(f.SkippedTotals, []string{"XYZ"}) {
		t.Fatalf("skipped totals %v", f.SkippedTotals)
	}
	p := BuildPlan(f, "INR", nil, nil)
	if !p.Balanced || len(p.Records) != 2 || len(p.Skipped) != 8 {
		t.Fatalf("plan: balanced %v, %d records, %d skipped", p.Balanced, len(p.Records), len(p.Skipped))
	}
}

func TestReconstructSinglePayer(t *testing.T) {
	f := load(t, "flat.csv")
	r, err := Reconstruct(f, 0) // Asha paid 1,200; Bilal and Chen owe 400 each
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind != RecordExpense || r.Amount != 120000 || !reflect.DeepEqual(r.Payers, []Alloc{{0, 120000}}) ||
		!reflect.DeepEqual(r.Shares, []Alloc{{0, 40000}, {1, 40000}, {2, 40000}}) || r.CategoryKey != "groceries" {
		t.Fatalf("%+v", r)
	}
	r, _ = Reconstruct(f, 2) // Bilal paid 300, Asha not involved (−0.00)
	if !reflect.DeepEqual(r.Shares, []Alloc{{1, 15000}, {2, 15000}}) || r.CategoryKey != "transport" {
		t.Fatalf("taxi %+v", r)
	}
	for i := range f.Rows {
		if r, err := Reconstruct(f, i); err == nil && !reflect.DeepEqual(r.Nets(3), f.Rows[i].Nets) {
			t.Fatalf("row %d: nets %v, file %v", i, r.Nets(3), f.Rows[i].Nets)
		}
	}
}

func TestReconstructSeveralPayers(t *testing.T) {
	f := load(t, "flat.csv")
	r, _ := Reconstruct(f, 3) // Asha +5,000, Bilal +5,000, Chen −10,000 on a 30,000 rent
	if r.Kind != RecordNetExpense || r.Amount != 1000000 || r.Cost != 3000000 ||
		!reflect.DeepEqual(r.Payers, []Alloc{{0, 500000}, {1, 500000}}) || !reflect.DeepEqual(r.Shares, []Alloc{{2, 1000000}}) {
		t.Fatalf("%+v", r)
	}
	// One positive member whose net is more than the cost cannot be the
	// full-cost payer: it becomes a balance-preserving entry too.
	f2, err := Parse([]byte("Date,Description,Category,Cost,Currency,A,B\n2026-01-01,x,General,1.00,INR,5.00,-5.00\nx,Total balance,,,INR,5,-5\n"), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := Reconstruct(f2, 0); r.Kind != RecordNetExpense || r.Amount != 500 {
		t.Fatalf("%+v", r)
	}
}

func TestReconstructPayment(t *testing.T) {
	f := load(t, "flat.csv")
	r, _ := Reconstruct(f, 4)
	if r.Kind != RecordPayment || r.From != 0 || r.To != 1 || r.Amount != 25000 || r.CategoryKey != "" {
		t.Fatalf("%+v", r)
	}
	if !reflect.DeepEqual(r.Nets(3), []int64{25000, -25000, 0}) {
		t.Fatalf("nets %v", r.Nets(3))
	}
}

func TestConvertKeepsOriginalAndSums(t *testing.T) {
	f := load(t, "flat.csv")
	r, _ := Reconstruct(f, 6) // USD 30: Asha paid, owes 10; Bilal and Chen owe 10
	c, err := Convert(r, "INR", rat("83.3333"))
	if err != nil {
		t.Fatal(err)
	}
	if c.OriginalAmount != 3000 || c.OriginalCurrency != "USD" || c.Rate != "83.3333" || c.Currency != "INR" || c.Amount != 250000 {
		t.Fatalf("%+v", c)
	}
	var ps, ss int64
	for _, a := range c.Payers {
		ps += a.Amount
	}
	for _, a := range c.Shares {
		ss += a.Amount
	}
	if ps != c.Amount || ss != c.Amount {
		t.Fatalf("payers %d shares %d amount %d", ps, ss, c.Amount)
	}
	if _, err := Convert(r, "INR", rat("0.0000001")); !IsConvertedTooSmall(err) {
		t.Fatalf("tiny rate: %v", err)
	}
	same, _ := Convert(r, "USD", rat("2"))
	if !reflect.DeepEqual(same, r) {
		t.Fatal("same currency must not change the record")
	}
}

func TestBuildPlanFixture(t *testing.T) {
	f := load(t, "flat.csv")
	p := BuildPlan(f, "INR", nil, nil)
	if !reflect.DeepEqual(p.MissingRates, []string{"USD"}) {
		t.Fatalf("missing rates %v", p.MissingRates)
	}
	if !p.Balanced || p.Expenses != 4 || p.NetExpenses != 1 || p.Payments != 1 || len(p.Skipped) != 1 || p.Skipped[0].Reason != SkipZero {
		t.Fatalf("plan %+v", p)
	}
	if p.DateFrom != "2026-01-03" || p.DateTo != "2026-01-12" || !reflect.DeepEqual(p.Currencies, []string{"INR", "USD"}) {
		t.Fatalf("range %s..%s %v", p.DateFrom, p.DateTo, p.Currencies)
	}
	p = BuildPlan(f, "INR", map[string]*big.Rat{"USD": rat("80")}, nil)
	if len(p.MissingRates) != 0 || !reflect.DeepEqual(p.GroupNets, []int64{575000 + 160000, 510000 - 80000, -1085000 - 80000}) {
		t.Fatalf("group nets %v", p.GroupNets)
	}
	// A wrong Total balance row is reported per member.
	data, _ := os.ReadFile("testdata/flat.csv")
	bad := strings.Replace(string(data), "INR,5750.00,5100.00,-10850.00", "INR,5750.01,5100.00,-10850.01", 1)
	fb, err := Parse([]byte(bad), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	pb := BuildPlan(fb, "INR", nil, nil)
	if pb.Balanced || pb.Checks[0].Equal || pb.Checks[0].Members[0].Equal || !pb.Checks[0].Members[1].Equal {
		t.Fatalf("mismatch not reported: %+v", pb.Checks)
	}
}

func TestFingerprintsAndAlreadyImported(t *testing.T) {
	f := load(t, "simple.csv")
	if f.Rows[0].Fingerprint == f.Rows[1].Fingerprint || f.Rows[0].Fingerprint == "" {
		t.Fatal("identical rows must have distinct fingerprints")
	}
	// The same rows with the member columns swapped keep their identity.
	g, err := Parse([]byte("Date,Description,Category,Cost,Currency,Bilal Khan,Asha Rao\n2026-02-01,Chai,Dining out,40.00,INR,-20.00,20.00\n"+
		"2026-02-01,Chai,Dining out,40.00,INR,-20.00,20.00\n2026-02-02,Bilal paid Asha,Payment,40.00,INR,40.00,-40.00\n"+
		"2026-03-01,New,Dining out,10.00,INR,-5.00,5.00\nx,Total balance,,,INR,-5.00,5.00\n"), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if g.Rows[i].Fingerprint != f.Rows[i].Fingerprint {
			t.Fatalf("row %d fingerprint changed with column order", i)
		}
	}
	already := map[string]bool{}
	for _, r := range f.Rows {
		already[r.Fingerprint] = true
	}
	if p := BuildPlan(f, "INR", nil, already); len(p.Records) != 0 || len(p.Already) != 3 || !p.Balanced {
		t.Fatalf("re-upload: %+v", p)
	}
	p := BuildPlan(g, "INR", nil, already)
	if len(p.Records) != 1 || len(p.Already) != 3 || !p.Balanced {
		t.Fatalf("later export: %d records, %d already, balanced %v", len(p.Records), len(p.Already), p.Balanced)
	}
	if FileHash([]byte("a")) == FileHash([]byte("b")) || len(FileHash(nil)) != 64 {
		t.Fatal("file hash")
	}
}

func TestSuggestMappingAndCategories(t *testing.T) {
	got := SuggestMapping([]string{"Asha Rao", "bilal  khan", "Chen", "Dev"},
		[]Candidate{{"1", "asha rao"}, {"2", "Bilal Khan"}, {"3", "Chen"}, {"4", "Chen"}, {"5", "Esha"}})
	if !reflect.DeepEqual(got, map[string]string{"Asha Rao": "1", "bilal  khan": "2"}) {
		t.Fatalf("%v", got)
	}
	if CategoryKey("Dining out") != "food_dining" || CategoryKey("GAS/FUEL") != "fuel" || CategoryKey("General") != "" || CategoryKey("Zzz") != "" {
		t.Fatal("categories")
	}
}

// randomFile builds a synthetic export whose Total balance rows are the
// sum of its rows, with single-payer, several-payer, payment, foreign
// currency, zero and comma-formatted rows.
func randomFile(rng *rand.Rand) (string, int) {
	n := 2 + rng.Intn(5)
	var b strings.Builder
	b.WriteString("Date,Description,Category,Cost,Currency")
	for m := 0; m < n; m++ {
		fmt.Fprintf(&b, ",Member %d", m)
	}
	b.WriteString("\r\n")
	totals := map[string][]int64{"INR": make([]int64, n), "USD": make([]int64, n)}
	format := func(v int64) string {
		s := money.Format(v, "INR")
		if rng.Intn(3) == 0 && (v >= 100000 || v <= -100000) {
			neg := strings.HasPrefix(s, "-")
			s = strings.TrimPrefix(s, "-")
			ip, fp, _ := strings.Cut(s, ".")
			var parts []string
			for len(ip) > 3 {
				parts = append([]string{ip[len(ip)-3:]}, parts...)
				ip = ip[:len(ip)-3]
			}
			s = strings.Join(append([]string{ip}, parts...), ",") + "." + fp
			if neg {
				s = "-" + s
			}
			return `"` + s + `"`
		}
		return s
	}
	rows := 1 + rng.Intn(40)
	for i := 0; i < rows; i++ {
		cur := "INR"
		if rng.Intn(5) == 0 {
			cur = "USD"
		}
		nets := make([]int64, n)
		cat, cost := "General", int64(0)
		switch rng.Intn(4) {
		case 0: // payment
			a, c := rng.Intn(n), rng.Intn(n)
			for c == a {
				c = rng.Intn(n)
			}
			amt := 1 + rng.Int63n(100000)
			nets[a], nets[c], cat, cost = amt, -amt, "Payment", amt
		default: // shares, one or more payers
			var total int64
			for m := 0; m < n; m++ {
				if rng.Intn(3) > 0 {
					s := rng.Int63n(500000)
					nets[m] -= s
					total += s
				}
			}
			if total == 0 {
				break
			}
			payers := 1 + rng.Intn(2)
			left := total
			for p := 0; p < payers; p++ {
				m := rng.Intn(n)
				amt := left
				if p < payers-1 {
					amt = left / 2
				}
				nets[m] += amt
				left -= amt
			}
			cost = total
			if rng.Intn(4) == 0 {
				cat = "Dining out"
			}
		}
		fmt.Fprintf(&b, "2026-%02d-%02d,Row %d,%s,%s,%s", 1+rng.Intn(12), 1+rng.Intn(28), i, cat, format(cost), cur)
		for m := 0; m < n; m++ {
			b.WriteString("," + format(nets[m]))
			totals[cur][m] += nets[m]
		}
		b.WriteString("\r\n")
		if rng.Intn(6) == 0 {
			b.WriteString("\r\n")
		}
	}
	for _, cur := range []string{"INR", "USD"} {
		b.WriteString("2026-12-31,Total balance, , ," + cur)
		for m := 0; m < n; m++ {
			b.WriteString("," + format(totals[cur][m]))
		}
		b.WriteString("\r\n")
	}
	return b.String(), n
}

// TestPropertyImportedNetsEqualFileNets: for random exports, every usable
// row rebuilds to records whose payers and shares add up to the amount,
// and the members' rebuilt balances equal the Total balance rows exactly —
// in the file's currencies, and in the group currency for its own rows.
func TestPropertyImportedNetsEqualFileNets(t *testing.T) {
	rng := rand.New(rand.NewSource(63))
	for iter := 0; iter < 500; iter++ {
		csv, n := randomFile(rng)
		f, err := Parse([]byte(csv), DefaultLimits)
		if err != nil {
			t.Fatalf("iteration %d: %v\n%s", iter, err, csv)
		}
		p := BuildPlan(f, "INR", map[string]*big.Rat{"USD": rat("83.47")}, nil)
		if !p.Balanced {
			t.Fatalf("iteration %d: not balanced: %+v\n%s", iter, p.Checks, csv)
		}
		inr := make([]int64, n)
		for _, r := range p.Records {
			checkRecord(t, r)
			if r.OriginalCurrency == "" {
				for m, v := range r.Nets(n) {
					inr[m] += v
				}
			}
		}
		for _, tot := range f.Totals {
			if tot.Currency == "INR" && !reflect.DeepEqual(inr, tot.Nets) {
				t.Fatalf("iteration %d: INR records %v, total %v", iter, inr, tot.Nets)
			}
		}
	}
}

func checkRecord(t *testing.T, r Record) {
	t.Helper()
	if r.Amount <= 0 {
		t.Fatalf("non-positive amount %+v", r)
	}
	if r.Kind == RecordPayment {
		if r.From == r.To {
			t.Fatalf("payment to self %+v", r)
		}
		return
	}
	var ps, ss int64
	for _, a := range r.Payers {
		if a.Amount <= 0 {
			t.Fatalf("payer amount %+v", r)
		}
		ps += a.Amount
	}
	for _, a := range r.Shares {
		if a.Amount <= 0 {
			t.Fatalf("share amount %+v", r)
		}
		ss += a.Amount
	}
	if ps != r.Amount || ss != r.Amount || len(r.Shares) == 0 {
		t.Fatalf("payers %d shares %d amount %d: %+v", ps, ss, r.Amount, r)
	}
}

func FuzzParse(f *testing.F) {
	for _, name := range []string{"flat.csv", "simple.csv"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add([]byte("Date,Description,Category,Cost,Currency,A,B\n\"2026-01-01\",\"x\"\"y\",Payment,1,INR,1,-1\nx,Total balance,,,INR,1,-1\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := Parse(data, Limits{MaxBytes: 1 << 16, MaxRows: 200, MaxColumns: 20, MaxCellRunes: 200})
		if err != nil {
			var pe *Error
			if !errors.As(err, &pe) || pe.Code == "" {
				t.Fatalf("untyped error %v", err)
			}
			return
		}
		for _, r := range file.Rows {
			if r.Skip == "" && len(r.Nets) != len(file.Members) {
				t.Fatalf("nets/members mismatch %+v", r)
			}
		}
		p := BuildPlan(file, "INR", map[string]*big.Rat{"USD": rat("83"), "EUR": rat("90.5")}, nil)
		for _, r := range p.Records {
			checkRecord(t, r)
		}
	})
}
