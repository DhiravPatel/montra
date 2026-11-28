// Package quickadd implements Quick Add (docs/WAVE4_FEATURES.md §3,
// docs/FEATURES.md §3.51, ADR-071): templates of the transactions a person
// records again and again, up to 8 pinned favourites in the person's order,
// one-tap use, and "Save as a favourite?" suggestions from a deterministic
// rule.
//
// A one-tap use is an ordinary transaction: it is recorded by the same
// function as POST /transactions (and POST /transactions/transfers for a
// transfer), reached through the hooks wired in internal/app, so category
// rules, Automation Rules, budgets, duplicate hints, the ledger and the
// audit trail behave exactly as for a hand-made one. Undo is the existing
// void. A template holds only what a transaction could hold, as references
// that are checked whenever it is read or used: one that points at an
// archived account, a deleted category or a removed payment method is
// "needs fixing" and cannot one-tap until it is edited. Everything is
// private to its owner: anyone else gets 404.
package quickadd

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// MaxPins is how many templates a person can pin as favourites.
const MaxPins = caps.QuickAddPins

// Suggestion rule (W4 §3): the same merchant, category and amount recorded
// at least SuggestionMinTimes times on or after today − SuggestionWindowDays.
const (
	SuggestionMinTimes   = 3
	SuggestionWindowDays = 60
	maxSuggestions       = 3
)

// CreateTransactionFunc records an expense or income exactly as
// POST /transactions does (finance.Service.CreateManualInTx), inside the
// caller's transaction.
type CreateTransactionFunc func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in finance.TransactionInput) (finance.CreateResult, error)

// CreateTransferFunc records a transfer exactly as
// POST /transactions/transfers does, inside the caller's transaction.
type CreateTransferFunc func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in finance.TransferInput) (finance.TransferDTO, error)

// ResolveMerchantFunc resolves a merchant name to one of the caller's
// merchants (matching names and aliases, creating it when missing), as a
// transaction's merchant_name does.
type ResolveMerchantFunc func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, name string) (*uuid.UUID, error)

// Service implements Quick Add.
type Service struct {
	DB  *database.DB
	Now func() time.Time // injectable clock (tests)

	// Wired in internal/app/quickadd_wiring.go. While a hook is unset the
	// operation that needs it answers 503 FEATURE_NOT_CONFIGURED, so the
	// wiring order never matters.
	CreateTransaction CreateTransactionFunc
	CreateTransfer    CreateTransferFunc
	ResolveMerchant   ResolveMerchantFunc
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

func notConfigured() error {
	return apperr.Unavailable(apperr.CodeNotConfigured, "Quick Add cannot record transactions right now.")
}

// read runs fn in the caller's read-only RLS transaction.
func read[T any](ctx context.Context, s *Service, fn func(tx pgx.Tx, uid uuid.UUID) (T, error)) (*T, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out T
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = fn(tx, uid)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// write runs fn in the caller's RLS transaction.
func write[T any](ctx context.Context, s *Service, fn func(tx pgx.Tx, uid uuid.UUID) (T, error)) (*T, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out T
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = fn(tx, uid)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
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

func record(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "quick_add_template", EntityID: &id, Action: action, Changes: changes})
}

// lockPins takes the person's pinned-list row for the rest of the
// transaction and returns its version. Every change to the set of
// templates or to their pins holds it, so the 100-template cap, the 8-pin
// limit and the positions are decided one edit at a time.
func lockPins(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (int32, error) {
	if _, err := tx.Exec(ctx, `insert into quick_add_settings (user_id) values ($1) on conflict (user_id) do nothing`, uid); err != nil {
		return 0, err
	}
	var v int32
	err := tx.QueryRow(ctx, `select pins_version from quick_add_settings where user_id = $1 for update`, uid).Scan(&v)
	return v, err
}

// bumpPins moves the pinned list to its next version.
func bumpPins(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	_, err := tx.Exec(ctx, `update quick_add_settings set pins_version = pins_version + 1 where user_id = $1`, uid)
	return err
}

// pinsVersion reads the pinned list's version (1 before the first change).
func pinsVersion(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (int32, error) {
	var v int32
	err := tx.QueryRow(ctx, `select coalesce((select pins_version from quick_add_settings where user_id = $1), 1)`, uid).Scan(&v)
	return v, err
}

const templatesQ = `select count(*) from quick_add_templates where user_id = $1`

func checkCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	return caps.Check(ctx, tx, uid, "quick_add_templates", templatesQ, caps.QuickAddTemplates)
}

// cleanText cleans optional free text: nil when empty; contains_secret for
// card numbers, CVVs, PINs, OTPs and passwords (a transaction refuses them
// too, so a template never stores what a transaction could not).
func cleanText(field, s string, maxRunes int) (*string, error) {
	out, err := textsafe.Clean(s, 0, maxRunes)
	if err != nil {
		code, params := textsafe.Problem(err, 0, maxRunes)
		if code == textsafe.CodeTooLong {
			return nil, apperr.FieldCode(field, code, "This is too long.", params)
		}
		return nil, apperr.FieldCode(field, code, "This text contains characters that are not allowed.", nil)
	}
	if out == "" {
		return nil, nil
	}
	if textsafe.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret,
			"Never store card or account numbers, CVVs, PINs, OTPs or passwords here.", nil)
	}
	return &out, nil
}

// nameText cleans a template name: one line, 1 to 40 characters.
func nameText(s string) (string, error) {
	out, err := cleanText("body.name", strings.Join(strings.Fields(s), " "), 40)
	if err != nil {
		return "", err
	}
	if out == nil {
		return "", apperr.FieldCode("body.name", textsafe.CodeRequired, "Give the template a name.", nil)
	}
	return *out, nil
}
