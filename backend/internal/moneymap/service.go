// Package moneymap implements Money Map & Trusted Contact
// (docs/PENDING_FEATURE.md §8, docs/FEATURES.md §3.40, ADR-054): a
// structured "if something happens to me" map of a person's financial
// life — never passwords, PINs, OTPs, full account, card or policy
// numbers, Aadhaar or PAN — and 1–3 trusted contacts (Montra friends) who
// receive a read-only snapshot of the sections chosen for them only under
// release rules the person controls: an inactivity period, three check-ins
// across a 14-day grace period, a request by one (or two) contacts and a
// waiting period the person can deny. Any sign-in or check-in answer
// cancels a pending release, and nothing is released while the owner used
// a session in the last 24 hours.
//
// Security (spec §8.9): everything typed into a map (entries, the letter,
// request notes, snapshots) is AES-256-GCM encrypted at rest under the
// money_map key purpose (a keyring derived from the data keys with HKDF),
// with the row ID as associated data. Content is never logged, never
// stored in idempotency records, never put in audit changes or
// notifications, and never served by staff endpoints. Before release a
// contact sees the person's name only and cannot tell whether the map has
// entries: nothing a contact can read depends on the map's content.
package moneymap

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/crypto"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// KeyPurpose is the key derivation purpose of all Money Map ciphertext.
const KeyPurpose = "money_map"

// ConsentType is the dedicated, versioned consent recorded when the
// release rules are first saved (and again when its wording changes).
const (
	ConsentType    = mm.ConsentType
	ConsentVersion = mm.ConsentVersion
)

// Disclaimer is shown on every Money Map screen and in every snapshot and
// PDF (spec §8.2).
const Disclaimer = "This is not a will or a legal nomination. Update nominations with your bank and insurer too."

// Service implements Money Map.
type Service struct {
	DB *database.DB
	// ReadDB is an app-role (RLS) pool used to read a person's live records
	// when the worker takes a release snapshot; nil uses DB (the API).
	ReadDB *database.DB
	// Keys is the money_map purpose keyring (crypto.Keyring.Derive).
	Keys    *crypto.Keyring
	Sources Sources
	Now     func() time.Time // injectable clock (tests)
	// ScanBatch and ReviewBatch bound how many maps one transaction of the
	// scan and of the review reminders reads (0: DefaultScanBatch and
	// DefaultReviewBatch); a run goes on batch after batch until every map
	// is done. Tests inject small sizes.
	ScanBatch   int
	ReviewBatch int
}

// Sources reads live records owned by other features (wired in
// internal/app so this package does not depend on them).
type Sources struct {
	// OpenIOUs lists the caller's open IOUs with what remains (Lend &
	// Borrow); nil leaves the IOU sections empty.
	OpenIOUs func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]IOU, error)
	// OpenLoans lists the caller's open loans (Loans & EMI Planner) for
	// Loans and liabilities; nil leaves them out.
	OpenLoans func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Loan, error)
	// OpenHoldings lists the caller's active holdings (Investments & Net
	// Worth) for Investments; nil leaves them out.
	OpenHoldings func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Holding, error)
	// OpenPolicies lists the caller's policies that have not ended
	// (Insurance Tracker) for Insurance; nil leaves them out.
	OpenPolicies func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Policy, error)
}

// Policy is one Insurance Tracker policy that has not ended: its label,
// kind and insurer label only (never the policy number, its last 4
// characters, the nominees, the agent or notes).
type Policy struct {
	ID         uuid.UUID
	Label      string  // the policy's label
	Insurer    *string // the insurer, as a label
	PolicyKind string  // term_life, savings_life, health, … (insurance kinds)
	Status     string  // active, in_grace or lapsed (as recorded in Montra)
}

// Holding is one active Investments & Net Worth holding: labels and
// figures only (never an account or folio number, a reference or notes).
type Holding struct {
	ID          uuid.UUID
	Label       string  // the holding's label
	Institution *string // the institution or platform label
	HoldingType string  // fd, rd, ppf, … (investments holding types)
	// Value is the latest recorded value (AtCost false, with ValueAsOf and
	// Stale), or the net invested amount when none is recorded (AtCost).
	Value     apitypes.Money
	AtCost    bool
	ValueAsOf *time.Time
	Stale     bool       // the recorded value is older than 90 days
	MaturesOn *time.Time // deposits (FD, RD, PPF): the maturity date
}

// Loan is one open Loans & EMI Planner loan: a label and figures only
// (never a loan or account number).
type Loan struct {
	ID          uuid.UUID
	Label       string // the lender label
	LoanType    string // home, car, … (loans.Types)
	Outstanding apitypes.Money
	NextDueOn   *time.Time // the next EMI still to be paid
	Paused      bool       // a moratorium covers the current installment
}

// IOU is one open Lend & Borrow IOU.
type IOU struct {
	ID          uuid.UUID
	PersonName  string
	OwedToMe    bool
	Remaining   apitypes.Money
	PromiseDate *time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) readDB() *database.DB {
	if s.ReadDB != nil {
		return s.ReadDB
	}
	return s.DB
}

// ---------------------------------------------------------------- crypto

func aad(kind string, id uuid.UUID) []byte { return []byte("money_map:" + kind + ":" + id.String()) }

func (s *Service) seal(kind string, id uuid.UUID, v any) ([]byte, string, error) {
	if s.Keys == nil {
		return nil, "", errors.New("money map keys are not configured")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, "", err
	}
	return s.Keys.Encrypt(b, aad(kind, id))
}

func (s *Service) open(kind string, id uuid.UUID, ct []byte, keyID string, v any) error {
	if s.Keys == nil {
		return errors.New("money map keys are not configured")
	}
	b, err := s.Keys.Decrypt(ct, keyID, aad(kind, id))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// ---------------------------------------------------------------- errors

func errNoMap() error {
	return apperr.Rule("money_map_not_started", "Start your Money Map first.", nil)
}

func notFound() error { return apperr.NotFound("money map") }

// cleanText checks one free-text field: trimmed, length-limited, and
// refused with contains_secret when it holds anything Money Map never
// stores. The value itself never appears in the error.
func cleanText(field string, v *string, maxRunes int) (*string, error) {
	if v == nil {
		return nil, nil
	}
	out, err := textsafe.Clean(*v, 0, maxRunes)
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
	if mm.Secret(out) {
		return nil, secretError(field)
	}
	return &out, nil
}

func secretError(field string) error {
	return apperr.FieldCode(field, textsafe.CodeContainsSecret,
		"Never enter passwords, PINs, OTPs, CVVs, net-banking IDs, full account, card or policy numbers, Aadhaar or PAN. Keep the last 4 characters only.",
		nil)
}

// ---------------------------------------------------------------- helpers

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func dateStrP(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := dateStr(*t)
	return &s
}

func ptr[T any](v T) *T { return &v }

// record writes an audit event without content: entity, action and the
// names of what changed only.
func record(ctx context.Context, tx pgx.Tx, owner, actor uuid.UUID, entity string, id *uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &owner, ActorUserID: &actor, EntityType: entity, EntityID: id, Action: action, Changes: changes})
}

// logAccess writes an owner-visible access log row from the owner's side.
func logAccess(ctx context.Context, tx pgx.Tx, owner uuid.UUID, actor *uuid.UUID, contact, snapshot *uuid.UUID, action string, attempt *int16,
	at time.Time) error {
	_, err := tx.Exec(ctx, `insert into money_map_access_log (owner_user_id, actor_user_id, contact_id, snapshot_id, action, attempt, at)
		values ($1,$2,$3,$4,$5,$6,$7)`, owner, actor, contact, snapshot, action, attempt, at)
	return err
}

// idemID makes a write idempotent while storing only the new row's ID in
// the idempotency record (never Money Map content).
type idemID struct {
	ID uuid.UUID `json:"id"`
}

// idem runs fn once per (user, key) inside tx. The idempotency record
// keeps only a keyed fingerprint of the request (a plain hash of short
// content could be guessed) and the new row's ID.
func (s *Service) idem(ctx context.Context, tx pgx.Tx, uid uuid.UUID, key, op string, req any, fn func() (uuid.UUID, error)) (uuid.UUID, bool, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return uuid.Nil, false, err
	}
	fp := s.Keys.Fingerprint(b)
	out, replayed, err := idempotency.Run(ctx, tx, uid, key, op, fp, func() (idemID, error) {
		id, err := fn()
		return idemID{ID: id}, err
	})
	return out.ID, replayed, err
}

func ownerName(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select coalesce((select display_name from profiles where user_id = $1), 'Someone')`, uid).Scan(&name)
	return name, err
}
