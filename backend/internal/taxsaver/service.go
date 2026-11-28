// Package taxsaver implements the Tax Saver Tracker (India)
// (docs/WAVE3_FEATURES.md §6, docs/FEATURES.md §3.47, ADR-064): a
// per-financial-year (April–March) record of deductions compared with the
// limits Montra recorded for that year, entries by hand or from a
// transaction, amounts pulled from Loans and Investments (confirmed by the
// person the first time each source appears, live until the year is
// locked), proof documents, rent receipts, a proof pack, the December and
// January proofs reminder and the dashboard widget tax_saver.
//
// It is a tracker, not tax advice: it never computes tax, taxable income,
// a qualifying donation amount or an HRA exemption, and never recommends a
// regime. Everything is keyed on stable deduction categories; the section
// labels, limits, Act and review status come from the versioned limits
// table of each year (limits/*.json, see tables.go), and every response
// for a year carries the year, the Act, the disclaimer and the table's
// review status. PAN and Aadhaar are never stored: every text field
// refuses them (contains_secret) and references keep at most 4 letters or
// digits (masked_only). Everything is private to its owner: anyone else
// gets 404. Montra never moves money and nothing here is AI.
package taxsaver

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/moneymap"
	"montra/backend/internal/domain/taxcalc"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/files"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/config"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/storage"
)

// LoanFigure is one loan's paid figures for a financial year, as the Loans
// feature computes them (loans.Service.FinancialYearInTx), in the loan's
// currency's minor units.
type LoanFigure struct {
	LoanID        uuid.UUID
	LoanType      string
	Label         string
	Currency      string
	InterestPaid  int64
	PrincipalPaid int64
}

// LoanSource reads the person's loans for the financial year starting in
// April of fyStart, inside their RLS transaction. It is wired in
// internal/app (Tax Saver never imports Loans).
type LoanSource func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, fyStart int) ([]LoanFigure, error)

// Contribution is what the person put into one holding during a financial
// year: Kind is taxcalc.ContributionPPF, ContributionELSS or
// ContributionNPS; AmountMinor is in Currency's minor units.
type Contribution struct {
	SourceID    uuid.UUID
	Kind        string
	Label       string
	Currency    string
	AmountMinor int64
	// OnlyIfELSS marks a mutual fund offered as ELSS without an ELSS marker
	// in Investments: it counts only once the person confirms it is ELSS.
	OnlyIfELSS bool
}

// ContributionSource reads PPF, ELSS and NPS contributions for the
// financial year starting in April of fyStart, inside the person's RLS
// transaction. Investments & Net Worth supplies it through internal/app;
// while it is nil the overview says investments are not connected.
type ContributionSource interface {
	ContributionsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, fyStart int) ([]Contribution, error)
}

// ContributionFunc adapts a function to ContributionSource.
type ContributionFunc func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, fyStart int) ([]Contribution, error)

// ContributionsInTx implements ContributionSource.
func (f ContributionFunc) ContributionsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, fyStart int) ([]Contribution, error) {
	return f(ctx, tx, uid, fyStart)
}

// Service implements the Tax Saver Tracker.
type Service struct {
	DB    *database.DB
	Files *files.Service
	Store storage.Store
	Cfg   *config.Config
	// Loans and Contributions feed the pulled amounts (wired in
	// internal/app; nil = not connected).
	Loans         LoanSource
	Contributions ContributionSource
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
	t := s.now().In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Currency is the only currency of the Tax Saver (Indian deductions).
const Currency = "INR"

// Fair use: live entries per financial year (spec §6.3; GET /limits
// max_tax_saver_entries_per_year).
const MaxEntriesPerYear = caps.TaxSaverEntriesPerYear

// Limits of one record or request.
const (
	maxProofsPerEntry = 10
	maxEntriesListed  = MaxEntriesPerYear
)

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

func m(minor int64) apitypes.Money { return apitypes.M(minor, Currency) }

func mp(minor *int64) *apitypes.Money { return apitypes.MP(minor, Currency) }

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func ptr[T any](v T) *T { return &v }

func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// ---------------------------------------------------------------- text

// cleanText cleans optional free text: nil when empty; contains_secret for
// anything Montra never stores: PAN, Aadhaar, card, account or policy
// numbers, labelled CVVs, PINs, OTPs or passwords, and runs of 9 or more
// digits (the Money Map secret check).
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
	if moneymap.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret,
			"Never store a PAN, Aadhaar, card, account or policy number, CVV, PIN, OTP or password here.", nil)
	}
	return &out, nil
}

// requiredText is cleanText for a field that must not be empty.
func requiredText(field, s string, maxRunes int, msg string) (string, error) {
	v, err := cleanText(field, s, maxRunes)
	if err != nil {
		return "", err
	}
	if v == nil {
		return "", apperr.FieldError(field, msg)
	}
	return *v, nil
}

// CodeMaskedOnly is the detail code for a reference longer than 4
// characters where only the last 4 may be kept.
const CodeMaskedOnly = "masked_only"

var refRe = regexp.MustCompile(`^[A-Za-z0-9]{1,4}$`)

// lastFour accepts the last 4 letters or digits of a policy or receipt
// reference.
func lastFour(field, s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if !refRe.MatchString(s) {
		return nil, apperr.FieldCode(field, CodeMaskedOnly, "Keep only the last 4 letters or digits of the reference.", map[string]string{"max": "4"})
	}
	return &s, nil
}

// ---------------------------------------------------------------- errors

func errLocked() error {
	return apperr.Rule("tax_year_locked", "This financial year is locked. Unlock it to change its entries.", nil)
}

func errOutsideYear(start int) error {
	from, to := taxcalc.Bounds(start)
	return apperr.Rule("date_outside_year", "Choose a date in this financial year.", map[string]string{"from": dateStr(from), "to": dateStr(to)})
}

// ---------------------------------------------------------------- audit

func (s *Service) audit(ctx context.Context, tx pgx.Tx, uid uuid.UUID, entity string, id *uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: entity, EntityID: id, Action: action, Changes: changes})
}

// ensureSettings creates the person's settings row on their first write
// (reminders on, widget not pinned).
func ensureSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	_, err := tx.Exec(ctx, `insert into tax_saver_settings (user_id) values ($1) on conflict (user_id) do nothing`, uid)
	return err
}

// mapErr maps database errors for the API.
func mapErr(err error) error { return database.MapError(err) }
