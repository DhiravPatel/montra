package investments

import (
	"math/big"
	"time"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/invcalc"
	"montra/backend/internal/platform/apperr"
)

// MaturityInputs are the terms a maturity was computed from.
type MaturityInputs struct {
	Principal    *apitypes.Money `json:"principal,omitempty" doc:"FD"`
	Installment  *apitypes.Money `json:"installment,omitempty" doc:"RD: paid every month"`
	RatePercent  string          `json:"rate_percent" doc:"Annual rate, e.g. \"7.1\""`
	Compounding  string          `json:"compounding" enum:"monthly,quarterly,half_yearly,yearly,simple" doc:"RD: always quarterly"`
	TenureMonths int             `json:"tenure_months"`
	TenureDays   int             `json:"tenure_days" doc:"FD: extra days after the months"`
	StartedOn    string          `json:"started_on"`
}

// MaturityCalc shows how a maturity value was computed.
type MaturityCalc struct {
	Formula   string          `json:"formula" doc:"FD: P × (1 + r ÷ n)^q × (1 + r × (m ÷ 12 + d ÷ 365)); simple: P × (1 + r × (months ÷ 12 + days ÷ 365)); RD: Σ R × (1 + r ÷ 4)^(k ÷ 3), k = 1 … N"`
	Inputs    MaturityInputs  `json:"inputs"`
	Periods   int             `json:"periods" doc:"FD: whole compounding periods q (n per year); RD: installments N"`
	PerYear   int             `json:"per_year" doc:"FD: compounding periods per year n (0 for simple)"`
	RemMonths int             `json:"rem_months" doc:"FD: months after the whole periods m (simple interest)"`
	RemDays   int             `json:"rem_days" doc:"FD: extra days d (simple interest)"`
	Exact     InvestmentExact `json:"exact" doc:"The maturity value before rounding and the rounding applied"`
	Invested  apitypes.Money  `json:"invested" doc:"Principal, or installment × months"`
	Interest  apitypes.Money  `json:"interest" doc:"Maturity value − invested"`
	Precision string          `json:"precision" enum:"exact,256_bit" doc:"exact: rational arithmetic; 256_bit: the RD's cube root to 256 bits (rounding to the minor unit is unaffected)"`
}

// InvestmentMaturity is a deposit's maturity: as per these terms and, when
// entered, as per the bank.
type InvestmentMaturity struct {
	Date        string          `json:"date"`
	Value       apitypes.Money  `json:"value" doc:"The figure shown: the bank's when entered, else as per these terms"`
	Basis       string          `json:"basis" enum:"terms,bank"`
	LabelCode   string          `json:"label_code" enum:"as_per_terms,as_per_bank"`
	Label       string          `json:"label" doc:"English; localize with label_code"`
	AsPerTerms  apitypes.Money  `json:"as_per_terms"`
	AsPerBank   *apitypes.Money `json:"as_per_bank,omitempty"`
	BankDiffers *apitypes.Money `json:"bank_difference,omitempty" doc:"as per bank − as per terms"`
	Calc        MaturityCalc    `json:"calculation"`
}

// InvestmentScheduleRow is one row of a maturity schedule.
type InvestmentScheduleRow struct {
	N       int             `json:"n"`
	Date    string          `json:"date"`
	Kind    string          `json:"kind" enum:"compounding,installment,maturity" doc:"FD: each compounding date, then maturity (which adds simple interest for a part period); RD: each installment"`
	Amount  *apitypes.Money `json:"amount,omitempty" doc:"RD: the installment"`
	Balance apitypes.Money  `json:"balance" doc:"FD: the balance after that date; RD: what that installment grows to by maturity (rounded for display; the maturity is rounded once from the exact sum)"`
}

func termsCalc(h *holding) (*invcalc.Maturity, *MaturityInputs, error) {
	if h.RatePPM == nil || h.TenureMonths == nil {
		return nil, nil, invcalc.ErrTerms
	}
	in := &MaturityInputs{RatePercent: invcalc.RatePercent(*h.RatePPM), TenureMonths: int(*h.TenureMonths), StartedOn: dateStr(h.StartedOn),
		Compounding: invcalc.CompQuarterly}
	switch h.Type {
	case invcalc.TypeFD:
		if h.Principal == nil || h.Compounding == nil || h.TenureDays == nil {
			return nil, nil, invcalc.ErrTerms
		}
		in.Principal, in.Compounding, in.TenureDays = moneyP(h.Principal, h.Currency), *h.Compounding, int(*h.TenureDays)
		m, err := invcalc.FD(*h.Principal, *h.RatePPM, *h.Compounding, in.TenureMonths, in.TenureDays)
		return m, in, err
	case invcalc.TypeRD:
		if h.Installment == nil {
			return nil, nil, invcalc.ErrTerms
		}
		in.Installment = moneyP(h.Installment, h.Currency)
		m, err := invcalc.RD(*h.Installment, *h.RatePPM, in.TenureMonths)
		return m, in, err
	}
	return nil, nil, invcalc.ErrTerms
}

func calcDTO(m *invcalc.Maturity, in *MaturityInputs, h *holding) MaturityCalc {
	out := MaturityCalc{Formula: m.Formula, Inputs: *in, Periods: m.Periods, RemMonths: m.RemMonths, RemDays: m.RemDays,
		Exact: exactOf(m.Exact, h.Currency), Invested: money(m.Invested, h.Currency), Interest: money(m.Interest, h.Currency), Precision: "exact"}
	if h.Type == invcalc.TypeRD {
		out.Precision = "256_bit"
	} else if in.Compounding != invcalc.CompSimple {
		out.PerYear = map[string]int{invcalc.CompMonthly: 12, invcalc.CompQuarterly: 4, invcalc.CompHalfYearly: 2, invcalc.CompYearly: 1}[in.Compounding]
	}
	return out
}

// maturityOf computes a deposit's maturity (nil for other types or
// incomplete terms).
func maturityOf(h *holding) *InvestmentMaturity {
	if !invcalc.IsDeposit(h.Type) || h.MaturityDate == nil {
		return nil
	}
	m, in, err := termsCalc(h)
	if err != nil {
		return nil
	}
	out := &InvestmentMaturity{Date: dateStr(*h.MaturityDate), Value: money(m.Value, h.Currency), Basis: "terms", LabelCode: "as_per_terms",
		Label: "As per these terms", AsPerTerms: money(m.Value, h.Currency), Calc: calcDTO(m, in, h)}
	if h.BankMaturity != nil {
		out.Value, out.Basis, out.LabelCode, out.Label = money(*h.BankMaturity, h.Currency), "bank", "as_per_bank", "As per bank"
		out.AsPerBank = moneyP(h.BankMaturity, h.Currency)
		d := money(*h.BankMaturity-m.Value, h.Currency)
		out.BankDiffers = &d
	}
	return out
}

func maturitySummary(h *holding, today time.Time) *HoldingMaturitySummary {
	if h.MaturityDate == nil {
		return nil
	}
	out := &HoldingMaturitySummary{Date: dateStr(*h.MaturityDate), Basis: "none", DaysLeft: invcalc.DaysBetween(today, *h.MaturityDate),
		Reminders: []int{}}
	out.Due = h.Status == StatusActive && out.DaysLeft <= 0
	if remindable(h.Type) {
		out.Reminders = []int{30, 7}
	}
	if m := maturityOf(h); m != nil {
		v := m.Value
		out.Value, out.Basis = &v, m.Basis
	}
	return out
}

// remindable types get maturity reminders and calendar entries.
func remindable(t string) bool {
	return t == invcalc.TypeFD || t == invcalc.TypeRD || t == invcalc.TypePPF
}

// schedule lists an FD's compounding dates and maturity, or an RD's
// installments with what each grows to by maturity.
func schedule(h *holding) []InvestmentScheduleRow {
	out := []InvestmentScheduleRow{}
	if h.RatePPM == nil || h.TenureMonths == nil || h.MaturityDate == nil {
		return out
	}
	months := int(*h.TenureMonths)
	switch h.Type {
	case invcalc.TypeFD:
		m, _, err := termsCalc(h)
		if err != nil {
			return out
		}
		if *h.Compounding != invcalc.CompSimple {
			pm := map[string]int{invcalc.CompMonthly: 1, invcalc.CompQuarterly: 3, invcalc.CompHalfYearly: 6, invcalc.CompYearly: 12}[*h.Compounding]
			r := big.NewRat(*h.RatePPM, invcalc.RateScale)
			step := new(big.Rat).Add(big.NewRat(1, 1), new(big.Rat).Quo(r, big.NewRat(int64(12/pm), 1)))
			bal := new(big.Rat).SetInt64(*h.Principal)
			for k := 1; k <= months/pm; k++ {
				bal.Mul(bal, step)
				out = append(out, InvestmentScheduleRow{N: k, Date: dateStr(invcalc.AddMonths(h.StartedOn, k*pm)), Kind: "compounding",
					Balance: money(invcalc.Round(bal), h.Currency)})
			}
		}
		final := InvestmentScheduleRow{N: len(out) + 1, Date: dateStr(*h.MaturityDate), Kind: "maturity", Balance: money(m.Value, h.Currency)}
		if n := len(out); n > 0 && out[n-1].Date == final.Date {
			final.N = n
			out[n-1] = final
		} else {
			out = append(out, final)
		}
	case invcalc.TypeRD:
		if h.Installment == nil {
			return out
		}
		growth, err := invcalc.RDGrowth(*h.Installment, *h.RatePPM, months)
		if err != nil {
			return out
		}
		for k, g := range growth {
			amt := money(*h.Installment, h.Currency)
			out = append(out, InvestmentScheduleRow{N: k + 1, Date: dateStr(invcalc.AddMonths(h.StartedOn, k)), Kind: "installment", Amount: &amt,
				Balance: money(invcalc.Round(g), h.Currency)})
		}
	}
	return out
}

// InvestmentProjection is a PPF/EPF estimate at a stated rate.
type InvestmentProjection struct {
	LabelCode    string                    `json:"label_code" enum:"estimate_at_rate"`
	Label        string                    `json:"label" doc:"\"Estimate at {rate} %\" (English; localize with label_code and rate_percent)"`
	RatePercent  string                    `json:"rate_percent"`
	Formula      string                    `json:"formula"`
	From         apitypes.Money            `json:"from" doc:"Today's value (recorded or at cost)"`
	Contribution apitypes.Money            `json:"contribution" doc:"Added at the start of each year"`
	Years        int                       `json:"years" doc:"Full years from today to the maturity date (or 15 years when there is none)"`
	ToDate       string                    `json:"to_date"`
	Value        apitypes.Money            `json:"value"`
	Exact        InvestmentExact           `json:"exact"`
	Rows         []InvestmentProjectionRow `json:"rows"`
}

// InvestmentProjectionRow is one year of an estimate.
type InvestmentProjectionRow struct {
	Year    int            `json:"year"`
	Opening apitypes.Money `json:"opening"`
	Added   apitypes.Money `json:"added"`
	Closing apitypes.Money `json:"closing"`
}

// projectionOf is the estimate for PPF/EPF with a stated rate.
func projectionOf(h *holding, from int64, today time.Time) *InvestmentProjection {
	if !invcalc.Projectable(h.Type) || h.ProjectionRatePPM == nil || h.Status != StatusActive {
		return nil
	}
	to := invcalc.AddMonths(today, 15*12)
	if h.MaturityDate != nil {
		to = *h.MaturityDate
	}
	years := 0
	for !invcalc.AddMonths(today, (years+1)*12).After(to) && years < 100 {
		years++
	}
	var contrib int64
	if h.ProjectionContrib != nil {
		contrib = *h.ProjectionContrib
	}
	p, err := invcalc.Project(from, contrib, *h.ProjectionRatePPM, years)
	if err != nil {
		return nil
	}
	rate := invcalc.RatePercent(*h.ProjectionRatePPM)
	out := &InvestmentProjection{LabelCode: "estimate_at_rate", Label: "Estimate at " + rate + " %", RatePercent: rate, Formula: p.Formula,
		From: money(from, h.Currency), Contribution: money(contrib, h.Currency), Years: years,
		ToDate: dateStr(invcalc.AddMonths(today, years*12)), Value: money(p.Value, h.Currency), Exact: exactOf(p.Exact, h.Currency),
		Rows: []InvestmentProjectionRow{}}
	for _, r := range p.Rows {
		out.Rows = append(out.Rows, InvestmentProjectionRow{Year: r.Year, Opening: money(r.Opening, h.Currency), Added: money(r.Added, h.Currency),
			Closing: money(r.Closing, h.Currency)})
	}
	return out
}

// ---------------------------------------------------------------- calculator

// InvestmentCalcInput previews a deposit's maturity without saving it.
type InvestmentCalcInput struct {
	HoldingType  string `json:"holding_type" enum:"fd,rd"`
	Currency     string `json:"currency" minLength:"3" maxLength:"3"`
	Amount       string `json:"amount" doc:"FD: the principal; RD: the monthly installment (decimal string)"`
	RatePercent  string `json:"rate_percent" doc:"Annual rate in percent, up to 4 decimals"`
	Compounding  string `json:"compounding,omitempty" enum:"monthly,quarterly,half_yearly,yearly,simple," doc:"FD only (default quarterly)"`
	TenureMonths int    `json:"tenure_months" minimum:"0" maximum:"1200"`
	TenureDays   int    `json:"tenure_days,omitempty" minimum:"0" maximum:"365" doc:"FD only"`
	StartedOn    string `json:"started_on" doc:"YYYY-MM-DD"`
}

// InvestmentCalcResult is the preview.
type InvestmentCalcResult struct {
	Maturity  InvestmentMaturity      `json:"maturity"`
	Schedule  []InvestmentScheduleRow `json:"schedule"`
	NotAdvice string                  `json:"not_advice" doc:"These numbers follow the terms you entered; your bank's figure may differ by its own rounding"`
}

// termsFromInput validates deposit terms into a holding value.
func termsFromInput(h *holding, amountStr, rate, compounding string, months, days int) error {
	ppm, err := rateField("body.rate_percent", rate)
	if err != nil {
		return err
	}
	h.RatePPM = &ppm
	mo := int16(months)
	h.TenureMonths = &mo
	switch h.Type {
	case invcalc.TypeFD:
		p, err := amount("body.amount", amountStr, h.Currency)
		if err != nil {
			return err
		}
		if compounding == "" {
			compounding = invcalc.CompQuarterly
		}
		if !invcalc.ValidCompounding(compounding) {
			return apperr.FieldError("body.compounding", "Choose monthly, quarterly, half-yearly, yearly or simple.")
		}
		if months < 0 || days < 0 || months > invcalc.MaxTenureMonths || days > invcalc.MaxTenureDays || (months == 0 && days == 0) {
			return apperr.FieldError("body.tenure_months", "Enter a tenure of at least 1 day (up to 1200 months and 365 extra days).")
		}
		dd := int16(days)
		h.Principal, h.Compounding, h.TenureDays = &p, &compounding, &dd
		md := invcalc.MaturityDate(h.StartedOn, months, days)
		h.MaturityDate = &md
		if _, err := invcalc.FD(p, ppm, compounding, months, days); err != nil {
			return apperr.Rule("deposit_terms_invalid", "These deposit terms are out of range.", nil)
		}
	case invcalc.TypeRD:
		p, err := amount("body.amount", amountStr, h.Currency)
		if err != nil {
			return err
		}
		if months < 1 || months > invcalc.MaxTenureMonths {
			return apperr.FieldError("body.tenure_months", "Enter a tenure of 1 to 1200 months.")
		}
		q, zero := invcalc.CompQuarterly, int16(0)
		h.Installment, h.Compounding, h.TenureDays = &p, &q, &zero
		md := invcalc.AddMonths(h.StartedOn, months)
		h.MaturityDate = &md
		if _, err := invcalc.RD(p, ppm, months); err != nil {
			return apperr.Rule("deposit_terms_invalid", "These deposit terms are out of range.", nil)
		}
	}
	return nil
}

// Calculate previews a deposit's maturity and schedule.
func (s *Service) Calculate(in InvestmentCalcInput) (*InvestmentCalcResult, error) {
	if !invcalc.IsDeposit(in.HoldingType) {
		return nil, apperr.FieldError("body.holding_type", "Choose fd or rd.")
	}
	start, err := parseDate("body.started_on", in.StartedOn)
	if err != nil {
		return nil, err
	}
	h := &holding{Type: in.HoldingType, Currency: in.Currency, StartedOn: start, Status: StatusActive}
	if _, err := amount("body.amount", "1", in.Currency); err != nil {
		return nil, apperr.FieldError("body.currency", "Unsupported currency.")
	}
	if err := termsFromInput(h, in.Amount, in.RatePercent, in.Compounding, in.TenureMonths, in.TenureDays); err != nil {
		return nil, err
	}
	m := maturityOf(h)
	if m == nil {
		return nil, apperr.Rule("deposit_terms_invalid", "These deposit terms are out of range.", nil)
	}
	return &InvestmentCalcResult{Maturity: *m, Schedule: schedule(h),
		NotAdvice: "These numbers follow the terms you entered; your bank's figure may differ by its own rounding."}, nil
}
