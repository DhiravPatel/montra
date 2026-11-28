package loans

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/database"
)

// LoansNextEMI is the next EMI across loans.
type LoansNextEMI struct {
	LoanID      uuid.UUID      `json:"loan_id"`
	LenderLabel string         `json:"lender_label"`
	Number      int            `json:"number"`
	DueOn       string         `json:"due_on"`
	Amount      apitypes.Money `json:"amount" doc:"What is still due on it"`
	Status      string         `json:"status" enum:"upcoming,due,partially_paid,overdue"`
}

// LoansDebtFree is when a currency's loans end (by their schedules).
type LoansDebtFree struct {
	Currency string `json:"currency"`
	EndOn    string `json:"end_on" doc:"The latest last-installment date among your open loans in this currency"`
}

// LoansSummary is the dashboard widget (widget key loans) and the loans list header.
type LoansSummary struct {
	ActiveCount  int              `json:"active_count" doc:"Open loans (active or paused)"`
	OverdueCount int              `json:"overdue_count" doc:"Overdue installments across them"`
	DueSoonCount int              `json:"due_soon_count" doc:"Installments due within 5 days"`
	Outstanding  []apitypes.Money `json:"outstanding" doc:"What the schedules say is owed today, per currency (never added across currencies)"`
	MonthlyEMI   []apitypes.Money `json:"monthly_emi" doc:"Σ the current EMI of open loans, per currency"`
	NextEMI      *LoansNextEMI    `json:"next_emi,omitempty" doc:"The earliest installment still to be paid"`
	DebtFree     []LoansDebtFree  `json:"debt_free" doc:"Per currency, by the schedules alone (the debt-free planner adds cards and extra payments)"`
}

// Summary returns the dashboard widget's figures.
func (s *Service) Summary(ctx context.Context) (*LoansSummary, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &LoansSummary{Outstanding: []apitypes.Money{}, MonthlyEMI: []apitypes.Money{}, DebtFree: []LoansDebtFree{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		views, err := s.views(ctx, tx, uid, `select `+loanCols+loanFrom+` where l.user_id = $1 and l.status = 'active' and l.archived_at is null
			order by l.created_at`, uid)
		if err != nil {
			return err
		}
		owed, emi := map[string]int64{}, map[string]int64{}
		end := map[string]time.Time{}
		var next *LoansNextEMI
		var nextDue time.Time
		for _, v := range views {
			out.ActiveCount++
			owed[v.l.Currency] += v.outstanding()
			emi[v.l.Currency] += v.current().EMI
			if e := v.rows[len(v.rows)-1].Due; e.After(end[v.l.Currency]) {
				end[v.l.Currency] = e
			}
			for _, r := range v.rows {
				if !payable(r) {
					continue
				}
				switch v.status(r) {
				case InstOverdue:
					out.OverdueCount++
				case InstDue:
					out.DueSoonCount++
				}
			}
			if n := v.next(); n != nil && (next == nil || n.Due.Before(nextDue)) {
				next, nextDue = &LoansNextEMI{LoanID: v.l.ID, LenderLabel: v.l.LenderLabel, Number: n.N, DueOn: dateStr(n.Due),
					Amount: v.l.money(max(0, n.Installment-v.paid(n.N))), Status: v.status(*n)}, n.Due
			}
		}
		out.NextEMI = next
		for _, c := range sortedKeys(owed) {
			out.Outstanding = append(out.Outstanding, m(owed[c], c))
			out.MonthlyEMI = append(out.MonthlyEMI, m(emi[c], c))
			out.DebtFree = append(out.DebtFree, LoansDebtFree{Currency: c, EndOn: dateStr(end[c])})
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

func sortedKeys[V any](mp map[string]V) []string {
	out := make([]string, 0, len(mp))
	for k := range mp {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// CalendarEntry is an EMI due date for the planning calendar (kind emi_due).
type CalendarEntry struct {
	Date     time.Time
	LoanID   uuid.UUID
	Title    string // the lender label
	Amount   apitypes.Money
	Status   string // scheduled | paid | overdue | skipped
	Currency string
}

// CalendarInTx lists EMI due dates of uid's open loans between from and to
// (inclusive) inside tx: paid, overdue, skipped (moratorium) or scheduled,
// with what is still due.
func (s *Service) CalendarInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CalendarEntry, error) {
	views, err := s.views(ctx, tx, uid, `select `+loanCols+loanFrom+` where l.user_id = $1 and l.archived_at is null
		and exists (select 1 from loan_installments i where i.loan_id = l.id and i.due_on between $2 and $3)`, uid, from, to)
	if err != nil {
		return nil, err
	}
	out := []CalendarEntry{}
	for _, v := range views {
		for _, r := range v.rows {
			if r.Due.Before(loancalc.Day(from)) || r.Due.After(loancalc.Day(to)) || r.Kind == loancalc.RowForeclosure {
				continue
			}
			status := "scheduled"
			amount := max(0, r.Installment-v.paid(r.N))
			switch v.status(r) {
			case InstPaid:
				status, amount = "paid", r.Installment
			case InstOverdue:
				status = "overdue"
			case InstSkipped:
				status = "skipped"
			}
			out = append(out, CalendarEntry{Date: r.Due, LoanID: v.l.ID, Title: v.l.LenderLabel, Amount: v.l.money(amount), Status: status,
				Currency: v.l.Currency})
		}
	}
	return out, nil
}

// ---------------------------------------------------------------- financial years

// LoanFinancialYear is one Indian financial year (April–March) of a loan.
type LoanFinancialYear struct {
	FY                 string         `json:"fy" doc:"For example 2026-27"`
	StartYear          int            `json:"start_year"`
	From               string         `json:"from"`
	To                 string         `json:"to"`
	InterestScheduled  apitypes.Money `json:"interest_scheduled" doc:"Σ interest of installments due in the year (interest added to the principal in a moratorium is not paid that year)"`
	PrincipalScheduled apitypes.Money `json:"principal_scheduled" doc:"Σ principal of installments due in the year, plus prepayments and a foreclosure dated in it (planned ones included)"`
	InterestPaid       apitypes.Money `json:"interest_paid" doc:"The interest of those installments that is paid (linked payments, interest first, or paid before tracking)"`
	PrincipalPaid      apitypes.Money `json:"principal_paid" doc:"The principal of those installments that is paid, plus recorded (not planned) prepayments and a foreclosure dated in the year"`
	Charges            apitypes.Money `json:"charges" doc:"Foreclosure charges dated in the year"`
	Installments       int            `json:"installments"`
	PaidInstallments   int            `json:"paid_installments"`
}

// LoanFinancialYears lists a loan's financial years.
type LoanFinancialYears struct {
	LoanID       uuid.UUID           `json:"loan_id"`
	LoanType     string              `json:"loan_type"`
	Currency     string              `json:"currency"`
	Years        []LoanFinancialYear `json:"years"`
	Explanations []LoanExplanation   `json:"explanations"`
}

// LoanYear is one loan's figures for one financial year (for the Tax Saver).
type LoanYear struct {
	LoanID      uuid.UUID
	LoanType    string
	LenderLabel string
	Currency    string
	LoanFinancialYear
}

// FinancialYears returns a loan's interest and principal per financial year.
func (s *Service) FinancialYears(ctx context.Context, id uuid.UUID) (*LoanFinancialYears, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *LoanFinancialYears
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		l, err := load(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		years, err := s.yearsOf(ctx, tx, uid, l)
		if err != nil {
			return err
		}
		out = &LoanFinancialYears{LoanID: l.ID, LoanType: l.LoanType, Currency: l.Currency, Years: years, Explanations: []LoanExplanation{
			{Figure: "fy_interest", Formula: "Σ interest of installments due 1 April–31 March; paid: the part covered by linked payments (interest first) or paid before tracking",
				Inputs: []LoanExplainInput{in("from", "from", "04-01"), in("to", "to", "03-31")}, Result: itoa(len(years)), Rounding: "none"},
			{Figure: "fy_principal", Formula: "Σ principal of installments due in the year + prepayments and a foreclosure dated in it; paid counts recorded prepayments only",
				Inputs: []LoanExplainInput{in("from", "from", "04-01"), in("to", "to", "03-31")}, Result: itoa(len(years)), Rounding: "none"},
		}}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// FinancialYearInTx returns every loan of uid with activity in the
// financial year starting in April of startYear (2026 → 2026-27): interest
// and principal scheduled and paid. Tax Saver reads it (home-loan
// principal and interest, education-loan interest) inside its own
// transaction; archived loans are included (their history counts).
func (s *Service) FinancialYearInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, startYear int) ([]LoanYear, error) {
	rows, err := tx.Query(ctx, `select `+loanCols+loanFrom+` where l.user_id = $1 order by l.created_at`, uid)
	if err != nil {
		return nil, err
	}
	var ls []*loanRow
	for rows.Next() {
		l, err := scanLoan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		ls = append(ls, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []LoanYear{}
	for _, l := range ls {
		years, err := s.yearsOf(ctx, tx, uid, l)
		if err != nil {
			return nil, err
		}
		for _, y := range years {
			if y.StartYear == startYear {
				out = append(out, LoanYear{LoanID: l.ID, LoanType: l.LoanType, LenderLabel: l.LenderLabel, Currency: l.Currency, LoanFinancialYear: y})
			}
		}
	}
	return out, nil
}

// yearsOf computes a loan's financial years from its stored schedule,
// links and recorded events.
func (s *Service) yearsOf(ctx context.Context, tx pgx.Tx, uid uuid.UUID, l *loanRow) ([]LoanFinancialYear, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	v, err := newView(ctx, tx, l, s.today(u.Loc))
	if err != nil {
		return nil, err
	}
	evs, err := loadEvents(ctx, tx, l.ID)
	if err != nil {
		return nil, err
	}
	type acc struct {
		intS, prinS, intP, prinP, charges int64
		n, paid                           int
	}
	by := map[int]*acc{}
	get := func(d time.Time) *acc {
		fy := loancalc.FYStart(d)
		if by[fy] == nil {
			by[fy] = &acc{}
		}
		return by[fy]
	}
	// Prepayment amounts in the schedule come from events (dated); the
	// foreclosure row is dated on the foreclosure.
	for _, r := range v.rows {
		a := get(r.Due)
		switch r.Kind {
		case loancalc.RowForeclosure:
			a.prinS += r.Principal
			a.prinP += r.Principal
			a.charges += r.Charge
			continue
		case loancalc.RowMoratoriumCapitalize:
			continue
		}
		if !payable(r) {
			continue
		}
		a.n++
		a.intS += r.Interest
		a.prinS += r.Principal
		paidAmt := v.paid(r.N)
		if v.status(r) == InstPaid {
			a.paid++
			paidAmt = r.Installment
		}
		i, p := loancalc.Allocate(paidAmt, r.Interest, r.Principal)
		a.intP += i
		a.prinP += p
	}
	for _, e := range evs {
		if e.Kind != loancalc.KindPrepayment || e.Status == "voided" || e.On == nil || e.Amount == nil {
			continue
		}
		if e.Monthly {
			// A planned monthly prepayment is in the schedule row by row.
			for _, r := range v.rows {
				if r.Prepayment > 0 && !r.Due.Before(*e.On) {
					get(r.Due).prinS += min(r.Prepayment, *e.Amount)
				}
			}
			continue
		}
		a := get(*e.On)
		if l.Method == MethodFormula {
			a.prinS += *e.Amount
		}
		if e.Status == "recorded" {
			a.prinP += *e.Amount
		}
	}
	keys := make([]int, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	out := make([]LoanFinancialYear, 0, len(keys))
	for _, k := range keys {
		a := by[k]
		from, to := loancalc.FYBounds(k)
		out = append(out, LoanFinancialYear{FY: loancalc.FYLabel(k), StartYear: k, From: dateStr(from), To: dateStr(to),
			InterestScheduled: l.money(a.intS), PrincipalScheduled: l.money(a.prinS), InterestPaid: l.money(a.intP), PrincipalPaid: l.money(a.prinP),
			Charges: l.money(a.charges), Installments: a.n, PaidInstallments: a.paid})
	}
	return out, nil
}

// ---------------------------------------------------------------- other features

// OpenLoan is an open loan as other features read it (labels and figures only).
type OpenLoan struct {
	ID          uuid.UUID
	LenderLabel string
	LoanType    string
	AccountID   uuid.UUID
	Currency    string
	Outstanding int64
	EMI         int64
	EndOn       time.Time
	// NextDueOn is the earliest installment still to be paid (nil when none).
	NextDueOn *time.Time
	// Paused: a moratorium covers the current installment.
	Paused bool
}

// OpenLoansInTx lists uid's open loans (active or paused, not archived)
// inside tx, for features that summarize them (for example Money Map's
// "Loans and liabilities").
func (s *Service) OpenLoansInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]OpenLoan, error) {
	views, err := s.views(ctx, tx, uid, `select `+loanCols+loanFrom+` where l.user_id = $1 and l.status = 'active' and l.archived_at is null
		order by l.created_at`, uid)
	if err != nil {
		return nil, err
	}
	out := make([]OpenLoan, 0, len(views))
	for _, v := range views {
		o := OpenLoan{ID: v.l.ID, LenderLabel: v.l.LenderLabel, LoanType: v.l.LoanType, AccountID: v.l.AccountID, Currency: v.l.Currency,
			Outstanding: v.outstanding(), EMI: v.current().EMI, EndOn: v.rows[len(v.rows)-1].Due, Paused: v.state() == StatePaused}
		if n := v.next(); n != nil {
			o.NextDueOn = ptr(n.Due)
		}
		out = append(out, o)
	}
	return out, nil
}
