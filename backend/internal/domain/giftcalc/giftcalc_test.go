package giftcalc

import (
	"errors"
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// The Sharma family from docs/PENDING_FEATURE.md §3.4 B: they gave ₹2,101
// at our wedding (Feb 2021) and ₹1,101 at the housewarming (Aug 2023); we
// gave ₹1,001 at Ravi's mundan (2022).
func sharma() []Gift {
	return []Gift{
		{ID: "w", Direction: Received, Kind: Cash, AmountMinor: 210100, Currency: "INR", Date: day(2021, 2, 14), Seq: 1, EventTitle: "Our wedding"},
		{ID: "m", Direction: Given, Kind: Cash, AmountMinor: 100100, Currency: "INR", Date: day(2022, 5, 1), Seq: 2, EventTitle: "Ravi's mundan"},
		{ID: "h", Direction: Received, Kind: Cash, AmountMinor: 110100, Currency: "INR", Date: day(2023, 8, 20), Seq: 3, EventTitle: "Housewarming"},
		// Items and other currencies never feed an INR suggestion.
		{ID: "i", Direction: Received, Kind: Item, AmountMinor: 900000, Currency: "INR", Date: day(2024, 1, 1), Seq: 4, EventTitle: "Lohri"},
		{ID: "u", Direction: Received, Kind: Cash, AmountMinor: 5000, Currency: "USD", Date: day(2024, 3, 1), Seq: 5, EventTitle: "Visit"},
	}
}

var table = map[string]int64{"close_family": 500100, "relative": 210100, "friend": 110100, "colleague": 50100}

func codes(s *Suggestion) []string {
	out := make([]string, len(s.Steps))
	for i, st := range s.Steps {
		out[i] = st.Code
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMatchLastUsesTheMostRecentCashGiftInTheCurrency(t *testing.T) {
	s, why, err := Suggest(Input{Rule: Rule{Kind: RuleMatchLast}, Currency: "INR", Exponent: 2, History: sharma(), Relation: "relative",
		RelationAmounts: table})
	if err != nil || s == nil {
		t.Fatalf("%v %q", err, why)
	}
	if s.AmountMinor != 110100 || s.Basis != RuleMatchLast || s.Fallback || s.Rounded {
		t.Fatalf("got %+v", s)
	}
	if !eq(codes(s), []string{StepLastReceived, StepResult}) || s.Steps[0].GiftID != "h" || s.Steps[0].EventTitle != "Housewarming" {
		t.Fatalf("steps %+v", s.Steps)
	}
}

func TestMatchLastBreaksSameDayTiesByCreationOrder(t *testing.T) {
	h := []Gift{
		{ID: "a", Direction: Received, Kind: Cash, AmountMinor: 50100, Currency: "INR", Date: day(2024, 1, 1), Seq: 2},
		{ID: "b", Direction: Received, Kind: Cash, AmountMinor: 70100, Currency: "INR", Date: day(2024, 1, 1), Seq: 9},
	}
	s, _, _ := Suggest(Input{Rule: Rule{Kind: RuleMatchLast}, Currency: "INR", Exponent: 2, History: h})
	if s.AmountMinor != 70100 || s.Steps[0].GiftID != "b" {
		t.Fatalf("got %+v", s)
	}
}

// The spec's worked example: last received + 10 %, shagun rounding.
func TestLastPlusPercentWithShagunRounding(t *testing.T) {
	h := sharma()[:2] // last received: ₹2,101 at the wedding
	s, _, err := Suggest(Input{Rule: Rule{Kind: RuleLastPlusPercent, Percent: 10, Rounding: true}, Currency: "INR", Exponent: 2, History: h})
	if err != nil {
		t.Fatal(err)
	}
	if s.AmountMinor != 230100 || !s.Rounded {
		t.Fatalf("want ₹2,301, got %+v", s)
	}
	if !eq(codes(s), []string{StepLastReceived, StepPercentAdded, StepShagunRounded, StepResult}) {
		t.Fatalf("steps %v", codes(s))
	}
	if p := s.Steps[1]; p.Percent != 10 || p.AmountMinor != 231110 {
		t.Fatalf("percent step %+v", p)
	}
	if r := s.Steps[2]; r.FromMinor != 231110 || r.RoundedTo != 10000 || r.AmountMinor != 230100 {
		t.Fatalf("rounding step %+v", r)
	}
}

func TestLastPlusPercentIsExactAndRoundsHalfUpToTheMinorUnit(t *testing.T) {
	h := []Gift{{Direction: Received, Kind: Cash, AmountMinor: 333, Currency: "INR", Date: day(2024, 1, 1)}}
	// 3.33 × 1.05 = 3.4965 → 3.50
	s, _, _ := Suggest(Input{Rule: Rule{Kind: RuleLastPlusPercent, Percent: 5}, Currency: "INR", Exponent: 2, History: h})
	if s.AmountMinor != 350 {
		t.Fatalf("got %d", s.AmountMinor)
	}
	// 0 % is allowed and equals match last; 100 % doubles.
	s, _, _ = Suggest(Input{Rule: Rule{Kind: RuleLastPlusPercent, Percent: 0}, Currency: "INR", Exponent: 2, History: h})
	if s.AmountMinor != 333 {
		t.Fatalf("0 %%: %d", s.AmountMinor)
	}
	s, _, _ = Suggest(Input{Rule: Rule{Kind: RuleLastPlusPercent, Percent: 100}, Currency: "INR", Exponent: 2, History: h})
	if s.AmountMinor != 666 {
		t.Fatalf("100 %%: %d", s.AmountMinor)
	}
}

func TestAverageOfWhatTheyGave(t *testing.T) {
	s, _, err := Suggest(Input{Rule: Rule{Kind: RuleAverage}, Currency: "INR", Exponent: 2, History: sharma()})
	if err != nil {
		t.Fatal(err)
	}
	// (2,101 + 1,101) / 2 = 1,601 — the item and the USD gift are not counted.
	if s.AmountMinor != 160100 || s.Steps[0].Code != StepAverage || s.Steps[0].Count != 2 || s.Steps[0].SumMinor != 320200 {
		t.Fatalf("got %+v", s)
	}
	// Rounded to the minor unit, ties up: (1 + 2) / 2 = 1.5 → 2.
	h := []Gift{{Direction: Received, Kind: Cash, AmountMinor: 1, Currency: "JPY"}, {Direction: Received, Kind: Cash, AmountMinor: 2, Currency: "JPY"}}
	s, _, _ = Suggest(Input{Rule: Rule{Kind: RuleAverage}, Currency: "JPY", Exponent: 0, History: h})
	if s.AmountMinor != 2 {
		t.Fatalf("JPY average: %d", s.AmountMinor)
	}
}

func TestRelationTableRule(t *testing.T) {
	s, _, err := Suggest(Input{Rule: Rule{Kind: RuleRelationTable}, Currency: "INR", Exponent: 2, History: sharma(), Relation: "friend",
		RelationAmounts: table})
	if err != nil {
		t.Fatal(err)
	}
	// History is ignored by this rule.
	if s.AmountMinor != 110100 || s.Fallback || s.Basis != RuleRelationTable || !eq(codes(s), []string{StepRelation, StepResult}) {
		t.Fatalf("got %+v", s)
	}
	if _, why, _ := Suggest(Input{Rule: Rule{Kind: RuleRelationTable}, Currency: "INR", Exponent: 2, RelationAmounts: table}); why != NoneNoRelation {
		t.Fatalf("no relation: %q", why)
	}
	if _, why, _ := Suggest(Input{Rule: Rule{Kind: RuleRelationTable}, Currency: "INR", Exponent: 2, Relation: "neighbour",
		RelationAmounts: table}); why != NoneNoRelationAmount {
		t.Fatalf("no amount: %q", why)
	}
}

func TestNoHistoryFallsBackToTheRelationTableOrToNoSuggestion(t *testing.T) {
	for _, rule := range []string{RuleMatchLast, RuleLastPlusPercent, RuleAverage} {
		// Only USD history: nothing in INR, so the relation table is used.
		s, _, err := Suggest(Input{Rule: Rule{Kind: rule, Percent: 10}, Currency: "INR", Exponent: 2, History: sharma()[4:],
			Relation: "colleague", RelationAmounts: table})
		if err != nil || s == nil {
			t.Fatalf("%s: %v", rule, err)
		}
		if !s.Fallback || s.Basis != RuleRelationTable || s.Rule != rule || s.AmountMinor != 50100 ||
			!eq(codes(s), []string{StepNoHistory, StepRelation, StepResult}) {
			t.Fatalf("%s fallback: %+v", rule, s)
		}
		// No relation amount: no suggestion.
		if s, why, _ := Suggest(Input{Rule: Rule{Kind: rule}, Currency: "INR", Exponent: 2, Relation: "neighbour", RelationAmounts: table}); s != nil ||
			why != NoneNoHistoryNoRelation {
			t.Fatalf("%s: %v %q", rule, s, why)
		}
		// No relation on the card: no suggestion.
		if s, why, _ := Suggest(Input{Rule: Rule{Kind: rule}, Currency: "INR", Exponent: 2, RelationAmounts: table}); s != nil || why != NoneNoHistoryNoRelation {
			t.Fatalf("%s: %v %q", rule, s, why)
		}
	}
	// Given gifts alone are not history for a suggestion.
	s, _, _ := Suggest(Input{Rule: Rule{Kind: RuleMatchLast}, Currency: "INR", Exponent: 2, History: sharma()[1:2], Relation: "friend", RelationAmounts: table})
	if !s.Fallback || s.AmountMinor != 110100 {
		t.Fatalf("given-only history: %+v", s)
	}
}

func TestFallbackIsRoundedToo(t *testing.T) {
	s, _, _ := Suggest(Input{Rule: Rule{Kind: RuleMatchLast, Rounding: true}, Currency: "INR", Exponent: 2, Relation: "friend",
		RelationAmounts: map[string]int64{"friend": 105000}})
	if s.AmountMinor != 110100 || !eq(codes(s), []string{StepNoHistory, StepRelation, StepShagunRounded, StepResult}) {
		t.Fatalf("got %+v", s)
	}
}

func TestShagunRounding(t *testing.T) {
	for _, c := range []struct {
		in, want, step int64
		exp            int
	}{
		{50000, 50100, 10000, 2},      // ₹500 → ₹501 (the spec)
		{110000, 110100, 10000, 2},    // ₹1,100 → ₹1,101 (the spec)
		{231110, 230100, 10000, 2},    // ₹2,311.10 → ₹2,301 (the spec's worked example)
		{210100, 210100, 10000, 2},    // already a shagun amount: unchanged
		{500100, 500100, 10000, 2},    // ₹5,001 unchanged
		{115000, 120100, 10000, 2},    // ₹1,150 → ties go up → ₹1,201
		{114999, 110100, 10000, 2},    // ₹1,149.99 → ₹1,101
		{5100, 5100, 1000, 2},         // ₹51 → nearest ten → ₹51
		{400, 1100, 1000, 2},          // ₹4 rounds to zero → the step → ₹11
		{1100, 1101, 100, 0},          // JPY (no minor units): ¥1,100 → ¥1,101
		{1100000, 1101000, 100000, 3}, // 3-decimal currencies: 1,100.000 → 1,101.000
	} {
		got, step, err := ShagunRound(c.in, c.exp)
		if err != nil || got != c.want || step != c.step {
			t.Errorf("ShagunRound(%d, %d) = %d (step %d, %v), want %d (step %d)", c.in, c.exp, got, step, err, c.want, c.step)
		}
		// Always ends in 1 (in major units).
		unit := pow10(c.exp)
		if (got/unit)%10 != 1 || got%unit != 0 {
			t.Errorf("%d does not end in 1", got)
		}
	}
	if _, _, err := ShagunRound(0, 2); !errors.Is(err, ErrAmount) {
		t.Fatalf("zero: %v", err)
	}
}

func TestRuleValidation(t *testing.T) {
	if _, _, err := Suggest(Input{Rule: Rule{Kind: "guess"}, Currency: "INR"}); !errors.Is(err, ErrUnknownRule) {
		t.Fatalf("unknown rule: %v", err)
	}
	for _, p := range []int{-1, 101} {
		if _, _, err := Suggest(Input{Rule: Rule{Kind: RuleLastPlusPercent, Percent: p}, Currency: "INR"}); !errors.Is(err, ErrPercent) {
			t.Fatalf("percent %d: %v", p, err)
		}
	}
}

func TestReciprocityStaysPerCurrency(t *testing.T) {
	tot, err := Reciprocity(sharma())
	if err != nil {
		t.Fatal(err)
	}
	if len(tot) != 2 || tot[0].Currency != "INR" || tot[1].Currency != "USD" {
		t.Fatalf("currencies: %+v", tot)
	}
	inr := tot[0]
	if inr.Received.CashMinor != 320200 || inr.Received.ItemsEstimateMinor != 900000 || inr.Received.Count != 3 {
		t.Fatalf("INR received %+v", inr.Received)
	}
	if inr.Given.CashMinor != 100100 || inr.Given.Count != 1 || inr.Given.ItemsEstimateMinor != 0 {
		t.Fatalf("INR given %+v", inr.Given)
	}
	if usd := tot[1]; usd.Received.CashMinor != 5000 || usd.Given.Count != 0 {
		t.Fatalf("USD %+v", usd)
	}
	if tot, _ := Reciprocity(nil); len(tot) != 0 {
		t.Fatal("empty history")
	}
}

func TestSeasonUsage(t *testing.T) {
	u, err := SeasonUsage(map[string]int64{"INR": 1000000}, map[string]int64{"INR": 500000, "USD": 2000}, map[string]int64{"INR": 300000})
	if err != nil {
		t.Fatal(err)
	}
	if len(u) != 2 || u[0].Currency != "INR" || u[1].Currency != "USD" {
		t.Fatalf("order: %+v", u)
	}
	inr := u[0]
	if inr.UsedMinor != 800000 || inr.RemainingMinor != 200000 || inr.PercentBP != 8000 || len(inr.Reached) != 1 || inr.Reached[0] != 80 {
		t.Fatalf("INR %+v", inr)
	}
	// No budget in USD: no percentage, no alerts.
	if usd := u[1]; usd.BudgetMinor != 0 || usd.PercentBP != 0 || usd.Reached != nil || usd.UsedMinor != 2000 {
		t.Fatalf("USD %+v", usd)
	}
	u, _ = SeasonUsage(map[string]int64{"INR": 1000}, map[string]int64{"INR": 1200}, nil)
	if u[0].RemainingMinor != -200 || len(u[0].Reached) != 2 {
		t.Fatalf("over budget %+v", u[0])
	}
	u, _ = SeasonUsage(map[string]int64{"INR": 1000}, nil, map[string]int64{"INR": 799})
	if len(u[0].Reached) != 0 {
		t.Fatalf("below 80 %%: %+v", u[0])
	}
}

func TestEnvelopesSumCashAndItemsSeparately(t *testing.T) {
	g := []Gift{
		{Direction: Received, Kind: Cash, AmountMinor: 110100, Currency: "INR"},
		{Direction: Received, Kind: Cash, AmountMinor: 50100, Currency: "INR"},
		{Direction: Received, Kind: Item, AmountMinor: 300000, Currency: "INR"},
		{Direction: Received, Kind: Cash, AmountMinor: 2000, Currency: "USD"},
		{Direction: Given, Kind: Cash, AmountMinor: 999, Currency: "INR"},
	}
	e, err := Envelopes(g)
	if err != nil {
		t.Fatal(err)
	}
	if len(e) != 2 || e[0].CashMinor != 160200 || e[0].CashCount != 2 || e[0].ItemCount != 1 || e[0].ItemsEstimateMinor != 300000 ||
		e[1].CashMinor != 2000 {
		t.Fatalf("got %+v", e)
	}
}
