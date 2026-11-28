package insights

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/budgets"
)

// Fixed clock for every rule test: today is 2026-11-13.
var (
	r9Today = time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC)
	r9Month = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func horizonOf(t *testing.T, s SavingsDTO) [3]string {
	t.Helper()
	if len(s.Horizon) != 3 || s.Horizon[0].Months != 1 || s.Horizon[1].Months != 6 || s.Horizon[2].Months != 12 {
		t.Fatalf("horizon months: %+v", s.Horizon)
	}
	if s.Monthly != s.Horizon[0].Amount || s.Calculation.Result != s.Monthly {
		t.Fatalf("monthly %v, result %v, horizon[0] %v differ", s.Monthly, s.Calculation.Result, s.Horizon[0].Amount)
	}
	return [3]string{s.Horizon[0].Amount.Amount, s.Horizon[1].Amount.Amount, s.Horizon[2].Amount.Amount}
}

func codes(notes []CodedNoteDTO) map[string]bool {
	out := map[string]bool{}
	for _, n := range notes {
		out[n.Code] = true
	}
	return out
}

// A yearly premium paid in its usual month is seasonal; the same amount
// off-season is not; a larger premium is above the pattern; with under 12
// months of history nothing is suppressed.
func TestSeasonalTransactionYearlyExpense(t *testing.T) {
	first := day(2024, 10, 1)
	lastYear := priorTxn{id: uuid.New(), date: day(2025, 11, 8), amount: 1200000}
	twoYears := priorTxn{id: uuid.New(), date: day(2024, 11, 20), amount: 1150000}
	prior := []priorTxn{twoYears, lastYear}

	got := seasonalTransaction("INR", 1250000, 60000, day(2026, 11, 10), first, prior)
	if !got.seasonal || got.note.Code != SeasonalPattern || got.note.Params["years_compared"] != 2 {
		t.Fatalf("usual month: %+v", got)
	}
	if ids := got.note.Params["reference_transaction_ids"].([]uuid.UUID); len(ids) != 2 {
		t.Fatalf("reference transactions: %v", ids)
	}
	if ref := got.note.Params["reference"]; ref != moneyOf(1200000, "INR") {
		t.Fatalf("reference = %v", ref)
	}

	off := seasonalTransaction("INR", 1250000, 60000, day(2026, 7, 10), first, prior)
	if off.seasonal || off.note.Code != NoSeasonalPattern {
		t.Fatalf("off-season: %+v", off)
	}

	// 25% above last year's premium is still seasonal; more is above the pattern.
	if c := seasonalTransaction("INR", 1500000, 60000, day(2026, 11, 10), first, []priorTxn{lastYear}); !c.seasonal {
		t.Fatalf("125%% of the reference must be seasonal: %+v", c)
	}
	above := seasonalTransaction("INR", 1500001, 60000, day(2026, 11, 10), first, []priorTxn{lastYear})
	if above.seasonal || above.note.Code != AboveSeasonalPattern {
		t.Fatalf("above pattern: %+v", above)
	}

	sparse := seasonalTransaction("INR", 1250000, 60000, day(2026, 11, 10), day(2026, 1, 15), prior)
	if sparse.seasonal || sparse.note.Code != SeasonalHistoryInsufficient || sparse.note.Params["history_months"] != 10 ||
		sparse.note.Params["required_months"] != 12 {
		t.Fatalf("sparse history: %+v", sparse)
	}
	none := seasonalTransaction("INR", 1250000, 60000, day(2026, 11, 10), time.Time{}, nil)
	if none.seasonal || none.note.Code != SeasonalHistoryInsufficient || none.note.Params["history_months"] != 0 {
		t.Fatalf("no history: %+v", none)
	}
}

// A festival month (November shopping) as high as last November is
// seasonal; well above it, or with nothing similar, it is flagged.
func TestSeasonalMonthFestivalUplift(t *testing.T) {
	first := day(2025, 9, 3)
	prior := map[int]int64{1: 600000}
	got := seasonalMonth("INR", 550000, 200000, r9Month, first, prior)
	if !got.seasonal || got.note.Code != SeasonalPattern || got.note.Params["reference_month"] != "2025-11" ||
		got.note.Params["years_compared"] != 1 {
		t.Fatalf("festival month: %+v", got)
	}
	if above := seasonalMonth("INR", 900000, 200000, r9Month, first, prior); above.seasonal || above.note.Code != AboveSeasonalPattern {
		t.Fatalf("above festival level: %+v", above)
	}
	if flat := seasonalMonth("INR", 550000, 200000, r9Month, first, map[int]int64{1: 190000}); flat.seasonal || flat.note.Code != NoSeasonalPattern {
		t.Fatalf("no festival uplift: %+v", flat)
	}
	if sparse := seasonalMonth("INR", 550000, 200000, r9Month, day(2025, 12, 1), prior); sparse.seasonal ||
		sparse.note.Code != SeasonalHistoryInsufficient || sparse.note.Params["history_months"] != 11 {
		t.Fatalf("sparse: %+v", sparse)
	}
	// Three earlier years at most are compared.
	if c := seasonalMonth("INR", 550000, 200000, r9Month, day(2019, 1, 1), map[int]int64{3: 500000}); !c.seasonal || c.note.Params["years_compared"] != 3 {
		t.Fatalf("three years: %+v", c)
	}
}

func sub(name, freq string, amount int64, cat uuid.UUID) subscriptionRow {
	return subscriptionRow{id: uuid.New(), category: &cat, categoryName: "Entertainment", name: name, cur: "INR", freq: freq, status: "active",
		amount: amount, count: 1}
}

// Overlapping subscriptions claim only the cheapest one's monthly
// equivalent; the horizon is exact from its yearly price.
func TestOverlappingSubscriptionsArithmetic(t *testing.T) {
	cat := uuid.New()
	netflix, prime := sub("Netflix", "monthly", 64900, cat), sub("Prime", "yearly", 149900, cat)
	c, err := overlapCandidate(cat, "INR", []subscriptionRow{netflix, prime})
	if err != nil {
		t.Fatal(err)
	}
	s := c.evidence["savings"].(SavingsDTO)
	if s.Projection != ProjectionSaving || horizonOf(t, s) != [3]string{"124.92", "749.50", "1499.00"} {
		t.Fatalf("overlap horizon: %+v", s.Horizon)
	}
	steps := s.Calculation.Steps
	if len(steps) != 4 || steps[1].Op != "multiply_ratio" || *steps[1].Denominator != 12 || steps[1].Result.Amount != "124.92" ||
		steps[2].Code != "monthly_total" || steps[2].Result.Amount != "773.92" || steps[3].Op != "minimum" || steps[3].Result.Amount != "124.92" {
		t.Fatalf("overlap steps: %+v", steps)
	}
	if r := s.Calculation.Rates; len(r) != 1 || r[0].Ref.ID != prime.id || r[0].Base.AmountMinor != 149900 {
		t.Fatalf("rate: %+v", r)
	}
	tr := codes(s.TradeOffs)
	if !tr["services_may_differ"] || !tr["lose_access_to_service"] || !tr["cancellation_fees_unknown"] {
		t.Fatalf("trade-offs: %v", tr)
	}
	as := codes(s.Assumptions)
	if !as["cancel_cheapest_only"] || !as["not_guaranteed"] || !as["past_records_only"] || !as["same_currency_only"] {
		t.Fatalf("assumptions: %v", as)
	}
	if c.scope != cat.String() || c.subtype != "overlapping_subscriptions" || len(c.fingerprint) > 128 {
		t.Fatalf("candidate: %+v", c)
	}
	// The fingerprint does not depend on order.
	c2, _ := overlapCandidate(cat, "INR", []subscriptionRow{prime, netflix})
	if c2.fingerprint != c.fingerprint {
		t.Fatalf("fingerprint depends on order")
	}
}

// Subscription costs are shown as a cost (no saving claimed), and a weekly
// price over 12 months is exactly 52 weeks.
func TestSubscriptionCostHorizonExact(t *testing.T) {
	cat := uuid.New()
	list := []subscriptionRow{sub("Milk", "weekly", 10000, cat), sub("Music", "monthly", 11900, cat), sub("Cloud", "yearly", 99900, cat)}
	list[1].status = "trial"
	c, err := subscriptionCostCandidate("INR", list, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	s := c.evidence["savings"].(SavingsDTO)
	// Monthly: 433.33 + 119.00 + 83.25 = 635.58; 6 months: 2600 + 714 + 499.50;
	// 12 months: 5200 + 1428 + 999.
	if s.Projection != ProjectionCost || horizonOf(t, s) != [3]string{"635.58", "3813.50", "7627.00"} {
		t.Fatalf("cost horizon: %+v", s.Horizon)
	}
	if c.params["yearly"] != moneyOf(762700, "INR") || !codes(s.Assumptions)["trial_counted_at_post_trial_price"] {
		t.Fatalf("yearly %v / assumptions %v", c.params["yearly"], s.Assumptions)
	}
	if ids := c.evidence["subscription_ids"].([]uuid.UUID); len(ids) != 3 {
		t.Fatalf("cited subscriptions: %v", ids)
	}
}

// Repeated overspend: the average over every period compared, as a monthly
// figure computed in one step so the 12-month horizon is exact.
func TestOverspendSavingsArithmetic(t *testing.T) {
	b := uuid.New()
	outcomes := []budgets.PeriodOutcome{
		{BudgetID: b, Currency: "INR", Period: "monthly", Start: day(2026, 10, 1), End: day(2026, 10, 31), Limit: 100000, Spent: 150000},
		{BudgetID: b, Currency: "INR", Period: "monthly", Start: day(2026, 9, 1), End: day(2026, 9, 30), Limit: 100000, Spent: 130000},
		{BudgetID: b, Currency: "INR", Period: "monthly", Start: day(2026, 8, 1), End: day(2026, 8, 31), Limit: 100000, Spent: 50000},
	}
	s, err := overspendSavings(b, "INR", "monthly", outcomes)
	if err != nil {
		t.Fatal(err)
	}
	// Overs 500 + 300 + 0 = 800 over 3 periods: 266.67 a month, 1600.00 and 3200.00.
	if horizonOf(t, s) != [3]string{"266.67", "1600.00", "3200.00"} || s.Calculation.Inputs[2].Amount.Amount != "0.00" {
		t.Fatalf("overspend: %+v", s)
	}
	w, err := overspendSavings(b, "INR", "weekly", outcomes)
	if err != nil {
		t.Fatal(err)
	}
	// Weekly: 800 / 3 per week × 52 / 12 = 1155.56; 12 months = 52 weeks = 13866.67.
	if horizonOf(t, w) != [3]string{"1155.56", "6933.33", "13866.67"} {
		t.Fatalf("weekly overspend: %+v", w.Horizon)
	}
}

// A bill that rose: the increase as a monthly figure from the rule's
// frequency (quarterly here), with the two payments cited.
func TestBillIncreaseArithmetic(t *testing.T) {
	rid, latest, prev := uuid.New(), uuid.New(), uuid.New()
	c, err := billIncreaseCandidate(rid, latest, prev, "Broadband", "quarterly", "", "INR", 1, 210000, 180000, day(2026, 11, 2), day(2026, 8, 2))
	if err != nil {
		t.Fatal(err)
	}
	s := c.evidence["savings"].(SavingsDTO)
	if horizonOf(t, s) != [3]string{"100.00", "600.00", "1200.00"} || c.params["percent"] != "16.67" || c.params["increase"] != moneyOf(30000, "INR") {
		t.Fatalf("bill increase: %+v %v", s.Horizon, c.params)
	}
	refs := evidenceRefs(roundTrip(t, c.evidence), roundTrip(t, c.params), &s, nil)
	want := map[string]string{prev.String(): "transaction", latest.String(): "transaction", rid.String(): "recurring_rule"}
	if len(refs) != 3 {
		t.Fatalf("refs: %+v", refs)
	}
	for _, r := range refs {
		if want[r.ID.String()] != r.Type {
			t.Fatalf("ref %+v", r)
		}
	}
	if m, d := recurringMonthlyFactor("biweekly", 1, ""); m != 26 || d != 12 {
		t.Fatalf("biweekly factor %d/%d", m, d)
	}
	if m, d := recurringMonthlyFactor("custom", 2, "month"); m != 1 || d != 2 {
		t.Fatalf("custom factor %d/%d", m, d)
	}
}

func roundTrip(t *testing.T, v map[string]any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAboveMedianThresholds(t *testing.T) {
	cases := []struct {
		last   int64
		prior  []int64
		usual  int64
		excess int64
		ok     bool
	}{
		{300000, []int64{200000, 180000, 260000}, 200000, 100000, true}, // +50%
		{259999, []int64{200000, 180000, 260000}, 200000, 59999, false}, // under 30%
		{260000, []int64{200000, 180000, 260000}, 200000, 60000, true},  // exactly 30%
		{300000, []int64{200000, 0, 260000}, 0, 0, false},               // a month without spending
		{1300, []int64{1000, 1000, 1000}, 1000, 300, false},             // too small to matter
	}
	for _, c := range cases {
		u, e, ok := aboveMedian(c.last, c.prior)
		if ok != c.ok || (ok && (u != c.usual || e != c.excess)) {
			t.Fatalf("aboveMedian(%d, %v) = %d %d %v", c.last, c.prior, u, e, ok)
		}
	}
	if m := medianOf([]int64{5, 1, 3, 9}); m != 3 {
		t.Fatalf("even median picks the lower middle value: %d", m)
	}
}

// Stored blocks are served as typed fields and every cited record appears once.
func TestScanSplitsSavingsAndCitesOnce(t *testing.T) {
	cat := uuid.New()
	c, err := overlapCandidate(cat, "INR", []subscriptionRow{sub("A", "monthly", 10000, cat), sub("B", "monthly", 20000, cat)})
	if err != nil {
		t.Fatal(err)
	}
	ev := roundTrip(t, c.evidence)
	s := readTyped[SavingsDTO](ev["savings"])
	if s == nil || s.Monthly.Amount != "100.00" || readTyped[SeasonalityDTO](nil) != nil {
		t.Fatalf("typed savings: %+v", s)
	}
	refs := evidenceRefs(ev, roundTrip(t, c.params), s, nil)
	if len(refs) != 3 { // category + two subscriptions
		t.Fatalf("refs: %+v", refs)
	}
	if !r9Today.After(r9Month) {
		t.Fatal("clock")
	}
}

func TestRuleCodesCoverNewSubtypes(t *testing.T) {
	for _, st := range []string{"overlapping_subscriptions", "category_above_median", "recurring_bill_increase", "fees_paid"} {
		if RuleCodes()[st] == "" {
			t.Fatalf("no rule code for %s", st)
		}
	}
}
