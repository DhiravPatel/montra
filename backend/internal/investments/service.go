// Package investments implements Investments & Net Worth
// (docs/WAVE3_FEATURES.md §3, docs/FEATURES.md §3.45, ADR-062): holdings
// with manual values (no price or NAV feeds), cash flows that can link to
// transactions, fixed and recurring deposit maturity maths "as per these
// terms" (or the bank's own figure), PPF/EPF estimates at a stated rate,
// XIRR, allocation, maturity reminders, payouts and renewals, SIP
// schedules that suggest matching transactions, and the daily net-worth
// timeline that never counts anything twice. Everything is private to its
// owner: anyone else gets 404. Montra never moves money and never stores
// account or folio numbers (labels and at most the last 4 characters).
// It says what the numbers are; it never advises what to buy or sell.
package investments

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/invcalc"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// AccountTotal is one currency's tracked account balances: the sum of the
// ledger balances of asset accounts and the amount owed on liability
// accounts (cards and loans), exactly as /analytics/accounts reports them.
type AccountTotal struct {
	Currency         string
	AssetsMinor      int64
	LiabilitiesMinor int64
}

// RecordedPosition is Lend & Borrow in one currency (recorded by the
// people involved, not guaranteed).
type RecordedPosition struct {
	Currency      string
	OwedToMeMinor int64
	IOweMinor     int64
}

// AccountTotalsFunc reads the caller's account totals inside their RLS
// transaction (all accounts that are not closed).
type AccountTotalsFunc func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]AccountTotal, error)

// RecordedFunc reads the caller's Lend & Borrow positions inside their RLS
// transaction.
type RecordedFunc func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]RecordedPosition, error)

// ReceivablesFunc reads recorded receivables per currency (minor units,
// each ≥ 0) inside the caller's RLS transaction: the input hook for
// outstanding reimbursement claims (feature 4).
type ReceivablesFunc func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (map[string]int64, error)

// Service implements Investments & Net Worth.
type Service struct {
	DB *database.DB
	// ReadDB is an RLS-enforcing (montra_app) pool the worker uses to
	// compute each person's net worth as that person (the hooks below rely
	// on row-level security). The API leaves it nil and uses DB; a worker
	// without one skips snapshots (fail closed).
	ReadDB  *database.DB
	Finance *finance.Service
	Now     func() time.Time // injectable clock (tests)

	// Net-worth inputs, wired in internal/app (nil leaves a part at zero).
	// Accounts is the /analytics/accounts balance logic; Recorded is Lend &
	// Borrow; ClaimsReceivable is outstanding reimbursement claims.
	Accounts         AccountTotalsFunc
	Recorded         RecordedFunc
	ClaimsReceivable ReceivablesFunc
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
	n := s.now().In(loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// loadUserLoc reads the caller's time zone.
func loadUserLoc(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*time.Location, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	return u.Loc, err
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
	return invcalc.Day(t), err
}

func money(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

func moneyP(minor *int64, cur string) *apitypes.Money { return apitypes.MP(minor, cur) }

// exponent is the currency's minor-unit digits.
func exponent(cur string) int {
	e := currency.Exponent(cur)
	if e < 0 {
		return 2
	}
	return e
}

// Fair-use caps (GET /limits max_holdings): holdings that are not archived;
// flows and values per holding.
const (
	holdingsQ = `select count(*) from investment_holdings where user_id = $1 and archived_at is null`
)

func checkHoldingCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	return caps.Check(ctx, tx, uid, "holdings", holdingsQ, caps.Holdings)
}

// checkChildCap refuses another flow or value once a holding has limit of
// them (voided ones count: they keep their history).
func checkChildCap(ctx context.Context, tx pgx.Tx, holdingID uuid.UUID, table, resource string, limit int) error {
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from `+table+` where holding_id = $1`, holdingID).Scan(&n); err != nil {
		return err
	}
	if n >= limit {
		return apperr.Rule("record_limit_reached",
			fmt.Sprintf("You can keep up to %d of these. End, archive or delete ones you no longer need.", limit),
			map[string]string{"resource": resource, "limit": strconv.Itoa(limit)})
	}
	return nil
}

// ---------------------------------------------------------------- text

// CodeMaskedOnly is the detail code for an account or folio number where
// only a label (and at most the last 4 characters) may be kept.
const CodeMaskedOnly = "masked_only"

var (
	// numberRe finds a run of 8 or more digits (spaces and hyphens allowed
	// between them): an account, folio, policy or certificate number.
	numberRe = regexp.MustCompile(`\d(?:[ -]?\d){7,}`)
	refRe    = regexp.MustCompile(`^[A-Za-z0-9]{1,4}$`)
)

// cleanText cleans optional free text: nil when empty; contains_secret
// for card numbers, CVVs, PINs, OTPs and passwords.
func cleanText(field, s string, maxRunes int) (*string, error) {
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
		return nil, nil
	}
	if textsafe.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret,
			"Never store card or account numbers, CVVs, PINs, OTPs or passwords here.", nil)
	}
	return &out, nil
}

// labelText is cleanText for labels: an account or folio number (8 or more
// digits) is refused with masked_only.
func labelText(field, s string, maxRunes int) (*string, error) {
	out, err := cleanText(field, s, maxRunes)
	if err != nil || out == nil {
		return out, err
	}
	if numberRe.MatchString(*out) {
		return nil, apperr.FieldCode(field, CodeMaskedOnly,
			"Keep only a label here. Montra never stores account or folio numbers; add the last 4 characters as the reference instead.",
			map[string]string{"max": "4"})
	}
	return out, nil
}

// refLast4 accepts at most the last 4 letters or digits of an account or
// folio number.
func refLast4(field, s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if !refRe.MatchString(s) {
		return nil, apperr.FieldCode(field, CodeMaskedOnly, "Keep only the last 4 letters or digits of the account or folio number.",
			map[string]string{"max": "4"})
	}
	return &s, nil
}

func amount(field, s, cur string) (int64, error) { return finance.ParseAmount(field, s, cur) }

func rateField(field, s string) (int64, error) {
	ppm, ok := invcalc.ParseRatePercent(s)
	if !ok {
		return 0, apperr.FieldError(field, "Enter the annual rate in percent, like 7.1 (up to 4 decimals, below 100).")
	}
	return ppm, nil
}

func decimalField(field, s string, places int, what string) (*big.Rat, error) {
	r, err := invcalc.ParsePositive(s, places)
	if err != nil {
		return nil, apperr.FieldError(field, "Enter "+what+" greater than 0 with at most "+itoa(places)+" decimals.")
	}
	return r, nil
}

func itoa(n int) string { return big.NewInt(int64(n)).String() }

// ---------------------------------------------------------------- audit & idempotency

func record(ctx context.Context, tx pgx.Tx, uid uuid.UUID, entity string, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: entity, EntityID: &id, Action: action, Changes: changes})
}

// idem runs an idempotent create inside the caller's transaction.
func idem[T any](ctx context.Context, s *Service, key, op string, req any, fn func(tx pgx.Tx, uid uuid.UUID) (T, error)) (*T, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out T
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, op, req, func() (T, error) { return fn(tx, uid) })
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// ---------------------------------------------------------------- exact values

// InvestmentExact is an exact figure in minor units with its rounding.
type InvestmentExact struct {
	Rounded            apitypes.Money `json:"rounded" doc:"Rounded once, half away from zero, to the currency's minor unit"`
	Decimal            string         `json:"decimal" doc:"The exact value in major units to 6 decimal places, before rounding"`
	RoundingDifference string         `json:"rounding_difference" doc:"rounded − exact, in major units to 6 decimal places"`
	Exact              bool           `json:"exact" doc:"True when no rounding was needed"`
}

func exactOf(r *big.Rat, cur string) InvestmentExact {
	scale := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exponent(cur))), nil))
	major := new(big.Rat).Quo(r, scale)
	rounded := invcalc.Round(r)
	diff := new(big.Rat).Sub(new(big.Rat).Quo(big.NewRat(rounded, 1), scale), major)
	return InvestmentExact{Rounded: money(rounded, cur), Decimal: major.FloatString(6), RoundingDifference: diff.FloatString(6), Exact: r.IsInt()}
}
