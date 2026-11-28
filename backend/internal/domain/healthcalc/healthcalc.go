// Package healthcalc is the pure arithmetic of the Money Health Check
// (docs/WAVE4_FEATURES.md §5, docs/FEATURES.md §3.53, ADR-073): eight
// measures of a person's own money, each with its formula, its band and the
// thresholds in use. There is no hidden score: the headline is the number
// of measures in the good band.
//
// Exact figures: money is integer minor units of one currency (the
// person's base currency; other currencies are never added in). Ratios are
// basis points (10000 = 100 %) and the Cushion is in hundredths of a month.
//
// Rounding is never in the person's favour: a measure where higher is
// better is rounded down, one where lower is better is rounded up. With
// integer thresholds this makes the band of the shown figure exactly the
// band of the exact fraction (floor(x) ≥ T ⇔ x ≥ T and ceil(x) ≤ T ⇔
// x ≤ T), so what is shown and what is judged never disagree.
package healthcalc

import (
	"fmt"
	"math/big"
	"strconv"
)

// Measure keys, in display order.
const (
	Cushion         = "cushion"
	SavingsRate     = "savings_rate"
	DebtLoad        = "debt_load"
	CardUtilization = "card_utilization"
	BudgetsKept     = "budgets_kept"
	BillsOnTime     = "bills_on_time"
	CoverOnRecord   = "cover_on_record"
	RecordsUpToDate = "records_up_to_date"
)

// Keys lists every measure in display order.
var Keys = []string{Cushion, SavingsRate, DebtLoad, CardUtilization, BudgetsKept, BillsOnTime, CoverOnRecord, RecordsUpToDate}

// IsKey reports whether k is a measure key.
func IsKey(k string) bool {
	for _, x := range Keys {
		if x == k {
			return true
		}
	}
	return false
}

// Bands.
const (
	Good          = "good"
	Watch         = "watch"
	Attention     = "attention"
	NotEnoughData = "not_enough_data"
	Hidden        = "hidden"
)

// Reasons a measure has not enough data. Each names the missing input.
const (
	ReasonEssentialNotChosen    = "essential_categories_not_chosen"
	ReasonNoLiquidAccounts      = "no_liquid_accounts"
	ReasonNoEssentialSpending   = "no_essential_spending"
	ReasonMonthsNotRecorded     = "months_not_recorded"
	ReasonNoIncome              = "no_income"
	ReasonCardStatementMissing  = "card_statement_missing"
	ReasonNoCards               = "no_cards"
	ReasonNoCardLimits          = "no_card_limits"
	ReasonNoClosedBudgetPeriods = "no_closed_budget_periods"
	ReasonNoBillsDue            = "no_bills_due"
	ReasonNoTransactions        = "no_transactions"
	ReasonSourceUnavailable     = "source_unavailable"
)

// Cover kinds a person can require for Cover on record.
const (
	CoverHealth = "health"
	CoverLife   = "life"
)

// Directions of a measure.
const (
	HigherIsBetter = "higher_is_better"
	LowerIsBetter  = "lower_is_better"
)

// Months is the number of full months the income and spending measures
// look back over.
const Months = 3

// Ratio holds the two boundaries of a measure in its unit (basis points,
// or hundredths of a month for the Cushion). Where higher is better:
// value ≥ Good is good, value < Attention is attention, otherwise watch
// (Good ≥ Attention). Where lower is better: value ≤ Good is good,
// value > Attention is attention, otherwise watch (Good ≤ Attention).
type Ratio struct {
	Good      int64 `json:"good"`
	Attention int64 `json:"attention"`
}

// Records holds the Records up to date boundaries: good when the last
// transaction is at most GoodDays old and at most GoodUncategorizedBP of
// the last 30 days' transactions have no category; attention when the last
// transaction is more than AttentionDays old; otherwise watch.
type Records struct {
	GoodDays            int   `json:"good_days"`
	GoodUncategorizedBP int64 `json:"good_uncategorized_bp"`
	AttentionDays       int   `json:"attention_days"`
}

// Thresholds are the boundaries in use for every measure.
type Thresholds struct {
	Cushion         Ratio    `json:"cushion"`
	SavingsRate     Ratio    `json:"savings_rate"`
	DebtLoad        Ratio    `json:"debt_load"`
	CardUtilization Ratio    `json:"card_utilization"`
	BudgetsKept     Ratio    `json:"budgets_kept"`
	BillsOnTime     Ratio    `json:"bills_on_time"`
	CoverRequired   []string `json:"cover_on_record"`
	Records         Records  `json:"records_up_to_date"`
}

// Defaults are the common rules of thumb of the spec (stated as such on
// every screen; the person can change each one).
func Defaults() Thresholds {
	return Thresholds{
		Cushion:         Ratio{Good: 600, Attention: 300},   // ≥ 6 months good · < 3 attention
		SavingsRate:     Ratio{Good: 2000, Attention: 1000}, // ≥ 20 % · < 10 %
		DebtLoad:        Ratio{Good: 3000, Attention: 4000}, // ≤ 30 % · > 40 %
		CardUtilization: Ratio{Good: 3000, Attention: 5000}, // ≤ 30 % · > 50 %
		BudgetsKept:     Ratio{Good: 8000, Attention: 5000}, // ≥ 80 % · < 50 %
		BillsOnTime:     Ratio{Good: 9500, Attention: 8000}, // ≥ 95 % · < 80 %
		CoverRequired:   []string{CoverHealth, CoverLife},   // both · one · none
		Records:         Records{GoodDays: 7, GoodUncategorizedBP: 500, AttentionDays: 30},
	}
}

// Direction is the direction of a ratio measure.
func Direction(key string) string {
	switch key {
	case DebtLoad, CardUtilization:
		return LowerIsBetter
	}
	return HigherIsBetter
}

// RatioFor returns the boundaries of a ratio measure.
func (t Thresholds) RatioFor(key string) (Ratio, bool) {
	switch key {
	case Cushion:
		return t.Cushion, true
	case SavingsRate:
		return t.SavingsRate, true
	case DebtLoad:
		return t.DebtLoad, true
	case CardUtilization:
		return t.CardUtilization, true
	case BudgetsKept:
		return t.BudgetsKept, true
	case BillsOnTime:
		return t.BillsOnTime, true
	}
	return Ratio{}, false
}

// SetRatio replaces the boundaries of a ratio measure.
func (t *Thresholds) SetRatio(key string, r Ratio) {
	switch key {
	case Cushion:
		t.Cushion = r
	case SavingsRate:
		t.SavingsRate = r
	case DebtLoad:
		t.DebtLoad = r
	case CardUtilization:
		t.CardUtilization = r
	case BudgetsKept:
		t.BudgetsKept = r
	case BillsOnTime:
		t.BillsOnTime = r
	}
}

// Limits of what a person may set.
const (
	MaxCushionHundredths = 12000 // 120 months
	MinSavingsBP         = -10000
	MaxBP                = 10000
	MaxRecordsDays       = 365
)

// Problem is one invalid threshold: the measure key, the field and a
// stable code.
type Problem struct {
	Key   string
	Field string
	Code  string
}

// Problem codes.
const (
	CodeOutOfRange    = "threshold_out_of_range"
	CodeOrder         = "threshold_order"
	CodeCoverRequired = "cover_required_invalid"
)

func (p Problem) Error() string { return p.Key + "." + p.Field + ": " + p.Code }

// Validate checks every boundary and returns the first problem, if any.
func (t Thresholds) Validate() *Problem {
	for _, k := range []string{Cushion, SavingsRate, DebtLoad, CardUtilization, BudgetsKept, BillsOnTime} {
		r, _ := t.RatioFor(k)
		lo, hi := int64(0), int64(MaxBP)
		switch k {
		case Cushion:
			hi = MaxCushionHundredths
		case SavingsRate:
			lo = MinSavingsBP
		}
		for _, f := range []struct {
			name string
			v    int64
		}{{"good", r.Good}, {"attention", r.Attention}} {
			if f.v < lo || f.v > hi {
				return &Problem{Key: k, Field: f.name, Code: CodeOutOfRange}
			}
		}
		if Direction(k) == HigherIsBetter && r.Good < r.Attention || Direction(k) == LowerIsBetter && r.Good > r.Attention {
			return &Problem{Key: k, Field: "good", Code: CodeOrder}
		}
	}
	if len(t.CoverRequired) == 0 || len(t.CoverRequired) > 2 {
		return &Problem{Key: CoverOnRecord, Field: "required", Code: CodeCoverRequired}
	}
	seen := map[string]bool{}
	for _, c := range t.CoverRequired {
		if (c != CoverHealth && c != CoverLife) || seen[c] {
			return &Problem{Key: CoverOnRecord, Field: "required", Code: CodeCoverRequired}
		}
		seen[c] = true
	}
	r := t.Records
	if r.GoodDays < 0 || r.GoodDays > MaxRecordsDays {
		return &Problem{Key: RecordsUpToDate, Field: "good_days", Code: CodeOutOfRange}
	}
	if r.AttentionDays < 0 || r.AttentionDays > MaxRecordsDays {
		return &Problem{Key: RecordsUpToDate, Field: "attention_days", Code: CodeOutOfRange}
	}
	if r.GoodUncategorizedBP < 0 || r.GoodUncategorizedBP > MaxBP {
		return &Problem{Key: RecordsUpToDate, Field: "good_uncategorized_bp", Code: CodeOutOfRange}
	}
	if r.GoodDays > r.AttentionDays {
		return &Problem{Key: RecordsUpToDate, Field: "good_days", Code: CodeOrder}
	}
	return nil
}

// Band of a ratio value against its boundaries.
func Band(key string, v int64, r Ratio) string {
	if Direction(key) == LowerIsBetter {
		switch {
		case v <= r.Good:
			return Good
		case v > r.Attention:
			return Attention
		}
		return Watch
	}
	switch {
	case v >= r.Good:
		return Good
	case v < r.Attention:
		return Attention
	}
	return Watch
}

// FloorDiv is ⌊num × scale ÷ den⌋ (den > 0), exact for any int64 inputs.
func FloorDiv(num, scale, den int64) int64 { return div(num, scale, den, false) }

// CeilDiv is ⌈num × scale ÷ den⌉ (den > 0), exact for any int64 inputs.
func CeilDiv(num, scale, den int64) int64 { return div(num, scale, den, true) }

func div(num, scale, den int64, up bool) int64 {
	if den <= 0 {
		panic("healthcalc: denominator must be positive")
	}
	n := new(big.Int).Mul(big.NewInt(num), big.NewInt(scale))
	q, m := new(big.Int).DivMod(n, big.NewInt(den), new(big.Int)) // Euclidean: m ≥ 0, so q is the floor
	if up && m.Sign() != 0 {
		q.Add(q, big.NewInt(1))
	}
	if !q.IsInt64() {
		if q.Sign() > 0 {
			return 1<<63 - 1
		}
		return -1 << 63
	}
	return q.Int64()
}

// MonthsString formats hundredths of a month as a decimal string with two
// places ("6.25", "-1.50").
func MonthsString(h int64) string {
	sign := ""
	u := h
	if h < 0 {
		sign, u = "-", -h
	}
	return fmt.Sprintf("%s%d.%02d", sign, u/100, u%100)
}

// ParseMonths parses a decimal string with at most two places into
// hundredths of a month.
func ParseMonths(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	neg := false
	if s[0] == '-' {
		neg, s = true, s[1:]
	}
	whole, frac := s, ""
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			whole, frac = s[:i], s[i+1:]
			break
		}
	}
	if whole == "" || len(frac) > 2 || len(whole) > 6 {
		return 0, false
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 {
		return 0, false
	}
	var f int64
	if frac != "" {
		for len(frac) < 2 {
			frac += "0"
		}
		x, err := strconv.ParseInt(frac, 10, 64)
		if err != nil || x < 0 {
			return 0, false
		}
		f = x
	}
	v := w*100 + f
	if neg {
		v = -v
	}
	return v, true
}

// Result is one measure's outcome.
type Result struct {
	Band string
	// Reason names the missing input when Band is NotEnoughData.
	Reason string
	// Value is the figure in the measure's unit: basis points for ratios,
	// hundredths of a month for the Cushion, days for Records up to date,
	// the number of required cover kinds recorded for Cover on record.
	Value int64
	// Second is the share of uncategorized transactions (basis points,
	// rounded up) for Records up to date; Of is the number of required
	// kinds for Cover on record.
	Second int64
	Of     int64
}

func missing(reason string) Result { return Result{Band: NotEnoughData, Reason: reason} }

// CushionInput are the Cushion's inputs (base currency, minor units).
type CushionInput struct {
	EssentialChosen bool  // the person chose at least one essential category
	LiquidAccounts  int   // liquid accounts in the base currency
	Liquid          int64 // Σ their tracked balances today
	Essential       int64 // net essential spending over the Months full months
	MonthsRecorded  int   // how many of those months have any counted transaction
}

// CushionMonths: months = liquid ÷ (essential ÷ Months), in hundredths of a
// month rounded down. Not enough data without essential categories, liquid
// accounts, essential spending or a full Months of records.
func CushionMonths(in CushionInput, r Ratio) Result {
	switch {
	case !in.EssentialChosen:
		return missing(ReasonEssentialNotChosen)
	case in.LiquidAccounts == 0:
		return missing(ReasonNoLiquidAccounts)
	case in.MonthsRecorded < Months:
		return missing(ReasonMonthsNotRecorded)
	case in.Essential <= 0:
		return missing(ReasonNoEssentialSpending)
	}
	v := FloorDiv(in.Liquid, 100*Months, in.Essential)
	return Result{Band: Band(Cushion, v, r), Value: v}
}

// SavingsRateBP: (income − spending) ÷ income over the Months full months,
// in basis points rounded down (it is negative when spending is more than
// income). Not enough data without income or a full Months of records.
func SavingsRateBP(income, spending int64, monthsRecorded int, r Ratio) Result {
	switch {
	case monthsRecorded < Months:
		return missing(ReasonMonthsNotRecorded)
	case income <= 0:
		return missing(ReasonNoIncome)
	}
	v := FloorDiv(income-spending, 10000, income)
	return Result{Band: Band(SavingsRate, v, r), Value: v}
}

// DebtLoadInput are the Debt load inputs (base currency, minor units).
type DebtLoadInput struct {
	MonthlyEMIs      int64 // Σ current EMIs of open loans not billed to a card
	CardMinimumDues  int64 // Σ minimum due of each card's latest recorded statement
	StatementMissing bool  // a card that owes money has no recorded statement
	Income           int64 // income over the Months full months
	MonthsRecorded   int
}

// DebtLoadBP: (monthly EMIs + card minimum dues) ÷ (income ÷ Months), in
// basis points rounded up.
func DebtLoadBP(in DebtLoadInput, r Ratio) Result {
	switch {
	case in.MonthsRecorded < Months:
		return missing(ReasonMonthsNotRecorded)
	case in.Income <= 0:
		return missing(ReasonNoIncome)
	case in.StatementMissing:
		return missing(ReasonCardStatementMissing)
	}
	v := CeilDiv(in.MonthlyEMIs+in.CardMinimumDues, 10000*Months, in.Income)
	return Result{Band: Band(DebtLoad, v, r), Value: v}
}

// CardUtilizationBP: outstanding of the cards with a limit ÷ their limits,
// in basis points rounded up. Cards without a limit are left out (and
// listed by the caller).
func CardUtilizationBP(cards int, outstandingWithLimit, limits int64, r Ratio) Result {
	switch {
	case cards == 0:
		return missing(ReasonNoCards)
	case limits <= 0:
		return missing(ReasonNoCardLimits)
	}
	v := CeilDiv(outstandingWithLimit, 10000, limits)
	return Result{Band: Band(CardUtilization, v, r), Value: v}
}

// BudgetsKeptBP: budget periods within their limit ÷ budget periods (the
// last closed periods of each budget), in basis points rounded down.
func BudgetsKeptBP(kept, total int64, r Ratio) Result {
	if total <= 0 {
		return missing(ReasonNoClosedBudgetPeriods)
	}
	v := FloorDiv(kept, 10000, total)
	return Result{Band: Band(BudgetsKept, v, r), Value: v}
}

// BillsOnTimeBP: bills paid on or before their due date ÷ bills due, in
// basis points rounded down.
func BillsOnTimeBP(onTime, due int64, r Ratio) Result {
	if due <= 0 {
		return missing(ReasonNoBillsDue)
	}
	v := FloorDiv(onTime, 10000, due)
	return Result{Band: Band(BillsOnTime, v, r), Value: v}
}

// CoverRecorded: how many of the required kinds have an active policy on
// record. All of them is good, some is watch, none is attention.
func CoverRecorded(hasHealth, hasLife bool, required []string) Result {
	var n int64
	for _, k := range required {
		if k == CoverHealth && hasHealth || k == CoverLife && hasLife {
			n++
		}
	}
	of := int64(len(required))
	band := Watch
	switch {
	case of > 0 && n == of:
		band = Good
	case n == 0:
		band = Attention
	}
	return Result{Band: band, Value: n, Of: of}
}

// RecordsInput are the Records up to date inputs.
type RecordsInput struct {
	HasTransactions bool  // any transaction on or before today
	DaysSinceLast   int   // today − the last transaction's date
	Categorizable   int64 // income, expense and refund transactions in the last 30 days
	Uncategorized   int64 // of those, the ones without a category
}

// RecordsUpToDateBand: days since the last transaction and the share of
// uncategorized transactions in the last 30 days (basis points rounded up;
// 0 when there is none to categorize).
func RecordsUpToDateBand(in RecordsInput, t Records) Result {
	if !in.HasTransactions {
		return missing(ReasonNoTransactions)
	}
	var share int64
	if in.Categorizable > 0 {
		share = CeilDiv(in.Uncategorized, 10000, in.Categorizable)
	}
	band := Watch
	switch {
	case in.DaysSinceLast > t.AttentionDays:
		band = Attention
	case in.DaysSinceLast <= t.GoodDays && share <= t.GoodUncategorizedBP:
		band = Good
	}
	return Result{Band: band, Value: int64(in.DaysSinceLast), Second: share}
}

// Headline counts the measures in each band. Shown is every measure that
// is not hidden; Good is the headline "Good of Shown in the good band".
type Headline struct {
	Good          int
	Watch         int
	Attention     int
	NotEnoughData int
	Shown         int
}

// Count builds the headline from the bands.
func Count(bands []string) Headline {
	var h Headline
	for _, b := range bands {
		switch b {
		case Hidden:
			continue
		case Good:
			h.Good++
		case Watch:
			h.Watch++
		case Attention:
			h.Attention++
		case NotEnoughData:
			h.NotEnoughData++
		}
		h.Shown++
	}
	return h
}
