// Package insurance implements the Insurance Tracker
// (docs/WAVE4_FEATURES.md §2, docs/FEATURES.md §3.50, ADR-070): policies
// with their terms, a premium schedule whose due dates, grace period and
// lapse come from pure maths (domain/inscalc), premiums paid by linking
// one of the person's transactions (or recording the expense from the due
// row), renewals that keep every earlier term, cover on record against
// the person's own targets, a claims log, documents and reminders.
//
// Everything is private to its owner: anyone else gets 404. Montra never
// stores a full policy number (labels and at most the last 4 characters),
// never contacts an insurer and never recommends a product or an amount
// of cover. Other features read it only through the hooks in hooks.go,
// wired in internal/app/insurance_wiring.go.
package insurance

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/inscalc"
	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// Service implements the Insurance Tracker.
type Service struct {
	DB      *database.DB
	Finance *finance.Service
	Now     func() time.Time // injectable clock (tests)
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

// userToday reads the caller's time zone and returns their date.
func (s *Service) userToday(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (time.Time, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return time.Time{}, err
	}
	return s.today(u.Loc), nil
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
	return inscalc.Day(t), err
}

func money(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

func moneyP(minor *int64, cur string) *apitypes.Money { return apitypes.MP(minor, cur) }

func amount(field, s, cur string) (int64, error) { return finance.ParseAmount(field, s, cur) }

// Policy kinds.
const (
	KindTermLife    = "term_life"
	KindSavingsLife = "savings_life"
	KindHealth      = "health"
	KindAccident    = "personal_accident"
	KindCritical    = "critical_illness"
	KindMotor       = "motor"
	KindHome        = "home"
	KindTravel      = "travel"
	KindOther       = "other"
)

var kinds = map[string]bool{KindTermLife: true, KindSavingsLife: true, KindHealth: true, KindAccident: true, KindCritical: true,
	KindMotor: true, KindHome: true, KindTravel: true, KindOther: true}

// Life reports whether a kind counts as life cover (R4: term and
// savings-linked life).
func Life(kind string) bool { return kind == KindTermLife || kind == KindSavingsLife }

// Renewable reports whether a kind is renewed yearly (R3).
func Renewable(kind string) bool {
	return kind == KindHealth || kind == KindMotor || kind == KindHome || kind == KindTravel
}

// Statuses the person records; in_grace and lapsed are computed (inscalc).
const (
	StatusActive      = "active"
	StatusMatured     = "matured"
	StatusSurrendered = "surrendered"
	StatusClaimedOut  = "claimed_out"
	StatusClosed      = "closed"
)

var endStatuses = map[string]bool{StatusMatured: true, StatusSurrendered: true, StatusClaimedOut: true, StatusClosed: true}

// Fair-use caps (GET /limits max_policies): every policy counts until it
// is deleted; documents, claims and payments per policy.
const (
	policiesQ          = `select count(*) from insurance_policies where user_id = $1`
	maxPeople          = 10
	maxPolicyDocuments = 20
	maxClaimDocuments  = 10
	maxClaims          = 200
	maxPayments        = 2000
	defaultGraceDays   = 30
)

func checkPolicyCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	return caps.Check(ctx, tx, uid, "policies", policiesQ, caps.Policies)
}

func limitReached(resource string, limit int, msg string) error {
	return apperr.Rule("record_limit_reached", msg, map[string]string{"resource": resource, "limit": itoa(limit)})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// ---------------------------------------------------------------- text

// CodeMaskedOnly is the detail code for a policy number where only a
// label (and at most the last 4 characters) may be kept.
const CodeMaskedOnly = "masked_only"

var (
	// numberRe finds a run of 8 or more digits (spaces and hyphens allowed
	// between them): a policy, account or certificate number.
	numberRe = regexp.MustCompile(`\d(?:[ -]?\d){7,}`)
	refRe    = regexp.MustCompile(`^[A-Za-z0-9]{1,4}$`)
	// tollFreeRe is an insurer helpline: 1800 or 1860 and 6 or 7 more digits.
	tollFreeRe = regexp.MustCompile(`^18[06]0[ -]?\d{2,4}[ -]?\d{3,4}$`)
)

func digitCount(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

const (
	msgSecret = "Never store policy, card or account numbers, CVVs, PINs, OTPs or passwords here."
	msgMasked = "Keep only a label here. Montra never stores a full policy number; add its last 4 characters as the reference instead."
	msgLast4  = "Keep only the last 4 letters or digits of the policy number. Montra never stores the full number."
)

// cleanText cleans optional free text: nil when empty; contains_secret
// for a policy, card or account number, a CVV, PIN, OTP or password.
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
	if textsafe.Secret(out) || mm.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret, msgSecret, nil)
	}
	return &out, nil
}

// labelText is cleanText for labels: a policy number (8 or more digits)
// is refused with masked_only.
func labelText(field, s string, maxRunes int) (*string, error) {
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
	if numberRe.MatchString(out) {
		return nil, apperr.FieldCode(field, CodeMaskedOnly, msgMasked, map[string]string{"max": "4"})
	}
	if textsafe.Secret(out) || mm.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret, msgSecret, nil)
	}
	return &out, nil
}

// labelList cleans a list of labels (who is covered, nominees): blanks
// are dropped, duplicates kept once, at most maxPeople.
func labelList(field string, in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for i, raw := range in {
		l, err := labelText(field+"["+itoa(i)+"]", raw, 80)
		if err != nil {
			return nil, err
		}
		if l == nil || seen[strings.ToLower(*l)] {
			continue
		}
		seen[strings.ToLower(*l)] = true
		out = append(out, *l)
	}
	if len(out) > maxPeople {
		return nil, apperr.FieldCode(field, "too_many", "Add at most 10 names.", map[string]string{"max": itoa(maxPeople)})
	}
	return out, nil
}

// refLast4 accepts at most the last 4 letters or digits of the policy
// number; anything longer is refused (never truncated silently).
func refLast4(field, s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if !refRe.MatchString(s) {
		return nil, apperr.FieldCode(field, CodeMaskedOnly, msgLast4, map[string]string{"max": "4"})
	}
	return &s, nil
}

// phoneField accepts an agent or helpline phone: + and the country code,
// 10 digits, a short helpline number, or a toll-free 1800/1860 number.
func phoneField(field, s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	tollFree := tollFreeRe.MatchString(s) && digitCount(s) >= 10 && digitCount(s) <= 11
	if len(s) > 20 || (!tollFree && !mm.Phone(s)) {
		return nil, apperr.FieldCode(field, "invalid_phone",
			"Enter a phone number with + and the country code, 10 digits, a short helpline number or a toll-free 1800 number.", nil)
	}
	return &s, nil
}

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

// idemDetail runs an idempotent create that returns a policy ID and
// answers with the policy's detail (read after the create, so a replay
// shows the current state).
func idemDetail(ctx context.Context, s *Service, key, op string, req any, fn func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error)) (*InsurancePolicyDetail,
	bool, error) {
	id, replayed, err := idem(ctx, s, key, op, req, fn)
	if err != nil {
		return nil, false, err
	}
	d, err := s.Get(ctx, *id)
	return d, replayed, err
}

func bump(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `update insurance_policies set version = version + 1 where id = $1`, id)
	return err
}
