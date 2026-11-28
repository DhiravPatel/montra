package loans

import (
	"math/big"
	"time"

	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/domain/money"
)

// LoanExplanation shows how a figure is calculated (spec §0: calculations
// are shown): the formula, its inputs, the value before rounding and the
// rounding rule. Formulas are symbolic and language-neutral; clients
// label figures and inputs by their codes.
type LoanExplanation struct {
	Figure   string             `json:"figure" enum:"emi,tenure_from_emi,total_interest,total_paid,outstanding,end_date,rounding_difference,financed_amount,no_cost_discount,real_cost,account_difference,lender_difference,row_interest,interest_saved,months_saved,emi_change,planner_budget,planner_total_interest,debt_free_date,fy_interest,fy_principal"`
	Formula  string             `json:"formula" doc:"Symbolic formula"`
	Inputs   []LoanExplainInput `json:"inputs"`
	Exact    *string            `json:"exact,omitempty" doc:"The value before rounding (major units)"`
	Result   string             `json:"result" doc:"The figure as shown (major units, a date or a count)"`
	Rounding string             `json:"rounding" enum:"up,half_away_from_zero,down_remainder_last,none"`
	Estimate *string            `json:"estimate,omitempty" enum:"formula_from_lender_balance,planner_assumptions" doc:"Set when the figure is an estimate; names the assumption"`
}

// LoanExplainInput is one input of a formula.
type LoanExplainInput struct {
	Key    string `json:"key" enum:"principal,annual_rate,monthly_rate,tenure,emi,price,financed,processing_fee,gst,installments,interest_rows,installments_sum,prepaid_sum,last_installment,emi_in_effect,last_due,today,schedule_outstanding,account_owed,lender_interest,formula_interest,before_interest,after_interest,before_installments,after_installments,before_emi,after_emi,minimums,extra,months,monthly_interest_rows,from,to"`
	Symbol string `json:"symbol"`
	Value  string `json:"value" doc:"Major units for money, percent for rates, a date or a count"`
}

func in(key, symbol, value string) LoanExplainInput {
	return LoanExplainInput{Key: key, Symbol: symbol, Value: value}
}

// exactMajor renders an exact amount in minor units as major units with 6
// more decimals than the currency.
func exactMajor(minor *big.Rat, cur string) string {
	exp := currency.Exponent(cur)
	if exp < 0 {
		exp = 2
	}
	x := new(big.Rat).Quo(minor, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exp)), nil)))
	return loancalc.FormatRat(x, exp+6)
}

func major(minor int64, cur string) string { return money.Format(minor, cur) }

func pct(ppm int64) string { return loancalc.FormatRatePPM(ppm) + " %" }

// monthlyRate is r as an exact decimal (annual ÷ 12 ÷ 100).
func monthlyRate(ppm int64) string {
	return loancalc.FormatRat(loancalc.MonthlyRate(ppm), 12)
}

type explainExtra struct {
	outstanding int64
	today       time.Time
	account     *LoanAccountCheck
}

// explainLoan explains a loan's (or a preview's) figures.
func explainLoan(l *loanRow, c *computed, x *explainExtra) []LoanExplanation {
	cur, s := l.Currency, c.sched
	out := []LoanExplanation{}
	rate := []LoanExplainInput{in("annual_rate", "R", pct(l.RatePPM)), in("monthly_rate", "r = R ÷ 12 ÷ 100", monthlyRate(l.RatePPM))}
	switch {
	case l.Method == MethodLender:
		out = append(out, LoanExplanation{Figure: "emi", Formula: "EMI = the first installment of the lender's table",
			Inputs: []LoanExplainInput{}, Result: major(s.EMI, cur), Rounding: "none"})
	case c.noCost != nil:
		out = append(out, LoanExplanation{Figure: "emi", Formula: "E = price ÷ n, rounded down; the remainder goes to the last installment",
			Inputs: []LoanExplainInput{in("price", "price", major(c.noCost.Price, cur)), in("tenure", "n", itoa(s.Tenure))},
			Exact:  ptr(exactMajor(new(big.Rat).SetFrac64(c.noCost.Price, int64(s.Tenure)), cur)), Result: major(s.EMI, cur), Rounding: "down_remainder_last"})
		out = append(out, LoanExplanation{Figure: "financed_amount", Formula: "financed = Σ Eₖ ÷ (1 + r)ᵏ, k = 1…n",
			Inputs: append([]LoanExplainInput{in("price", "Σ Eₖ", major(c.noCost.Price, cur)), in("tenure", "n", itoa(s.Tenure))}, rate...),
			Exact:  ptr(exactMajor(c.noCost.FinancedExact, cur)), Result: major(c.noCost.Financed, cur), Rounding: "half_away_from_zero"})
		out = append(out, LoanExplanation{Figure: "no_cost_discount", Formula: "discount = price − financed = Σ interest",
			Inputs: []LoanExplainInput{in("price", "price", major(c.noCost.Price, cur)), in("financed", "financed", major(c.noCost.Financed, cur))},
			Result: major(c.noCost.Discount, cur), Rounding: "none"})
		var fee, gst int64
		if l.Fee != nil {
			fee = *l.Fee
		}
		if l.GST != nil {
			gst = *l.GST
		}
		out = append(out, LoanExplanation{Figure: "real_cost", Formula: "real cost = processing fee + GST",
			Inputs: []LoanExplainInput{in("processing_fee", "fee", major(fee, cur)), in("gst", "GST", major(gst, cur))},
			Result: major(fee+gst, cur), Rounding: "none"})
	case l.EMIEntered != nil:
		out = append(out, LoanExplanation{Figure: "tenure_from_emi",
			Formula: "n = the number of installments of EMI that repay P at r (the last pays what remains)",
			Inputs:  append([]LoanExplainInput{in("principal", "P", major(l.Principal, cur)), in("emi", "EMI", major(*l.EMIEntered, cur))}, rate...),
			Result:  itoa(s.Tenure), Rounding: "none"})
	case l.RatePPM == 0:
		out = append(out, LoanExplanation{Figure: "emi", Formula: "EMI = P ÷ n, rounded down; the remainder goes to the last installment",
			Inputs: []LoanExplainInput{in("principal", "P", major(l.Principal, cur)), in("tenure", "n", itoa(l.Tenure))},
			Exact:  ptr(exactMajor(s.EMIExact, cur)), Result: major(s.EMI, cur), Rounding: "down_remainder_last"})
	default:
		out = append(out, LoanExplanation{Figure: "emi", Formula: "EMI = P × r × (1 + r)ⁿ ÷ ((1 + r)ⁿ − 1), rounded up to the minor unit",
			Inputs: append([]LoanExplainInput{in("principal", "P", major(l.Principal, cur)), in("tenure", "n", itoa(l.Tenure))}, rate...),
			Exact:  ptr(exactMajor(s.EMIExact, cur)), Result: major(s.EMI, cur), Rounding: "up"})
	}
	out = append(out,
		LoanExplanation{Figure: "total_interest", Formula: "Σ interest of every row; each row's interest = round(opening × r), half away from zero",
			Inputs: append([]LoanExplainInput{in("installments", "n", itoa(len(s.Rows)))}, rate...), Result: major(s.Totals.Interest, cur),
			Rounding: "half_away_from_zero"},
		LoanExplanation{Figure: "total_paid", Formula: "Σ installments + Σ prepayments",
			Inputs: []LoanExplainInput{in("installments_sum", "Σ installments", major(s.Totals.Installments, cur)),
				in("prepaid_sum", "Σ prepayments", major(s.Totals.Prepaid, cur))}, Result: major(s.Totals.Paid, cur), Rounding: "none"})
	last := s.Last()
	if last.Kind == loancalc.RowFinal && c.noCost == nil {
		out = append(out, LoanExplanation{Figure: "rounding_difference", Formula: "last installment − EMI in effect (the last installment pays the remaining balance plus its interest)",
			Inputs: []LoanExplainInput{in("last_installment", "last", major(last.Installment, cur)), in("emi_in_effect", "EMI", major(last.EMI, cur))},
			Result: major(s.RoundingDifference, cur), Rounding: "none"})
	}
	if c.noCost != nil {
		out = append(out, LoanExplanation{Figure: "rounding_difference", Formula: "last interest − round(opening × r): the last installment absorbs the rounding",
			Inputs: []LoanExplainInput{in("last_installment", "last", major(last.Installment, cur))}, Result: major(s.RoundingDifference, cur), Rounding: "none"})
	}
	out = append(out, LoanExplanation{Figure: "end_date", Formula: "due date of the last installment",
		Inputs: []LoanExplainInput{in("installments", "n", itoa(len(s.Rows))), in("last_due", "date", dateStr(s.End()))}, Result: dateStr(s.End()), Rounding: "none"})
	if x != nil {
		out = append(out, LoanExplanation{Figure: "outstanding", Formula: "closing balance after the last installment due on or before today (prepayments included)",
			Inputs: []LoanExplainInput{in("today", "today", dateStr(x.today))}, Result: major(x.outstanding, cur), Rounding: "none"})
		if a := x.account; a != nil {
			out = append(out, LoanExplanation{Figure: "account_difference", Formula: "account owed − schedule outstanding (the ledger balance is the truth)",
				Inputs: []LoanExplainInput{in("account_owed", "account", a.AccountOwed.Amount), in("schedule_outstanding", "schedule", a.ScheduleOutstanding.Amount)},
				Result: a.Difference.Amount, Rounding: "none"})
		}
	}
	if c.formula != nil {
		out = append(out, LoanExplanation{Figure: "lender_difference", Formula: "lender Σ interest − formula Σ interest",
			Inputs: []LoanExplainInput{in("lender_interest", "lender", major(s.Totals.Interest, cur)),
				in("formula_interest", "formula", major(c.formula.Totals.Interest, cur))}, Result: major(c.interestDiff, cur), Rounding: "none"})
	}
	return out
}

// explainSchedule explains the schedule table's figures.
func explainSchedule(l *loanRow, c *computed) []LoanExplanation {
	cur, s := l.Currency, c.sched
	out := []LoanExplanation{{Figure: "row_interest", Formula: "interest = round(opening × r), half away from zero; r = R ÷ 12 ÷ 100 for the row's rate R",
		Inputs: []LoanExplainInput{in("annual_rate", "R", pct(l.RatePPM)), in("monthly_rate", "r", monthlyRate(l.RatePPM))},
		Result: major(s.Rows[0].Interest, cur), Exact: ptr(exactMajor(loancalc.InterestExact(s.Rows[0].Opening, s.Rows[0].RatePPM), cur)),
		Rounding: "half_away_from_zero"}}
	if l.Method == MethodLender {
		out[0].Formula = "interest = the lender's figure (Montra's formula row is shown next to it)"
		out[0].Rounding = "none"
	}
	return append(out, LoanExplanation{Figure: "total_interest", Formula: "Σ interest of every row",
		Inputs: []LoanExplainInput{in("installments", "n", itoa(len(s.Rows)))}, Result: major(s.Totals.Interest, cur), Rounding: "none"})
}

// explainComparison explains a what-if or preview.
func explainComparison(l *loanRow, c *LoanComparison) []LoanExplanation {
	cur := l.Currency
	out := []LoanExplanation{
		{Figure: "interest_saved", Formula: "Σ interest before − Σ interest after (equal to the remaining interest from the change point before − after)",
			Inputs: []LoanExplainInput{in("before_interest", "before", major(c.Before.TotalInterest.AmountMinor, cur)),
				in("after_interest", "after", major(c.After.TotalInterest.AmountMinor, cur))},
			Result: c.InterestSaved.Amount, Rounding: "none", Estimate: c.Estimate},
		{Figure: "months_saved", Formula: "installments before − installments after",
			Inputs: []LoanExplainInput{in("before_installments", "before", itoa(c.Before.Installments)), in("after_installments", "after", itoa(c.After.Installments))},
			Result: itoa(c.MonthsSaved), Rounding: "none", Estimate: c.Estimate},
		{Figure: "emi_change", Formula: "EMI after − EMI before, from the first installment the change affects",
			Inputs: []LoanExplainInput{in("before_emi", "before", c.Before.EMI.Amount), in("after_emi", "after", c.After.EMI.Amount)},
			Result: c.EMIChange.Amount, Rounding: "none", Estimate: c.Estimate},
	}
	return out
}
