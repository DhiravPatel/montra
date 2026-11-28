// Package claims implements Reimbursement Claims (docs/WAVE3_FEATURES.md
// §4, docs/FEATURES.md §3.43, ADR-060): mark work expenses reimbursable
// for a payer label, bundle them into a claim (one payer, one currency;
// expenses in other currencies carry the exchange rate entered when they
// were added), export a claim pack with only the ticked parts, track
// draft → submitted → approved (per-item approved amounts; rejected items
// go back to "not claimed" or are written off) → paid (one or more
// payments) → closed, or cancelled, and see what employers still owe.
//
// The employer's money is counted once (ADR-060): a claim payment is an
// incoming reimbursement whose settled part is never income or spending;
// what it pays back is shared between the approved items and leaves
// spending at each expense's own date, category and merchant in the
// net-of-reimbursements view (finance keeps the figures on the
// transactions; analytics reads them). Everything is private to its owner:
// anyone else gets 404. Montra never moves money: every payment is one the
// person recorded.
package claims

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/claimcalc"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/files"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/config"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/storage"
)

// Service implements Reimbursement Claims.
type Service struct {
	DB      *database.DB
	Finance *finance.Service
	Files   *files.Service
	Store   storage.Store
	Cfg     *config.Config
	Now     func() time.Time // injectable clock (tests)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// today is the person's calendar date.
func (s *Service) today(loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	return claimcalc.Day(s.now().In(loc))
}

// Limits of one request or record.
const (
	maxItemsPerClaim = 500
	maxBulkMarks     = 200
	maxReimbursables = 500
)

// Open-claim fair-use count (GET /limits max_open_claims).
const openClaimsQ = `select count(*) from reimbursement_claims where user_id = $1 and status in ('draft','submitted','approved')`

// Payer labels count (GET /limits max_reimbursement_payers).
const payersQ = `select count(*) from reimbursement_payers where user_id = $1`

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

// ---------------------------------------------------------------- text

var accountRe = regexp.MustCompile(`(?i)\b(?:a/?c|acct|account|policy|folio|ifsc|card)\b[^0-9]{0,20}\d[\d -]{7,}\d`)

// cleanText cleans optional free text: nil when empty; contains_secret for
// card, account or policy numbers, CVVs, PINs, OTPs or passwords.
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
			"Never store card, account or policy numbers, CVVs, PINs, OTPs or passwords here.", nil)
	}
	return &out, nil
}

// requiredText is cleanText for a field that cannot be empty.
func requiredText(field, s string, maxRunes int) (string, error) {
	v, err := cleanText(field, s, maxRunes)
	if err != nil {
		return "", err
	}
	if v == nil {
		return "", apperr.FieldCode(field, textsafe.CodeRequired, "This is required.", nil)
	}
	return *v, nil
}

// nameKey is a payer name compared case-insensitively with spaces collapsed.
func nameKey(name string) string { return strings.ToLower(strings.Join(strings.Fields(name), " ")) }

func parseDate(field, s string) (time.Time, error) {
	t, err := finance.ParseDate(field, s, time.UTC)
	return claimcalc.Day(t), err
}

func dateStr(t time.Time) string { return t.Format("2006-01-02") }

func datePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := dateStr(*t)
	return &s
}

// ---------------------------------------------------------------- history

func (s *Service) audit(ctx context.Context, tx pgx.Tx, uid uuid.UUID, entity string, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: entity, EntityID: &id, Action: action, Changes: changes})
}

// event appends a step to a claim's timeline.
func event(ctx context.Context, tx pgx.Tx, uid, claimID uuid.UUID, kind, from, to string, on *time.Time, ref *uuid.UUID) error {
	var fs, ts *string
	if from != "" {
		fs = &from
	}
	if to != "" {
		ts = &to
	}
	// clock_timestamp, not now(): several steps written in one transaction
	// (created and its items; approved then closed) keep their order.
	_, err := tx.Exec(ctx, `insert into reimbursement_claim_events (claim_id, user_id, kind, from_status, to_status, on_date, ref_id, at)
		values ($1,$2,$3,$4,$5,$6,$7,clock_timestamp())`, claimID, uid, kind, fs, ts, on, ref)
	return err
}

// ---------------------------------------------------------------- errors

// Error helpers keep one message per code.
func errNotDraft(status string) error {
	return apperr.Rule("claim_not_draft", "Only a draft claim's expenses can change. Cancel this claim and build a new one to change them.",
		map[string]string{"status": status})
}

func errTransition(from, to string) error {
	return apperr.Rule("claim_status_invalid", "This claim cannot move from "+from+" to "+to+".", map[string]string{"from": from, "to": to})
}
