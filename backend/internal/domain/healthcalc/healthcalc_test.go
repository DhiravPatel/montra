package healthcalc

import (
	"math/big"
	"math/rand"
	"testing"
)

func TestDefaultsAreTheSpecRulesOfThumb(t *testing.T) {
	d := Defaults()
	if p := d.Validate(); p != nil {
		t.Fatalf("defaults invalid: %v", p)
	}
	want := map[string]Ratio{Cushion: {600, 300}, SavingsRate: {2000, 1000}, DebtLoad: {3000, 4000}, CardUtilization: {3000, 5000},
		BudgetsKept: {8000, 5000}, BillsOnTime: {9500, 8000}}
	for k, r := range want {
		if got, _ := d.RatioFor(k); got != r {
			t.Fatalf("%s = %+v, want %+v", k, got, r)
		}
	}
	if len(d.CoverRequired) != 2 || d.Records != (Records{7, 500, 30}) {
		t.Fatalf("cover/records defaults = %v %+v", d.CoverRequired, d.Records)
	}
	if len(Keys) != 8 || !IsKey(RecordsUpToDate) || IsKey("score") {
		t.Fatal("keys")
	}
}

// Every band boundary of every ratio measure with the default thresholds,
// exactly on, one unit inside and one unit outside.
func TestBandBoundaries(t *testing.T) {
	d := Defaults()
	cases := []struct {
		key  string
		v    int64
		want string
	}{
		{Cushion, 600, Good}, {Cushion, 599, Watch}, {Cushion, 300, Watch}, {Cushion, 299, Attention}, {Cushion, -50, Attention},
		{SavingsRate, 2000, Good}, {SavingsRate, 1999, Watch}, {SavingsRate, 1000, Watch}, {SavingsRate, 999, Attention}, {SavingsRate, -3000, Attention},
		{DebtLoad, 3000, Good}, {DebtLoad, 3001, Watch}, {DebtLoad, 4000, Watch}, {DebtLoad, 4001, Attention}, {DebtLoad, 0, Good},
		{CardUtilization, 3000, Good}, {CardUtilization, 3001, Watch}, {CardUtilization, 5000, Watch}, {CardUtilization, 5001, Attention},
		{BudgetsKept, 8000, Good}, {BudgetsKept, 7999, Watch}, {BudgetsKept, 5000, Watch}, {BudgetsKept, 4999, Attention},
		{BillsOnTime, 9500, Good}, {BillsOnTime, 9499, Watch}, {BillsOnTime, 8000, Watch}, {BillsOnTime, 7999, Attention}, {BillsOnTime, 10000, Good},
	}
	for _, c := range cases {
		r, _ := d.RatioFor(c.key)
		if got := Band(c.key, c.v, r); got != c.want {
			t.Errorf("%s %d = %s, want %s", c.key, c.v, got, c.want)
		}
	}
}

// Worked examples: each measure equals its formula to the stated rounding.
func TestCushionWorkedExamples(t *testing.T) {
	r := Defaults().Cushion
	// ₹1,50,000.00 liquid; essential ₹75,000.00 over 3 months (₹25,000 a month) → 6.00 months, good.
	got := CushionMonths(CushionInput{EssentialChosen: true, LiquidAccounts: 2, Liquid: 15000000, Essential: 7500000, MonthsRecorded: 3}, r)
	if got.Value != 600 || got.Band != Good || MonthsString(got.Value) != "6.00" {
		t.Fatalf("cushion = %+v", got)
	}
	// ₹1,00,000.00 ÷ (₹90,000.01 ÷ 3) = 3.3333… → rounded down to 3.33, watch.
	got = CushionMonths(CushionInput{EssentialChosen: true, LiquidAccounts: 1, Liquid: 10000000, Essential: 9000001, MonthsRecorded: 3}, r)
	if got.Value != 333 || got.Band != Watch || MonthsString(got.Value) != "3.33" {
		t.Fatalf("cushion = %+v", got)
	}
	// 5.999… months never shows as 6.00: rounded down to 5.99, watch.
	got = CushionMonths(CushionInput{EssentialChosen: true, LiquidAccounts: 1, Liquid: 14999999, Essential: 7500000, MonthsRecorded: 3}, r)
	if got.Value != 599 || got.Band != Watch {
		t.Fatalf("cushion = %+v", got)
	}
	// An overdrawn liquid total is a negative cushion: −0.40 months rounds down to −0.40, attention.
	got = CushionMonths(CushionInput{EssentialChosen: true, LiquidAccounts: 1, Liquid: -10000, Essential: 75000, MonthsRecorded: 3}, r)
	if got.Value != -40 || got.Band != Attention || MonthsString(got.Value) != "-0.40" {
		t.Fatalf("cushion = %+v", got)
	}
}

func TestCushionNotEnoughDataExactlyWhenAnInputIsMissing(t *testing.T) {
	r := Defaults().Cushion
	ok := CushionInput{EssentialChosen: true, LiquidAccounts: 1, Liquid: 100, Essential: 100, MonthsRecorded: 3}
	if got := CushionMonths(ok, r); got.Band == NotEnoughData {
		t.Fatal("complete inputs must give a band")
	}
	for name, c := range map[string]struct {
		mut    func(*CushionInput)
		reason string
	}{
		"no essentials":  {func(in *CushionInput) { in.EssentialChosen = false }, ReasonEssentialNotChosen},
		"no liquid":      {func(in *CushionInput) { in.LiquidAccounts = 0 }, ReasonNoLiquidAccounts},
		"two months":     {func(in *CushionInput) { in.MonthsRecorded = 2 }, ReasonMonthsNotRecorded},
		"zero essential": {func(in *CushionInput) { in.Essential = 0 }, ReasonNoEssentialSpending},
		"net refunds":    {func(in *CushionInput) { in.Essential = -5 }, ReasonNoEssentialSpending},
	} {
		in := ok
		c.mut(&in)
		if got := CushionMonths(in, r); got.Band != NotEnoughData || got.Reason != c.reason {
			t.Errorf("%s: %+v, want %s", name, got, c.reason)
		}
	}
	// A zero liquid balance is a known figure, not missing.
	in := ok
	in.Liquid = 0
	if got := CushionMonths(in, r); got.Band != Attention || got.Value != 0 {
		t.Fatalf("zero liquid = %+v", got)
	}
}

func TestSavingsRateWorkedExamples(t *testing.T) {
	r := Defaults().SavingsRate
	// Income ₹3,00,000.00, spending ₹2,40,000.00 → 20.00 %, good.
	if got := SavingsRateBP(30000000, 24000000, 3, r); got.Value != 2000 || got.Band != Good {
		t.Fatalf("savings = %+v", got)
	}
	// (300 − 270.01) ÷ 300 = 9.9966… % → rounded down to 9.99 %, attention.
	if got := SavingsRateBP(30000, 27001, 3, r); got.Value != 999 || got.Band != Attention {
		t.Fatalf("savings = %+v", got)
	}
	// Spending more than income: (100 − 150.01) ÷ 100 = −50.01 % → −50.01 %.
	if got := SavingsRateBP(10000, 15001, 3, r); got.Value != -5001 || got.Band != Attention {
		t.Fatalf("savings = %+v", got)
	}
	// −0.005 % rounds down (towards −∞) to −0.01 %.
	if got := SavingsRateBP(2000000, 2000001, 3, r); got.Value != -1 {
		t.Fatalf("savings = %+v", got)
	}
	if got := SavingsRateBP(0, 100, 3, r); got.Band != NotEnoughData || got.Reason != ReasonNoIncome {
		t.Fatalf("no income = %+v", got)
	}
	if got := SavingsRateBP(100, 0, 2, r); got.Band != NotEnoughData || got.Reason != ReasonMonthsNotRecorded {
		t.Fatalf("two months = %+v", got)
	}
}

func TestDebtLoadWorkedExamples(t *testing.T) {
	r := Defaults().DebtLoad
	// EMIs ₹20,000 + card minimum ₹4,000 against ₹2,40,000 of income over 3 months (₹80,000 a month) → 30.00 %, good.
	in := DebtLoadInput{MonthlyEMIs: 2000000, CardMinimumDues: 400000, Income: 24000000, MonthsRecorded: 3}
	if got := DebtLoadBP(in, r); got.Value != 3000 || got.Band != Good {
		t.Fatalf("debt = %+v", got)
	}
	// One paisa more: 30.0000125 % → rounded up to 30.01 %, watch (never shown as 30.00 % good).
	in.CardMinimumDues++
	if got := DebtLoadBP(in, r); got.Value != 3001 || got.Band != Watch {
		t.Fatalf("debt = %+v", got)
	}
	// No loans and no cards: 0 %, good (a known zero, not missing).
	if got := DebtLoadBP(DebtLoadInput{Income: 100, MonthsRecorded: 3}, r); got.Value != 0 || got.Band != Good {
		t.Fatalf("debt = %+v", got)
	}
	for name, c := range map[string]struct {
		in     DebtLoadInput
		reason string
	}{
		"no income":    {DebtLoadInput{MonthlyEMIs: 5, MonthsRecorded: 3}, ReasonNoIncome},
		"two months":   {DebtLoadInput{Income: 5, MonthsRecorded: 2}, ReasonMonthsNotRecorded},
		"no statement": {DebtLoadInput{Income: 5, MonthsRecorded: 3, StatementMissing: true}, ReasonCardStatementMissing},
	} {
		if got := DebtLoadBP(c.in, r); got.Band != NotEnoughData || got.Reason != c.reason {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestCardUtilizationWorkedExamples(t *testing.T) {
	r := Defaults().CardUtilization
	// ₹30,000 of ₹1,00,000 → 30.00 %, good; ₹50,000.01 → 50.0001 % rounded up to 50.01 %, attention.
	if got := CardUtilizationBP(2, 3000000, 10000000, r); got.Value != 3000 || got.Band != Good {
		t.Fatalf("util = %+v", got)
	}
	if got := CardUtilizationBP(2, 5000001, 10000000, r); got.Value != 5001 || got.Band != Attention {
		t.Fatalf("util = %+v", got)
	}
	if got := CardUtilizationBP(1, 0, 10000000, r); got.Value != 0 || got.Band != Good {
		t.Fatalf("util = %+v", got)
	}
	if got := CardUtilizationBP(0, 0, 0, r); got.Reason != ReasonNoCards {
		t.Fatalf("no cards = %+v", got)
	}
	if got := CardUtilizationBP(1, 500, 0, r); got.Reason != ReasonNoCardLimits {
		t.Fatalf("no limits = %+v", got)
	}
}

func TestBudgetsAndBillsWorkedExamples(t *testing.T) {
	d := Defaults()
	// 2 of 3 budget periods kept: 66.666… % → 66.66 %, watch.
	if got := BudgetsKeptBP(2, 3, d.BudgetsKept); got.Value != 6666 || got.Band != Watch {
		t.Fatalf("budgets = %+v", got)
	}
	if got := BudgetsKeptBP(4, 5, d.BudgetsKept); got.Value != 8000 || got.Band != Good {
		t.Fatalf("budgets = %+v", got)
	}
	if got := BudgetsKeptBP(0, 0, d.BudgetsKept); got.Reason != ReasonNoClosedBudgetPeriods {
		t.Fatalf("budgets = %+v", got)
	}
	// 19 of 20 bills on time: 95.00 %, good; 18 of 19 = 94.736… → 94.73 %, watch.
	if got := BillsOnTimeBP(19, 20, d.BillsOnTime); got.Value != 9500 || got.Band != Good {
		t.Fatalf("bills = %+v", got)
	}
	if got := BillsOnTimeBP(18, 19, d.BillsOnTime); got.Value != 9473 || got.Band != Watch {
		t.Fatalf("bills = %+v", got)
	}
	if got := BillsOnTimeBP(0, 1, d.BillsOnTime); got.Value != 0 || got.Band != Attention {
		t.Fatalf("bills = %+v", got)
	}
	if got := BillsOnTimeBP(0, 0, d.BillsOnTime); got.Reason != ReasonNoBillsDue {
		t.Fatalf("bills = %+v", got)
	}
}

func TestCoverOnRecord(t *testing.T) {
	both := []string{CoverHealth, CoverLife}
	for _, c := range []struct {
		health, life bool
		req          []string
		band         string
		n, of        int64
	}{
		{true, true, both, Good, 2, 2}, {true, false, both, Watch, 1, 2}, {false, true, both, Watch, 1, 2}, {false, false, both, Attention, 0, 2},
		// The person requires health only: health alone is good.
		{true, false, []string{CoverHealth}, Good, 1, 1}, {false, true, []string{CoverHealth}, Attention, 0, 1},
	} {
		got := CoverRecorded(c.health, c.life, c.req)
		if got.Band != c.band || got.Value != c.n || got.Of != c.of {
			t.Errorf("%v/%v %v = %+v", c.health, c.life, c.req, got)
		}
	}
}

func TestRecordsUpToDate(t *testing.T) {
	d := Defaults().Records
	for _, c := range []struct {
		in    RecordsInput
		band  string
		share int64
	}{
		{RecordsInput{true, 7, 20, 1}, Good, 500},      // 7 days and exactly 5 %
		{RecordsInput{true, 7, 39, 2}, Watch, 513},     // 5.128… % rounds up to 5.13 %
		{RecordsInput{true, 8, 10, 0}, Watch, 0},       // 8 days
		{RecordsInput{true, 30, 10, 10}, Watch, 10000}, // 30 days is not more than 30
		{RecordsInput{true, 31, 0, 0}, Attention, 0},   // more than 30 days
		{RecordsInput{true, 0, 0, 0}, Good, 0},         // nothing to categorize: 0 %
		{RecordsInput{true, 2, 3, 1}, Watch, 3334},     // 33.33… % rounds up
		{RecordsInput{true, 45, 100, 100}, Attention, 10000},
	} {
		got := RecordsUpToDateBand(c.in, d)
		if got.Band != c.band || got.Second != c.share || got.Value != int64(c.in.DaysSinceLast) {
			t.Errorf("%+v = %+v, want %s %d", c.in, got, c.band, c.share)
		}
	}
	if got := RecordsUpToDateBand(RecordsInput{}, d); got.Band != NotEnoughData || got.Reason != ReasonNoTransactions {
		t.Fatalf("no transactions = %+v", got)
	}
}

// Changing a threshold changes only the band, never the figure.
func TestChangingAThresholdChangesOnlyTheBand(t *testing.T) {
	in := CushionInput{EssentialChosen: true, LiquidAccounts: 1, Liquid: 10000000, Essential: 7500000, MonthsRecorded: 3}
	a := CushionMonths(in, Defaults().Cushion)
	b := CushionMonths(in, Ratio{Good: 300, Attention: 100})
	if a.Value != b.Value || a.Value != 400 || a.Band != Watch || b.Band != Good {
		t.Fatalf("a=%+v b=%+v", a, b)
	}
	x := DebtLoadBP(DebtLoadInput{MonthlyEMIs: 45, Income: 300, MonthsRecorded: 3}, Defaults().DebtLoad)
	y := DebtLoadBP(DebtLoadInput{MonthlyEMIs: 45, Income: 300, MonthsRecorded: 3}, Ratio{Good: 5000, Attention: 6000})
	if x.Value != y.Value || x.Value != 4500 || x.Band != Attention || y.Band != Good {
		t.Fatalf("x=%+v y=%+v", x, y)
	}
}

func TestValidate(t *testing.T) {
	bad := []func(*Thresholds){
		func(t *Thresholds) { t.Cushion = Ratio{200, 300} },         // good below attention
		func(t *Thresholds) { t.DebtLoad = Ratio{4000, 3000} },      // lower is better: good above attention
		func(t *Thresholds) { t.CardUtilization = Ratio{-1, 10} },   // negative
		func(t *Thresholds) { t.BudgetsKept = Ratio{10001, 100} },   // over 100 %
		func(t *Thresholds) { t.Cushion = Ratio{12001, 100} },       // over 120 months
		func(t *Thresholds) { t.SavingsRate = Ratio{0, -10001} },    // under −100 %
		func(t *Thresholds) { t.CoverRequired = nil },               // nothing required
		func(t *Thresholds) { t.CoverRequired = []string{"motor"} }, // unknown kind
		func(t *Thresholds) { t.CoverRequired = []string{CoverLife, CoverLife} },
		func(t *Thresholds) { t.Records.GoodDays = 40 },               // good after attention
		func(t *Thresholds) { t.Records.AttentionDays = 400 },         // over a year
		func(t *Thresholds) { t.Records.GoodUncategorizedBP = 10001 }, // over 100 %
	}
	for i, mut := range bad {
		th := Defaults()
		mut(&th)
		if th.Validate() == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	ok := Defaults()
	ok.Cushion = Ratio{300, 300} // equal boundaries leave no watch band, which is allowed
	ok.SavingsRate = Ratio{0, -500}
	ok.CoverRequired = []string{CoverLife}
	if p := ok.Validate(); p != nil {
		t.Fatalf("valid thresholds refused: %v", p)
	}
}

func TestMonthsStringAndParse(t *testing.T) {
	for h, s := range map[int64]string{0: "0.00", 5: "0.05", 600: "6.00", 1234: "12.34", -150: "-1.50", -7: "-0.07"} {
		if got := MonthsString(h); got != s {
			t.Errorf("%d = %q", h, got)
		}
		if got, ok := ParseMonths(s); !ok || got != h {
			t.Errorf("parse %q = %d %v", s, got, ok)
		}
	}
	for _, s := range []string{"6", "6.5", "6.25"} {
		if _, ok := ParseMonths(s); !ok {
			t.Errorf("%q refused", s)
		}
	}
	if v, _ := ParseMonths("6.5"); v != 650 {
		t.Fatal("6.5")
	}
	for _, s := range []string{"", ".5", "6.255", "abc", "1.x", "--1", "1234567"} {
		if _, ok := ParseMonths(s); ok {
			t.Errorf("%q accepted", s)
		}
	}
}

// FloorDiv and CeilDiv equal the exact rational floor and ceiling for
// random inputs, including values that overflow int64 when multiplied.
func TestFloorCeilAgainstBigRat(t *testing.T) {
	rng := rand.New(rand.NewSource(73))
	for i := 0; i < 20000; i++ {
		num := rng.Int63n(1<<50) - 1<<49
		den := rng.Int63n(1<<45) + 1
		scale := []int64{100, 300, 10000, 30000}[rng.Intn(4)]
		exact := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(num), big.NewInt(scale)), big.NewInt(den))
		fl := new(big.Int).Div(exact.Num(), exact.Denom()) // Euclidean = floor for a positive denominator
		ce := new(big.Int).Set(fl)
		if !exact.IsInt() {
			ce.Add(ce, big.NewInt(1))
		}
		if got := FloorDiv(num, scale, den); got != fl.Int64() {
			t.Fatalf("floor(%d*%d/%d) = %d, want %v", num, scale, den, got, fl)
		}
		if got := CeilDiv(num, scale, den); got != ce.Int64() {
			t.Fatalf("ceil(%d*%d/%d) = %d, want %v", num, scale, den, got, ce)
		}
		// The band of the rounded figure is the band of the exact fraction.
		r := Ratio{Good: 3000, Attention: 4000}
		lower := CeilDiv(num, scale, den)
		exactLE := exact.Cmp(new(big.Rat).SetInt64(r.Good)) <= 0
		if (Band(DebtLoad, lower, r) == Good) != exactLE {
			t.Fatalf("rounded-up band disagrees with the exact one for %v", exact)
		}
		upper := FloorDiv(num, scale, den)
		exactGE := exact.Cmp(new(big.Rat).SetInt64(2000)) >= 0
		if (Band(SavingsRate, upper, Ratio{Good: 2000, Attention: 1000}) == Good) != exactGE {
			t.Fatalf("rounded-down band disagrees with the exact one for %v", exact)
		}
	}
}

func TestHeadlineCountsOnlyShownMeasures(t *testing.T) {
	h := Count([]string{Good, Good, Watch, Attention, NotEnoughData, Hidden, Hidden, Good})
	if h.Good != 3 || h.Shown != 6 || h.Watch != 1 || h.Attention != 1 || h.NotEnoughData != 1 {
		t.Fatalf("headline = %+v", h)
	}
	if h := Count(nil); h.Shown != 0 || h.Good != 0 {
		t.Fatal("empty")
	}
}
