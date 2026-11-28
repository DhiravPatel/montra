package insights

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/google/uuid"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/money"
)

// Savings suggestions (spec §4.13, §20B.14, SAV-001) carry their numbers in
// a structured form: the inputs and every arithmetic step in minor units,
// the assumptions and trade-offs as codes with params, and a 1-, 6- and
// 12-month horizon computed exactly from the same rates. Nothing here is a
// promise: the projection says whether the amount is a saving, an upper
// bound on one, or only a cost made visible.

// Projection kinds of a savings block.
const (
	// ProjectionSaving: the amount following the suggestion would save,
	// given the assumptions.
	ProjectionSaving = "saving"
	// ProjectionSavingUpTo: an upper bound; only part may be avoidable.
	ProjectionSavingUpTo = "saving_up_to"
	// ProjectionCost: what the items cost over the horizon; no saving is
	// claimed (cost visibility).
	ProjectionCost = "cost"
)

// HorizonMonths are the horizons every savings block projects.
var HorizonMonths = []int64{1, 6, 12}

// CodedNoteDTO is an assumption or trade-off: a stable code clients
// localize, with the values it refers to.
type CodedNoteDTO struct {
	Code   string         `json:"code" doc:"Stable code; see docs/API.md (Savings suggestions)"`
	Params map[string]any `json:"params,omitempty" doc:"Values the code refers to: amounts as Money objects, counts as numbers, names, dates (YYYY-MM-DD), months (YYYY-MM) and IDs as strings"`
}

// EvidenceRefDTO names one of the caller's records an insight is based on.
type EvidenceRefDTO struct {
	Type string    `json:"type" enum:"transaction,subscription,subscription_event,recurring_rule,recurring_occurrence,budget,category,merchant,account,tracked_product,price_point"`
	ID   uuid.UUID `json:"id"`
}

// SavingsInputDTO is one number a calculation starts from.
type SavingsInputDTO struct {
	Code   string          `json:"code" doc:"What the number is, e.g. subscription_price, month_total, payment, period_overspend; see docs/API.md"`
	Amount apitypes.Money  `json:"amount"`
	Ref    *EvidenceRefDTO `json:"ref,omitempty" doc:"The record the number comes from"`
	Params map[string]any  `json:"params,omitempty" doc:"Context: name, month (YYYY-MM), local_date, billing_frequency, interval_count, interval_unit, period_start, period_end, limit, spent"`
}

// SavingsStepDTO is one exact arithmetic step in minor units.
type SavingsStepDTO struct {
	Code        string           `json:"code" doc:"What the step computes, e.g. monthly_equivalent, total, usual_month, increase, per_period_average, saving"`
	Op          string           `json:"op" enum:"sum,subtract,multiply_ratio,median,minimum" doc:"sum: all operands; subtract: first minus second; multiply_ratio: operand × numerator ÷ denominator, rounded half away from zero to the minor unit; median and minimum: of the operands"`
	Operands    []apitypes.Money `json:"operands"`
	Numerator   *int64           `json:"numerator,omitempty"`
	Denominator *int64           `json:"denominator,omitempty"`
	Result      apitypes.Money   `json:"result"`
	Params      map[string]any   `json:"params,omitempty" doc:"Context, e.g. the subscription name"`
}

// SavingsRateDTO turns a base amount into a monthly figure:
// base × months × numerator ÷ denominator for any horizon.
type SavingsRateDTO struct {
	Base        apitypes.Money  `json:"base"`
	Numerator   int64           `json:"numerator"`
	Denominator int64           `json:"denominator"`
	Ref         *EvidenceRefDTO `json:"ref,omitempty"`
}

// SavingsCalculationDTO shows how the monthly amount was reached.
type SavingsCalculationDTO struct {
	Inputs []SavingsInputDTO `json:"inputs"`
	Steps  []SavingsStepDTO  `json:"steps"`
	Rates  []SavingsRateDTO  `json:"rates" doc:"The horizon for N months is the sum over rates of base × N × numerator ÷ denominator, each rounded half away from zero to the minor unit"`
	Result apitypes.Money    `json:"result" doc:"The monthly amount (the 1-month horizon)"`
	// Rounding names the rounding applied by multiply_ratio and rates.
	Rounding string `json:"rounding" enum:"half_away_from_zero"`
}

// SavingsHorizonDTO is the projected amount over a number of months.
type SavingsHorizonDTO struct {
	Months int64          `json:"months" minimum:"1" maximum:"12" doc:"1, 6 or 12"`
	Amount apitypes.Money `json:"amount"`
}

// SavingsDTO is a savings suggestion's calculation, assumptions, horizon
// and trade-offs. Amounts are in the one currency of the suggestion.
type SavingsDTO struct {
	Projection  string                `json:"projection" enum:"saving,saving_up_to,cost" doc:"saving: what following the suggestion could save under the assumptions; saving_up_to: an upper bound (only part may be avoidable); cost: what the items cost (visibility; no saving is claimed)"`
	Monthly     apitypes.Money        `json:"monthly" doc:"Projected amount per month"`
	Horizon     []SavingsHorizonDTO   `json:"horizon" doc:"1, 6 and 12 months, each computed exactly from calculation.rates"`
	Calculation SavingsCalculationDTO `json:"calculation"`
	Assumptions []CodedNoteDTO        `json:"assumptions" doc:"Codes: see docs/API.md (Savings suggestions)"`
	TradeOffs   []CodedNoteDTO        `json:"trade_offs" doc:"Codes: see docs/API.md (Savings suggestions)"`
}

// savingsBuilder collects a calculation in one currency.
type savingsBuilder struct {
	cur         string
	projection  string
	inputs      []SavingsInputDTO
	steps       []SavingsStepDTO
	rates       []SavingsRateDTO
	assumptions []CodedNoteDTO
	tradeOffs   []CodedNoteDTO
}

func newSavings(cur, projection string) *savingsBuilder {
	return &savingsBuilder{cur: cur, projection: projection}
}

func ref(kind string, id uuid.UUID) *EvidenceRefDTO { return &EvidenceRefDTO{Type: kind, ID: id} }

func (b *savingsBuilder) input(code string, minor int64, r *EvidenceRefDTO, params map[string]any) *savingsBuilder {
	b.inputs = append(b.inputs, SavingsInputDTO{Code: code, Amount: moneyOf(minor, b.cur), Ref: r, Params: params})
	return b
}

func (b *savingsBuilder) moneys(vals []int64) []apitypes.Money {
	out := make([]apitypes.Money, len(vals))
	for i, v := range vals {
		out[i] = moneyOf(v, b.cur)
	}
	return out
}

// sum adds the operands and records the step.
func (b *savingsBuilder) sum(code string, vals []int64) int64 {
	var total int64
	for _, v := range vals {
		total += v
	}
	b.steps = append(b.steps, SavingsStepDTO{Code: code, Op: "sum", Operands: b.moneys(vals), Result: moneyOf(total, b.cur)})
	return total
}

// subtract records a − c.
func (b *savingsBuilder) subtract(code string, a, c int64) int64 {
	b.steps = append(b.steps, SavingsStepDTO{Code: code, Op: "subtract", Operands: b.moneys([]int64{a, c}), Result: moneyOf(a-c, b.cur)})
	return a - c
}

// ratio records round(v × num ÷ den), half away from zero.
func (b *savingsBuilder) ratio(code string, v, num, den int64, params map[string]any) (int64, error) {
	r, err := money.MulRatio(v, num, den)
	if err != nil {
		return 0, err
	}
	n, d := num, den
	b.steps = append(b.steps, SavingsStepDTO{Code: code, Op: "multiply_ratio", Operands: b.moneys([]int64{v}), Numerator: &n, Denominator: &d,
		Result: moneyOf(r, b.cur), Params: params})
	return r, nil
}

// median records the median of an odd number of values (exact), or the
// lower middle value of an even number (never an invented amount).
func (b *savingsBuilder) median(code string, vals []int64) int64 {
	m := medianOf(vals)
	b.steps = append(b.steps, SavingsStepDTO{Code: code, Op: "median", Operands: b.moneys(vals), Result: moneyOf(m, b.cur)})
	return m
}

// minimum records the smallest value.
func (b *savingsBuilder) minimum(code string, vals []int64) int64 {
	m := vals[0]
	for _, v := range vals[1:] {
		m = min(m, v)
	}
	b.steps = append(b.steps, SavingsStepDTO{Code: code, Op: "minimum", Operands: b.moneys(vals), Result: moneyOf(m, b.cur)})
	return m
}

// rate adds base × num ÷ den per month to the projection.
func (b *savingsBuilder) rate(base, num, den int64, r *EvidenceRefDTO) *savingsBuilder {
	b.rates = append(b.rates, SavingsRateDTO{Base: moneyOf(base, b.cur), Numerator: num, Denominator: den, Ref: r})
	return b
}

func (b *savingsBuilder) assume(code string, params map[string]any) *savingsBuilder {
	b.assumptions = append(b.assumptions, CodedNoteDTO{Code: code, Params: params})
	return b
}

func (b *savingsBuilder) tradeOff(code string, params map[string]any) *savingsBuilder {
	b.tradeOffs = append(b.tradeOffs, CodedNoteDTO{Code: code, Params: params})
	return b
}

// build computes the horizon from the rates: for N months, the sum over
// rates of round(base × N × num ÷ den). Every block also states that it is
// based on past records and is not a guarantee.
func (b *savingsBuilder) build() (SavingsDTO, error) {
	if len(b.rates) == 0 {
		return SavingsDTO{}, fmt.Errorf("savings without a rate")
	}
	b.assume("past_records_only", nil)
	b.assume("not_guaranteed", nil)
	b.assume("same_currency_only", map[string]any{"currency": b.cur})
	horizon := make([]SavingsHorizonDTO, 0, len(HorizonMonths))
	for _, months := range HorizonMonths {
		total, err := horizonAmount(b.rates, months)
		if err != nil {
			return SavingsDTO{}, err
		}
		horizon = append(horizon, SavingsHorizonDTO{Months: months, Amount: moneyOf(total, b.cur)})
	}
	monthly := horizon[0].Amount
	if b.tradeOffs == nil {
		b.tradeOffs = []CodedNoteDTO{}
	}
	return SavingsDTO{Projection: b.projection, Monthly: monthly, Horizon: horizon,
		Calculation: SavingsCalculationDTO{Inputs: b.inputs, Steps: nonNil(b.steps), Rates: b.rates, Result: monthly, Rounding: "half_away_from_zero"},
		Assumptions: b.assumptions, TradeOffs: b.tradeOffs}, nil
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// horizonAmount is the exact projection for a number of months.
func horizonAmount(rates []SavingsRateDTO, months int64) (int64, error) {
	var total int64
	for _, r := range rates {
		v, err := money.MulRatio(r.Base.AmountMinor, months*r.Numerator, r.Denominator)
		if err != nil {
			return 0, err
		}
		total += v
	}
	return total, nil
}

// medianOf returns the median of an odd count, or the lower middle value of
// an even count, so the result is always one of the user's own amounts.
func medianOf(vals []int64) int64 {
	s := append([]int64(nil), vals...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[(len(s)-1)/2]
}

// readTyped converts a JSON-shaped evidence value into a typed DTO.
func readTyped[T any](v any) *T {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out T
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return &out
}

// refKeys maps evidence and message_params keys to the record type they
// name (single IDs and lists).
var refKeys = []struct{ key, kind string }{
	{"transaction_id", "transaction"},
	{"transaction_ids", "transaction"},
	{"subscription_id", "subscription"},
	{"subscription_ids", "subscription"},
	{"recurring_rule_id", "recurring_rule"},
	{"occurrence_id", "recurring_occurrence"},
	{"budget_id", "budget"},
	{"merchant_id", "merchant"},
	{"category_id", "category"},
	{"account_id", "account"},
	{"tracked_product_id", "tracked_product"},
	{"price_point_id", "price_point"},
	{"price_point_ids", "price_point"},
}

// evidenceRefs lists the records an insight cites, in a stable order:
// evidence and message_params keys, then savings inputs and rates, then
// the seasonal reference transactions. Each record appears once.
func evidenceRefs(ev, params map[string]any, s *SavingsDTO, season *SeasonalityDTO) []EvidenceRefDTO {
	seen := map[uuid.UUID]bool{}
	var out []EvidenceRefDTO
	add := func(kind string, raw any) {
		var ids []any
		switch x := raw.(type) {
		case []any:
			ids = x
		default:
			ids = []any{x}
		}
		for _, v := range ids {
			str, ok := v.(string)
			if !ok {
				continue
			}
			id, err := uuid.Parse(str)
			if err != nil || seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, EvidenceRefDTO{Type: kind, ID: id})
		}
	}
	for _, src := range []map[string]any{ev, params} {
		for _, k := range refKeys {
			if v, ok := src[k.key]; ok {
				add(k.kind, v)
			}
		}
	}
	if s != nil {
		for _, in := range s.Calculation.Inputs {
			if in.Ref != nil {
				add(in.Ref.Type, in.Ref.ID.String())
			}
		}
		for _, r := range s.Calculation.Rates {
			if r.Ref != nil {
				add(r.Ref.Type, r.Ref.ID.String())
			}
		}
	}
	if season != nil {
		add("transaction", season.Params["reference_transaction_ids"])
	}
	return out
}
