// Package giftregister implements the Shagun & Gift Register
// (docs/PENDING_FEATURE.md §3, docs/FEATURES.md §3.37): a private record of
// gifts given and received at weddings, festivals and other events, by
// family, so a person can reciprocate properly.
//
// Each person has one register (created on first use). Its families and
// people are a private address book typed by the person: never matched to
// Montra users, never contacted, no contact upload. The owner can share the
// whole register with exactly one co-editor: a friend they invite, who sees
// nothing until they accept. Removing the co-editor, or the co-editor
// leaving, ends their access at once; their past entries stay, shown as
// added by a former editor. Anyone else gets 404 for every part of it
// (RLS). Gifts are voided, never deleted: a voided gift counts nowhere but
// stays in the history and can be restored.
//
// Reciprocity is history, never a debt: no response uses the words owe, due
// or debt, and every reciprocity view carries "This is a record, not money
// owed." Suggested amounts come from the person's own fixed rule
// (domain/giftcalc) and always carry their working. Amounts are integer
// minor units with one currency per gift; totals stay per currency.
package giftregister

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/giftcalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/outbox"
)

// Notice is shown with every reciprocity view (docs/PENDING_FEATURE.md §3.3).
const Notice = "This is a record, not money owed."

// NoticeCode localizes Notice.
const NoticeCode = "record_not_money_owed"

// Fair-use caps per register (GET /limits).
const (
	MaxGifts    = caps.GiftRecords
	MaxFamilies = caps.GiftFamilies
	maxSeasons  = 50
	maxList     = 200
)

// Event types, sides and sources.
const (
	TypeCondolence = "condolence"
	SideOurs       = "ours"
	SideTheirs     = "theirs"
	SourceManual   = "manual"
	SourceEnvelope = "envelope"
	SourceMarked   = "mark_given"
	SourceLendBorr = "lend_borrow_forgiveness"
	SourceOwned    = "things_i_own"
)

// EventTypes lists the event types.
var EventTypes = []string{"wedding", "engagement", "housewarming", "birthday", "festival", "naming_ceremony", TypeCondolence, "other"}

// defaultRelationAmounts is the spec's relation table, offered to a
// register whose default currency is INR (docs/PENDING_FEATURE.md §3.5).
// The person changes or removes them; nothing else is pre-filled.
var defaultRelationAmounts = map[string]int64{"close_family": 500100, "relative": 210100, "friend": 110100, "colleague": 50100}

// Events emitted to the outbox.
const (
	// EventChanged: something that counts against a season changed (worker
	// re-evaluates the register's season alerts).
	EventChanged = "gift_register.changed"
	// EventInvited: tell the invited friend (no names).
	EventInvited = "gift_register.co_editor_invited"
	// EventInvitationAnswered: tell the owner the invitation was accepted
	// or declined (no names).
	EventInvitationAnswered = "gift_register.invitation_answered"
)

// Service implements the Gift Register.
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

// register is one register as stored.
type register struct {
	ID            uuid.UUID
	Owner         uuid.UUID
	CoEditor      *uuid.UUID
	CoEditorSince *time.Time
	Currency      string
	Rule          giftcalc.Rule
	Version       int32
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

const registerCols = `r.id, r.owner_user_id, r.co_editor_user_id, r.co_editor_since, r.default_currency, r.rule_kind, r.rule_percent,
	r.shagun_rounding, r.version, r.created_at, r.updated_at`

func scanRegister(row pgx.Row) (*register, error) {
	var r register
	var pct int16
	if err := row.Scan(&r.ID, &r.Owner, &r.CoEditor, &r.CoEditorSince, &r.Currency, &r.Rule.Kind, &pct, &r.Rule.Rounding, &r.Version,
		&r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	r.Rule.Percent = int(pct)
	return &r, nil
}

// role is the caller's role in the register.
func (r *register) role(me uuid.UUID) string {
	if r.Owner == me {
		return "owner"
	}
	return "co_editor"
}

// loadRegister reads a register the caller may see (RLS); anything else
// answers 404.
func loadRegister(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock bool) (*register, error) {
	q := `select ` + registerCols + ` from gift_registers r where r.id = $1`
	if lock {
		q += ` for update of r`
	}
	r, err := scanRegister(tx.QueryRow(ctx, q, id))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("gift register")
	}
	return r, err
}

// ensureOwn returns the caller's own register, creating it on first use
// (default currency: their base currency; the spec's relation table and
// shagun rounding are offered when that is INR).
func ensureOwn(ctx context.Context, tx pgx.Tx, me uuid.UUID) (*register, error) {
	r, err := scanRegister(tx.QueryRow(ctx, `select `+registerCols+` from gift_registers r where r.owner_user_id = $1`, me))
	if err == nil || !database.IsNoRows(err) {
		return r, err
	}
	u, err := finance.LoadUser(ctx, tx, me)
	if err != nil {
		return nil, err
	}
	inr := u.BaseCurrency == "INR"
	id := uuid.New()
	// A plain insert in a savepoint: ON CONFLICT would check the new row
	// against the read policy, whose helper cannot see a row the same
	// statement is inserting. A concurrent first use loses the race to the
	// unique owner key and reads the winner's register.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := sp.Exec(ctx, `insert into gift_registers (id, owner_user_id, default_currency, shagun_rounding) values ($1,$2,$3,$4)`,
		id, me, u.BaseCurrency, inr); err != nil {
		_ = sp.Rollback(ctx)
		if !database.IsUniqueViolation(err, "gift_registers_owner_user_id_key") {
			return nil, err
		}
	} else {
		if err := sp.Commit(ctx); err != nil {
			return nil, err
		}
		if inr {
			for rel, amt := range defaultRelationAmounts {
				if _, err := tx.Exec(ctx, `insert into gift_relation_amounts (register_id, relation, currency, amount_minor) values ($1,$2,'INR',$3)`,
					id, rel, amt); err != nil {
					return nil, err
				}
			}
		}
	}
	return scanRegister(tx.QueryRow(ctx, `select `+registerCols+` from gift_registers r where r.owner_user_id = $1`, me))
}

// resolve picks the register a request addresses: the given one (404
// unless the caller is its owner or co-editor) or the caller's own.
func resolve(ctx context.Context, tx pgx.Tx, me uuid.UUID, id *uuid.UUID) (*register, error) {
	if id == nil || *id == uuid.Nil {
		return ensureOwn(ctx, tx, me)
	}
	return loadRegister(ctx, tx, *id, false)
}

// read runs fn in a read transaction as the caller.
func (s *Service) read(ctx context.Context, fn func(tx pgx.Tx, me uuid.UUID) error) error {
	me, err := identity.UserID(ctx)
	if err != nil {
		return err
	}
	return database.MapError(s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error { return fn(tx, me) }))
}

// write runs fn in a write transaction as the caller.
func (s *Service) write(ctx context.Context, fn func(tx pgx.Tx, me uuid.UUID) error) error {
	me, err := identity.UserID(ctx)
	if err != nil {
		return err
	}
	return database.MapError(s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error { return fn(tx, me) }))
}

// people resolves the display names of the register's owner and co-editor
// (minimal profile: friends and the caller only).
type people struct {
	me       uuid.UUID
	reg      *register
	names    map[uuid.UUID]*string
	resolved bool
}

func newPeople(me uuid.UUID, r *register) *people {
	return &people{me: me, reg: r, names: map[uuid.UUID]*string{}}
}

func (p *people) load(ctx context.Context, tx pgx.Tx) error {
	if p.resolved {
		return nil
	}
	p.resolved = true
	ids := []uuid.UUID{p.reg.Owner}
	if p.reg.CoEditor != nil {
		ids = append(ids, *p.reg.CoEditor)
	}
	for _, id := range ids {
		var name *string
		err := tx.QueryRow(ctx, `select display_name from montra.minimal_profile($1)`, id).Scan(&name)
		if err != nil && !database.IsNoRows(err) {
			return err
		}
		p.names[id] = name
	}
	return nil
}

// GiftAddedBy says who added an entry, as the caller sees it.
type GiftAddedBy struct {
	Kind        string     `json:"kind" enum:"you,owner,co_editor,former_editor" doc:"former_editor: someone who is no longer the co-editor (shown as \"added by a former editor\")"`
	UserID      *uuid.UUID `json:"user_id,omitempty" doc:"Owner or current co-editor only"`
	DisplayName *string    `json:"display_name,omitempty" doc:"Omitted when their profile is not visible to you"`
}

func (p *people) addedBy(by *uuid.UUID) GiftAddedBy {
	switch {
	case by != nil && *by == p.me:
		id := *by
		return GiftAddedBy{Kind: "you", UserID: &id}
	case by != nil && *by == p.reg.Owner:
		id := *by
		return GiftAddedBy{Kind: "owner", UserID: &id, DisplayName: p.names[id]}
	case by != nil && p.reg.CoEditor != nil && *by == *p.reg.CoEditor:
		id := *by
		return GiftAddedBy{Kind: "co_editor", UserID: &id, DisplayName: p.names[id]}
	}
	return GiftAddedBy{Kind: "former_editor"}
}

// record writes the audit event of a change: the register owner is the
// subject, the caller the actor.
func record(ctx context.Context, tx pgx.Tx, me uuid.UUID, r *register, entityType string, id uuid.UUID, action string, changes map[string]any) error {
	owner := r.Owner
	if changes == nil {
		changes = map[string]any{}
	}
	if me != r.Owner {
		changes["by_co_editor"] = true
	}
	return audit.Record(ctx, tx, audit.Event{UserID: &owner, ActorUserID: &me, EntityType: entityType, EntityID: &id, Action: action, Changes: changes})
}

// changed asks the worker to re-evaluate the register's season alerts.
func changed(ctx context.Context, tx pgx.Tx, r *register) error {
	owner := r.Owner
	return outbox.Emit(ctx, tx, outbox.Event{Type: EventChanged, AggregateType: "gift_register", AggregateID: r.ID, UserID: &owner,
		Payload: map[string]any{"register_id": r.ID}})
}

// today is the caller's local date (UTC midnight).
func today(ctx context.Context, tx pgx.Tx, uid uuid.UUID, now time.Time) (time.Time, finance.UserContext, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return time.Time{}, u, err
	}
	l := now.In(u.Loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC), u, nil
}

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

// parseDate parses YYYY-MM-DD as a date (UTC midnight).
func parseDate(field, v string) (time.Time, error) {
	d, err := finance.ParseDate(field, strings.TrimSpace(v), time.UTC)
	if err != nil {
		return time.Time{}, err
	}
	return d, nil
}

func money(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

// cleanText trims s and returns nil when empty (cut to max runes).
func cleanText(s string, max int) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max])
	}
	return &s
}

// checkCurrency validates an optional currency, defaulting to the
// register's.
func checkCurrency(field, cur string, r *register) (string, error) {
	cur = strings.TrimSpace(cur)
	if cur == "" {
		return r.Currency, nil
	}
	if !currency.Valid(cur) {
		return "", apperr.FieldError(field, "Unsupported currency.")
	}
	return cur, nil
}

func validRelation(rel string) bool {
	for _, r := range giftcalc.Relations {
		if r == rel {
			return true
		}
	}
	return false
}

func validEventType(t string) bool {
	for _, x := range EventTypes {
		if x == t {
			return true
		}
	}
	return false
}

func clearSet(c []string) map[string]bool {
	out := map[string]bool{}
	for _, f := range c {
		out[f] = true
	}
	return out
}
