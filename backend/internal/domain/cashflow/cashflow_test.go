package cashflow

import (
	"errors"
	"math"
	"math/rand"
	"reflect"
	"testing"
	"time"

	"montra/backend/internal/domain/money"
)

var today = time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)

func day(n int) time.Time { return today.AddDate(0, 0, n) }

func item(key string, d int, dir, acct string, amount int64) Item {
	return Item{Key: key, Date: day(d), Direction: dir, Account: acct, Amount: amount, Known: true, Currency: "INR"}
}

func transfer(key string, d int, from, to string, amount int64) Item {
	it := item(key, d, Transfer, from, amount)
	it.ToAccount = to
	return it
}

func mustProject(t *testing.T, in Input) *Result {
	t.Helper()
	res, err := Project(in)
	if err != nil {
		t.Fatalf("Project: %v", err)
	}
	return res
}

func series(t *testing.T, res *Result, id string) AccountSeries {
	t.Helper()
	for _, s := range res.Accounts {
		if s.Account == id {
			return s
		}
	}
	t.Fatalf("no series for %s", id)
	return AccountSeries{}
}

func excludedReason(res *Result, key string) string {
	for _, e := range res.Excluded {
		if e.Key == key {
			return e.Reason
		}
	}
	return ""
}

// checkBalances proves the acceptance rule: the balance on any day equals
// the opening balance plus the counted effects up to that day, to the
// minor unit, and every item is in exactly one of Counted and Excluded.
func checkBalances(t *testing.T, in Input, res *Result) {
	t.Helper()
	if len(res.Counted)+len(res.Excluded) != len(in.Items) {
		t.Fatalf("counted %d + excluded %d != items %d", len(res.Counted), len(res.Excluded), len(in.Items))
	}
	seen := map[int]bool{}
	for _, c := range res.Counted {
		if seen[c.Index] {
			t.Fatalf("item %d counted twice", c.Index)
		}
		seen[c.Index] = true
		if c.Date.Before(res.Today) || c.Date.After(res.End) {
			t.Fatalf("counted item %d dated %s outside the forecast", c.Index, c.Date)
		}
	}
	for _, e := range res.Excluded {
		if seen[e.Index] {
			t.Fatalf("item %d both counted and excluded", e.Index)
		}
		seen[e.Index] = true
	}
	if len(res.Accounts) != len(in.Accounts) {
		t.Fatalf("series %d != accounts %d", len(res.Accounts), len(in.Accounts))
	}
	for i, a := range in.Accounts {
		s := res.Accounts[i]
		if len(s.Days) != in.Horizon+1 {
			t.Fatalf("%s: %d days, want %d", a.ID, len(s.Days), in.Horizon+1)
		}
		low, lowest := 0, s.Days[0]
		for d, p := range s.Days {
			want := a.Opening
			for _, c := range res.Counted {
				if c.Date.After(p.Date) {
					continue
				}
				for _, e := range c.Effects {
					if e.Account == a.ID {
						want += e.Delta
					}
				}
			}
			if p.Balance != want {
				t.Fatalf("%s day %d: balance %d, want opening + items = %d", a.ID, d, p.Balance, want)
			}
			if wantLow := !a.Liability && p.Balance < a.Buffer; p.Low != wantLow {
				t.Fatalf("%s day %d: low %v, want %v", a.ID, d, p.Low, wantLow)
			}
			if p.Low {
				low++
			}
			if p.Balance < lowest.Balance {
				lowest = p
			}
		}
		if s.LowDays != low {
			t.Fatalf("%s: low days %d, want %d", a.ID, s.LowDays, low)
		}
		if s.Lowest != lowest {
			t.Fatalf("%s: lowest %+v, want %+v", a.ID, s.Lowest, lowest)
		}
		if s.Closing != s.Days[len(s.Days)-1].Balance {
			t.Fatalf("%s: closing %d != last day %d", a.ID, s.Closing, s.Days[len(s.Days)-1].Balance)
		}
		n := 0
		for _, st := range s.Stretches {
			n += st.Days
			if daysBetween(st.From, st.To)+1 != st.Days {
				t.Fatalf("%s: stretch %+v days mismatch", a.ID, st)
			}
		}
		if n != low {
			t.Fatalf("%s: stretches cover %d days, low days %d", a.ID, n, low)
		}
	}
}

func TestProjectDailyBalances(t *testing.T) {
	in := Input{Today: today, Horizon: 30, Accounts: []Account{
		{ID: "bank", Currency: "INR", Opening: 50_000_00, Buffer: 5_000_00, Spending: true},
		{ID: "savings", Currency: "INR", Opening: 200_000_00},
		{ID: "card", Currency: "INR", Opening: -12_345_67, Liability: true},
	}, Items: []Item{
		item("bill:rent", 4, Out, "bank", 20_000_00),
		item("sub:music", 9, Out, "bank", 119_00),
		item("rule:salary", 10, In, "bank", 85_000_00),
		transfer("card_due:c1", 12, "bank", "card", 12_345_67),
		transfer("rule:sweep", 12, "bank", "savings", 10_000_00),
	}}
	res := mustProject(t, in)
	checkBalances(t, in, res)

	bank := series(t, res, "bank")
	for _, c := range []struct {
		day  int
		want int64
	}{{0, 50_000_00}, {3, 50_000_00}, {4, 30_000_00}, {9, 29_881_00}, {10, 114_881_00}, {12, 92_535_33}, {30, 92_535_33}} {
		if got := bank.Days[c.day].Balance; got != c.want {
			t.Errorf("bank day %d = %d, want %d", c.day, got, c.want)
		}
	}
	if bank.Lowest.Balance != 29_881_00 || !bank.Lowest.Date.Equal(day(9)) {
		t.Errorf("bank lowest = %+v", bank.Lowest)
	}
	if bank.LowDays != 0 || res.LowDays != 0 || res.FirstLowOn != nil {
		t.Errorf("no low day expected: %d / %d / %v", bank.LowDays, res.LowDays, res.FirstLowOn)
	}
	// R3: a transfer moves the same amount between two lines on the same day.
	card := series(t, res, "card")
	if card.Days[11].Balance != -12_345_67 || card.Days[12].Balance != 0 || card.Days[12].Change != 12_345_67 {
		t.Errorf("card around the due date: %+v %+v", card.Days[11], card.Days[12])
	}
	if card.LowDays != 0 || card.Buffer != 0 {
		t.Errorf("a liability has no buffer and no low days: %+v", card)
	}
	sav := series(t, res, "savings")
	if sav.Days[12].Balance != 210_000_00 {
		t.Errorf("savings after the sweep = %d", sav.Days[12].Balance)
	}
	// The currency total is the asset accounts only; a transfer between two
	// of them leaves it unchanged, the card payment lowers it.
	if len(res.Currencies) != 1 || res.Currencies[0].Currency != "INR" {
		t.Fatalf("currencies = %+v", res.Currencies)
	}
	tot := res.Currencies[0].Days
	if tot[0].Balance != 250_000_00 || tot[12].Balance != 92_535_33+210_000_00 || tot[12].Change != -12_345_67 {
		t.Errorf("currency totals: day0 %+v day12 %+v", tot[0], tot[12])
	}
}

func TestOverdueCountsToday(t *testing.T) {
	in := Input{Today: today, Horizon: 30, Accounts: []Account{{ID: "bank", Currency: "INR", Opening: 10_000_00, Spending: true}},
		Items: []Item{item("bill:power", -6, Out, "bank", 1_800_50)}}
	res := mustProject(t, in)
	checkBalances(t, in, res)
	if len(res.Counted) != 1 || !res.Counted[0].Overdue || !res.Counted[0].Date.Equal(today) {
		t.Fatalf("overdue bill should count today: %+v", res.Counted)
	}
	if got := series(t, res, "bank").Days[0].Balance; got != 8_199_50 {
		t.Errorf("today's balance = %d, want 819950", got)
	}
	if res.Safe[0].Outflows != 1_800_50 || res.Safe[0].Amount != 8_199_50 {
		t.Errorf("safe to spend counts the overdue bill: %+v", res.Safe[0])
	}
}

func TestExclusionsAndDuplicates(t *testing.T) {
	unknown := item("bill:water", 3, Out, "bank", 0)
	unknown.Known = false
	usd := item("sub:cloud", 5, Out, "bank", 20_00)
	usd.Currency = "USD"
	off := item("planned:fees", 6, Out, "bank", 40_000_00)
	off.Off = true
	in := Input{Today: today, Horizon: 30, Accounts: []Account{
		{ID: "bank", Currency: "INR", Opening: 100_000_00, Spending: true},
		{ID: "usd", Currency: "USD", Opening: 500_00, Spending: true},
	}, Items: []Item{
		item("bill:rent:2026-11-25", 4, Out, "bank", 20_000_00),
		item("bill:rent:2026-11-25", 4, Out, "bank", 20_000_00), // the same bill from its rule: once
		unknown,
		item("emi:l1", 7, Out, "", 9_000_00),
		item("emi:l2", 7, Out, "closed", 9_000_00),
		usd,
		off,
		item("rule:gym", 31, Out, "bank", 1_000_00),
		item("bad:zero", 2, Out, "bank", 0),
		item("bad:dir", 2, "sideways", "bank", 5),
		transfer("rule:self", 2, "bank", "bank", 5_00),
		transfer("rule:fx", 2, "bank", "usd", 5_00),
		transfer("rule:gone", 2, "bank", "closed", 5_00),
		transfer("rule:nowhere", 2, "bank", "", 5_00),
	}}
	res := mustProject(t, in)
	checkBalances(t, in, res)
	if len(res.Counted) != 1 || res.Counted[0].Index != 0 {
		t.Fatalf("only the first rent item counts: %+v", res.Counted)
	}
	for key, want := range map[string]string{
		"bill:water": ReasonAmountUnknown, "emi:l1": ReasonNoAccount, "emi:l2": ReasonAccountInactive, "sub:cloud": ReasonCurrencyMismatch,
		"planned:fees": ReasonSwitchedOff, "rule:gym": ReasonAfterHorizon, "bad:zero": ReasonInvalid, "bad:dir": ReasonInvalid,
		"rule:self": ReasonSameAccount, "rule:fx": ReasonCurrencyMismatch, "rule:gone": ReasonAccountInactive, "rule:nowhere": ReasonNoAccount,
		"bill:rent:2026-11-25": ReasonDuplicate,
	} {
		if got := excludedReason(res, key); got != want {
			t.Errorf("%s excluded as %q, want %q", key, got, want)
		}
	}
	if got := series(t, res, "bank").Closing; got != 80_000_00 {
		t.Errorf("closing = %d: the rent must be counted exactly once", got)
	}
	// Currencies stay separate (R3).
	if len(res.Currencies) != 2 || res.Currencies[1].Currency != "USD" || res.Currencies[1].Days[30].Balance != 500_00 {
		t.Errorf("currencies: %+v", res.Currencies)
	}
	if len(res.Safe) != 2 || res.Safe[0].Currency != "INR" || res.Safe[1].Currency != "USD" || res.Safe[1].Amount != 500_00 {
		t.Errorf("safe to spend per currency: %+v", res.Safe)
	}
}

func TestLastDayIsInsideHorizon(t *testing.T) {
	in := Input{Today: today, Horizon: 30, Accounts: []Account{{ID: "bank", Currency: "INR", Opening: 100}},
		Items: []Item{item("a", 30, Out, "bank", 40), item("b", 31, Out, "bank", 40)}}
	res := mustProject(t, in)
	checkBalances(t, in, res)
	if !res.End.Equal(day(30)) || series(t, res, "bank").Days[30].Balance != 60 || excludedReason(res, "b") != ReasonAfterHorizon {
		t.Fatalf("day 30 is the last day: end %s, %+v", res.End, res.Excluded)
	}
}

func TestLowDaysAndStretches(t *testing.T) {
	in := Input{Today: today, Horizon: 30, Accounts: []Account{
		{ID: "bank", Currency: "INR", Opening: 10_000_00, Buffer: 5_000_00, Spending: true},
		{ID: "wallet", Currency: "INR", Opening: 100_00, Buffer: 500_00},
		{ID: "loan", Currency: "INR", Opening: -900_000_00, Buffer: 1, Liability: true},
	}, Items: []Item{
		item("rent", 2, Out, "bank", 6_000_00),    // 4,000: low from day 2
		item("pay", 5, In, "bank", 2_000_00),      // 6,000: back above on day 5
		item("emi", 9, Out, "bank", 7_000_00),     // −1,000: low from day 9
		item("salary", 12, In, "bank", 50_000_00), // recovers on day 12
	}}
	res := mustProject(t, in)
	checkBalances(t, in, res)
	bank := series(t, res, "bank")
	want := []Stretch{
		{From: day(2), To: day(4), Days: 3, Lowest: 4_000_00, LowestOn: day(2)},
		{From: day(9), To: day(11), Days: 3, Lowest: -1_000_00, LowestOn: day(9)},
	}
	if !reflect.DeepEqual(bank.Stretches, want) {
		t.Errorf("stretches = %+v\nwant %+v", bank.Stretches, want)
	}
	if bank.LowDays != 6 || bank.Lowest.Balance != -1_000_00 || !bank.Lowest.Date.Equal(day(9)) {
		t.Errorf("bank low days %d lowest %+v", bank.LowDays, bank.Lowest)
	}
	// The wallet is under its buffer on every day, the loan never is.
	if w := series(t, res, "wallet"); w.LowDays != 31 || len(w.Stretches) != 1 || w.Stretches[0].Days != 31 {
		t.Errorf("wallet: %+v", w.Stretches)
	}
	if l := series(t, res, "loan"); l.LowDays != 0 || l.Buffer != 0 {
		t.Errorf("a liability is never low: %+v", l)
	}
	// Days on which any account is low: all 31 (the wallet).
	if res.LowDays != 31 || res.FirstLowOn == nil || !res.FirstLowOn.Equal(today) {
		t.Errorf("low days %d first %v", res.LowDays, res.FirstLowOn)
	}
	// A balance exactly on the buffer is not low.
	in2 := Input{Today: today, Horizon: 3, Accounts: []Account{{ID: "a", Currency: "INR", Opening: 500, Buffer: 500}},
		Items: []Item{item("x", 2, Out, "a", 1)}}
	a := series(t, mustProject(t, in2), "a")
	if a.Days[0].Low || a.Days[1].Low || !a.Days[2].Low || !a.Days[3].Low {
		t.Errorf("exactly on the buffer is not low: %+v", a.Days)
	}
}

// TestSafeToSpendWorkedExamples are the R5 worked examples.
func TestSafeToSpendWorkedExamples(t *testing.T) {
	accounts := []Account{
		{ID: "bank", Currency: "INR", Opening: 50_000_00, Buffer: 5_000_00, Spending: true},
		{ID: "cash", Currency: "INR", Opening: 2_500_00, Buffer: 500_00, Spending: true},
		{ID: "savings", Currency: "INR", Opening: 300_000_00, Buffer: 100_000_00},
		{ID: "card", Currency: "INR", Opening: -8_000_00, Liability: true, Spending: true},
	}
	t.Run("up to the next income", func(t *testing.T) {
		// 50,000 + 2,500 − (rent 20,000 + music 119 + card due 8,000 + to
		// savings 5,000) − buffers 5,500 = 13,881. The EMI on salary day
		// and the items after it are not counted.
		in := Input{Today: today, Horizon: 30, Accounts: accounts, Items: []Item{
			item("rent", 4, Out, "bank", 20_000_00),
			item("music", 6, Out, "bank", 119_00),
			transfer("card_due", 7, "bank", "card", 8_000_00),
			transfer("to_savings", 8, "bank", "savings", 5_000_00),
			transfer("to_cash", 8, "bank", "cash", 1_000_00), // between spending accounts: nothing leaves
			item("savings_fee", 9, Out, "savings", 999_00),   // not a spending account
			item("salary", 10, In, "bank", 85_000_00),
			item("emi", 10, Out, "bank", 12_000_00),
			item("insurance", 20, Out, "bank", 15_000_00),
		}}
		res := mustProject(t, in)
		checkBalances(t, in, res)
		s := res.Safe[0]
		if s.Balance != 52_500_00 || s.Outflows != 33_119_00 || s.Buffers != 5_500_00 || s.Amount != 13_881_00 || s.Short {
			t.Fatalf("safe to spend = %+v", s)
		}
		if s.NextIncomeOn == nil || !s.NextIncomeOn.Equal(day(10)) || s.NoIncomeInHorizon || !s.WindowTo.Equal(day(9)) || !s.Before.Equal(day(10)) {
			t.Errorf("window: %+v", s)
		}
		if !reflect.DeepEqual(s.Accounts, []string{"bank", "cash"}) {
			t.Errorf("a liability is never a spending account: %v", s.Accounts)
		}
		var keys []string
		var sum int64
		for _, it := range s.Items {
			keys = append(keys, res.Counted[it.Counted].Key)
			sum += it.Amount
		}
		if !reflect.DeepEqual(keys, []string{"rent", "music", "card_due", "to_savings"}) || sum != s.Outflows {
			t.Errorf("counted items %v sum %d", keys, sum)
		}
		if s.Amount != s.Balance-s.Outflows-s.Buffers {
			t.Errorf("formula does not hold: %+v", s)
		}
	})
	t.Run("no income in the horizon", func(t *testing.T) {
		in := Input{Today: today, Horizon: 30, Accounts: accounts, Items: []Item{
			item("rent", 4, Out, "bank", 20_000_00),
			item("insurance", 30, Out, "bank", 15_000_00),
			item("salary", 31, In, "bank", 85_000_00), // after the horizon
		}}
		s := mustProject(t, in).Safe[0]
		if !s.NoIncomeInHorizon || s.NextIncomeOn != nil || !s.WindowTo.Equal(day(30)) || !s.Before.Equal(day(30)) {
			t.Fatalf("window should be the horizon: %+v", s)
		}
		if s.Outflows != 35_000_00 || s.Amount != 12_000_00 {
			t.Errorf("safe to spend = %+v", s)
		}
	})
	t.Run("short before the next income", func(t *testing.T) {
		in := Input{Today: today, Horizon: 30, Accounts: accounts, Items: []Item{
			item("rent", 4, Out, "bank", 20_000_00),
			item("fees", 6, Out, "bank", 40_000_00),
			item("salary", 10, In, "bank", 85_000_00),
		}}
		s := mustProject(t, in).Safe[0]
		// 52,500 − 60,000 − 5,500 = −13,000: "Short by 13,000 before day 10".
		if !s.Short || s.ShortBy != 13_000_00 || s.Amount != -13_000_00 || !s.Before.Equal(day(10)) {
			t.Fatalf("shortfall = %+v", s)
		}
	})
	t.Run("income expected today is not counted", func(t *testing.T) {
		late := item("salary_late", -2, In, "bank", 85_000_00)
		in := Input{Today: today, Horizon: 30, Accounts: accounts, Items: []Item{
			late,
			item("refund_today", 0, In, "cash", 300_00),
			item("rent", 4, Out, "bank", 20_000_00),
			item("salary_next", 28, In, "bank", 85_000_00),
		}}
		res := mustProject(t, in)
		s := res.Safe[0]
		if s.NextIncomeOn == nil || !s.NextIncomeOn.Equal(day(28)) || s.Outflows != 20_000_00 || s.Amount != 27_000_00 {
			t.Fatalf("money expected today is not the next income and is not spendable: %+v", s)
		}
		if len(s.IncomeNotCounted) != 2 || res.Counted[s.IncomeNotCounted[0]].Key != "salary_late" {
			t.Errorf("income not counted: %+v", s.IncomeNotCounted)
		}
	})
	t.Run("a transfer into the spending accounts is the next income", func(t *testing.T) {
		in := Input{Today: today, Horizon: 30, Accounts: accounts, Items: []Item{
			item("rent", 4, Out, "bank", 20_000_00),
			transfer("from_savings", 5, "savings", "bank", 10_000_00),
			item("fees", 6, Out, "bank", 40_000_00),
		}}
		s := mustProject(t, in).Safe[0]
		if s.NextIncomeOn == nil || !s.NextIncomeOn.Equal(day(5)) || s.Outflows != 20_000_00 || s.Amount != 27_000_00 {
			t.Fatalf("safe to spend = %+v", s)
		}
	})
	t.Run("no spending accounts", func(t *testing.T) {
		in := Input{Today: today, Horizon: 30, Accounts: []Account{{ID: "savings", Currency: "INR", Opening: 5}}}
		if s := mustProject(t, in).Safe; len(s) != 0 {
			t.Fatalf("no spending account, no figure: %+v", s)
		}
	})
}

// TestSwitchingOffChangesOnlyLaterDays is the R6 acceptance rule.
func TestSwitchingOffChangesOnlyLaterDays(t *testing.T) {
	base := Input{Today: today, Horizon: 60, Accounts: []Account{
		{ID: "bank", Currency: "INR", Opening: 80_000_00, Buffer: 10_000_00, Spending: true},
		{ID: "savings", Currency: "INR", Opening: 10_000_00},
	}, Items: []Item{
		item("rent", 4, Out, "bank", 20_000_00),
		transfer("sweep", 17, "bank", "savings", 30_000_00),
		item("salary", 40, In, "bank", 90_000_00),
	}}
	before := mustProject(t, base)
	off := base
	off.Items = append([]Item(nil), base.Items...)
	off.Items[1].Off = true
	after := mustProject(t, off)
	checkBalances(t, off, after)
	for _, id := range []string{"bank", "savings"} {
		b, a := series(t, before, id), series(t, after, id)
		delta := int64(30_000_00)
		if id == "savings" {
			delta = -delta
		}
		for d := range b.Days {
			want := b.Days[d].Balance
			if d >= 17 {
				want += delta
			}
			if a.Days[d].Balance != want {
				t.Fatalf("%s day %d: %d, want %d", id, d, a.Days[d].Balance, want)
			}
		}
	}
	if excludedReason(after, "sweep") != ReasonSwitchedOff {
		t.Errorf("switched-off item should be listed: %+v", after.Excluded)
	}
}

func TestInputErrors(t *testing.T) {
	a := []Account{{ID: "bank", Currency: "INR"}}
	for name, c := range map[string]struct {
		in   Input
		want error
	}{
		"no horizon":        {Input{Today: today, Horizon: 0, Accounts: a}, ErrHorizon},
		"long horizon":      {Input{Today: today, Horizon: 367, Accounts: a}, ErrHorizon},
		"duplicate account": {Input{Today: today, Horizon: 30, Accounts: append(a, a[0])}, ErrDuplicateAccount},
		"empty account id":  {Input{Today: today, Horizon: 30, Accounts: []Account{{Currency: "INR"}}}, ErrDuplicateAccount},
		"negative buffer":   {Input{Today: today, Horizon: 30, Accounts: []Account{{ID: "b", Currency: "INR", Buffer: -1}}}, ErrBuffer},
		"overflow": {Input{Today: today, Horizon: 30, Accounts: []Account{{ID: "b", Currency: "INR", Opening: math.MaxInt64 - 5}},
			Items: []Item{{Key: "x", Date: today, Direction: In, Account: "b", Amount: 10, Known: true, Currency: "INR"}}}, money.ErrOverflow},
	} {
		if _, err := Project(c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
	}
	// No accounts and no items is an empty forecast, not an error.
	res := mustProject(t, Input{Today: today, Horizon: 30})
	if len(res.Accounts) != 0 || len(res.Currencies) != 0 || len(res.Safe) != 0 || res.Accounts == nil || res.Counted == nil {
		t.Errorf("empty forecast: %+v", res)
	}
}

func TestDeterministic(t *testing.T) {
	in := randomInput(rand.New(rand.NewSource(7)))
	a, b := mustProject(t, in), mustProject(t, in)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("the same input must give the same forecast (R1)")
	}
}

func TestTimeOfDayIsIgnored(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	it := item("rent", 0, Out, "bank", 100)
	it.Date = time.Date(2026, 11, 25, 23, 59, 0, 0, ist) // the 25th, whatever the zone
	in := Input{Today: time.Date(2026, 11, 21, 23, 30, 0, 0, ist), Horizon: 10, Accounts: []Account{{ID: "bank", Currency: "INR", Opening: 500}},
		Items: []Item{it}}
	res := mustProject(t, in)
	if !res.Today.Equal(today) || !res.Counted[0].Date.Equal(day(4)) {
		t.Fatalf("days are calendar days: today %s item %s", res.Today, res.Counted[0].Date)
	}
}

func randomInput(r *rand.Rand) Input {
	curs := []string{"INR", "USD"}
	in := Input{Today: today, Horizon: []int{30, 60, 90}[r.Intn(3)]}
	ids := []string{""}
	for i := 0; i < 1+r.Intn(5); i++ {
		id := string(rune('a' + i))
		ids = append(ids, id)
		in.Accounts = append(in.Accounts, Account{ID: id, Currency: curs[r.Intn(2)], Opening: r.Int63n(2_000_000) - 500_000,
			Buffer: r.Int63n(100_000), Liability: r.Intn(4) == 0, Spending: r.Intn(2) == 0})
	}
	ids = append(ids, "gone")
	dirs := []string{In, Out, Transfer, "x"}
	for i := 0; i < r.Intn(40); i++ {
		in.Items = append(in.Items, Item{Key: string(rune('A' + r.Intn(30))), Date: day(r.Intn(110) - 10), Direction: dirs[r.Intn(4)],
			Account: ids[r.Intn(len(ids))], ToAccount: ids[r.Intn(len(ids))], Amount: r.Int63n(300_000) - 10, Known: r.Intn(8) != 0,
			Currency: curs[r.Intn(2)], Off: r.Intn(10) == 0})
	}
	return in
}

// TestRandomInvariants checks the balance, exclusion and safe-to-spend
// invariants on many random forecasts.
func TestRandomInvariants(t *testing.T) {
	r := rand.New(rand.NewSource(20261121))
	for n := 0; n < 500; n++ {
		in := randomInput(r)
		res := mustProject(t, in)
		checkBalances(t, in, res)
		checkSafe(t, in, res)
	}
}

func checkSafe(t *testing.T, in Input, res *Result) {
	t.Helper()
	for _, s := range res.Safe {
		var bal, buf int64
		set := map[string]bool{}
		for _, a := range in.Accounts {
			if a.Spending && !a.Liability && a.Currency == s.Currency {
				bal, buf = bal+a.Opening, buf+a.Buffer
				set[a.ID] = true
			}
		}
		if s.Balance != bal || s.Buffers != buf || len(s.Accounts) != len(set) {
			t.Fatalf("safe %s: balance %d buffers %d, want %d %d", s.Currency, s.Balance, s.Buffers, bal, buf)
		}
		var out int64
		for _, c := range res.Counted {
			var net int64
			for _, e := range c.Effects {
				if set[e.Account] {
					net += e.Delta
				}
			}
			if net > 0 && c.Date.After(res.Today) && (s.NextIncomeOn == nil || c.Date.Before(*s.NextIncomeOn)) {
				t.Fatalf("safe %s: income on %s is before the reported next income %v", s.Currency, c.Date, s.NextIncomeOn)
			}
			if net < 0 && !c.Date.After(s.WindowTo) {
				out += -net
			}
		}
		if s.Outflows != out || s.Amount != bal-out-buf || s.Short != (s.Amount < 0) || (s.Short && s.ShortBy != -s.Amount) {
			t.Fatalf("safe %s: %+v, want outflows %d", s.Currency, s, out)
		}
		if s.NoIncomeInHorizon != (s.NextIncomeOn == nil) || (s.NoIncomeInHorizon && !s.WindowTo.Equal(res.End)) {
			t.Fatalf("safe %s window: %+v", s.Currency, s)
		}
	}
}

func FuzzProject(f *testing.F) {
	f.Add(int64(1), int64(50_000_00), int64(20_000_00), 4, 30)
	f.Add(int64(2), int64(-5), int64(1), -3, 90)
	f.Add(int64(3), int64(math.MaxInt64), int64(math.MaxInt64), 0, 1)
	f.Fuzz(func(t *testing.T, seed, opening, amount int64, offset, horizon int) {
		in := randomInput(rand.New(rand.NewSource(seed)))
		in.Horizon = horizon
		if offset > -5000 && offset < 5000 {
			in.Items = append(in.Items, Item{Key: "fuzz", Date: day(offset), Direction: Out, Account: "a", Amount: amount, Known: true,
				Currency: in.Accounts[0].Currency})
		}
		in.Accounts[0].Opening = opening
		res, err := Project(in)
		if err != nil {
			if errors.Is(err, ErrHorizon) || errors.Is(err, money.ErrOverflow) {
				return
			}
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Counted)+len(res.Excluded) != len(in.Items) {
			t.Fatalf("items lost: %d + %d != %d", len(res.Counted), len(res.Excluded), len(in.Items))
		}
		// Switching every counted item off leaves every balance at its opening.
		off := in
		off.Items = append([]Item(nil), in.Items...)
		for i := range off.Items {
			off.Items[i].Off = true
		}
		flat, err := Project(off)
		if err != nil {
			t.Fatalf("all off: %v", err)
		}
		for i, s := range flat.Accounts {
			if len(flat.Counted) != 0 || s.Closing != in.Accounts[i].Opening || s.Lowest.Balance != in.Accounts[i].Opening {
				t.Fatalf("all off should be flat: %+v", s)
			}
		}
	})
}
