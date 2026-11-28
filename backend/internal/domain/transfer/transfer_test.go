package transfer

import (
	"errors"
	"math"
	"math/big"
	"testing"
	"time"

	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/domain/money"
)

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic(s)
	}
	return r
}

func i64(v int64) *int64 { return &v }

func TestBuild(t *testing.T) {
	base := Spec{FromAccount: "a", ToAccount: "b", FromCurrency: "INR", ToCurrency: "INR", AmountMinor: 70000}
	cases := []struct {
		name string
		spec func(Spec) Spec
		err  error
		want func(t *testing.T, p Pair)
	}{
		{"same currency", func(s Spec) Spec { return s }, nil, func(t *testing.T, p Pair) {
			if p.From != (Leg{"a", ledger.Outflow, 70000, "INR"}) || p.To != (Leg{"b", ledger.Inflow, 70000, "INR"}) || p.Fee != nil || p.Rate != nil || p.TotalDebitMinor != 70000 {
				t.Fatalf("%+v", p)
			}
		}},
		{"same currency with matching to_amount", func(s Spec) Spec { s.ToAmountMinor = i64(70000); return s }, nil, nil},
		{"fee is a separate source leg", func(s Spec) Spec { s.FeeMinor = 500; return s }, nil, func(t *testing.T, p Pair) {
			if p.Fee == nil || *p.Fee != (Leg{"a", ledger.Outflow, 500, "INR"}) || p.TotalDebitMinor != 70500 || p.To.AmountMinor != 70000 {
				t.Fatalf("%+v", p)
			}
		}},
		{"same account", func(s Spec) Spec { s.ToAccount = "a"; return s }, ErrSameAccount, nil},
		{"zero amount", func(s Spec) Spec { s.AmountMinor = 0; return s }, ErrAmountNotPositive, nil},
		{"negative amount", func(s Spec) Spec { s.AmountMinor = -1; return s }, ErrAmountNotPositive, nil},
		{"amount out of range", func(s Spec) Spec { s.AmountMinor = money.MaxMinor + 1; return s }, ErrOutOfRange, nil},
		{"fee pushes the debit out of range", func(s Spec) Spec { s.AmountMinor, s.FeeMinor = money.MaxMinor, 1; return s }, ErrOutOfRange, nil},
		{"fee overflow", func(s Spec) Spec { s.FeeMinor = math.MaxInt64; return s }, ErrOutOfRange, nil},
		{"same currency mismatch", func(s Spec) Spec { s.ToAmountMinor = i64(69500); return s }, ErrReceivedMismatch, nil},
		{"negative fee", func(s Spec) Spec { s.FeeMinor = -1; return s }, ErrNegativeFee, nil},
		{"unknown currency", func(s Spec) Spec { s.ToCurrency = "XXX"; return s }, ErrUnknownCurrency, nil},
		{"cross-currency needs a rate or amount", func(s Spec) Spec { s.ToCurrency = "USD"; return s }, ErrRateRequired, nil},
		{"cross-currency from received amount", func(s Spec) Spec { s.ToCurrency, s.ToAmountMinor = "USD", i64(83850); return s }, nil, func(t *testing.T, p Pair) {
			// 700.00 INR -> 838.50 USD: 1.1978571428... USD per INR
			if !p.RateDerived || p.Rate.Cmp(rat("1677/1400")) != 0 || p.To.AmountMinor != 83850 || p.RoundingDelta != "" {
				t.Fatalf("%+v rate=%s", p, p.Rate.FloatString(6))
			}
		}},
		{"cross-currency received amount beats rate", func(s Spec) Spec {
			s.ToCurrency, s.ToAmountMinor, s.Rate = "USD", i64(100), rat("5")
			return s
		}, nil, func(t *testing.T, p Pair) {
			if !p.RateDerived || p.To.AmountMinor != 100 {
				t.Fatalf("%+v", p)
			}
		}},
		{"cross-currency received must be positive", func(s Spec) Spec { s.ToCurrency, s.ToAmountMinor = "USD", i64(0); return s }, ErrReceivedNotPositive, nil},
		{"cross-currency received out of range", func(s Spec) Spec { s.ToCurrency, s.ToAmountMinor = "USD", i64(money.MaxMinor+1); return s }, ErrOutOfRange, nil},
		{"cross-currency from rate", func(s Spec) Spec { s.ToCurrency, s.Rate = "USD", rat("0.012"); return s }, nil, func(t *testing.T, p Pair) {
			if p.RateDerived || p.To != (Leg{"b", ledger.Inflow, 840, "USD"}) || p.Rate.Cmp(rat("0.012")) != 0 || p.RoundingDelta != "0" {
				t.Fatalf("%+v", p)
			}
		}},
		{"rate rounding is reported", func(s Spec) Spec { s.ToCurrency, s.Rate, s.AmountMinor = "USD", rat("0.0123"), 100; return s }, nil, func(t *testing.T, p Pair) {
			// 1.00 INR × 0.0123 = 0.0123 USD = 1.23 cents -> 1 cent, delta 0.23
			if p.To.AmountMinor != 1 || p.RoundingDelta != "0.23" {
				t.Fatalf("%+v", p)
			}
		}},
		{"rate to a zero-exponent currency", func(s Spec) Spec { s.ToCurrency, s.Rate, s.AmountMinor = "JPY", rat("1.8"), 12345; return s }, nil, func(t *testing.T, p Pair) {
			if p.To.AmountMinor != 222 || p.To.Currency != "JPY" { // 123.45 × 1.8 = 222.21 JPY
				t.Fatalf("%+v", p)
			}
		}},
		{"converted amount rounds to zero", func(s Spec) Spec { s.ToCurrency, s.Rate, s.AmountMinor = "USD", rat("0.00001"), 100; return s }, ErrConvertedZero, nil},
		{"converted amount out of range", func(s Spec) Spec { s.ToCurrency, s.Rate = "USD", rat("1e20"); return s }, ErrConvertedOutOfRange, nil},
		{"non-positive rate", func(s Spec) Spec { s.ToCurrency, s.Rate = "USD", rat("-2"); return s }, ErrInvalidRate, nil},
		{"zero rate", func(s Spec) Spec { s.ToCurrency, s.Rate = "USD", rat("0"); return s }, ErrInvalidRate, nil},
		{"cross-currency fee stays in the source currency", func(s Spec) Spec { s.ToCurrency, s.Rate, s.FeeMinor = "USD", rat("0.012"), 2500; return s }, nil, func(t *testing.T, p Pair) {
			if p.Fee == nil || p.Fee.Currency != "INR" || p.Fee.AmountMinor != 2500 || p.TotalDebitMinor != 72500 {
				t.Fatalf("%+v", p)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := Build(c.spec(base))
			if !errors.Is(err, c.err) || (c.err == nil) != (err == nil) {
				t.Fatalf("err = %v want %v", err, c.err)
			}
			if err == nil && (p.From.Direction != ledger.Outflow || p.To.Direction != ledger.Inflow) {
				t.Fatalf("directions: %+v", p)
			}
			if c.want != nil {
				c.want(t, p)
			}
		})
	}
	var e *Error
	if _, err := Build(Spec{FromAccount: "a", ToAccount: "a"}); !errors.As(err, &e) || e.Code != "same_account" || e.Field != "to_account_id" {
		t.Fatalf("typed error: %v", err)
	}
	if errors.Is(ErrSameAccount, ErrNegativeFee) || !errors.Is(ErrSameAccount, &Error{Code: "same_account"}) {
		t.Fatal("Is matches by code")
	}
}

func TestRatePerUnit(t *testing.T) {
	cases := []struct {
		to          int64
		toCur       string
		from        int64
		fromCur     string
		want        string
		wantDecimal string
	}{
		{835000, "INR", 10000, "USD", "167/2", "83.5"},
		{10000, "USD", 835000, "INR", "2/167", "0.011976047904"},
		{15000, "JPY", 10000, "USD", "150", "150"},
		{10000, "USD", 15000, "JPY", "1/150", "0.006666666667"},
		{500, "KWD", 1000, "USD", "1/2", "0.5"}, // KWD has three decimals: 0.500 KWD per 10.00 USD = 0.05
	}
	for _, c := range cases {
		got := RatePerUnit(c.to, c.toCur, c.from, c.fromCur)
		if c.toCur == "KWD" {
			if got.Cmp(rat("1/20")) != 0 {
				t.Errorf("KWD rate = %s", got.RatString())
			}
			continue
		}
		if got.RatString() != c.want || money.FormatRate(got) != c.wantDecimal {
			t.Errorf("RatePerUnit(%d %s, %d %s) = %s (%s) want %s (%s)", c.to, c.toCur, c.from, c.fromCur, got.RatString(), money.FormatRate(got), c.want, c.wantDecimal)
		}
	}
}

func TestValidate(t *testing.T) {
	out := Leg{"a", ledger.Outflow, 10000, "INR"}
	in := Leg{"b", ledger.Inflow, 10000, "INR"}
	cases := []struct {
		name    string
		out, in Leg
		fee     int64
		err     error
	}{
		{"exact", out, in, 0, nil},
		{"fee inside the outgoing leg", Leg{"a", ledger.Outflow, 10250, "INR"}, in, 250, nil},
		{"fee as a separate leg", out, in, 250, nil},
		{"inflow larger", Leg{"a", ledger.Outflow, 9000, "INR"}, in, 0, ErrReceivedMismatch},
		{"wrong fee", Leg{"a", ledger.Outflow, 10300, "INR"}, in, 250, ErrReceivedMismatch},
		{"cross-currency any amounts", Leg{"a", ledger.Outflow, 10000, "USD"}, Leg{"b", ledger.Inflow, 835000, "INR"}, 0, nil},
		{"same account", out, Leg{"a", ledger.Inflow, 10000, "INR"}, 0, ErrSameAccount},
		{"two outflows", out, Leg{"b", ledger.Outflow, 10000, "INR"}, 0, ErrDirections},
		{"swapped", in, out, 0, ErrDirections},
		{"zero outflow", Leg{"a", ledger.Outflow, 0, "INR"}, in, 0, ErrAmountNotPositive},
		{"zero inflow", out, Leg{"b", ledger.Inflow, 0, "INR"}, 0, ErrReceivedNotPositive},
		{"negative fee", out, in, -1, ErrNegativeFee},
		{"unknown currency", out, Leg{"b", ledger.Inflow, 10000, "ZZZ"}, 0, ErrUnknownCurrency},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := Validate(c.out, c.in, c.fee); !errors.Is(err, c.err) || (c.err == nil) != (err == nil) {
				t.Fatalf("err = %v want %v", err, c.err)
			}
		})
	}
}

func TestIdentity(t *testing.T) {
	p, err := Build(Spec{FromAccount: "a", ToAccount: "b", FromCurrency: "INR", ToCurrency: "INR", AmountMinor: 70000, FeeMinor: 500})
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	id := Identity(p, day)
	if len(id) != 64 || id != Identity(p, time.Date(2026, 11, 16, 23, 30, 0, 0, time.UTC)) {
		t.Fatalf("identity %q is not stable within the day", id)
	}
	again, _ := Build(Spec{FromAccount: "a", ToAccount: "b", FromCurrency: "INR", ToCurrency: "INR", AmountMinor: 70000, FeeMinor: 500})
	if Identity(again, day) != id {
		t.Fatal("rebuilding the same spec must give the same identity")
	}
	variants := []Spec{
		{FromAccount: "b", ToAccount: "a", FromCurrency: "INR", ToCurrency: "INR", AmountMinor: 70000, FeeMinor: 500},
		{FromAccount: "a", ToAccount: "b", FromCurrency: "INR", ToCurrency: "INR", AmountMinor: 70000},
		{FromAccount: "a", ToAccount: "b", FromCurrency: "INR", ToCurrency: "INR", AmountMinor: 70001, FeeMinor: 500},
		{FromAccount: "a", ToAccount: "b", FromCurrency: "INR", ToCurrency: "USD", AmountMinor: 70000, ToAmountMinor: i64(840), FeeMinor: 500},
	}
	for _, v := range variants {
		q, err := Build(v)
		if err != nil {
			t.Fatal(err)
		}
		if Identity(q, day) == id {
			t.Fatalf("variant %+v collides", v)
		}
	}
	if Identity(p, day.AddDate(0, 0, 1)) == id {
		t.Fatal("another day is another transfer")
	}
}

func TestMatchLegs(t *testing.T) {
	d := func(day int) time.Time { return time.Date(2026, 11, day, 0, 0, 0, 0, time.UTC) }
	items := []Candidate{
		{"out1", "bank", ledger.Outflow, 50000, "INR", d(3)},
		{"in1", "wallet", ledger.Inflow, 50000, "INR", d(3)},
		{"out2", "bank", ledger.Outflow, 20100, "INR", d(5)},  // fee of 1.00 inside the debit
		{"in2", "savings", ledger.Inflow, 20000, "INR", d(6)}, // posts a day later
		{"out3", "bank", ledger.Outflow, 10000, "USD", d(10)},
		{"in3", "inr", ledger.Inflow, 835000, "INR", d(11)}, // 100 USD at 83.5
		{"exp", "bank", ledger.Outflow, 999, "INR", d(3)},   // plain expense
		{"inc", "bank", ledger.Inflow, 50000, "INR", d(3)},  // same account as out1: never a pair
		{"neg", "wallet", ledger.Inflow, -5, "INR", d(3)},
	}
	t.Run("exact only by default", func(t *testing.T) {
		got := MatchLegs(items, MatchOptions{})
		if len(got) != 1 || got[0] != (Match{OutID: "out1", InID: "in1"}) {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("fees and days apart", func(t *testing.T) {
		got := MatchLegs(items, MatchOptions{MaxDaysApart: 1, MaxFeeMinor: 200})
		if len(got) != 2 || got[0] != (Match{OutID: "out1", InID: "in1"}) || got[1] != (Match{OutID: "out2", InID: "in2", FeeMinor: 100, DaysApart: 1}) {
			t.Fatalf("%+v", got)
		}
		if got = MatchLegs(items, MatchOptions{MaxDaysApart: 1, MaxFeeMinor: 50}); len(got) != 1 {
			t.Fatalf("fee above the cap must not match: %+v", got)
		}
		if got = MatchLegs(items, MatchOptions{MaxDaysApart: 0, MaxFeeMinor: 200}); len(got) != 1 {
			t.Fatalf("a day apart must not match: %+v", got)
		}
	})
	t.Run("cross-currency with a rate", func(t *testing.T) {
		rate := func(from, to string) (*big.Rat, bool) {
			if from == "USD" && to == "INR" {
				return rat("83.4"), true // the statement used 83.5: 0.12 % off
			}
			return nil, false
		}
		got := MatchLegs(items, MatchOptions{MaxDaysApart: 2, Rate: rate, ToleranceBP: 50})
		if len(got) != 2 || got[1].OutID != "out3" || got[1].InID != "in3" || got[1].Rate == nil || got[1].Rate.Cmp(rat("83.5")) != 0 || got[1].DaysApart != 1 {
			t.Fatalf("%+v", got)
		}
		if got = MatchLegs(items, MatchOptions{MaxDaysApart: 2, Rate: rate, ToleranceBP: 5}); len(got) != 1 {
			t.Fatalf("outside tolerance must not match: %+v", got)
		}
		if got = MatchLegs(items, MatchOptions{MaxDaysApart: 2, ToleranceBP: 50}); len(got) != 1 {
			t.Fatalf("no rate source, no cross-currency match: %+v", got)
		}
	})
	t.Run("each leg once, exact beats fee, deterministic", func(t *testing.T) {
		amb := []Candidate{
			{"o-b", "x", ledger.Outflow, 1050, "INR", d(1)},
			{"o-a", "x", ledger.Outflow, 1000, "INR", d(1)},
			{"i-1", "y", ledger.Inflow, 1000, "INR", d(1)},
			{"i-2", "z", ledger.Inflow, 1000, "INR", d(2)},
		}
		got := MatchLegs(amb, MatchOptions{MaxDaysApart: 3, MaxFeeMinor: 100})
		if len(got) != 2 || got[0] != (Match{OutID: "o-a", InID: "i-1"}) || got[1] != (Match{OutID: "o-b", InID: "i-2", FeeMinor: 50, DaysApart: 1}) {
			t.Fatalf("%+v", got)
		}
		// Reversed input order gives the same pairs.
		rev := []Candidate{amb[3], amb[2], amb[1], amb[0]}
		if again := MatchLegs(rev, MatchOptions{MaxDaysApart: 3, MaxFeeMinor: 100}); len(again) != 2 || again[0] != got[0] || again[1] != got[1] {
			t.Fatalf("order-dependent: %+v", again)
		}
	})
	if MatchLegs(nil, MatchOptions{}) != nil {
		t.Fatal("nil in, nil out")
	}
}

// FuzzBuild checks that Build never panics and that every pair it returns
// satisfies the pairing rules.
func FuzzBuild(f *testing.F) {
	f.Add("a", "b", "INR", "USD", int64(70000), int64(840), true, "0.012", int64(500))
	f.Add("a", "a", "INR", "INR", int64(0), int64(0), false, "", int64(-1))
	f.Add("a", "b", "JPY", "KWD", money.MaxMinor, money.MaxMinor, false, "1e30", money.MaxMinor)
	f.Add("a", "b", "USD", "INR", int64(1), int64(1), false, "-3/7", int64(0))
	f.Fuzz(func(t *testing.T, from, to, fromCur, toCur string, amount, toAmount int64, useTo bool, rateS string, fee int64) {
		s := Spec{FromAccount: from, ToAccount: to, FromCurrency: fromCur, ToCurrency: toCur, AmountMinor: amount, FeeMinor: fee}
		if useTo {
			s.ToAmountMinor = &toAmount
		}
		if r, ok := new(big.Rat).SetString(rateS); ok {
			s.Rate = r
		}
		p, err := Build(s)
		if err != nil {
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("untyped error %v", err)
			}
			return
		}
		if p.From.AccountID == p.To.AccountID || p.From.Direction != ledger.Outflow || p.To.Direction != ledger.Inflow {
			t.Fatalf("legs: %+v", p)
		}
		if p.From.AmountMinor <= 0 || p.To.AmountMinor <= 0 || p.From.AmountMinor > money.MaxMinor || p.To.AmountMinor > money.MaxMinor {
			t.Fatalf("amounts: %+v", p)
		}
		if p.From.Currency == p.To.Currency && (p.From.AmountMinor != p.To.AmountMinor || p.Rate != nil) {
			t.Fatalf("same currency must move the same amount without a rate: %+v", p)
		}
		if p.From.Currency != p.To.Currency && (p.Rate == nil || p.Rate.Sign() <= 0) {
			t.Fatalf("cross currency needs a positive rate: %+v", p)
		}
		var feeMinor int64
		if p.Fee != nil {
			feeMinor = p.Fee.AmountMinor
			if feeMinor <= 0 || p.Fee.Currency != p.From.Currency || p.Fee.AccountID != p.From.AccountID {
				t.Fatalf("fee leg: %+v", p)
			}
		}
		if p.TotalDebitMinor != p.From.AmountMinor+feeMinor || p.TotalDebitMinor > money.MaxMinor {
			t.Fatalf("total debit: %+v", p)
		}
		if err := Validate(p.From, p.To, 0); err != nil {
			t.Fatalf("a built pair validates: %v", err)
		}
		first, again := Identity(p, time.Time{}), Identity(Pair{From: p.From, To: p.To, Fee: p.Fee}, time.Time{})
		if first != again || len(first) != 64 {
			t.Fatal("identity must be deterministic and depend on the legs only")
		}
	})
}
