package loans

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// LoanRow is one row of a schedule.
type LoanRow struct {
	Number        int            `json:"number"`
	DueOn         string         `json:"due_on" doc:"Due date (a foreclosure row: the foreclosure date)"`
	Kind          string         `json:"kind" enum:"installment,final,moratorium_capitalized,moratorium_interest_paid,foreclosure"`
	AnnualRate    string         `json:"annual_rate" doc:"The rate this row's interest used"`
	EMI           apitypes.Money `json:"emi" doc:"The EMI in effect"`
	Opening       apitypes.Money `json:"opening"`
	Installment   apitypes.Money `json:"installment" doc:"What is due (0 in a capitalized moratorium month)"`
	Interest      apitypes.Money `json:"interest" doc:"round(opening × r), half away from zero (a no-cost EMI's last row absorbs the rounding)"`
	InterestExact string         `json:"interest_exact" doc:"opening × r before rounding, in major units with 6 more decimals"`
	Principal     apitypes.Money `json:"principal"`
	Capitalized   apitypes.Money `json:"capitalized" doc:"Moratorium interest added to the principal"`
	Prepayment    apitypes.Money `json:"prepayment" doc:"Prepaid after this installment"`
	Charge        apitypes.Money `json:"charge" doc:"Foreclosure charge"`
	Closing       apitypes.Money `json:"closing"`
	Refs          []string       `json:"refs" doc:"IDs of the events that touch this row (what-if events: whatif-1…)"`
}

func rowDTO(l *loanRow, r loancalc.Row) LoanRow {
	refs := r.Refs
	if refs == nil {
		refs = []string{}
	}
	return LoanRow{Number: r.N, DueOn: dateStr(r.Due), Kind: r.Kind, AnnualRate: loancalc.FormatRatePPM(r.RatePPM), EMI: l.money(r.EMI),
		Opening: l.money(r.Opening), Installment: l.money(r.Installment), Interest: l.money(r.Interest),
		InterestExact: exactMajor(loancalc.InterestExact(r.Opening, r.RatePPM), l.Currency), Principal: l.money(r.Principal),
		Capitalized: l.money(r.Capitalized), Prepayment: l.money(r.Prepayment), Charge: l.money(r.Charge), Closing: l.money(r.Closing), Refs: refs}
}

func rowsDTO(l *loanRow, rows []loancalc.Row) []LoanRow {
	out := make([]LoanRow, len(rows))
	for i, r := range rows {
		out[i] = rowDTO(l, r)
	}
	return out
}

// LoanLink is a transaction linked to an installment.
type LoanLink struct {
	ID            uuid.UUID      `json:"id"`
	TransactionID uuid.UUID      `json:"transaction_id"`
	Amount        apitypes.Money `json:"amount" doc:"The part of the transaction applied to this installment"`
	LocalDate     string         `json:"local_date"`
	Description   *string        `json:"description,omitempty"`
	MerchantName  *string        `json:"merchant_name,omitempty"`
	Counts        bool           `json:"counts" doc:"False when the transaction was voided or deleted (it no longer pays the installment)"`
	Source        string         `json:"source" enum:"suggestion,manual"`
	CreatedAt     time.Time      `json:"created_at"`
}

// LoanFormulaRow is Montra's formula row next to a lender row.
type LoanFormulaRow struct {
	Missing         bool            `json:"missing" doc:"The formula has no row with this number"`
	Installment     *apitypes.Money `json:"installment,omitempty"`
	Interest        *apitypes.Money `json:"interest,omitempty"`
	Principal       *apitypes.Money `json:"principal,omitempty"`
	Closing         *apitypes.Money `json:"closing,omitempty"`
	InstallmentDiff apitypes.Money  `json:"installment_diff" doc:"lender − formula"`
	InterestDiff    apitypes.Money  `json:"interest_diff"`
	PrincipalDiff   apitypes.Money  `json:"principal_diff"`
	ClosingDiff     apitypes.Money  `json:"closing_diff"`
}

// LoanInstallment is a row of a saved loan's schedule with its status.
type LoanInstallment struct {
	LoanRow
	Status             string          `json:"status" enum:"upcoming,due,paid,partially_paid,overdue,skipped" doc:"due: within 5 days; overdue: from the day after the due date and not covered; skipped: moratorium"`
	PaidAmount         apitypes.Money  `json:"paid_amount" doc:"Σ linked payments that count"`
	PaidBeforeTracking bool            `json:"paid_before_tracking" doc:"Marked paid before you started tracking (paid_through)"`
	Links              []LoanLink      `json:"links"`
	Formula            *LoanFormulaRow `json:"formula,omitempty" doc:"Lender schedule: Montra's formula row and the difference"`
}

// LoanLenderSummary compares the lender's whole table with the formula.
type LoanLenderSummary struct {
	Revision        int            `json:"revision"`
	LenderInterest  apitypes.Money `json:"lender_interest"`
	FormulaInterest apitypes.Money `json:"formula_interest"`
	Difference      apitypes.Money `json:"difference" doc:"lender − formula total interest"`
	RowsDiffering   int            `json:"rows_differing"`
	TablePrincipal  apitypes.Money `json:"table_principal" doc:"The principal the lender's rows repay (the table's opening balance)"`
	PrincipalDiff   apitypes.Money `json:"principal_difference" doc:"table_principal − the loan's principal (for example a prepayment the lender already applied)"`
}

// LoanSchedule is a saved loan's full schedule.
type LoanSchedule struct {
	LoanID          uuid.UUID          `json:"loan_id"`
	Currency        string             `json:"currency"`
	Method          string             `json:"method" enum:"formula,lender_schedule"`
	ScheduleVersion int                `json:"schedule_version"`
	Version         int32              `json:"version"`
	Rows            []LoanInstallment  `json:"rows"`
	Totals          LoanTotals         `json:"totals"`
	Lender          *LoanLenderSummary `json:"lender,omitempty"`
	Explanations    []LoanExplanation  `json:"explanations"`
}

// Schedule returns a loan's schedule with each installment's status.
func (s *Service) Schedule(ctx context.Context, id uuid.UUID) (*LoanSchedule, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *LoanSchedule
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		l, err := load(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		v, err := newView(ctx, tx, l, s.today(u.Loc))
		if err != nil {
			return err
		}
		c, _, err := computeLoan(ctx, tx, l)
		if err != nil {
			return err
		}
		out = &LoanSchedule{LoanID: l.ID, Currency: l.Currency, Method: l.Method, ScheduleVersion: l.ScheduleVersion, Version: l.Version,
			Rows: make([]LoanInstallment, 0, len(v.rows)), Totals: totalsDTO(l, c.sched), Explanations: explainSchedule(l, c)}
		diffs := map[int]loancalc.RowDiff{}
		for _, x := range c.diffs {
			diffs[x.N] = x
		}
		for _, r := range v.rows {
			it := LoanInstallment{LoanRow: rowDTO(l, r), Status: v.status(r), PaidAmount: l.money(v.paid(r.N)),
				PaidBeforeTracking: r.N <= l.PaidThrough && payable(r), Links: []LoanLink{}}
			if cv := v.cov[r.N]; cv != nil {
				for _, k := range cv.links {
					it.Links = append(it.Links, LoanLink{ID: k.ID, TransactionID: k.TransactionID, Amount: l.money(k.Amount), LocalDate: dateStr(k.LocalDate),
						Description: k.Description, MerchantName: k.Merchant, Counts: k.Counts, Source: k.Source, CreatedAt: k.CreatedAt})
				}
			}
			if x, ok := diffs[r.N]; ok && c.formula != nil {
				f := &LoanFormulaRow{Missing: x.Missing}
				if !x.Missing {
					f.Installment, f.Interest, f.Principal, f.Closing = ptr(l.money(x.Formula.Installment)), ptr(l.money(x.Formula.Interest)),
						ptr(l.money(x.Formula.Principal)), ptr(l.money(x.Formula.Closing))
				}
				f.InstallmentDiff, f.InterestDiff, f.PrincipalDiff, f.ClosingDiff = l.money(x.Installment), l.money(x.Interest), l.money(x.Principal),
					l.money(x.Closing)
				it.Formula = f
			}
			out.Rows = append(out.Rows, it)
		}
		if c.formula != nil {
			n := 0
			for _, x := range c.diffs {
				if x.Missing || x.Installment != 0 || x.Interest != 0 || x.Principal != 0 {
					n++
				}
			}
			out.Lender = &LoanLenderSummary{Revision: l.LenderRevision, LenderInterest: l.money(c.sched.Totals.Interest),
				FormulaInterest: l.money(c.formula.Totals.Interest), Difference: l.money(c.interestDiff), RowsDiffering: n,
				TablePrincipal: l.money(c.lenderPrincipal()), PrincipalDiff: l.money(c.lenderPrincipal() - l.Principal)}
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// ---------------------------------------------------------------- events

// LoanEventInput describes a prepayment, rate change, moratorium or foreclosure.
type LoanEventInput struct {
	Kind            string     `json:"kind" enum:"prepayment,rate_change,moratorium,foreclosure"`
	On              string     `json:"on,omitempty" doc:"Prepayment or foreclosure date (YYYY-MM-DD, on or after the first EMI); it follows the last installment due on or before it"`
	Amount          string     `json:"amount,omitempty" doc:"Prepayment amount (each month when monthly), or the foreclosure charge (default 0)"`
	Mode            string     `json:"mode,omitempty" enum:"reduce_tenure,reduce_emi,keep_emi,change_emi,extend_tenure,keep_end_date," doc:"Prepayment: reduce_tenure (default) or reduce_emi. Rate change: keep_emi (default, the Indian norm: the tenure changes) or change_emi. Moratorium: extend_tenure (default: keep the EMI afterwards) or keep_end_date"`
	Monthly         bool       `json:"monthly,omitempty" doc:"Prepayment: every month from the date until the loan is repaid (reduce tenure; recorded as planned)"`
	AnnualRate      string     `json:"annual_rate,omitempty" doc:"Rate change: the new annual rate in percent"`
	FromInstallment int        `json:"from_installment,omitempty" minimum:"0" maximum:"600" doc:"Rate change or moratorium: the first installment affected"`
	Months          int        `json:"months,omitempty" minimum:"0" maximum:"36" doc:"Moratorium length"`
	Interest        string     `json:"interest,omitempty" enum:"capitalize,pay," doc:"Moratorium: add the interest to the principal (default) or pay it each month"`
	TransactionID   *uuid.UUID `json:"transaction_id,omitempty" doc:"Prepayment or foreclosure: the payment in your transactions (a link only; balances never change)"`
	Note            string     `json:"note,omitempty" maxLength:"500"`
}

// LoanEventCreate records an event.
type LoanEventCreate struct {
	Version int32 `json:"version" minimum:"1" doc:"The loan's version"`
	Planned bool  `json:"planned,omitempty" doc:"Prepayment: record it as planned (what-if Apply). A monthly prepayment is always planned"`
	LoanEventInput
}

// LoanEventVoid voids an event (it stays as history).
type LoanEventVoid struct {
	Version int32  `json:"version" minimum:"1"`
	Reason  string `json:"reason,omitempty" maxLength:"300"`
}

// LoanWhatIfInput is a what-if: hypothetical events, never saved.
type LoanWhatIfInput struct {
	Events []LoanEventInput `json:"events" minItems:"1" maxItems:"5"`
}

type eventValues struct {
	kind         string
	on           *time.Time
	from, months *int
	amount, rate *int64
	mode         *string
	interestPaid bool
	monthly      bool
	txID         *uuid.UUID
	note         *string
}

// eventValues validates an event for a loan. recorded: the event is
// recorded as having happened (dates on or before today).
func eventValuesOf(ctx context.Context, tx pgx.Tx, uid uuid.UUID, l *loanRow, in LoanEventInput, field string, recorded bool,
	today time.Time) (*eventValues, error) {
	v := &eventValues{kind: in.Kind}
	f := func(name string) string { return field + "." + name }
	var err error
	if v.note, err = cleanText(f("note"), in.Note, 500); err != nil {
		return nil, err
	}
	mode := func(def string, allowed ...string) (*string, error) {
		md := strings.TrimSpace(in.Mode)
		if md == "" {
			return ptr(def), nil
		}
		for _, a := range allowed {
			if md == a {
				return ptr(md), nil
			}
		}
		return nil, apperr.FieldError(f("mode"), "This mode does not apply to this change.")
	}
	dated := func() error {
		if strings.TrimSpace(in.On) == "" {
			return apperr.FieldError(f("on"), "Enter the date.")
		}
		on, err := parseDate(f("on"), in.On)
		if err != nil {
			return err
		}
		if recorded && on.After(today) {
			return apperr.FieldError(f("on"), "A payment you record is dated today or earlier. Plan a future one from a what-if.")
		}
		v.on = &on
		return nil
	}
	switch in.Kind {
	case loancalc.KindPrepayment:
		if err := dated(); err != nil {
			return nil, err
		}
		a, err := parseAmount(f("amount"), in.Amount, l.Currency)
		if err != nil {
			return nil, err
		}
		v.amount = &a
		if v.mode, err = mode(loancalc.ModeReduceTenure, loancalc.ModeReduceTenure, loancalc.ModeReduceEMI); err != nil {
			return nil, err
		}
		v.monthly = in.Monthly
		if v.monthly && *v.mode != loancalc.ModeReduceTenure {
			return nil, apperr.FieldError(f("mode"), "A monthly prepayment shortens the loan (reduce tenure).")
		}
	case loancalc.KindForeclosure:
		if err := dated(); err != nil {
			return nil, err
		}
		charge, err := parseOptAmount(f("amount"), in.Amount, l.Currency)
		if err != nil {
			return nil, err
		}
		if charge == nil {
			charge = ptr(int64(0))
		}
		v.amount = charge
	case loancalc.KindRateChange:
		r, err := parseRate(f("annual_rate"), in.AnnualRate)
		if err != nil {
			return nil, err
		}
		v.rate = &r
		if in.FromInstallment < 1 {
			return nil, apperr.FieldError(f("from_installment"), "Choose the first installment at the new rate.")
		}
		v.from = ptr(in.FromInstallment)
		if v.mode, err = mode(loancalc.ModeKeepEMI, loancalc.ModeKeepEMI, loancalc.ModeChangeEMI); err != nil {
			return nil, err
		}
	case loancalc.KindMoratorium:
		if in.FromInstallment < 1 {
			return nil, apperr.FieldError(f("from_installment"), "Choose the first installment to skip.")
		}
		if in.Months < 1 || in.Months > 36 {
			return nil, apperr.FieldError(f("months"), "Choose 1 to 36 months.")
		}
		v.from, v.months = ptr(in.FromInstallment), ptr(in.Months)
		v.interestPaid = in.Interest == "pay"
		if v.mode, err = mode(loancalc.ModeExtendTenure, loancalc.ModeExtendTenure, loancalc.ModeKeepEndDate); err != nil {
			return nil, err
		}
	default:
		return nil, apperr.FieldError(f("kind"), "Choose prepayment, rate change, moratorium or foreclosure.")
	}
	if in.Kind != loancalc.KindPrepayment && in.Monthly {
		return nil, apperr.FieldError(f("monthly"), "Only a prepayment repeats monthly.")
	}
	if in.TransactionID != nil {
		if in.Kind != loancalc.KindPrepayment && in.Kind != loancalc.KindForeclosure {
			return nil, apperr.FieldError(f("transaction_id"), "Only a prepayment or foreclosure links a payment.")
		}
		if _, err := eligibleTransaction(ctx, tx, uid, l, *in.TransactionID, f("transaction_id")); err != nil {
			return nil, err
		}
		v.txID = in.TransactionID
	}
	return v, nil
}

// engine is the calculator form of validated event values.
func (v *eventValues) engine(l *loanRow, ref string) loancalc.Event {
	e := eventRow{Kind: v.kind, On: v.on, From: v.from, Months: v.months, Amount: v.amount, RatePPM: v.rate, Mode: v.mode,
		InterestPaid: v.interestPaid, Monthly: v.monthly}
	ev := e.engine(l)
	ev.Ref = ref
	return ev
}

// LoanScenario is one side of a comparison.
type LoanScenario struct {
	EMI               apitypes.Money `json:"emi" doc:"The EMI in effect from the first installment the change affects"`
	EndOn             string         `json:"end_on"`
	Installments      int            `json:"installments" doc:"Rows in the schedule"`
	TotalInterest     apitypes.Money `json:"total_interest"`
	TotalPaid         apitypes.Money `json:"total_paid"`
	RemainingInterest apitypes.Money `json:"remaining_interest" doc:"Σ interest from the first installment the change affects"`
	Rows              []LoanRow      `json:"rows"`
}

// LoanComparison is a schedule before and after a change (a what-if or an
// event's preview), side by side.
type LoanComparison struct {
	Currency        string            `json:"currency"`
	FromInstallment int               `json:"from_installment" doc:"The first installment the change affects"`
	Before          LoanScenario      `json:"before"`
	After           LoanScenario      `json:"after"`
	InterestSaved   apitypes.Money    `json:"interest_saved" doc:"before.total_interest − after.total_interest, exactly (equal to the difference of the remaining interest; negative when the change costs more)"`
	MonthsSaved     int               `json:"months_saved" doc:"before.installments − after.installments"`
	EMIChange       apitypes.Money    `json:"emi_change" doc:"after.emi − before.emi"`
	Estimate        *string           `json:"estimate,omitempty" enum:"formula_from_lender_balance" doc:"Set when the figures are an estimate, naming the assumption"`
	Explanations    []LoanExplanation `json:"explanations"`
}

// WhatIf compares the loan's schedule with and without hypothetical events.
// Nothing is saved.
func (s *Service) WhatIf(ctx context.Context, id uuid.UUID, in LoanWhatIfInput) (*LoanComparison, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *LoanComparison
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		l, err := load(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		if l.Status == StatusClosed {
			return errClosed()
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today := s.today(u.Loc)
		var extra []loancalc.Event
		for i, e := range in.Events {
			v, err := eventValuesOf(ctx, tx, uid, l, e, "body.events["+itoa(i)+"]", false, today)
			if err != nil {
				return err
			}
			extra = append(extra, v.engine(l, "whatif-"+itoa(i+1)))
		}
		out, err = s.compare(ctx, tx, l, extra)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// changePoint is the first installment hypothetical events affect.
func changePoint(evs []loancalc.Event) int {
	c := loancalc.MaxPeriods + 1
	for _, e := range evs {
		p := e.From
		if e.Kind == loancalc.KindPrepayment || e.Kind == loancalc.KindForeclosure {
			p = e.After + 1
		}
		c = min(c, p)
	}
	return max(c, 1)
}

// compare builds the before and after schedules of extra events.
func (s *Service) compare(ctx context.Context, tx pgx.Tx, l *loanRow, extra []loancalc.Event) (*LoanComparison, error) {
	before, evs, err := computeLoan(ctx, tx, l)
	if err != nil {
		return nil, err
	}
	point := changePoint(extra)
	var b, a *loancalc.Schedule
	var estimate *string
	offset := 0
	allForeclosure := true
	for _, e := range extra {
		allForeclosure = allForeclosure && e.Kind == loancalc.KindForeclosure
	}
	switch {
	case l.Method == MethodLender && !allForeclosure:
		// Estimate: Montra's formula from the lender's balance before the change, with and without it.
		k := point - 1
		if k >= len(before.sched.Rows) {
			return nil, ruleError(&loancalc.Error{Code: loancalc.CodeEventAfterEnd, Params: map[string]string{"installment": itoa(k)}})
		}
		bal, first := l.Principal, before.sched.Rows[0].Due
		if k > 0 {
			bal, first = before.sched.Rows[k-1].Closing, before.sched.Rows[k].Due
		}
		terms := loancalc.Terms{Principal: bal, RatePPM: l.RatePPM, Tenure: len(before.sched.Rows) - k, FirstDue: first, EMIDay: l.EMIDay}
		shifted := make([]loancalc.Event, len(extra))
		for i, e := range extra {
			e.After -= k
			if e.From > 0 {
				e.From -= k
			}
			shifted[i] = e
		}
		if b, err = loancalc.Build(terms, nil); err != nil {
			return nil, ruleError(err)
		}
		if a, err = loancalc.Build(terms, shifted); err != nil {
			return nil, ruleError(err)
		}
		offset, estimate = k, ptr("formula_from_lender_balance")
	default:
		after, err := compute(l, append(activeEvents(l, evs), extra...), lenderRowsOf(before))
		if err != nil {
			return nil, err
		}
		b, a = before.sched, after.sched
	}
	renumber := func(rows []loancalc.Row) []loancalc.Row {
		if offset == 0 {
			return rows
		}
		out := make([]loancalc.Row, len(rows))
		for i, r := range rows {
			r.N += offset
			out[i] = r
		}
		return out
	}
	b.Rows, a.Rows = renumber(b.Rows), renumber(a.Rows)
	side := func(sc *loancalc.Schedule) LoanScenario {
		emi := sc.Last().EMI
		var remaining int64
		for _, r := range sc.Rows {
			if r.N >= point {
				remaining += r.Interest
			}
		}
		for _, r := range sc.Rows {
			if r.N == point {
				emi = r.EMI
				break
			}
		}
		return LoanScenario{EMI: l.money(emi), EndOn: dateStr(sc.End()), Installments: len(sc.Rows), TotalInterest: l.money(sc.Totals.Interest),
			TotalPaid: l.money(sc.Totals.Paid), RemainingInterest: l.money(remaining), Rows: rowsDTO(l, sc.Rows)}
	}
	out := &LoanComparison{Currency: l.Currency, FromInstallment: point, Before: side(b), After: side(a), Estimate: estimate}
	out.InterestSaved = l.money(b.Totals.Interest - a.Totals.Interest)
	out.MonthsSaved = len(b.Rows) - len(a.Rows)
	out.EMIChange = l.money(out.After.EMI.AmountMinor - out.Before.EMI.AmountMinor)
	out.Explanations = explainComparison(l, out)
	return out, nil
}

// lenderRowsOf recovers the lender rows a computed lender schedule used.
func lenderRowsOf(c *computed) []loancalc.LenderRow {
	var out []loancalc.LenderRow
	for _, r := range c.sched.Rows {
		if r.Kind == loancalc.RowForeclosure {
			continue
		}
		out = append(out, loancalc.LenderRow{N: r.N, Due: r.Due, Installment: r.Installment, Interest: r.Interest, Principal: r.Principal})
	}
	return out
}

// RecordEvent records a prepayment, rate change, moratorium or
// foreclosure (idempotent; version required). The schedule is recomputed:
// the result equals the event's preview. A foreclosure closes the loan.
func (s *Service) RecordEvent(ctx context.Context, id uuid.UUID, key string, in LoanEventCreate) (*LoanDetail, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out LoanDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "loans.events.create", struct {
			ID uuid.UUID
			In LoanEventCreate
		}{id, in}, func() (LoanDetail, error) {
			l, err := lockLoan(ctx, tx, uid, id, in.Version)
			if err != nil {
				return LoanDetail{}, err
			}
			if l.Status == StatusClosed {
				return LoanDetail{}, errClosed()
			}
			u, err := finance.LoadUser(ctx, tx, uid)
			if err != nil {
				return LoanDetail{}, err
			}
			planned := in.Planned || in.Monthly
			if planned && in.Kind != loancalc.KindPrepayment {
				return LoanDetail{}, apperr.FieldError("body.planned", "Only a prepayment can be planned.")
			}
			// The lender's table decides a lender-schedule loan: a prepayment you
			// made is recorded (it counts as paid) and a foreclosure closes it.
			if l.Method == MethodLender && in.Kind != loancalc.KindForeclosure && (in.Kind != loancalc.KindPrepayment || planned) {
				return LoanDetail{}, errNotSupported(MethodLender)
			}
			v, err := eventValuesOf(ctx, tx, uid, l, in.LoanEventInput, "body", !planned, s.today(u.Loc))
			if err != nil {
				return LoanDetail{}, err
			}
			status := "recorded"
			if planned {
				status = "planned"
			}
			eid := uuid.New()
			if _, err := tx.Exec(ctx, `insert into loan_events (id, loan_id, user_id, kind, status, effective_on, from_installment, months, amount_minor,
				rate_ppm, mode, interest_paid, monthly, transaction_id, note) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
				eid, l.ID, uid, v.kind, status, v.on, v.from, v.months, v.amount, v.rate, eventMode(v), v.interestPaid, v.monthly, v.txID, v.note); err != nil {
				return LoanDetail{}, err
			}
			if _, err := rematerialize(ctx, tx, l); err != nil {
				return LoanDetail{}, err
			}
			kind := "event_recorded"
			if planned {
				kind = "event_planned"
			}
			if err := history(ctx, tx, uid, l.ID, kind, &eid, map[string]any{"kind": v.kind}); err != nil {
				return LoanDetail{}, err
			}
			if err := s.audit(ctx, tx, uid, l.ID, "event_"+status, map[string]any{"kind": v.kind, "event_id": eid}); err != nil {
				return LoanDetail{}, err
			}
			if v.kind == loancalc.KindForeclosure {
				if _, err := tx.Exec(ctx, `update loans set status = 'closed', closed_reason = 'foreclosed', closed_at = now() where id = $1`, l.ID); err != nil {
					return LoanDetail{}, err
				}
				if err := history(ctx, tx, uid, l.ID, "closed", &eid, map[string]any{"reason": "foreclosed"}); err != nil {
					return LoanDetail{}, err
				}
			} else if err := s.settle(ctx, tx, uid, l.ID); err != nil {
				return LoanDetail{}, err
			}
			d, err := s.detail(ctx, tx, uid, l.ID)
			if err != nil {
				return LoanDetail{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// eventMode is the stored mode (a foreclosure has none).
func eventMode(v *eventValues) *string {
	if v.kind == loancalc.KindForeclosure {
		return nil
	}
	return v.mode
}

func lockEvent(ctx context.Context, tx pgx.Tx, loanID, eventID uuid.UUID) (*eventRow, error) {
	e, err := scanEvent(tx.QueryRow(ctx, `select `+eventCols+` from loan_events where id = $1 and loan_id = $2 for update`, eventID, loanID))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("loan event")
	}
	return e, err
}

// ConfirmEvent marks a planned one-off prepayment as made (its date must
// have come). The schedule does not change.
func (s *Service) ConfirmEvent(ctx context.Context, id, eventID uuid.UUID, version int32) (*LoanDetail, error) {
	return s.change(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		l, err := lockLoan(ctx, tx, uid, id, version)
		if err != nil {
			return err
		}
		e, err := lockEvent(ctx, tx, l.ID, eventID)
		if err != nil {
			return err
		}
		if e.Status != "planned" || e.Monthly {
			return apperr.Rule("event_not_planned", "Only a planned one-off prepayment can be confirmed.", map[string]string{"status": e.Status})
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		if e.On != nil && e.On.After(s.today(u.Loc)) {
			return apperr.Rule("event_not_planned", "Confirm a prepayment on or after its date.", map[string]string{"on": dateStr(*e.On)})
		}
		if _, err := tx.Exec(ctx, `update loan_events set status = 'recorded', confirmed_at = now() where id = $1`, e.ID); err != nil {
			return err
		}
		if err := bump(ctx, tx, l.ID); err != nil {
			return err
		}
		if err := history(ctx, tx, uid, l.ID, "event_confirmed", &e.ID, map[string]any{"kind": e.Kind}); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, l.ID, "event_confirmed", map[string]any{"event_id": e.ID})
	})
}

// VoidEvent voids an event (kept as history) and recomputes the schedule;
// voiding a foreclosure reopens the loan.
func (s *Service) VoidEvent(ctx context.Context, id, eventID uuid.UUID, in LoanEventVoid) (*LoanDetail, error) {
	return s.change(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		l, err := lockLoan(ctx, tx, uid, id, in.Version)
		if err != nil {
			return err
		}
		e, err := lockEvent(ctx, tx, l.ID, eventID)
		if err != nil {
			return err
		}
		if e.Status == "voided" {
			return apperr.Rule("event_already_voided", "This change was already voided.", nil)
		}
		reason, err := cleanText("body.reason", in.Reason, 300)
		if err != nil {
			return err
		}
		if reason == nil {
			reason = ptr("Voided")
		}
		if _, err := tx.Exec(ctx, `update loan_events set status = 'voided', voided_at = now(), void_reason = $2 where id = $1`, e.ID, *reason); err != nil {
			return err
		}
		if e.Kind == loancalc.KindForeclosure && l.Status == StatusClosed {
			if _, err := tx.Exec(ctx, `update loans set status = 'active', closed_reason = null, closed_at = null where id = $1`, l.ID); err != nil {
				return err
			}
			l.Status, l.ClosedReason = StatusActive, nil
			if err := history(ctx, tx, uid, l.ID, "reopened", &e.ID, map[string]any{"reason": "foreclosure_voided"}); err != nil {
				return err
			}
		}
		if _, err := rematerialize(ctx, tx, l); err != nil {
			return err
		}
		if err := history(ctx, tx, uid, l.ID, "event_voided", &e.ID, map[string]any{"kind": e.Kind}); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, uid, l.ID, "event_voided", map[string]any{"event_id": e.ID}); err != nil {
			return err
		}
		return s.settle(ctx, tx, uid, l.ID)
	})
}

// ---------------------------------------------------------------- timeline

// LoanTimelineEntry is one entry of a loan's history.
type LoanTimelineEntry struct {
	ID        int64          `json:"id"`
	Kind      string         `json:"kind" enum:"created,terms_updated,event_recorded,event_planned,event_confirmed,event_voided,links_added,link_removed,paid_through_set,lender_schedule_replaced,method_changed,archived,unarchived,closed,reopened"`
	EventID   *uuid.UUID     `json:"event_id,omitempty"`
	Params    map[string]any `json:"params" doc:"Numbers and kinds only (installments, event kind, reason)"`
	CreatedAt time.Time      `json:"created_at"`
}

// Timeline returns a loan's history, newest first (at most 500 entries).
func (s *Service) Timeline(ctx context.Context, id uuid.UUID) ([]LoanTimelineEntry, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []LoanTimelineEntry{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := load(ctx, tx, uid, id, false); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select id, kind, event_id, params, created_at from loan_timeline where loan_id = $1 order by id desc limit 500`, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e LoanTimelineEntry
			if err := rows.Scan(&e.ID, &e.Kind, &e.EventID, &e.Params, &e.CreatedAt); err != nil {
				return err
			}
			if e.Params == nil {
				e.Params = map[string]any{}
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}
