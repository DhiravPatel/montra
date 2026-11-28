// Package forecast implements the Cash-flow Forecast and Safe to Spend
// (docs/WAVE4_FEATURES.md §1, docs/FEATURES.md §3.49, ADR-069): the
// projected balance of every account for every day of the next 30, 60 or
// 90 days, built only from what Montra already knows (today's tracked
// balances, unpaid bills and recurring rules, subscription renewals, loan
// EMIs, credit card dues, SIP installments, deposit maturities and the
// planned items the person adds by hand), with low-balance days, a
// what-if that saves nothing, and one "safe to spend" figure per currency.
//
// Nothing is predicted (R1): the arithmetic is the pure engine in
// internal/domain/cashflow. The other features' items arrive through the
// Sources hooks wired in internal/app/forecast_wiring.go, so this package
// depends on none of them. Everything is private to its owner: another
// person's planned item answers 404.
package forecast

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cashflow"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// Source kinds: where a forecast item comes from. Each item is identified
// by its kind, the source record's ID and the occurrence.
const (
	KindBill             = "bill"              // an unpaid occurrence of a bill
	KindRecurring        = "recurring"         // an occurrence of a recurring rule (income, expense or transfer)
	KindSubscription     = "subscription"      // a subscription renewal
	KindLoanEMI          = "loan_emi"          // a loan installment
	KindCardDue          = "card_due"          // a credit card statement due
	KindSIP              = "sip"               // a SIP or RD installment
	KindDepositMaturity  = "deposit_maturity"  // an FD, RD or PPF maturity
	KindInsurancePremium = "insurance_premium" // an insurance premium (fed by the Insurance Tracker through ExtraSources)
	KindPlanned          = "planned"           // a planned item added by hand
	KindWhatIf           = "what_if"           // a hypothetical item of a what-if (never saved)
)

// Amount bases (R2).
const (
	BasisFixed            = "fixed"                // the recorded amount
	BasisEstimateLast     = "estimate_last_amount" // a varying amount: the last amount paid
	BasisEstimateExpected = "estimate_expected"    // a varying amount never paid yet: the expected amount entered
)

// Reasons a source can give for an item that must not be counted (the
// engine adds its own: amount_unknown, no_account, account_inactive,
// currency_mismatch, switched_off).
const (
	// ReasonBilledToCard: an EMI of a loan that sits on a credit card is
	// part of that card's statement, so it is counted once, in the card due.
	ReasonBilledToCard = "billed_to_card"
)

// Range is the span a source lists items for: local dates at UTC midnight.
// Items due before Today that are still unpaid are overdue; sources that
// track them return them too (they count today).
type Range struct {
	Today time.Time
	To    time.Time
}

// SourceItem is one scheduled movement supplied by a feature.
type SourceItem struct {
	// Kind is one of the Kind constants; ID the source record (the bill,
	// rule, subscription, loan, card account, holding or policy);
	// Occurrence tells occurrences of one record apart (the scheduled date
	// as YYYY-MM-DD). Kind, ID and Occurrence together are the item's
	// stable key: an item returned twice with the same key is counted once.
	Kind       string
	ID         uuid.UUID
	Occurrence string
	// Date is the day it is due (a date before Range.Today is overdue and
	// counts today).
	Date  time.Time
	Label string
	// Direction is cashflow.In, cashflow.Out or cashflow.Transfer.
	Direction string
	// AmountMinor is nil when the amount is unknown (the item is listed as
	// "amount unknown" and left out of the totals).
	AmountMinor *int64
	AmountBasis string // a Basis constant; empty means fixed
	Currency    string
	// AccountID is the account that pays (Out, Transfer) or receives (In);
	// nil when the record names none: the person's default account for
	// that currency is then used, and without one the item is excluded
	// with reason no_account. ToAccountID receives a Transfer.
	AccountID   *uuid.UUID
	ToAccountID *uuid.UUID
	// Link is the web path of the source record (IDs only), for example
	// /planning/bills/{id}. Mobile resolves the same paths.
	Link string
	// NotCounted, when set, lists the item as excluded with this reason
	// (for example ReasonBilledToCard).
	NotCounted string
}

// Source lists one feature's items for the caller inside their RLS
// transaction.
type Source func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r Range) ([]SourceItem, error)

// Service implements the Cash-flow Forecast.
type Service struct {
	DB *database.DB
	// ReadDB is an RLS-enforcing (montra_app) pool the worker uses to
	// compute each person's forecast as that person for the daily alerts
	// (the sources rely on row-level security). The API leaves it nil and
	// uses DB; a worker without one sends no low-balance alerts (fail
	// closed).
	ReadDB *database.DB
	Now    func() time.Time // injectable clock (tests)

	// Sources are the features the forecast reads (bills and recurring
	// rules, subscriptions, loan EMIs, card dues, SIPs and deposit
	// maturities), wired in internal/app/forecast_wiring.go.
	Sources []Source
	// ExtraSources is the extension point for features wired later (the
	// Insurance Tracker appends its premiums here, with KindInsurancePremium).
	// Append only; a nil or empty slice adds nothing. Each source runs in
	// the forecast's RLS transaction, after Sources.
	ExtraSources []Source
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// today is the person's calendar date at UTC midnight.
func (s *Service) today(loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	return cashflow.Day(s.now().In(loc))
}

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func dateStrP(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := dateStr(*t)
	return &s
}

func parseDate(field, s string) (time.Time, error) {
	t, err := finance.ParseDate(field, s, time.UTC)
	return cashflow.Day(t), err
}

func money(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

func ptr[T any](v T) *T { return &v }

// Fair-use cap (GET /limits max_open_planned_items): planned items that
// are still open.
const openPlannedQ = `select count(*) from forecast_planned_items where user_id = $1 and status = 'open'`

func checkPlannedCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	return caps.Check(ctx, tx, uid, "planned_items", openPlannedQ, caps.OpenPlannedItems)
}

// cleanText cleans free text: at least minRunes and at most maxRunes
// characters; contains_secret for card numbers, CVVs, PINs, OTPs and
// passwords. An empty optional text returns nil.
func cleanText(field, s string, minRunes, maxRunes int) (*string, error) {
	out, err := textsafe.Clean(s, 0, maxRunes)
	if err != nil {
		code, params := textsafe.Problem(err, 0, maxRunes)
		if code == textsafe.CodeTooLong {
			return nil, apperr.FieldCode(field, code, "This is too long.", params)
		}
		return nil, apperr.FieldCode(field, code, "This text contains characters that are not allowed.", nil)
	}
	out = strings.Join(strings.Fields(out), " ")
	if out == "" {
		if minRunes > 0 {
			return nil, apperr.FieldError(field, "Enter a label.")
		}
		return nil, nil
	}
	if textsafe.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret,
			"Never store card or account numbers, CVVs, PINs, OTPs or passwords here.", nil)
	}
	return &out, nil
}

func record(ctx context.Context, tx pgx.Tx, uid uuid.UUID, entity string, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: entity, EntityID: &id, Action: action, Changes: changes})
}
