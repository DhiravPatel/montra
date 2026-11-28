package wishlist

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func ptr(n int) *int { return &n }

func TestDefaultTiersAndRuleWait(t *testing.T) {
	tiers := DefaultTiers(2) // INR: paise
	if err := ValidateTiers(tiers); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		price    int64
		override int
		want     int
		tier     int
		raised   bool
	}{
		{99999, 0, 24, 0, false},      // ₹999.99 → 24 hours
		{100000, 0, 72, 1, false},     // ₹1,000 → 72 hours
		{999999, 0, 72, 1, false},     // ₹9,999.99
		{1000000, 0, 168, 2, false},   // ₹10,000 → 7 days
		{4999999, 0, 168, 2, false},   // ₹49,999.99
		{5000000, 0, 720, 3, false},   // ₹50,000 → 30 days
		{1, 168, 168, 0, true},        // category minimum raises a cheap item
		{5000000, 168, 720, 3, false}, // the tier is already longer
		{100000, 72, 72, 1, false},    // equal: not raised
		{900000000000, 2000, 2000, 3, true},
	}
	for _, c := range cases {
		h, b := RuleWait(c.price, tiers, c.override)
		if h != c.want || b.TierIndex != c.tier || b.OverrideRaised != c.raised {
			t.Errorf("RuleWait(%d, override %d) = %d %+v, want %d tier %d raised %v", c.price, c.override, h, b, c.want, c.tier, c.raised)
		}
	}
	if got := DefaultTiers(0)[1].MinMinor; got != 1000 { // JPY has no minor unit
		t.Fatalf("zero-exponent tier = %d", got)
	}
}

func TestValidateTiers(t *testing.T) {
	cases := []struct {
		tiers []Tier
		want  error
	}{
		{nil, ErrTiersEmpty},
		{[]Tier{{MinMinor: 5, WaitHours: 24}}, ErrTiersStart},
		{[]Tier{{0, 24}, {100, 48}, {100, 72}}, ErrTiersOrder},
		{[]Tier{{0, 24}, {100, 12}}, ErrTiersShortened},
		{[]Tier{{0, 0}}, ErrTiersWait},
		{[]Tier{{0, 8761}}, ErrTiersWait},
		{make([]Tier, MaxTiers+1), ErrTiersTooMany},
		{[]Tier{{0, 1}, {1, 8760}}, nil},
	}
	for _, c := range cases {
		if err := ValidateTiers(c.tiers); !errors.Is(err, c.want) {
			t.Errorf("ValidateTiers(%v) = %v, want %v", c.tiers, err, c.want)
		}
	}
}

func TestChooseWait(t *testing.T) {
	cases := []struct {
		rule    *int
		chosen  int
		confirm bool
		hours   int
		source  string
		err     error
	}{
		{ptr(72), 0, false, 72, SourceRule, nil},
		{ptr(72), 72, false, 72, SourceRule, nil},
		{ptr(72), 168, false, 168, SourceLonger, nil},
		{ptr(72), 24, false, 0, "", ErrShorterUnconfirm},
		{ptr(72), 24, true, 24, SourceShorter, nil},
		{nil, 0, false, 0, "", ErrWaitRequired},
		{nil, 48, false, 48, SourceNoRate, nil},
		{ptr(72), 9000, false, 0, "", ErrWaitRange},
		{nil, -1, false, 0, "", ErrWaitRange},
	}
	for _, c := range cases {
		h, src, err := ChooseWait(c.rule, c.chosen, c.confirm)
		if h != c.hours || src != c.source || !errors.Is(err, c.err) {
			t.Errorf("ChooseWait(%v, %d, %v) = %d %q %v", c.rule, c.chosen, c.confirm, h, src, err)
		}
	}
}

func TestChangeWait(t *testing.T) {
	added := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	now := added.Add(24 * time.Hour)
	rule := ptr(72)
	if err := ChangeWait(now, added, rule, added.Add(100*time.Hour), false); err != nil {
		t.Fatalf("lengthening: %v", err)
	}
	if err := ChangeWait(now, added, rule, added.Add(48*time.Hour), false); !errors.Is(err, ErrShorterUnconfirm) {
		t.Fatalf("shortening below the rule = %v", err)
	}
	if err := ChangeWait(now, added, rule, added.Add(48*time.Hour), true); err != nil {
		t.Fatalf("confirmed shortening: %v", err)
	}
	if err := ChangeWait(now, added, nil, added.Add(30*time.Hour), false); err != nil {
		t.Fatalf("no rule: %v", err)
	}
	if err := ChangeWait(now, added, rule, now, true); !errors.Is(err, ErrWaitRange) {
		t.Fatalf("an end in the past = %v", err)
	}
	if err := ChangeWait(now, added, rule, now.Add(8761*time.Hour), false); !errors.Is(err, ErrWaitRange) {
		t.Fatalf("more than a year = %v", err)
	}
}

func TestStateMachine(t *testing.T) {
	now := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	if got := Effective(StatusWaiting, now.Add(time.Hour), now); got != StatusWaiting {
		t.Fatalf("effective before the end = %s", got)
	}
	if got := Effective(StatusWaiting, now, now); got != StatusReady {
		t.Fatalf("effective at the end = %s", got)
	}
	if got := Effective(StatusSkipped, now.Add(-time.Hour), now); got != StatusSkipped {
		t.Fatalf("effective skipped = %s", got)
	}
	all := []string{StatusWaiting, StatusReady, StatusBought, StatusSkipped, StatusReviewed, StatusRemoved}
	want := map[string][]string{
		ActionEdit:   {StatusWaiting, StatusReady},
		ActionWait:   {StatusWaiting, StatusReady},
		ActionBuy:    {StatusWaiting, StatusReady},
		ActionSkip:   {StatusReady},
		ActionReopen: {StatusSkipped},
		ActionRemove: {StatusWaiting, StatusReady},
		ActionLink:   {StatusBought, StatusReviewed},
		ActionReview: {StatusBought},
		ActionBuddy:  {StatusWaiting, StatusReady},
		ActionPlan:   {StatusSkipped},
		ActionTrack:  {StatusBought, StatusReviewed},
		ActionRegret: {StatusBought},
		ActionNotify: {StatusWaiting},
		ActionShare:  {StatusWaiting, StatusReady, StatusBought, StatusSkipped, StatusReviewed},
	}
	for action, ok := range want {
		var got []string
		for _, s := range all {
			if Check(s, action) == nil {
				got = append(got, s)
			}
		}
		if !reflect.DeepEqual(got, ok) {
			t.Errorf("%s allowed from %v, want %v", action, got, ok)
		}
	}
	var te *ErrTransition
	if err := Check(StatusRemoved, ActionBuy); !errors.As(err, &te) || te.From != StatusRemoved {
		t.Fatalf("refusal = %v", err)
	}
	next := map[string]string{ActionBuy: StatusBought, ActionSkip: StatusSkipped, ActionReopen: StatusReady, ActionRemove: StatusRemoved,
		ActionReview: StatusReviewed, ActionWait: StatusWaiting, ActionEdit: StatusReady}
	for action, s := range next {
		if got := Next(StatusReady, action); got != s {
			t.Errorf("Next(ready, %s) = %s, want %s", action, got, s)
		}
	}
	if !IsImpulse(StatusWaiting) || IsImpulse(StatusReady) {
		t.Fatal("impulse is buying before the wait ends")
	}
	if !IsOpen(StatusWaiting) || !IsOpen(StatusReady) || IsOpen(StatusSkipped) || IsOpen(StatusBought) {
		t.Fatal("open items are waiting or ready to decide")
	}
}

// The buddy sees only waiting, bought or skipped (spec §4.6), never the
// finer states, and nothing for a removed item.
func TestSharedDecision(t *testing.T) {
	for status, want := range map[string]string{StatusWaiting: DecisionWaiting, StatusReady: DecisionWaiting, StatusBought: DecisionBought,
		StatusReviewed: DecisionBought, StatusSkipped: DecisionSkipped, StatusRemoved: "", "unknown": ""} {
		if got := SharedDecision(status); got != want {
			t.Errorf("SharedDecision(%s) = %q, want %q", status, got, want)
		}
	}
}

func TestKeptPerCurrency(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, ist)
	items := []KeptItem{
		{Currency: "INR", Minor: 150000, DecidedAt: time.Date(2026, 11, 2, 9, 0, 0, 0, ist)},
		{Currency: "INR", Minor: 50000, DecidedAt: time.Date(2026, 10, 31, 23, 0, 0, 0, ist)},
		// 31 Oct 20:00 UTC is 1 Nov in India: this month locally.
		{Currency: "INR", Minor: 1000, DecidedAt: time.Date(2026, 10, 31, 20, 0, 0, 0, time.UTC)},
		{Currency: "USD", Minor: 2500, DecidedAt: time.Date(2026, 11, 10, 0, 0, 0, 0, ist)},
		{Currency: "INR", Minor: 7000, DecidedAt: time.Date(2025, 11, 10, 0, 0, 0, 0, ist)},
	}
	got := Kept(items, now, ist)
	want := []KeptTotals{
		{Currency: "INR", Month: 151000, Year: 201000, AllTime: 208000, Count: 4},
		{Currency: "USD", Month: 2500, Year: 2500, AllTime: 2500, Count: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Kept = %+v, want %+v", got, want)
	}
	if len(Kept(nil, now, nil)) != 0 {
		t.Fatal("no skipped items keep nothing")
	}
}

func TestPurchaseMatching(t *testing.T) {
	bought := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	it := MatchItem{Currency: "INR", PriceMinor: 1000000, CategoryID: "gadgets", ParentID: "shopping", MerchantName: "Croma",
		LinkURL: "https://www.amazon.in/dp/B0X", BoughtOn: bought}
	base := MatchTx{Currency: "INR", AmountMinor: 1000000, CategoryID: "gadgets", LocalDate: bought}
	cases := []struct {
		name    string
		tx      func(MatchTx) MatchTx
		ok      bool
		reasons []string
	}{
		{"exact", func(x MatchTx) MatchTx { return x }, true, []string{ReasonAmount, ReasonCategory, ReasonDate}},
		{"plus 10 percent", func(x MatchTx) MatchTx { x.AmountMinor = 1100000; return x }, true, nil},
		{"minus 10 percent", func(x MatchTx) MatchTx { x.AmountMinor = 900000; return x }, true, nil},
		{"over 10 percent", func(x MatchTx) MatchTx { x.AmountMinor = 1100001; return x }, false, nil},
		{"under 10 percent", func(x MatchTx) MatchTx { x.AmountMinor = 899999; return x }, false, nil},
		{"other currency", func(x MatchTx) MatchTx { x.Currency = "USD"; return x }, false, nil},
		{"day 14", func(x MatchTx) MatchTx { x.LocalDate = bought.AddDate(0, 0, 14); return x }, true, nil},
		{"day 15", func(x MatchTx) MatchTx { x.LocalDate = bought.AddDate(0, 0, 15); return x }, false, nil},
		{"before buying", func(x MatchTx) MatchTx { x.LocalDate = bought.AddDate(0, 0, -1); return x }, false, nil},
		{"parent category", func(x MatchTx) MatchTx { x.CategoryID = "shopping"; return x }, true, nil},
		{"child category", func(x MatchTx) MatchTx { x.CategoryID = "phones"; x.CategoryParent = "gadgets"; return x }, true, nil},
		{"no category, merchant", func(x MatchTx) MatchTx { x.CategoryID = "food"; x.MerchantName = "CROMA Retail"; return x }, true,
			[]string{ReasonAmount, ReasonMerchant, ReasonDate}},
		{"link host in description", func(x MatchTx) MatchTx { x.CategoryID = ""; x.Description = "AMAZON PAY INDIA"; return x }, true, nil},
		{"nothing in common", func(x MatchTx) MatchTx { x.CategoryID = "food"; x.Description = "Grocer"; return x }, false, nil},
	}
	for _, c := range cases {
		ok, reasons := Match(it, c.tx(base))
		if ok != c.ok || (c.reasons != nil && !reflect.DeepEqual(reasons, c.reasons)) {
			t.Errorf("%s: Match = %v %v", c.name, ok, reasons)
		}
	}
	for link, want := range map[string]string{"https://www.amazon.in/x": "amazon", "https://shop.boat-lifestyle.com/p": "boatlifestyle",
		"https://flipkart.com": "flipkart", "https://localhost": "", "https://a.io/x": "", "not a url": ""} {
		if got := LinkLabel(link); got != want {
			t.Errorf("LinkLabel(%q) = %q, want %q", link, got, want)
		}
	}
}

func TestRegretRulesAndSuggestion(t *testing.T) {
	c := CategoryReviews{WorthIt: 1, Meh: 0, Regret: 2}
	if c.Total() != 3 || !c.ShowHistory() || c.RegretRateBP() != 6667 {
		t.Fatalf("reviews %+v: total %d history %v rate %d", c, c.Total(), c.ShowHistory(), c.RegretRateBP())
	}
	if (CategoryReviews{Regret: 2}).ShowHistory() {
		t.Fatal("history needs 3 reviews")
	}
	if _, ok := SuggestLongerWait(CategoryReviews{Regret: 4}, 0); ok {
		t.Fatal("no suggestion before 5 reviews")
	}
	five := CategoryReviews{WorthIt: 2, Regret: 3}
	if h, ok := SuggestLongerWait(five, 0); !ok || h != 14*24 {
		t.Fatalf("first suggestion = %d %v", h, ok)
	}
	if h, ok := SuggestLongerWait(five, 14*24); !ok || h != 28*24 {
		t.Fatalf("doubling = %d %v", h, ok)
	}
	if h, ok := SuggestLongerWait(five, 60*24); !ok || h != 90*24 {
		t.Fatalf("capped = %d %v", h, ok)
	}
	if _, ok := SuggestLongerWait(five, 90*24); ok {
		t.Fatal("no suggestion at the cap")
	}
	if got := RegretDue(time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC), 30); !got.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("RegretDue = %v", got)
	}
	for _, d := range []int{7, 30, 90} {
		if !ValidRegretDays(d) {
			t.Errorf("%d days must be allowed", d)
		}
	}
	if ValidRegretDays(14) {
		t.Fatal("14 days is not an option")
	}
	if !PriceDropped(1000, 900) || PriceDropped(1000, 1000) || PriceDropped(1000, 0) {
		t.Fatal("PriceDropped")
	}
}
