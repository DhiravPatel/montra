package loans

import (
	"context"
	"strconv"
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

func itoa(n int) string { return strconv.Itoa(n) }

// LoanInput is a loan's terms (create, preview and full replacement on edit).
type LoanInput struct {
	LenderLabel string    `json:"lender_label" maxLength:"80" doc:"The lender's name as you know it (for example \"HDFC home loan\")"`
	LenderRef   string    `json:"lender_ref,omitempty" maxLength:"40" doc:"Only the last 4 letters or digits of the loan reference (422 masked_only); never the full number"`
	LoanType    string    `json:"loan_type" enum:"home,car,two_wheeler,education,personal,gold,consumer_durable,no_cost_emi,loan_against_property,other"`
	AccountID   uuid.UUID `json:"account_id,omitempty" doc:"Your liability account (loan or credit card) this loan belongs to; required to save, optional for a preview. Its currency is the loan's"`
	Currency    string    `json:"currency,omitempty" doc:"Preview without an account: the currency (otherwise the account's)"`
	Principal   string    `json:"principal" doc:"Amount borrowed (a no-cost EMI: the item price)"`
	AnnualRate  string    `json:"annual_rate" doc:"Percent a year, up to 4 decimals (\"8.5\"); 0 is allowed"`
	StartOn     string    `json:"start_on" doc:"Disbursement date (YYYY-MM-DD)"`
	EMIDay      int       `json:"emi_day" minimum:"1" maximum:"31" doc:"Day of the month EMIs fall on (the month's last day when shorter)"`
	FirstDueOn  string    `json:"first_due_on,omitempty" doc:"First EMI date; default the EMI day of the month after the start date"`
	Tenure      int       `json:"tenure_months,omitempty" minimum:"0" maximum:"600" doc:"Number of EMIs. Send tenure_months or emi (tenure from EMI), not both"`
	EMI         string    `json:"emi,omitempty" doc:"Tenure from EMI: your EMI, kept as entered; the tenure follows from it"`
	Fee         string    `json:"processing_fee,omitempty" doc:"Processing fee paid (not part of the schedule)"`
	GST         string    `json:"gst,omitempty" doc:"No-cost EMI only: the GST on the interest from your card statement (the rate depends on the lender)"`
	PaidThrough int       `json:"paid_through,omitempty" minimum:"0" maximum:"600" doc:"Installments up to this number were paid before you started tracking (shown as paid)"`
	Notes       string    `json:"notes,omitempty" maxLength:"1000" doc:"Card, account and loan numbers are refused (422 contains_secret)"`
}

// LoanUpdate replaces a loan's terms.
type LoanUpdate struct {
	Version int32 `json:"version" minimum:"1" doc:"The loan's current version (409 VERSION_CONFLICT when stale)"`
	LoanInput
}

// LoanVersion carries a loan's version for an action.
type LoanVersion struct {
	Version int32 `json:"version" minimum:"1"`
}

// LoanNextDue is the next installment still to be paid.
type LoanNextDue struct {
	Number int            `json:"number"`
	DueOn  string         `json:"due_on"`
	Amount apitypes.Money `json:"amount" doc:"What is still due on it"`
	Status string         `json:"status" enum:"upcoming,due,partially_paid,overdue"`
}

// Loan is a loan in a list.
type Loan struct {
	ID                  uuid.UUID      `json:"id"`
	LenderLabel         string         `json:"lender_label"`
	LenderRef           *string        `json:"lender_ref,omitempty" doc:"At most the last 4 letters or digits"`
	LoanType            string         `json:"loan_type" enum:"home,car,two_wheeler,education,personal,gold,consumer_durable,no_cost_emi,loan_against_property,other"`
	AccountID           uuid.UUID      `json:"account_id"`
	AccountName         string         `json:"account_name"`
	Currency            string         `json:"currency"`
	Method              string         `json:"method" enum:"formula,lender_schedule" doc:"Montra's formula or the lender's own table"`
	State               string         `json:"state" enum:"active,paused,closed,archived" doc:"paused: a moratorium covers the current installment"`
	ClosedReason        *string        `json:"closed_reason,omitempty" enum:"foreclosed,repaid"`
	Principal           apitypes.Money `json:"principal"`
	AnnualRate          string         `json:"annual_rate" doc:"Percent a year in effect for the current installment"`
	EMI                 apitypes.Money `json:"emi" doc:"The EMI in effect for the current installment"`
	Outstanding         apitypes.Money `json:"outstanding" doc:"What the schedule says is owed today (after every installment due on or before today); 0 once closed"`
	TotalInterest       apitypes.Money `json:"total_interest" doc:"Σ interest of the whole schedule"`
	EndOn               string         `json:"end_on" doc:"The last installment's date (the debt-free date of this loan)"`
	NextDue             *LoanNextDue   `json:"next_due,omitempty"`
	Installments        int            `json:"installments" doc:"Installments that ask for a payment"`
	PaidInstallments    int            `json:"paid_installments"`
	OverdueInstallments int            `json:"overdue_installments"`
	Version             int32          `json:"version"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
}

// LoanTerms are the terms as entered.
type LoanTerms struct {
	Principal       apitypes.Money  `json:"principal"`
	AnnualRate      string          `json:"annual_rate" doc:"The rate entered (rate changes are events)"`
	StartOn         string          `json:"start_on"`
	FirstDueOn      string          `json:"first_due_on"`
	EMIDay          int             `json:"emi_day"`
	TenureMonths    int             `json:"tenure_months" doc:"Derived from the EMI when emi_entered is set"`
	EMIEntered      *apitypes.Money `json:"emi_entered,omitempty" doc:"Tenure from EMI: the EMI you entered"`
	ProcessingFee   *apitypes.Money `json:"processing_fee,omitempty"`
	GST             *apitypes.Money `json:"gst,omitempty"`
	PaidThrough     int             `json:"paid_through"`
	Notes           *string         `json:"notes,omitempty"`
	LenderRevision  int             `json:"lender_revision" doc:"The lender's table in use (0: none entered)"`
	ScheduleVersion int             `json:"schedule_version" doc:"Grows with every change to the schedule"`
}

// LoanTotals add up a schedule.
type LoanTotals struct {
	Installments       apitypes.Money `json:"installments" doc:"Σ installments"`
	Interest           apitypes.Money `json:"interest" doc:"Σ interest (capitalized interest included)"`
	Principal          apitypes.Money `json:"principal" doc:"Σ principal repaid through installments and a foreclosure"`
	Prepaid            apitypes.Money `json:"prepaid" doc:"Σ prepayments (planned ones included)"`
	Capitalized        apitypes.Money `json:"capitalized" doc:"Σ moratorium interest added to the principal"`
	Charges            apitypes.Money `json:"charges" doc:"Σ foreclosure charges"`
	Paid               apitypes.Money `json:"paid" doc:"Σ installments + Σ prepayments: everything the schedule pays"`
	RoundingDifference apitypes.Money `json:"rounding_difference" doc:"The last installment minus the EMI in effect on it (what the last installment absorbs)"`
}

// LoanAccountCheck compares the schedule with the linked account.
type LoanAccountCheck struct {
	AccountID           uuid.UUID      `json:"account_id"`
	AccountName         string         `json:"account_name"`
	AccountOwed         apitypes.Money `json:"account_owed" doc:"What the account's ledger balance says is owed (the ledger is the truth)"`
	ScheduleOutstanding apitypes.Money `json:"schedule_outstanding" doc:"What the schedules of the account's open loans say is owed today"`
	LoansOnAccount      int            `json:"loans_on_account" doc:"Open loans linked to this account (their schedules are added)"`
	Difference          apitypes.Money `json:"difference" doc:"account_owed − schedule_outstanding"`
	Matches             bool           `json:"matches"`
	AdjustTargetBalance apitypes.Money `json:"adjust_target_balance" doc:"The target_balance to send to POST /accounts/{id}/adjustments to make the account match the schedule (a liability's balance is negative when money is owed). Montra never adjusts it by itself"`
}

// LoanNoCost is a no-cost EMI's real cost.
type LoanNoCost struct {
	Price         apitypes.Money  `json:"price" doc:"Σ installments: the item price"`
	Financed      apitypes.Money  `json:"financed" doc:"The amount the lender financed: Σ Eₖ ÷ (1 + r)ᵏ"`
	Discount      apitypes.Money  `json:"discount" doc:"The upfront discount that offsets the interest (price − financed)"`
	ProcessingFee *apitypes.Money `json:"processing_fee,omitempty"`
	GST           *apitypes.Money `json:"gst,omitempty" doc:"As you entered it"`
	RealCost      apitypes.Money  `json:"real_cost" doc:"processing fee + GST"`
}

// LoanEvent is a recorded, planned or voided change to a loan.
type LoanEvent struct {
	ID               uuid.UUID       `json:"id"`
	Kind             string          `json:"kind" enum:"prepayment,rate_change,moratorium,foreclosure"`
	Status           string          `json:"status" enum:"planned,recorded,voided" doc:"planned: a prepayment you plan (in the schedule as the plan); voided events stay as history"`
	On               *string         `json:"on,omitempty" doc:"Prepayment or foreclosure date"`
	AfterInstallment *int            `json:"after_installment,omitempty" doc:"Prepayment or foreclosure: the installment it follows"`
	FromInstallment  *int            `json:"from_installment,omitempty" doc:"Rate change or moratorium: the first installment it affects"`
	Months           *int            `json:"months,omitempty"`
	Amount           *apitypes.Money `json:"amount,omitempty" doc:"Prepayment (each month when monthly) or foreclosure charge"`
	AnnualRate       *string         `json:"annual_rate,omitempty"`
	Mode             *string         `json:"mode,omitempty" enum:"reduce_tenure,reduce_emi,keep_emi,change_emi,extend_tenure,keep_end_date"`
	Interest         *string         `json:"interest,omitempty" enum:"capitalize,pay" doc:"Moratorium: interest added to the principal or paid each month"`
	Monthly          bool            `json:"monthly"`
	TransactionID    *uuid.UUID      `json:"transaction_id,omitempty" doc:"The payment in your transactions (a link only: balances never change)"`
	Note             *string         `json:"note,omitempty"`
	ConfirmedAt      *time.Time      `json:"confirmed_at,omitempty"`
	VoidedAt         *time.Time      `json:"voided_at,omitempty"`
	VoidReason       *string         `json:"void_reason,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
}

// LoanDetail is one loan with its terms, totals, checks and explanations.
type LoanDetail struct {
	Loan
	Terms        LoanTerms         `json:"terms"`
	Totals       LoanTotals        `json:"totals"`
	FirstEMI     apitypes.Money    `json:"first_emi" doc:"The EMI of the first installment"`
	Account      LoanAccountCheck  `json:"account"`
	NoCost       *LoanNoCost       `json:"no_cost,omitempty" doc:"No-cost EMI: the discount and the real cost"`
	Events       []LoanEvent       `json:"events"`
	UnlinkedPast int               `json:"unlinked_past" doc:"Installments already due that are not paid or linked (offer \"Match past EMIs\")"`
	Explanations []LoanExplanation `json:"explanations" doc:"How each figure is calculated: formula, inputs and rounding"`
	Warnings     []string          `json:"warnings" enum:"unlinked_past_installments,account_differs,lender_formula_differs,lender_principal_differs,planned_prepayment_passed,linked_transaction_voided"`
	CardPurchase *LoanCardPurchase `json:"card_purchase,omitempty" doc:"A card EMI: the card purchase this loan was created from (Credit Card Manager). Its card's balance also holds other spending, so it is not compared with this schedule (no account_differs warning; do not offer a balance adjustment)"`
}

// LoanCardPurchase is the card purchase a card EMI loan was created from.
type LoanCardPurchase struct {
	CardID        uuid.UUID      `json:"card_id" doc:"The card's account ID (GET /cards/{id})"`
	CardName      string         `json:"card_name"`
	TransactionID uuid.UUID      `json:"transaction_id"`
	PurchaseOn    string         `json:"purchase_on"`
	Amount        apitypes.Money `json:"amount"`
	Description   *string        `json:"description,omitempty"`
	Kind          string         `json:"kind" enum:"no_cost,standard"`
}

// CardPurchaseSource finds the card purchase a loan was created from.
// internal/app wires it to Credit Card Manager's card EMIs (the card_emis
// link); nil means no loan comes from a card purchase.
type CardPurchaseSource interface {
	CardPurchaseInTx(ctx context.Context, tx pgx.Tx, uid, loanID uuid.UUID) (*LoanCardPurchase, error)
}

// ---------------------------------------------------------------- validation

type loanValues struct {
	label, typ, cur string
	ref, notes      *string
	account         uuid.UUID
	accountName     string
	principal, rate int64
	start, first    time.Time
	day, tenure     int
	emi, fee, gst   *int64
	paidThrough     int
}

// values validates terms. withAccount: an account is required (create,
// update); a preview may name a currency instead.
func values(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in LoanInput, withAccount bool) (*loanValues, error) {
	v := &loanValues{typ: in.LoanType}
	label, err := cleanText("body.lender_label", in.LenderLabel, 80)
	if err != nil {
		return nil, err
	}
	switch {
	case label != nil:
		v.label = *label
	case withAccount:
		return nil, apperr.FieldError("body.lender_label", "Name the lender.")
	default:
		v.label = "Preview" // a preview saves nothing and shows no label
	}
	if v.ref, err = lenderRef("body.lender_ref", in.LenderRef); err != nil {
		return nil, err
	}
	if v.notes, err = cleanText("body.notes", in.Notes, 1000); err != nil {
		return nil, err
	}
	switch {
	case in.AccountID != uuid.Nil:
		var typ, cur, status, name string
		var liability bool
		var owner uuid.UUID
		err := tx.QueryRow(ctx, `select user_id, account_type, is_liability, currency, status, name from financial_accounts where id = $1`, in.AccountID).
			Scan(&owner, &typ, &liability, &cur, &status, &name)
		if database.IsNoRows(err) || (err == nil && owner != uid) {
			return nil, apperr.FieldError("body.account_id", "Choose one of your accounts.")
		}
		if err != nil {
			return nil, err
		}
		if !liability {
			return nil, apperr.Rule("account_not_liability", "Choose a loan or credit card account: a loan belongs to a liability account.",
				map[string]string{"account_type": typ})
		}
		if status != "active" {
			return nil, apperr.FieldError("body.account_id", "Choose an active account.")
		}
		if in.Currency != "" && in.Currency != cur {
			return nil, apperr.Rule("currency_mismatch", "A loan has the currency of its account.", map[string]string{"account_currency": cur})
		}
		v.account, v.cur, v.accountName = in.AccountID, cur, name
	case withAccount:
		return nil, apperr.FieldError("body.account_id", "Choose the liability account this loan belongs to.")
	default:
		v.cur = in.Currency
		if v.cur == "" {
			u, err := finance.LoadUser(ctx, tx, uid)
			if err != nil {
				return nil, err
			}
			v.cur = u.BaseCurrency
		}
	}
	if v.principal, err = parseAmount("body.principal", in.Principal, v.cur); err != nil {
		return nil, err
	}
	if v.rate, err = parseRate("body.annual_rate", in.AnnualRate); err != nil {
		return nil, err
	}
	if v.start, err = parseDate("body.start_on", in.StartOn); err != nil {
		return nil, err
	}
	v.day = in.EMIDay
	if v.day < 1 || v.day > 31 {
		return nil, apperr.FieldError("body.emi_day", "Choose a day from 1 to 31.")
	}
	v.first = loancalc.DefaultFirstDue(v.start, v.day)
	if strings.TrimSpace(in.FirstDueOn) != "" {
		if v.first, err = parseDate("body.first_due_on", in.FirstDueOn); err != nil {
			return nil, err
		}
	}
	if !v.first.After(v.start) {
		return nil, apperr.FieldError("body.first_due_on", "The first EMI falls after the start date.")
	}
	if v.first.After(v.start.AddDate(1, 0, 0)) {
		return nil, apperr.FieldError("body.first_due_on", "The first EMI falls within a year of the start date.")
	}
	hasEMI := strings.TrimSpace(in.EMI) != ""
	switch {
	case hasEMI && in.Tenure > 0:
		return nil, apperr.FieldError("body.emi", "Send the tenure or the EMI, not both.")
	case hasEMI:
		e, err := parseAmount("body.emi", in.EMI, v.cur)
		if err != nil {
			return nil, err
		}
		v.emi = &e
	case in.Tenure > 0:
		v.tenure = in.Tenure
	default:
		return nil, apperr.FieldError("body.tenure_months", "Enter the number of EMIs, or your EMI.")
	}
	if v.typ == TypeNoCost {
		if v.emi != nil {
			return nil, apperr.FieldError("body.emi", "A no-cost EMI needs its number of installments.")
		}
		if v.tenure > loancalc.MaxNoCostTenure {
			return nil, apperr.FieldError("body.tenure_months", "A no-cost EMI runs for at most 60 months.")
		}
	}
	if v.fee, err = parseOptAmount("body.processing_fee", in.Fee, v.cur); err != nil {
		return nil, err
	}
	if v.gst, err = parseOptAmount("body.gst", in.GST, v.cur); err != nil {
		return nil, err
	}
	if v.gst != nil && v.typ != TypeNoCost {
		return nil, apperr.FieldError("body.gst", "GST on interest applies to no-cost EMIs only.")
	}
	v.paidThrough = in.PaidThrough
	// Tenure from EMI: derive the tenure (refusing an EMI that never repays).
	if v.emi != nil {
		s, err := loancalc.Build(loancalc.Terms{Principal: v.principal, RatePPM: v.rate, EMI: *v.emi, FirstDue: v.first, EMIDay: v.day}, nil)
		if err != nil {
			return nil, ruleError(err)
		}
		v.tenure = s.Tenure
	}
	if v.paidThrough > v.tenure {
		return nil, apperr.FieldError("body.paid_through", "This is more installments than the loan has.")
	}
	return v, nil
}

// row turns validated values into a loan row (for computing).
func (v *loanValues) row(id, uid uuid.UUID) *loanRow {
	return &loanRow{ID: id, owner: uid, AccountID: v.account, AccountName: v.accountName, LenderLabel: v.label, LenderRef: v.ref, LoanType: v.typ,
		Currency: v.cur, Principal: v.principal, RatePPM: v.rate, StartOn: v.start, FirstDueOn: v.first, EMIDay: v.day, Tenure: v.tenure,
		EMIEntered: v.emi, Method: MethodFormula, Fee: v.fee, GST: v.gst, PaidThrough: v.paidThrough, Notes: v.notes, Status: StatusActive,
		ScheduleVersion: 1, Version: 1}
}

// ---------------------------------------------------------------- create and preview

// LoanPreview is the schedule a loan's terms give, before saving.
type LoanPreview struct {
	Currency     string            `json:"currency"`
	EMI          apitypes.Money    `json:"emi" doc:"The first EMI"`
	TenureMonths int               `json:"tenure_months"`
	EndOn        string            `json:"end_on"`
	FirstDueOn   string            `json:"first_due_on"`
	Totals       LoanTotals        `json:"totals"`
	NoCost       *LoanNoCost       `json:"no_cost,omitempty"`
	Rows         []LoanRow         `json:"rows"`
	PastDue      int               `json:"past_due" doc:"Installments already due today (offer \"EMIs already paid\")"`
	Explanations []LoanExplanation `json:"explanations"`
}

// Preview computes the schedule of terms without saving anything.
func (s *Service) Preview(ctx context.Context, in LoanInput) (*LoanPreview, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *LoanPreview
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		v, err := values(ctx, tx, uid, in, false)
		if err != nil {
			return err
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		l := v.row(uuid.Nil, uid)
		c, err := compute(l, nil, nil)
		if err != nil {
			return err
		}
		today := s.today(u.Loc)
		out = &LoanPreview{Currency: l.Currency, EMI: l.money(c.sched.EMI), TenureMonths: c.sched.Tenure, EndOn: dateStr(c.sched.End()),
			FirstDueOn: dateStr(l.FirstDueOn), Totals: totalsDTO(l, c.sched), NoCost: noCostDTO(l, c.noCost), Rows: rowsDTO(l, c.sched.Rows),
			PastDue: loancalc.DueBy(l.FirstDueOn, l.EMIDay, today, len(c.sched.Rows)), Explanations: explainLoan(l, c, nil)}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// Create adds a loan (idempotent with Idempotency-Key). Its account's
// balance is untouched: the loan is a plan beside the ledger.
func (s *Service) Create(ctx context.Context, key string, in LoanInput) (*LoanDetail, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out LoanDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "loans.create", in, func() (LoanDetail, error) {
			id, err := s.CreateInTx(ctx, tx, uid, in)
			if err != nil {
				return LoanDetail{}, err
			}
			d, err := s.detail(ctx, tx, uid, id)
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

// CreateInTx adds uid's loan inside the caller's transaction tx (Create
// without its idempotency wrapper; Credit Card Manager's card EMI uses it
// through internal/app): the same validation, the 50-active-loans cap, the
// materialized schedule, the timeline entry and the audit record. No
// balance changes.
func (s *Service) CreateInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in LoanInput) (uuid.UUID, error) {
	v, err := values(ctx, tx, uid, in, true)
	if err != nil {
		return uuid.Nil, err
	}
	if err := checkCap(ctx, tx, uid); err != nil {
		return uuid.Nil, err
	}
	id := uuid.New()
	l := v.row(id, uid)
	c, err := compute(l, nil, nil)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `insert into loans (id, user_id, account_id, lender_label, lender_ref, loan_type, currency, principal_minor,
		annual_rate_ppm, start_on, first_due_on, emi_day, tenure_months, emi_minor, processing_fee_minor, gst_minor, paid_through, notes)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		id, uid, l.AccountID, l.LenderLabel, l.LenderRef, l.LoanType, l.Currency, l.Principal, l.RatePPM, l.StartOn, l.FirstDueOn, l.EMIDay,
		l.Tenure, l.EMIEntered, l.Fee, l.GST, l.PaidThrough, l.Notes); err != nil {
		return uuid.Nil, err
	}
	if err := materialize(ctx, tx, l, c.sched); err != nil {
		return uuid.Nil, err
	}
	if err := history(ctx, tx, uid, id, "created", nil, map[string]any{"loan_type": l.LoanType, "installments": len(c.sched.Rows)}); err != nil {
		return uuid.Nil, err
	}
	if err := s.audit(ctx, tx, uid, id, "created", map[string]any{"loan_type": l.LoanType, "currency": l.Currency}); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// Update replaces a loan's terms (version required). The schedule is
// recomputed with its events; a change that drops installments with linked
// payments is refused. A closed loan keeps its terms (loan_closed): void
// its foreclosure or remove a payment first, as for its other changes.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in LoanUpdate) (*LoanDetail, error) {
	return s.change(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		l, err := lockLoan(ctx, tx, uid, id, in.Version)
		if err != nil {
			return err
		}
		if l.Status == StatusClosed {
			return errClosed()
		}
		v, err := values(ctx, tx, uid, in.LoanInput, true)
		if err != nil {
			return err
		}
		if v.cur != l.Currency {
			return apperr.Rule("currency_mismatch", "A loan keeps its currency: choose an account in the same currency.",
				map[string]string{"account_currency": v.cur})
		}
		if v.typ == TypeNoCost && l.LoanType != TypeNoCost || v.typ != TypeNoCost && l.LoanType == TypeNoCost {
			evs, err := loadEvents(ctx, tx, l.ID)
			if err != nil {
				return err
			}
			for _, e := range evs {
				if e.Status != "voided" && e.Kind != loancalc.KindForeclosure {
					return errNotSupported(TypeNoCost)
				}
			}
		}
		next := v.row(l.ID, uid)
		next.Method, next.LenderRevision, next.Status, next.ClosedReason, next.ClosedAt = l.Method, l.LenderRevision, l.Status, l.ClosedReason, l.ClosedAt
		next.ScheduleVersion, next.Version = l.ScheduleVersion, l.Version
		if _, err := tx.Exec(ctx, `update loans set account_id = $2, lender_label = $3, lender_ref = $4, loan_type = $5, principal_minor = $6,
			annual_rate_ppm = $7, start_on = $8, first_due_on = $9, emi_day = $10, tenure_months = $11, emi_minor = $12, processing_fee_minor = $13,
			gst_minor = $14, paid_through = $15, notes = $16 where id = $1`,
			l.ID, next.AccountID, next.LenderLabel, next.LenderRef, next.LoanType, next.Principal, next.RatePPM, next.StartOn, next.FirstDueOn,
			next.EMIDay, next.Tenure, next.EMIEntered, next.Fee, next.GST, next.PaidThrough, next.Notes); err != nil {
			return err
		}
		scheduleChanged := next.Principal != l.Principal || next.RatePPM != l.RatePPM || !next.FirstDueOn.Equal(l.FirstDueOn) ||
			next.EMIDay != l.EMIDay || next.Tenure != l.Tenure || !eqPtr(next.EMIEntered, l.EMIEntered) || next.LoanType != l.LoanType
		if scheduleChanged {
			if _, err := rematerialize(ctx, tx, next); err != nil {
				return err
			}
		} else if err := bump(ctx, tx, l.ID); err != nil {
			return err
		}
		if next.PaidThrough != l.PaidThrough {
			if err := history(ctx, tx, uid, l.ID, "paid_through_set", nil, map[string]any{"from": l.PaidThrough, "to": next.PaidThrough}); err != nil {
				return err
			}
		}
		if err := history(ctx, tx, uid, l.ID, "terms_updated", nil, map[string]any{"schedule_changed": scheduleChanged}); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, uid, l.ID, "updated", map[string]any{"schedule_changed": scheduleChanged}); err != nil {
			return err
		}
		return s.settle(ctx, tx, uid, l.ID)
	})
}

func eqPtr(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// settle re-reads a loan after a change and closes or reopens it.
func (s *Service) settle(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) error {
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
	return settleStatus(ctx, tx, uid, v)
}

// change runs a versioned change and returns the loan's detail.
func (s *Service) change(ctx context.Context, id uuid.UUID, fn func(tx pgx.Tx, uid uuid.UUID) error) (*LoanDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *LoanDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := fn(tx, uid); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// Archive keeps a loan as a record: out of the lists, planner and reminders.
func (s *Service) Archive(ctx context.Context, id uuid.UUID, version int32) (*LoanDetail, error) {
	return s.change(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		l, err := lockLoan(ctx, tx, uid, id, version)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update loans set archived_at = now(), version = version + 1 where id = $1`, l.ID); err != nil {
			return err
		}
		if err := history(ctx, tx, uid, l.ID, "archived", nil, nil); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, l.ID, "archived", nil)
	})
}

// Unarchive restores an archived loan (an active one counts toward the cap again).
func (s *Service) Unarchive(ctx context.Context, id uuid.UUID, version int32) (*LoanDetail, error) {
	return s.change(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		l, err := load(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if version != l.Version {
			return apperr.VersionConflict()
		}
		if l.ArchivedAt == nil {
			return nil
		}
		if l.Status == StatusActive {
			if err := checkCap(ctx, tx, uid); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update loans set archived_at = null, version = version + 1 where id = $1`, l.ID); err != nil {
			return err
		}
		if err := history(ctx, tx, uid, l.ID, "unarchived", nil, nil); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, l.ID, "unarchived", nil)
	})
}

// ---------------------------------------------------------------- read

// ListFilter filters the loans list.
type ListFilter struct {
	Status string `query:"status" enum:"active,closed,archived,all," doc:"active (default: active and paused), closed, archived or all"`
}

// List returns the caller's loans, newest first (at most 500).
func (s *Service) List(ctx context.Context, f ListFilter) ([]Loan, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []Loan{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		where := ` and l.status = 'active' and l.archived_at is null`
		switch f.Status {
		case "closed":
			where = ` and l.status = 'closed' and l.archived_at is null`
		case "archived":
			where = ` and l.archived_at is not null`
		case "all":
			where = ``
		}
		views, err := s.views(ctx, tx, uid, `select `+loanCols+loanFrom+` where l.user_id = $1`+where+` order by l.created_at desc limit 500`, uid)
		if err != nil {
			return err
		}
		for _, v := range views {
			out = append(out, v.dto())
		}
		return nil
	})
	return out, database.MapError(err)
}

// views loads loans with their stored schedules and coverage.
func (s *Service) views(ctx context.Context, tx pgx.Tx, uid uuid.UUID, q string, args ...any) ([]*view, error) {
	rows, err := tx.Query(ctx, q, args...)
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
	ids := make([]uuid.UUID, len(ls))
	for i, l := range ls {
		ids[i] = l.ID
	}
	inst, err := loadInstallments(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	cov, err := loadCoverage(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	today := s.today(u.Loc)
	out := make([]*view, 0, len(ls))
	for _, l := range ls {
		if len(inst[l.ID]) == 0 {
			continue
		}
		out = append(out, &view{l: l, rows: inst[l.ID], cov: cov[l.ID], today: today})
	}
	return out, nil
}

// dto is the list view of a loan.
func (v *view) dto() Loan {
	l := v.l
	cur := v.current()
	var interest int64
	for _, r := range v.rows {
		interest += r.Interest
	}
	paid, overdue, total := v.counts()
	out := Loan{ID: l.ID, LenderLabel: l.LenderLabel, LenderRef: l.LenderRef, LoanType: l.LoanType, AccountID: l.AccountID, AccountName: l.AccountName,
		Currency: l.Currency, Method: l.Method, State: v.state(), ClosedReason: l.ClosedReason, Principal: l.money(l.Principal),
		AnnualRate: loancalc.FormatRatePPM(cur.RatePPM), EMI: l.money(cur.EMI), Outstanding: l.money(v.outstanding()),
		TotalInterest: l.money(interest), EndOn: dateStr(v.rows[len(v.rows)-1].Due), Installments: total, PaidInstallments: paid,
		OverdueInstallments: overdue, Version: l.Version, CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt}
	if n := v.next(); n != nil {
		out.NextDue = &LoanNextDue{Number: n.N, DueOn: dateStr(n.Due), Amount: l.money(max(0, n.Installment-v.paid(n.N))), Status: v.status(*n)}
	}
	return out
}

// Get returns one loan.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*LoanDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *LoanDetail
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.detail(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// detail builds a loan's detail inside tx.
func (s *Service) detail(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*LoanDetail, error) {
	l, err := load(ctx, tx, uid, id, false)
	if err != nil {
		return nil, err
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	today := s.today(u.Loc)
	v, err := newView(ctx, tx, l, today)
	if err != nil {
		return nil, err
	}
	c, evs, err := computeLoan(ctx, tx, l)
	if err != nil {
		return nil, err
	}
	d := &LoanDetail{Loan: v.dto(), Totals: totalsDTO(l, c.sched), FirstEMI: l.money(c.sched.EMI), NoCost: noCostDTO(l, c.noCost),
		Events: []LoanEvent{}, Warnings: []string{}}
	d.Terms = LoanTerms{Principal: l.money(l.Principal), AnnualRate: loancalc.FormatRatePPM(l.RatePPM), StartOn: dateStr(l.StartOn),
		FirstDueOn: dateStr(l.FirstDueOn), EMIDay: l.EMIDay, TenureMonths: l.Tenure, EMIEntered: mp(l.EMIEntered, l.Currency),
		ProcessingFee: mp(l.Fee, l.Currency), GST: mp(l.GST, l.Currency), PaidThrough: l.PaidThrough, Notes: l.Notes,
		LenderRevision: l.LenderRevision, ScheduleVersion: l.ScheduleVersion}
	plannedPassed := false
	for _, e := range evs {
		d.Events = append(d.Events, eventDTO(l, e))
		if e.Status == "planned" && !e.Monthly && e.On != nil && e.On.Before(today) {
			plannedPassed = true
		}
	}
	if d.Account, err = accountCheck(ctx, tx, uid, l, today); err != nil {
		return nil, err
	}
	for _, r := range v.rows {
		if payable(r) && v.status(r) == InstOverdue && v.paid(r.N) == 0 {
			d.UnlinkedPast++
		}
	}
	voided := false
	for _, c := range v.cov {
		voided = voided || c.voided
	}
	if d.UnlinkedPast > 0 && l.Status == StatusActive {
		d.Warnings = append(d.Warnings, "unlinked_past_installments")
	}
	if s.CardPurchases != nil {
		if d.CardPurchase, err = s.CardPurchases.CardPurchaseInTx(ctx, tx, uid, l.ID); err != nil {
			return nil, err
		}
	}
	if !d.Account.Matches && d.CardPurchase == nil {
		d.Warnings = append(d.Warnings, "account_differs")
	}
	if c.formula != nil && (c.interestDiff != 0 || anyDiff(c.diffs)) {
		d.Warnings = append(d.Warnings, "lender_formula_differs")
	}
	if l.Method == MethodLender && c.lenderPrincipal() != l.Principal {
		d.Warnings = append(d.Warnings, "lender_principal_differs")
	}
	if plannedPassed {
		d.Warnings = append(d.Warnings, "planned_prepayment_passed")
	}
	if voided {
		d.Warnings = append(d.Warnings, "linked_transaction_voided")
	}
	d.Explanations = explainLoan(l, c, &explainExtra{outstanding: v.outstanding(), today: today, account: &d.Account})
	return d, nil
}

func anyDiff(ds []loancalc.RowDiff) bool {
	for _, x := range ds {
		if x.Installment != 0 || x.Interest != 0 || x.Principal != 0 || x.Missing {
			return true
		}
	}
	return false
}

// accountCheck compares the account's owed balance with the schedules of
// its open loans (the ledger is the truth; nothing is changed).
func accountCheck(ctx context.Context, tx pgx.Tx, uid uuid.UUID, l *loanRow, today time.Time) (LoanAccountCheck, error) {
	var balance int64
	if err := tx.QueryRow(ctx, `select coalesce(sum(amount_minor), 0)::bigint from account_ledger_entries where account_id = $1`, l.AccountID).
		Scan(&balance); err != nil {
		return LoanAccountCheck{}, err
	}
	rows, err := tx.Query(ctx, `select `+loanCols+loanFrom+` where l.user_id = $1 and l.account_id = $2 and l.archived_at is null
		and (l.status = 'active' or l.id = $3)`, uid, l.AccountID, l.ID)
	if err != nil {
		return LoanAccountCheck{}, err
	}
	var ls []*loanRow
	for rows.Next() {
		x, err := scanLoan(rows)
		if err != nil {
			rows.Close()
			return LoanAccountCheck{}, err
		}
		ls = append(ls, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return LoanAccountCheck{}, err
	}
	ids := make([]uuid.UUID, len(ls))
	for i, x := range ls {
		ids[i] = x.ID
	}
	inst, err := loadInstallments(ctx, tx, ids)
	if err != nil {
		return LoanAccountCheck{}, err
	}
	var sched int64
	for _, x := range ls {
		if len(inst[x.ID]) == 0 {
			continue
		}
		v := &view{l: x, rows: inst[x.ID], today: today}
		sched += v.outstanding()
	}
	owed := -balance
	return LoanAccountCheck{AccountID: l.AccountID, AccountName: l.AccountName, AccountOwed: l.money(owed), ScheduleOutstanding: l.money(sched),
		LoansOnAccount: len(ls), Difference: l.money(owed - sched), Matches: owed == sched, AdjustTargetBalance: l.money(-sched)}, nil
}

// ---------------------------------------------------------------- DTO helpers

func totalsDTO(l *loanRow, s *loancalc.Schedule) LoanTotals {
	t := s.Totals
	return LoanTotals{Installments: l.money(t.Installments), Interest: l.money(t.Interest), Principal: l.money(t.Principal), Prepaid: l.money(t.Prepaid),
		Capitalized: l.money(t.Capitalized), Charges: l.money(t.Charges), Paid: l.money(t.Paid), RoundingDifference: l.money(s.RoundingDifference)}
}

func noCostDTO(l *loanRow, nc *loancalc.NoCost) *LoanNoCost {
	if nc == nil {
		return nil
	}
	var cost int64
	if l.Fee != nil {
		cost += *l.Fee
	}
	if l.GST != nil {
		cost += *l.GST
	}
	return &LoanNoCost{Price: l.money(nc.Price), Financed: l.money(nc.Financed), Discount: l.money(nc.Discount), ProcessingFee: mp(l.Fee, l.Currency),
		GST: mp(l.GST, l.Currency), RealCost: l.money(cost)}
}

func eventDTO(l *loanRow, e eventRow) LoanEvent {
	out := LoanEvent{ID: e.ID, Kind: e.Kind, Status: e.Status, On: dateStrP(e.On), FromInstallment: e.From, Months: e.Months,
		Amount: mp(e.Amount, l.Currency), Mode: e.Mode, Monthly: e.Monthly, TransactionID: e.TransactionID, Note: e.Note,
		ConfirmedAt: e.ConfirmedAt, VoidedAt: e.VoidedAt, VoidReason: e.VoidReason, CreatedAt: e.CreatedAt}
	if e.On != nil {
		out.AfterInstallment = ptr(loancalc.DueBy(l.FirstDueOn, l.EMIDay, *e.On, loancalc.MaxPeriods))
	}
	if e.RatePPM != nil {
		out.AnnualRate = ptr(loancalc.FormatRatePPM(*e.RatePPM))
	}
	if e.Kind == loancalc.KindMoratorium {
		out.Interest = ptr("capitalize")
		if e.InterestPaid {
			out.Interest = ptr("pay")
		}
	}
	return out
}
