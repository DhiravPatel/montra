// Package loans implements Loans & EMI Planner (docs/WAVE3_FEATURES.md §1,
// docs/FEATURES.md §3.42, ADR-059): a loan's amortization schedule beside
// the ledger, EMI links to real transactions with suggestions,
// prepayment, rate-change, moratorium and foreclosure events (each
// previewed old-versus-new before it is recorded), what-ifs that are never
// saved unless applied, the lender's own schedule and its difference from
// the formula, interest and principal per Indian financial year, EMI
// reminders and the debt-free planner across loans and credit cards.
//
// A loan links to a liability account but never changes a balance: the
// account's ledger balance stays the truth, and when the schedule and the
// account differ both are shown with the existing balance-adjustment flow
// offered. The arithmetic is exact and lives in domain/loancalc; the
// current schedule is materialized in loan_installments whenever the terms
// or events change. Everything is private to its owner: anyone else gets
// 404. Montra never moves money and nothing here is AI.
package loans

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// Service implements Loans & EMI Planner.
type Service struct {
	DB *database.DB
	// Revolving lists the credit-card balances the debt-free planner can
	// include. nil uses AccountCards (the person's credit-card liability
	// accounts, with the APR and minimum-due rule entered in the planner);
	// Credit Card Manager can supply its own source later.
	Revolving RevolvingSource
	// CardPurchases finds the card purchase a card EMI loan came from
	// (loan detail's card_purchase); nil: none.
	CardPurchases CardPurchaseSource
	Now           func() time.Time // injectable clock (tests)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// today is the calendar date in loc.
func (s *Service) today(loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	return loancalc.Day(s.now().In(loc))
}

func (s *Service) revolving() RevolvingSource {
	if s.Revolving != nil {
		return s.Revolving
	}
	return AccountCards{}
}

// Loan types.
var Types = []string{"home", "car", "two_wheeler", "education", "personal", "gold", "consumer_durable", "no_cost_emi",
	"loan_against_property", "other"}

// Methods, statuses and states.
const (
	MethodFormula = "formula"
	MethodLender  = "lender_schedule"

	StatusActive = "active"
	StatusClosed = "closed"

	StateActive   = "active"
	StatePaused   = "paused" // a moratorium covers the current installment
	StateClosed   = "closed"
	StateArchived = "archived"

	TypeNoCost = "no_cost_emi"
)

// Installment statuses (spec §1.4).
const (
	InstUpcoming = "upcoming"
	InstDue      = "due" // due within 5 days
	InstPaid     = "paid"
	InstPartial  = "partially_paid"
	InstOverdue  = "overdue" // past due (from the next day) and not covered
	InstSkipped  = "skipped" // moratorium
)

// dueWindowDays: an installment is "due" this many days ahead.
const dueWindowDays = 5

// Fair use: active loans (spec §1.6).
const activeLoansQ = `select count(*) from loans where user_id = $1 and status = 'active' and archived_at is null`

func checkCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	return caps.Check(ctx, tx, uid, "loans", activeLoansQ, caps.ActiveLoans)
}

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

func m(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

func mp(minor *int64, cur string) *apitypes.Money { return apitypes.MP(minor, cur) }

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func dateStrP(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := dateStr(*t)
	return &v
}

func ptr[T any](v T) *T { return &v }

func parseDate(field, s string) (time.Time, error) {
	t, err := finance.ParseDate(field, s, time.UTC)
	return loancalc.Day(t), err
}

func parseAmount(field, s, cur string) (int64, error) { return finance.ParseAmount(field, s, cur) }

// parseOptAmount parses an optional amount that may be zero.
func parseOptAmount(field, s, cur string) (*int64, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	v, err := finance.ParseSignedAmount(field, s, cur)
	if err != nil {
		return nil, err
	}
	if v < 0 {
		return nil, apperr.FieldError(field, "Amount must not be negative.")
	}
	return &v, nil
}

func parseRate(field, s string) (int64, error) {
	ppm, ok := loancalc.ParseRatePercent(strings.TrimSpace(s))
	if !ok {
		return 0, apperr.FieldError(field, "Enter the annual rate in percent, like 8.5 (up to 4 decimals, below 100).")
	}
	return ppm, nil
}

// ---------------------------------------------------------------- text

var accountRe = regexp.MustCompile(`(?i)\b(?:a/?c|acct|account|loan|ref|card)\b[^0-9]{0,20}\d[\d -]{7,}\d`)

// cleanText cleans optional free text: nil when empty; contains_secret for
// card, account or loan numbers, CVVs, PINs, OTPs or passwords.
func cleanText(field, s string, maxRunes int) (*string, error) {
	out, err := textsafe.Clean(s, 0, maxRunes)
	if err != nil {
		code, params := textsafe.Problem(err, 0, maxRunes)
		if code == textsafe.CodeTooLong {
			return nil, apperr.FieldCode(field, code, "This is too long.", params)
		}
		return nil, apperr.FieldCode(field, code, "This text contains characters that are not allowed.", nil)
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return nil, nil
	}
	if textsafe.Secret(out) || accountRe.MatchString(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret,
			"Never store card, account or loan numbers, CVVs, PINs, OTPs or passwords here.", nil)
	}
	return &out, nil
}

// LenderLabelAccepted reports whether s is accepted as a lender label
// (non-empty, at most 80 characters, no card, account or loan numbers).
func LenderLabelAccepted(s string) bool {
	v, err := cleanText("body.lender_label", s, 80)
	return err == nil && v != nil
}

// CodeMaskedOnly is the detail code for a reference longer than 4
// characters where only the last 4 may be kept.
const CodeMaskedOnly = "masked_only"

var refRe = regexp.MustCompile(`^[A-Za-z0-9]{1,4}$`)

// lenderRef accepts the last 4 letters or digits of a loan reference.
func lenderRef(field, s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if !refRe.MatchString(s) {
		return nil, apperr.FieldCode(field, CodeMaskedOnly, "Keep only the last 4 letters or digits of the loan reference.", map[string]string{"max": "4"})
	}
	return &s, nil
}

// ---------------------------------------------------------------- errors

// ruleError turns a loancalc rule into the API's 422 with its detail code.
func ruleError(err error) error {
	var e *loancalc.Error
	if !errors.As(err, &e) {
		return err
	}
	p := e.Params
	switch e.Code {
	case loancalc.CodeEMIBelowInterest:
		return apperr.Rule("emi_below_interest", "Keeping this EMI would never repay the loan: it does not cover the month's interest. Choose to change the EMI instead.", p)
	case loancalc.CodeTenureLimit:
		return apperr.Rule("tenure_limit_exceeded", "At this EMI the loan would run past 600 installments. Choose to change the EMI instead.", p)
	case loancalc.CodePrepaymentExceedsBalance:
		return apperr.Rule("prepayment_exceeds_balance", "This pays off everything that is left: record a foreclosure instead.", p)
	case loancalc.CodeEventAfterEnd:
		return apperr.Rule("event_after_loan_end", "The loan is already repaid by then.", p)
	case loancalc.CodeBeforeFirst:
		return apperr.Rule("before_first_installment", "This is before the first EMI. Change the loan's amount or dates instead.", p)
	case loancalc.CodeMoratoriumPastEnd:
		return apperr.Rule("moratorium_past_end", "Keeping the end date leaves no installment after this moratorium. Choose to extend the tenure instead.", p)
	case loancalc.CodeEventsOverlap:
		return apperr.Rule("events_overlap", "This overlaps another change on the loan.", p)
	case loancalc.CodeBalanceTooLarge:
		return apperr.Rule("balance_too_large", "The balance would grow beyond what Montra can record.", p)
	case loancalc.CodeLenderRow:
		return apperr.Rule("lender_row_invalid", "A row of the lender's table does not add up: installment = interest + principal, numbers in order and dates increasing.", p)
	case loancalc.CodeInvalid:
		field := "body"
		if f := p["field"]; f != "" {
			field = "body." + f
		}
		return apperr.FieldError(field, "This value cannot be used for a loan.")
	}
	return err
}

// ---------------------------------------------------------------- audit and history

func (s *Service) audit(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "loan", EntityID: &id, Action: action, Changes: changes})
}

// history appends a timeline entry.
func history(ctx context.Context, tx pgx.Tx, uid, loanID uuid.UUID, kind string, eventID *uuid.UUID, params map[string]any) error {
	if params == nil {
		params = map[string]any{}
	}
	_, err := tx.Exec(ctx, `insert into loan_timeline (loan_id, user_id, kind, event_id, params) values ($1,$2,$3,$4,$5)`, loanID, uid, kind, eventID, params)
	return err
}
