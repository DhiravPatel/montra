// Package giftcalc is the exact, deterministic arithmetic of the Gift
// Register (docs/PENDING_FEATURE.md §3.5): the suggested amount for an
// event from the person's own rule (match the last gift received, last
// received + X %, a fixed amount by relation, or the average of what the
// family gave), optional shagun rounding, the fallback to the relation
// table, reciprocity totals per currency and season budget usage.
//
// Every amount is integer minor units of one currency. Nothing is ever
// added or compared across currencies and no floating point is used. Every
// suggestion carries the steps that produced it, so a person can always
// expand "Why this number".
package giftcalc

import (
	"errors"
	"sort"
	"time"

	"montra/backend/internal/domain/budgetcalc"
	"montra/backend/internal/domain/money"
)

// Suggestion rules.
const (
	RuleMatchLast       = "match_last"
	RuleLastPlusPercent = "last_plus_percent"
	RuleRelationTable   = "relation_table"
	RuleAverage         = "average"
)

// Rules lists the rule kinds in display order.
var Rules = []string{RuleMatchLast, RuleLastPlusPercent, RuleRelationTable, RuleAverage}

// Relations a family card can have.
var Relations = []string{"close_family", "relative", "friend", "colleague", "neighbour", "other"}

// Directions and kinds of a gift.
const (
	Given    = "given"
	Received = "received"
	Cash     = "cash"
	Item     = "item"
)

// MaxPercent bounds "last received + X %".
const MaxPercent = 100

// Errors.
var (
	ErrUnknownRule = errors.New("unknown suggestion rule")
	ErrPercent     = errors.New("percent must be between 0 and 100")
	ErrAmount      = errors.New("amount must be positive")
)

// Gift is one gift as the calculations see it.
type Gift struct {
	ID          string
	Direction   string // given | received
	Kind        string // cash | item
	AmountMinor int64  // an item's estimated value
	Currency    string
	Date        time.Time
	Seq         int64 // creation order: breaks ties between gifts on the same date (higher = later)
	EventTitle  string
}

// Rule is the person's suggestion rule (or an event's override).
type Rule struct {
	Kind     string
	Percent  int
	Rounding bool
}

// Validate checks the rule.
func (r Rule) Validate() error {
	switch r.Kind {
	case RuleMatchLast, RuleLastPlusPercent, RuleRelationTable, RuleAverage:
	default:
		return ErrUnknownRule
	}
	if r.Percent < 0 || r.Percent > MaxPercent {
		return ErrPercent
	}
	return nil
}

// Step codes of "Why this number" (clients localize them).
const (
	StepLastReceived  = "last_received"   // the most recent cash gift they gave (amount, date, event)
	StepPercentAdded  = "percent_added"   // + percent % of it (amount = the result)
	StepAverage       = "average"         // sum of count gifts / count (amount = the average, sum in Sum)
	StepRelation      = "relation_amount" // the amount for their relation (amount, relation)
	StepNoHistory     = "no_history"      // nothing received from them in this currency, so the relation table is used
	StepShagunRounded = "shagun_rounding" // rounded to the nearest RoundedTo, then + one unit so it ends in 1
	StepResult        = "result"          // the suggested amount
)

// Step is one line of the working.
type Step struct {
	Code        string
	AmountMinor int64
	Percent     int
	Count       int
	SumMinor    int64
	RoundedTo   int64 // shagun rounding: the step it rounded to (minor units)
	FromMinor   int64 // shagun rounding: the amount before rounding
	Relation    string
	GiftID      string
	Date        time.Time
	EventTitle  string
}

// Reasons there is no suggestion.
const (
	NoneNoHistoryNoRelation = "no_history_no_relation" // nothing received in this currency and no relation amount for it
	NoneNoRelation          = "no_relation"            // relation rule, but the family has no relation set
	NoneNoRelationAmount    = "no_relation_amount"     // relation rule, but no amount for that relation in this currency
)

// Suggestion is a suggested amount with its working.
type Suggestion struct {
	AmountMinor int64
	Currency    string
	Rule        string // the rule asked for
	Basis       string // the rule actually used (relation_table when it fell back)
	Fallback    bool   // the rule had no history and fell back to the relation table
	Rounded     bool
	Steps       []Step
}

// Input is everything a suggestion needs.
type Input struct {
	Rule     Rule
	Currency string
	Exponent int // minor-unit exponent of Currency
	// History is every gift with the family, both ways and in any currency:
	// only cash gifts they gave (received) in Currency are used.
	History  []Gift
	Relation string // the family's relation ("" when not set)
	// RelationAmounts are the relation table amounts in Currency.
	RelationAmounts map[string]int64
}

// receivedCash returns the cash gifts received in cur, most recent first.
func receivedCash(h []Gift, cur string) []Gift {
	out := make([]Gift, 0, len(h))
	for _, g := range h {
		if g.Direction == Received && g.Kind == Cash && g.Currency == cur && g.AmountMinor > 0 {
			out = append(out, g)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Date.Equal(out[j].Date) {
			return out[i].Date.After(out[j].Date)
		}
		return out[i].Seq > out[j].Seq
	})
	return out
}

// Suggest applies the rule. It returns nil and a reason (one of the None*
// constants) when there is no suggestion.
func Suggest(in Input) (*Suggestion, string, error) {
	if err := in.Rule.Validate(); err != nil {
		return nil, "", err
	}
	s := &Suggestion{Currency: in.Currency, Rule: in.Rule.Kind, Basis: in.Rule.Kind}
	got := false
	if in.Rule.Kind != RuleRelationTable {
		recv := receivedCash(in.History, in.Currency)
		if len(recv) > 0 {
			got = true
			last := recv[0]
			switch in.Rule.Kind {
			case RuleMatchLast:
				s.AmountMinor = last.AmountMinor
				s.Steps = append(s.Steps, lastStep(last))
			case RuleLastPlusPercent:
				s.Steps = append(s.Steps, lastStep(last))
				v, err := money.MulRatio(last.AmountMinor, int64(100+in.Rule.Percent), 100)
				if err != nil {
					return nil, "", err
				}
				s.AmountMinor = v
				s.Steps = append(s.Steps, Step{Code: StepPercentAdded, Percent: in.Rule.Percent, AmountMinor: v})
			case RuleAverage:
				var sum int64
				for _, g := range recv {
					var err error
					if sum, err = money.Add(sum, g.AmountMinor); err != nil {
						return nil, "", err
					}
				}
				v, err := money.MulRatio(sum, 1, int64(len(recv)))
				if err != nil {
					return nil, "", err
				}
				s.AmountMinor = v
				s.Steps = append(s.Steps, Step{Code: StepAverage, Count: len(recv), SumMinor: sum, AmountMinor: v})
			}
		}
	}
	if !got {
		if in.Relation == "" {
			if in.Rule.Kind == RuleRelationTable {
				return nil, NoneNoRelation, nil
			}
			return nil, NoneNoHistoryNoRelation, nil
		}
		amt, ok := in.RelationAmounts[in.Relation]
		if !ok || amt <= 0 {
			if in.Rule.Kind == RuleRelationTable {
				return nil, NoneNoRelationAmount, nil
			}
			return nil, NoneNoHistoryNoRelation, nil
		}
		if in.Rule.Kind != RuleRelationTable {
			s.Fallback = true
			s.Steps = append(s.Steps, Step{Code: StepNoHistory})
		}
		s.Basis = RuleRelationTable
		s.AmountMinor = amt
		s.Steps = append(s.Steps, Step{Code: StepRelation, Relation: in.Relation, AmountMinor: amt})
	}
	if in.Rule.Rounding {
		r, step, err := ShagunRound(s.AmountMinor, in.Exponent)
		if err != nil {
			return nil, "", err
		}
		s.Steps = append(s.Steps, Step{Code: StepShagunRounded, FromMinor: s.AmountMinor, RoundedTo: step, AmountMinor: r})
		s.AmountMinor, s.Rounded = r, true
	}
	s.Steps = append(s.Steps, Step{Code: StepResult, AmountMinor: s.AmountMinor})
	return s, "", nil
}

func lastStep(g Gift) Step {
	return Step{Code: StepLastReceived, AmountMinor: g.AmountMinor, GiftID: g.ID, Date: g.Date, EventTitle: g.EventTitle}
}

func pow10(exp int) int64 {
	v := int64(1)
	for i := 0; i < exp; i++ {
		v *= 10
	}
	return v
}

// ShagunRound rounds an amount to the nearest hundred (the nearest ten
// below 100) in major units, ties up, then adds one major unit so it ends
// in 1: ₹500 → ₹501, ₹1,100 → ₹1,101, ₹2,311.10 → ₹2,301, ₹2,101 stays
// ₹2,101. An amount that rounds to zero rounds to the step itself (₹4 →
// ₹11). It returns the result and the step (both in minor units).
func ShagunRound(minor int64, exponent int) (int64, int64, error) {
	if minor <= 0 {
		return 0, 0, ErrAmount
	}
	if exponent < 0 || exponent > 4 {
		exponent = 2
	}
	unit := pow10(exponent)
	step := 100 * unit
	if minor < step {
		step = 10 * unit
	}
	q, err := money.MulRatio(minor, 1, step) // nearest, ties away from zero (up for positives)
	if err != nil {
		return 0, 0, err
	}
	if q < 1 {
		q = 1
	}
	r := q*step + unit
	if r <= 0 || r > 1_000_000_000_000_000 {
		return 0, 0, money.ErrOverflow
	}
	return r, step, nil
}

// Side is one direction of reciprocity totals in one currency.
type Side struct {
	CashMinor          int64
	ItemsEstimateMinor int64 // estimated value of items (always labelled "estimated")
	Count              int
}

// Totals are reciprocity totals in one currency.
type Totals struct {
	Currency string
	Given    Side
	Received Side
}

// Reciprocity sums the history both ways, per currency (sorted by
// currency). Currencies are never added together.
func Reciprocity(gifts []Gift) ([]Totals, error) {
	by := map[string]*Totals{}
	for _, g := range gifts {
		t := by[g.Currency]
		if t == nil {
			t = &Totals{Currency: g.Currency}
			by[g.Currency] = t
		}
		side := &t.Given
		if g.Direction == Received {
			side = &t.Received
		}
		var err error
		if g.Kind == Item {
			side.ItemsEstimateMinor, err = money.Add(side.ItemsEstimateMinor, g.AmountMinor)
		} else {
			side.CashMinor, err = money.Add(side.CashMinor, g.AmountMinor)
		}
		if err != nil {
			return nil, err
		}
		side.Count++
	}
	out := make([]Totals, 0, len(by))
	for _, t := range by {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out, nil
}

// Thresholds of a season budget alert.
var Thresholds = []int16{80, 100}

// Usage is a season budget's use in one currency.
type Usage struct {
	Currency       string
	BudgetMinor    int64 // 0: no budget in this currency
	GivenMinor     int64
	PlannedMinor   int64
	UsedMinor      int64 // given + planned
	RemainingMinor int64 // budget − used (negative: over budget); 0 without a budget
	PercentBP      int64 // used / budget in basis points; 0 without a budget
	Reached        []int16
}

// SeasonUsage combines budgets, given and planned amounts per currency
// (sorted: currencies with a budget first, then by code).
func SeasonUsage(budgets, given, planned map[string]int64) ([]Usage, error) {
	curs := map[string]bool{}
	for _, m := range []map[string]int64{budgets, given, planned} {
		for c := range m {
			curs[c] = true
		}
	}
	out := make([]Usage, 0, len(curs))
	for c := range curs {
		u := Usage{Currency: c, BudgetMinor: budgets[c], GivenMinor: given[c], PlannedMinor: planned[c]}
		var err error
		if u.UsedMinor, err = money.Add(u.GivenMinor, u.PlannedMinor); err != nil {
			return nil, err
		}
		if u.BudgetMinor > 0 {
			if u.RemainingMinor, err = money.Sub(u.BudgetMinor, u.UsedMinor); err != nil {
				return nil, err
			}
			u.PercentBP = money.PercentBasisPoints(u.UsedMinor, u.BudgetMinor)
			u.Reached = budgetcalc.ReachedThresholds(u.UsedMinor, u.BudgetMinor, Thresholds)
		}
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].BudgetMinor > 0) != (out[j].BudgetMinor > 0) {
			return out[i].BudgetMinor > 0
		}
		return out[i].Currency < out[j].Currency
	})
	return out, nil
}

// EnvelopeTotals are the entries of an envelope count in one currency.
type EnvelopeTotals struct {
	Currency           string
	CashMinor          int64
	CashCount          int
	ItemsEstimateMinor int64
	ItemCount          int
}

// Envelopes sums received gifts entered at an event, per currency.
func Envelopes(gifts []Gift) ([]EnvelopeTotals, error) {
	by := map[string]*EnvelopeTotals{}
	for _, g := range gifts {
		if g.Direction != Received {
			continue
		}
		t := by[g.Currency]
		if t == nil {
			t = &EnvelopeTotals{Currency: g.Currency}
			by[g.Currency] = t
		}
		var err error
		if g.Kind == Item {
			t.ItemsEstimateMinor, err = money.Add(t.ItemsEstimateMinor, g.AmountMinor)
			t.ItemCount++
		} else {
			t.CashMinor, err = money.Add(t.CashMinor, g.AmountMinor)
			t.CashCount++
		}
		if err != nil {
			return nil, err
		}
	}
	out := make([]EnvelopeTotals, 0, len(by))
	for _, t := range by {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out, nil
}
