// Package cards implements Credit Card Manager (docs/WAVE3_FEATURES.md §2,
// docs/FEATURES.md §3.44, ADR-061) on top of the existing credit-card
// liability accounts: there is no second card entity. A managed card is a
// credit_cards row keyed by its account; statements, fee tags, card EMIs
// and reminder markers hang off it. Cycles, the cycle total, the payment
// status, interest-free days and utilization follow the fixed rules in
// domain/cardcycle, in the person's time zone. Montra never moves money:
// payments are the existing transfer from a bank account to the card, and
// a card EMI only creates a loan record through the CardEMICreator hook.
// Card numbers are never stored (the account keeps the last 4 digits as a
// label). Everything is private to its owner: anyone else gets 404.
package cards

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cardcycle"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/identity"
)

// Service implements Credit Card Manager.
type Service struct {
	DB      dbRunner
	Finance *finance.Service
	// EMI creates the Loans & EMI Planner loan for a card EMI inside the
	// caller's transaction. nil: POST /cards/{id}/emis answers 503
	// FEATURE_NOT_CONFIGURED and GET /cards says emi_available false.
	EMI CardEMICreator
	Now func() time.Time // injectable clock (tests)
}

// dbRunner is the subset of *database.DB the service uses.
type dbRunner interface {
	WithUserTx(ctx context.Context, userID uuid.UUID, fn func(tx pgx.Tx) error) error
	WithUserReadTx(ctx context.Context, userID uuid.UUID, fn func(tx pgx.Tx) error) error
	WithSystemTx(ctx context.Context, fn func(tx pgx.Tx) error) error
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// ---------------------------------------------------------------- hooks

// EMI kinds.
const (
	EMINoCost   = "no_cost"
	EMIStandard = "standard"
)

// CardEMIRequest is a card purchase to turn into an EMI loan. Amounts are
// minor units of the card's currency; dates are calendar days.
type CardEMIRequest struct {
	UserID        uuid.UUID
	AccountID     uuid.UUID // the card's liability account (the loan's account)
	TransactionID uuid.UUID // the purchase
	Kind          string    // EMINoCost or EMIStandard
	Label         string    // the card's name, for the loan's lender label
	Currency      string
	Principal     int64     // the purchase amount
	AnnualRatePPM int64     // 0 for a no-cost EMI
	TenureMonths  int       // 1-120
	StartOn       time.Time // the purchase date
	FirstDueOn    time.Time // the due date of the statement that includes the purchase
	EMIDay        int       // the card's payment due day
	ProcessingFee *int64    // optional
	GST           *int64    // optional; no-cost EMIs only
}

// CardEMICreator creates the one loan for a card EMI inside the caller's
// transaction tx and returns its ID. It must not change any balance.
// internal/app wires it to Loans & EMI Planner.
type CardEMICreator interface {
	CreateCardEMIInTx(ctx context.Context, tx pgx.Tx, req CardEMIRequest) (uuid.UUID, error)
}

// MinDueRule is a card's minimum-due rule as the person entered it: a
// percentage of the balance (basis points: 500 = 5 %) with a floor.
type MinDueRule struct {
	PercentBP  int64
	FloorMinor int64
}

// RevolvingCard is a managed card with money owed, for the debt-free
// planner (field for field like loans.RevolvingDebt; internal/app adapts it).
type RevolvingCard struct {
	AccountID uuid.UUID
	Label     string
	Currency  string
	OwedMinor int64       // > 0
	APRPPM    *int64      // nil until entered in card settings
	MinDue    *MinDueRule // nil until entered in card settings
}

// RevolvingCardsInTx lists uid's managed, active cards with money owed,
// with the APR and minimum-due rule from card settings.
func RevolvingCardsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]RevolvingCard, error) {
	rows, err := tx.Query(ctx, `select a.id, a.name, a.currency,
		-coalesce((select sum(e.amount_minor) from account_ledger_entries e where e.account_id = a.id), 0)::bigint,
		c.apr_ppm, c.min_due_percent_bp, c.min_due_floor_minor
		from credit_cards c join financial_accounts a on a.id = c.account_id
		where c.user_id = $1 and c.archived_at is null and a.status = 'active' order by a.display_order, a.created_at`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RevolvingCard{}
	for rows.Next() {
		var r RevolvingCard
		var apr, pct *int32
		var floor *int64
		if err := rows.Scan(&r.AccountID, &r.Label, &r.Currency, &r.OwedMinor, &apr, &pct, &floor); err != nil {
			return nil, err
		}
		if r.OwedMinor <= 0 {
			continue
		}
		if apr != nil {
			v := int64(*apr)
			r.APRPPM = &v
		}
		if pct != nil && floor != nil {
			r.MinDue = &MinDueRule{PercentBP: int64(*pct), FloorMinor: *floor}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- caps

// Fair use: managed cards that are not archived (spec §2.4).
const activeCardsQ = `select count(*) from credit_cards where user_id = $1 and archived_at is null`

func checkCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	return caps.Check(ctx, tx, uid, "cards", activeCardsQ, caps.Cards)
}

// ---------------------------------------------------------------- helpers

func userID(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

func m(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func ptr[T any](v T) *T { return &v }

func parseDate(field, s string) (time.Time, error) {
	t, err := finance.ParseDate(field, s, time.UTC)
	return cardcycle.Day(t), err
}

// parseNonNeg parses an amount that may be zero.
func parseNonNeg(field, s, cur string) (int64, error) {
	v, err := finance.ParseSignedAmount(field, strings.TrimSpace(s), cur)
	if err != nil {
		return 0, err
	}
	if v < 0 {
		return 0, apperr.FieldError(field, "Amount must not be negative.")
	}
	return v, nil
}

// parseLimit parses a credit limit, which must be more than zero (a zero
// limit has no utilization; leave it empty instead).
func parseLimit(field, s, cur string) (int64, error) {
	v, err := parseNonNeg(field, s, cur)
	if err != nil {
		return 0, err
	}
	if v == 0 {
		return 0, apperr.FieldError(field, "The credit limit must be more than zero. Leave it empty if you do not know it.")
	}
	return v, nil
}

// Percent inputs: the APR keeps 4 decimals (ppm), the minimum-due
// percentage 2 (basis points).
func parsePercent(field, s string, scale int, max int64) (int64, error) {
	v, ok := cardcycle.ParseDecimal(s, scale)
	if !ok || v > max {
		return 0, apperr.FieldError(field, "Enter a percent like 42 or 3.5 (below 100).")
	}
	return v, nil
}

var last4Re = regexp.MustCompile(`^[0-9]{4}$`)

// CodeMaskedOnly is the detail code for a card number longer than the last
// 4 digits: only those may be kept, as a label.
const CodeMaskedOnly = "masked_only"

// last4 accepts exactly the last 4 digits ("" clears).
func last4(field, s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if !last4Re.MatchString(s) {
		return nil, apperr.FieldCode(field, CodeMaskedOnly, "Keep only the last 4 digits of the card number.", map[string]string{"max": "4"})
	}
	return &s, nil
}

// cleanText cleans optional free text (nil when empty); card and account
// numbers, CVVs, PINs, OTPs and passwords are refused (contains_secret).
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
	if textsafe.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret,
			"Never store card or account numbers, CVVs, PINs, OTPs or passwords here.", nil)
	}
	return &out, nil
}

func (s *Service) audit(ctx context.Context, tx pgx.Tx, uid uuid.UUID, entity string, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: entity, EntityID: &id, Action: action, Changes: changes})
}
