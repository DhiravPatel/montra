package transfer

import (
	"errors"
	"slices"
	"testing"
	"time"

	"montra/backend/internal/domain/ledger"
)

func cday(day int) time.Time { return time.Date(2026, 11, day, 0, 0, 0, 0, time.UTC) }

func expense(id, acct string, amount int64, day int) ConvLeg {
	return ConvLeg{ID: id, AccountID: acct, AccountName: acct, Type: ledger.TypeExpense, Direction: ledger.Outflow, Status: ledger.StatusPosted,
		AmountMinor: amount, Currency: "INR", Date: cday(day), AccountActive: true}
}

func income(id, acct string, amount int64, day int) ConvLeg {
	l := expense(id, acct, amount, day)
	l.Type, l.Direction = ledger.TypeIncome, ledger.Inflow
	return l
}

func TestIneligibility(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*ConvLeg)
		dir  string
		want string
	}{
		{"eligible expense", func(*ConvLeg) {}, ledger.Outflow, ""},
		{"voided", func(l *ConvLeg) { l.Status = ledger.StatusVoided }, ledger.Outflow, IneligibleVoided},
		{"pending", func(l *ConvLeg) { l.Status = ledger.StatusPending }, ledger.Outflow, IneligibleNotPosted},
		{"draft", func(l *ConvLeg) { l.Status = ledger.StatusDraft }, ledger.Outflow, IneligibleNotPosted},
		{"transfer leg", func(l *ConvLeg) { l.Type = ledger.TypeTransfer; l.InTransfer = true }, ledger.Outflow, IneligibleAlreadyTransfer},
		{"transfer fee", func(l *ConvLeg) { l.InTransfer = true }, ledger.Outflow, IneligibleAlreadyTransfer},
		{"group expense", func(l *ConvLeg) { l.Type = ledger.TypeGroupExpense; l.GroupLinked = true }, ledger.Outflow, IneligibleGroupLinked},
		{"settlement", func(l *ConvLeg) { l.Type = ledger.TypeSettlement }, ledger.Outflow, IneligibleGroupLinked},
		{"refund", func(l *ConvLeg) { l.Type, l.Direction = ledger.TypeRefund, ledger.Inflow }, ledger.Inflow, IneligibleType},
		{"adjustment", func(l *ConvLeg) { l.Type = ledger.TypeAdjustment }, ledger.Outflow, IneligibleType},
		{"opening balance", func(l *ConvLeg) { l.Type = ledger.TypeOpeningBalance }, ledger.Outflow, IneligibleType},
		{"expense as the inflow", func(*ConvLeg) {}, ledger.Inflow, IneligibleDirection},
		{"inactive account", func(l *ConvLeg) { l.AccountActive = false }, ledger.Outflow, IneligibleAccountInactive},
		{"refunded", func(l *ConvLeg) { l.HasRefunds = true }, ledger.Outflow, IneligibleHasRefunds},
		{"subscription payment", func(l *ConvLeg) { l.SubscriptionLinked = true }, ledger.Outflow, IneligibleSubscriptionLinked},
		{"goal contribution", func(l *ConvLeg) { l.GoalLinked = true }, ledger.Outflow, IneligibleGoalLinked},
		{"recurring", func(l *ConvLeg) { l.RecurringLinked = true }, ledger.Outflow, IneligibleRecurringLinked},
		// The most fundamental reason wins: a voided transfer leg is "voided".
		{"voided transfer leg", func(l *ConvLeg) { l.Status = ledger.StatusVoided; l.InTransfer = true }, ledger.Outflow, IneligibleVoided},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := expense("x", "bank", 100, 1)
			c.mod(&l)
			if got := Ineligibility(l, c.dir); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
	if got := Ineligibility(income("i", "bank", 100, 1), ledger.Inflow); got != "" {
		t.Fatalf("income as the inflow: %q", got)
	}
	if got := Ineligibility(income("i", "bank", 100, 1), ledger.Outflow); got != IneligibleDirection {
		t.Fatalf("income as the outflow: %q", got)
	}
	for _, r := range IneligibleReasons() {
		if r == "" {
			t.Fatal("empty reason")
		}
	}
}

func TestCheckPair(t *testing.T) {
	out, in := expense("o", "bank", 50000, 10), income("i", "savings", 50000, 12)
	if err := CheckPair(out, in, ConvertMaxDaysApart); err != nil {
		t.Fatalf("valid pair: %v", err)
	}
	cases := []struct {
		name         string
		out, in      func() (ConvLeg, ConvLeg)
		code, reason string
		side         string
	}{
		{"swapped legs", func() (ConvLeg, ConvLeg) { return in, out }, nil, CodePairIneligible, IneligibleDirection, "from"},
		{"same transaction", func() (ConvLeg, ConvLeg) { return out, out }, nil, CodeSameAccount, "", ""},
		{"same account", func() (ConvLeg, ConvLeg) { x := in; x.AccountID = "bank"; return out, x }, nil, CodeSameAccount, "", ""},
		{"currency", func() (ConvLeg, ConvLeg) { x := in; x.Currency = "USD"; return out, x }, nil, CodePairCurrencyMismatch, "", ""},
		{"amount", func() (ConvLeg, ConvLeg) { x := in; x.AmountMinor = 49999; return out, x }, nil, CodePairAmountMismatch, "", ""},
		{"dates", func() (ConvLeg, ConvLeg) { x := in; x.Date = cday(18); return out, x }, nil, CodePairIneligible, IneligibleDatesApart, ""},
		{"voided destination", func() (ConvLeg, ConvLeg) { x := in; x.Status = ledger.StatusVoided; return out, x }, nil, CodePairIneligible, IneligibleVoided, "to"},
		{"refunded source", func() (ConvLeg, ConvLeg) { x := out; x.HasRefunds = true; return x, in }, nil, CodePairIneligible, IneligibleHasRefunds, "from"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, i := c.out()
			err := CheckPair(o, i, ConvertMaxDaysApart)
			var pe *PairError
			if !errors.As(err, &pe) || pe.Code != c.code || pe.Reason != c.reason || pe.Side != c.side {
				t.Fatalf("got %v, want %s/%s/%s", err, c.code, c.reason, c.side)
			}
			if pe.Error() == "" {
				t.Fatal("empty message")
			}
		})
	}
	// Exactly the window is allowed; one more day is not.
	edge := in
	edge.Date = cday(17)
	if err := CheckPair(out, edge, ConvertMaxDaysApart); err != nil {
		t.Fatalf("7 days apart: %v", err)
	}
	if err := CheckPair(out, edge, SuggestMaxDaysApart); err == nil {
		t.Fatal("7 days apart is outside the suggestion window")
	}
}

func TestScoreExplainsPairs(t *testing.T) {
	out, in := expense("o", "HDFC Bank", 50000, 10), income("i", "ICICI Savings", 50000, 10)
	s := Score(out, in, 0)
	if !slices.Equal(s.ReasonCodes, []string{ReasonSameAmount, ReasonSameDate, ReasonOnlyCandidate}) || s.Confidence != 860 || s.DaysApart != 0 {
		t.Fatalf("%+v", s)
	}
	out.Description, in.Description = "NEFT TRF TO ICICI XX1234", "NEFT credit"
	out.Imported, in.Imported = true, true
	in.Date = cday(11)
	s = Score(out, in, 2)
	want := []string{ReasonSameAmount, ReasonOneDayApart, ReasonTransferWording, ReasonAccountNamed, ReasonBothImported}
	if !slices.Equal(s.ReasonCodes, want) || s.Confidence != 550+170+80+60+20 || s.DaysApart != 1 {
		t.Fatalf("%+v", s)
	}
	// Everything at once stays below certainty.
	in.Date = cday(10)
	if s = Score(out, in, 0); s.Confidence != maxConfidence {
		t.Fatalf("cap: %+v", s)
	}
	in.Date = cday(13)
	if s = Score(out, in, 1); !slices.Contains(s.ReasonCodes, ReasonWithin3Days) {
		t.Fatalf("3 days: %+v", s)
	}
	in.Date = cday(16)
	if s = Score(out, in, 1); !slices.Contains(s.ReasonCodes, ReasonWithinAWeek) {
		t.Fatalf("6 days: %+v", s)
	}
	for _, code := range s.ReasonCodes {
		if !slices.Contains(ReasonCodes(), code) {
			t.Fatalf("unlisted reason %q", code)
		}
	}
}

func TestWordingAndAccountNames(t *testing.T) {
	for desc, want := range map[string]bool{
		"NEFT TRF TO SAVINGS": true, "IMPS-self": true, "Credit card payment": true, "PAYMENT RECEIVED - THANK YOU": true,
		"Swiggy order": false, "": false, "Transactional alert": false, "Transfer": true,
	} {
		if got := TransferWording(desc); got != want {
			t.Errorf("TransferWording(%q) = %v", desc, got)
		}
	}
	for _, c := range []struct {
		desc, account string
		want          bool
	}{
		{"NEFT TO HDFC SAVINGS", "HDFC Savings", true},
		{"Transfer to savings", "ICICI Savings", false}, // a generic word names no account
		{"Paid card XX4321", "Amex 4321", true},
		{"Coffee", "Amex 4321", false},
		{"Salary", "", false},
		{"My money", "My card", false}, // short words are ignored
	} {
		if got := NamesAccount(c.desc, c.account); got != c.want {
			t.Errorf("NamesAccount(%q, %q) = %v", c.desc, c.account, got)
		}
	}
}

func TestSuggest(t *testing.T) {
	legs := []ConvLeg{
		expense("o1", "bank", 50000, 10),
		income("i1", "savings", 50000, 10), // same day: best for o1
		income("i2", "wallet", 50000, 12),  // also matches o1, weaker: dropped
		expense("o2", "bank", 20000, 5),
		income("i3", "savings", 20000, 9), // 4 days apart: outside the window
		expense("o3", "bank", 7000, 3),
		income("i4", "bank", 7000, 3), // same account: never a pair
		expense("o4", "bank", 3000, 1),
		income("i5", "savings", 3000, 1), // dismissed
		expense("o5", "bank", 1000, 20),
		income("i6", "usd", 1000, 20), // another currency
		expense("o6", "bank", 900, 21),
		income("i7", "savings", 901, 21), // another amount
		expense("o7", "bank", 800, 22),
		income("i8", "savings", 800, 23), // eligible, one day apart
	}
	legs[10].Currency = "USD"
	vo := expense("o8", "bank", 600, 24)
	vo.Status = ledger.StatusVoided
	legs = append(legs, vo, income("i9", "savings", 600, 24)) // voided outflow: no pair
	got := Suggest(legs, map[PairKey]bool{{"o4", "i5"}: true})
	var pairs []PairKey
	for _, s := range got {
		pairs = append(pairs, PairKey{s.OutID, s.InID})
	}
	want := []PairKey{{"o1", "i1"}, {"o7", "i8"}}
	if !slices.Equal(pairs, want) {
		t.Fatalf("pairs = %v, want %v", pairs, want)
	}
	// o1 had two candidates: its winning pair is not "only candidate".
	if slices.Contains(got[0].ReasonCodes, ReasonOnlyCandidate) || !slices.Contains(got[1].ReasonCodes, ReasonOnlyCandidate) {
		t.Fatalf("competition: %+v", got)
	}
	// Without the dismissal the pair comes back; each leg is used once.
	got = Suggest(legs, nil)
	seen := map[string]bool{}
	for _, s := range got {
		if seen[s.OutID] || seen[s.InID] {
			t.Fatalf("a transaction appears twice: %+v", got)
		}
		seen[s.OutID], seen[s.InID] = true, true
	}
	if len(got) != 3 {
		t.Fatalf("without dismissal: %+v", got)
	}
	for k := 1; k < len(got); k++ {
		if Less(got[k], got[k-1]) {
			t.Fatalf("not ordered best first: %+v", got)
		}
	}
	if len(Suggest(nil, nil)) != 0 {
		t.Fatal("empty input")
	}
}

func TestSuggestTieBreaksDeterministically(t *testing.T) {
	legs := []ConvLeg{expense("ob", "bank", 100, 5), expense("oa", "bank", 100, 5), income("ia", "savings", 100, 5), income("ib", "wallet", 100, 5)}
	first := Suggest(legs, nil)
	for n := 0; n < 20; n++ {
		slices.Reverse(legs)
		if got := Suggest(legs, nil); !slices.EqualFunc(got, first, func(a, b Suggestion) bool { return a.OutID == b.OutID && a.InID == b.InID }) {
			t.Fatalf("order depends on input: %+v vs %+v", got, first)
		}
	}
	if len(first) != 2 || first[0].OutID != "oa" || first[0].InID != "ia" {
		t.Fatalf("%+v", first)
	}
}

func TestCounterparts(t *testing.T) {
	self := expense("o", "bank", 50000, 10)
	others := []ConvLeg{
		income("near", "savings", 50000, 10),
		income("far", "wallet", 50000, 16), // 6 days: allowed by hand
		income("tooFar", "wallet", 50000, 18),
		income("otherAmount", "savings", 40000, 10),
		income("sameAccount", "bank", 50000, 10),
		expense("anotherExpense", "savings", 50000, 10),
		self,
	}
	got := Counterparts(self, others)
	if len(got) != 2 || got[0].InID != "near" || got[1].InID != "far" || got[0].OutID != "o" {
		t.Fatalf("%+v", got)
	}
	// From the income side the transaction is the destination.
	in := income("i", "savings", 50000, 10)
	got = Counterparts(in, []ConvLeg{expense("e", "bank", 50000, 11)})
	if len(got) != 1 || got[0].OutID != "e" || got[0].InID != "i" || !slices.Contains(got[0].ReasonCodes, ReasonOnlyCandidate) {
		t.Fatalf("%+v", got)
	}
	bad := self
	bad.InTransfer = true
	if got := Counterparts(bad, others); len(got) != 0 {
		t.Fatalf("ineligible transaction has counterparts: %+v", got)
	}
}
