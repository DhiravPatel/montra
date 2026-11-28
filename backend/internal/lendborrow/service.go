// Package lendborrow implements Lend & Borrow (docs/PENDING_FEATURE.md §2,
// ADR-052): one-to-one IOUs for money and things. A private record is
// visible only to its owner; a shared record is visible to the owner and
// one counterpart (a friend when it is created) and changes to its amount,
// dates, interest or terms need the other person's acceptance. Remaining
// amounts are derived on every read (domain/iou). Money moved from or into
// an account is a lending_transfer: balances change, income and spending
// never do. Montra never moves money; every amount is user-reported.
package lendborrow

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/finance"
	"montra/backend/internal/groups"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/outbox"
)

// Service implements Lend & Borrow.
type Service struct {
	DB      *database.DB
	Finance *finance.Service
	Groups  *groups.Service
	Now     func() time.Time
	// GiftRecorder records a forgiven amount as a gift given on the
	// forgiving person's Gift Register, inside the forgiveness transaction
	// (wired by the app; nil records nothing).
	GiftRecorder func(ctx context.Context, tx pgx.Tx, me uuid.UUID, g ForgivenGift) error
	// OwnedItems connects Things I Own (wired by the app; nil hooks store
	// owned_item_id as given and change nothing else).
	OwnedItems OwnedItemHooks
}

// Owned-item loan outcomes passed to OwnedItemHooks.Ended.
const (
	OwnedLoanReturned  = "returned"
	OwnedLoanLost      = "lost" // lost or damaged
	OwnedLoanGivenAway = "given_away"
)

// OwnedItemHooks move a Things I Own item with its loan, inside the loan's
// transaction as the lender: Lend puts it in lent (and refuses an item
// that is not the lender's or not available); Ended follows the loan
// closing (returned, lost or damaged, given away).
type OwnedItemHooks struct {
	Lend  func(ctx context.Context, tx pgx.Tx, me, ownedItemID, loanID uuid.UUID) error
	Ended func(ctx context.Context, tx pgx.Tx, me, ownedItemID, loanID uuid.UUID, outcome, note string) error
}

func (s *Service) ownedEnded(ctx context.Context, tx pgx.Tx, me uuid.UUID, x *itemRow, outcome, note string) error {
	if x.OwnedItemID == nil || s.OwnedItems.Ended == nil {
		return nil
	}
	return s.OwnedItems.Ended(ctx, tx, me, *x.OwnedItemID, x.ID, outcome, note)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Roles and directions.
const (
	RoleLender   = "lender"
	RoleBorrower = "borrower"
	DirLent      = "lent"
	DirBorrowed  = "borrowed"
	VisPrivate   = "private"
	VisShared    = "shared"
	deletedName  = "Deleted member"
	unknownName  = "Montra user"
	reminderGap  = 7 * 24 * time.Hour
	maxListItems = 500
)

// LendBorrowPersonRef is the other person of a record, as the caller sees
// them. The server sends no display text of its own: party_kind says what
// the client shows ("named": name; "deleted": a deleted member;
// "montra_user": a member whose name you may not see).
type LendBorrowPersonRef struct {
	UserID    *uuid.UUID `json:"user_id,omitempty" doc:"Set when they are on Montra and the record is shared with them"`
	PartyKind string     `json:"party_kind" enum:"named,deleted,montra_user"`
	Name      *string    `json:"name,omitempty" doc:"Only when party_kind is named: their display name, or the name typed for someone not on Montra"`
	OnApp     bool       `json:"on_montra" doc:"The record is shared with them on Montra"`
	Deleted   bool       `json:"deleted" doc:"Their Montra account was deleted; the record became private"`
}

// Party kinds.
const (
	PartyNamed      = "named"
	PartyDeleted    = "deleted"
	PartyMontraUser = "montra_user"
)

// partyRef builds the person reference from the name the caller may see
// (nil when hidden or deleted).
func partyRef(name *string, deleted bool) LendBorrowPersonRef {
	switch {
	case deleted:
		return LendBorrowPersonRef{PartyKind: PartyDeleted, Deleted: true}
	case name != nil:
		n := *name
		return LendBorrowPersonRef{PartyKind: PartyNamed, Name: &n}
	}
	return LendBorrowPersonRef{PartyKind: PartyMontraUser}
}

// fallbackName is the stored text used where a name must be written into
// the caller's own records (a linked transaction's description, a gift
// card): never shown by the clients in place of party_kind.
func fallbackName(name *string, deleted bool) string {
	switch {
	case deleted:
		return deletedName
	case name != nil:
		return *name
	}
	return unknownName
}

// row is one IOU as stored, plus the caller's view of it.
type row struct {
	ID                 uuid.UUID
	Owner              uuid.UUID
	Counterpart        *uuid.UUID
	CounterpartName    string
	CounterpartDeleted bool
	Direction          string
	Visibility         string
	Status             string
	Currency           string
	Principal          int64
	GivenOn            time.Time
	PromiseDate        *time.Time
	RateBP             *int32
	SharedTerms        *string
	Timezone           string
	Origin             string
	GroupID            *uuid.UUID
	GroupSettlementID  *uuid.UUID
	ItemLoanID         *uuid.UUID
	LenderTx           *uuid.UUID
	BorrowerTx         *uuid.UUID
	ConfirmedAt        *time.Time
	DeclinedAt         *time.Time
	DeclineReason      *string
	ClosedOn           *time.Time
	RemindersMutedAt   *time.Time
	Version            int32
	CreatedAt          time.Time
	UpdatedAt          time.Time
	// derived for the caller
	ShownName  *string // the other person's name as the caller may see it (nil: hidden or deleted)
	PersonName string  // ShownName, or the stored fallback text (see fallbackName)
	Blocked    bool
}

const iouCols = `i.id, i.owner_user_id, i.counterpart_user_id, i.counterpart_name, i.counterpart_deleted, i.direction, i.visibility, i.status,
	i.currency, i.principal_minor, i.given_on, i.promise_date, i.interest_rate_bp, i.shared_terms, i.timezone, i.origin, i.group_id,
	i.group_settlement_id, i.item_loan_id, i.lender_transaction_id, i.borrower_transaction_id, i.confirmed_at, i.declined_at,
	i.decline_reason, i.closed_on, i.reminders_muted_at, i.version, i.created_at, i.updated_at,
	case when i.owner_user_id = montra.current_user_id()
	     then case when i.counterpart_deleted then null
	               else coalesce(montra.lend_borrow_party_name(i.counterpart_user_id), i.counterpart_name) end
	     else montra.lend_borrow_party_name(i.owner_user_id) end,
	(i.visibility = 'shared' and i.counterpart_user_id is not null and montra.is_blocked_between(i.owner_user_id, i.counterpart_user_id))`

func scanRow(r pgx.Row) (*row, error) {
	var x row
	if err := r.Scan(&x.ID, &x.Owner, &x.Counterpart, &x.CounterpartName, &x.CounterpartDeleted, &x.Direction, &x.Visibility, &x.Status,
		&x.Currency, &x.Principal, &x.GivenOn, &x.PromiseDate, &x.RateBP, &x.SharedTerms, &x.Timezone, &x.Origin, &x.GroupID,
		&x.GroupSettlementID, &x.ItemLoanID, &x.LenderTx, &x.BorrowerTx, &x.ConfirmedAt, &x.DeclinedAt, &x.DeclineReason, &x.ClosedOn,
		&x.RemindersMutedAt, &x.Version, &x.CreatedAt, &x.UpdatedAt, &x.ShownName, &x.Blocked); err != nil {
		return nil, err
	}
	x.PersonName = fallbackName(x.ShownName, x.CounterpartDeleted)
	return &x, nil
}

// loadIOU reads one IOU the caller may see (RLS), optionally locking it.
// Anything else answers 404.
func loadIOU(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock bool) (*row, error) {
	q := `select ` + iouCols + ` from ious i where i.id = $1`
	if lock {
		q += ` for update of i`
	}
	x, err := scanRow(tx.QueryRow(ctx, q, id))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("iou")
	}
	return x, err
}

// shared reports whether both people take part (a shared record whose
// counterpart is still on Montra).
func (x *row) shared() bool { return x.Visibility == VisShared && x.Counterpart != nil }

// lender returns the lender's user ID when the lender is on Montra.
func (x *row) lender() *uuid.UUID {
	if x.Direction == DirLent {
		return &x.Owner
	}
	if x.shared() {
		return x.Counterpart
	}
	return nil
}

// borrower returns the borrower's user ID when the borrower is on Montra.
func (x *row) borrower() *uuid.UUID {
	if x.Direction == DirBorrowed {
		return &x.Owner
	}
	if x.shared() {
		return x.Counterpart
	}
	return nil
}

// roleOf is the caller's role (lender or borrower).
func (x *row) roleOf(me uuid.UUID) string {
	if (x.Direction == DirLent) == (x.Owner == me) {
		return RoleLender
	}
	return RoleBorrower
}

// other is the other party on Montra, if any.
func (x *row) other(me uuid.UUID) *uuid.UUID {
	if !x.shared() {
		return nil
	}
	if x.Owner == me {
		return x.Counterpart
	}
	return &x.Owner
}

// actsAsLender: the lender, or the owner of a private record (who records
// both sides because the other person is not on Montra).
func (x *row) actsAsLender(me uuid.UUID) bool {
	return (!x.shared() && x.Owner == me) || x.roleOf(me) == RoleLender
}

// myTx is the caller's own linked principal transaction.
func (x *row) myTx(me uuid.UUID) *uuid.UUID {
	if x.roleOf(me) == RoleLender {
		return x.LenderTx
	}
	return x.BorrowerTx
}

// readOnly: a shared record between people who blocked each other is
// read-only history (no changes, no reminders).
func (x *row) readOnly() bool { return x.shared() && x.Blocked }

func (x *row) person(me uuid.UUID) LendBorrowPersonRef {
	p := partyRef(x.ShownName, x.CounterpartDeleted)
	if o := x.other(me); o != nil {
		id := *o
		p.UserID, p.OnApp = &id, true
	}
	return p
}

// today is the record's local date (both people see the same figures).
func (s *Service) today(tz string) time.Time {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	n := s.now().In(loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func dateStrP(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := dateStr(*t)
	return &s
}

func money(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

// errReadOnly is the neutral answer for changes to a record between people
// who blocked each other (who blocked whom is never disclosed).
func errReadOnly() error {
	return apperr.Rule("iou_read_only", "This record is read-only now; its history stays visible.", nil)
}

func errFinal(status string) error {
	return apperr.ConflictCode("iou_not_open", "This loan is no longer open.", map[string]string{"status": status})
}

// event appends a timeline entry (visible to whoever sees the record).
func event(ctx context.Context, tx pgx.Tx, actor uuid.UUID, iouID, itemID *uuid.UUID, kind string, related *uuid.UUID, amount *int64,
	params map[string]any) error {
	if params == nil {
		params = map[string]any{}
	}
	_, err := tx.Exec(ctx, `insert into lend_borrow_events (iou_id, item_loan_id, actor_user_id, kind, related_id, amount_minor, params)
		values ($1,$2,$3,$4,$5,$6,$7)`, iouID, itemID, actor, kind, related, amount, params)
	return err
}

// record writes the audit event for a change.
func record(ctx context.Context, tx pgx.Tx, actor uuid.UUID, entityType string, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &actor, ActorUserID: &actor, EntityType: entityType, EntityID: &id, Action: action,
		Changes: changes})
}

// Notification kinds (safe texts in jobs.go).
const (
	NoticeRecorded         = "loan_recorded"
	NoticeUpdated          = "loan_updated"
	NoticeForgiven         = "loan_forgiven"
	NoticeReminder         = "loan_reminder"
	NoticeRepaymentWaiting = "repayment_waiting"
	NoticeSettled          = "loan_settled"
)

// EventNotify asks the worker to notify the other person.
const EventNotify = "lend_borrow.notify"

// notify queues a notification for the other party of a shared record
// (never for the actor, never across a block).
func notify(ctx context.Context, tx pgx.Tx, actor uuid.UUID, recipient *uuid.UUID, kind, entityType string, entityID uuid.UUID) error {
	if recipient == nil || *recipient == actor {
		return nil
	}
	return outbox.Emit(ctx, tx, outbox.Event{Type: EventNotify, AggregateType: entityType, AggregateID: entityID, UserID: recipient,
		Payload: map[string]any{"kind": kind, "actor_id": actor, "recipient_id": *recipient, "entity_type": entityType}})
}
