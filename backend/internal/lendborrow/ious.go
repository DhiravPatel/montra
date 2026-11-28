package lendborrow

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/iou"
	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// Fair-use caps (spec §2.6): the same for everyone, shown in GET /limits.
const (
	MaxOpenIOUs      = caps.OpenIOUs
	MaxOpenItemLoans = caps.OpenItemLoans
)

// IOUDTO is an IOU in lists.
type IOUDTO struct {
	ID             uuid.UUID           `json:"id"`
	Person         LendBorrowPersonRef `json:"person"`
	MyRole         string              `json:"my_role" enum:"lender,borrower" doc:"lender: owed to you; borrower: you owe"`
	Visibility     string              `json:"visibility" enum:"private,shared"`
	Status         string              `json:"status" enum:"draft,pending_confirmation,open,settled,declined,forgiven"`
	Overdue        bool                `json:"overdue" doc:"Open and past its promise date (shown to both; no penalties)"`
	Currency       string              `json:"currency"`
	Principal      apitypes.Money      `json:"principal"`
	Remaining      apitypes.Money      `json:"remaining" doc:"principal + accrued interest − confirmed repayments − forgiven, as of today"`
	GivenOn        string              `json:"given_on"`
	PromiseDate    *string             `json:"promise_date,omitempty"`
	InterestRateBP *int64              `json:"interest_rate_bp,omitempty"`
	Origin         string              `json:"origin" enum:"manual,group_conversion,item_compensation"`
	Owned          bool                `json:"owned" doc:"You created this record"`
	WaitingForMe   []string            `json:"waiting_for_me" doc:"What needs your answer: confirm, review_change, confirm_repayment, resolve_transfer (a declined loan whose lending transfer you still have to void or keep)"`
	ClosedOn       *string             `json:"closed_on,omitempty" doc:"Settled or forgiven on"`
	Version        int32               `json:"version"`
	CreatedAt      time.Time           `json:"created_at"`
	UpdatedAt      time.Time           `json:"updated_at"`
}

// IOUActions says what the caller may do now (the server re-checks).
type IOUActions struct {
	Edit            bool `json:"edit" doc:"PATCH: private records, or shared ones not yet confirmed"`
	Send            bool `json:"send"`
	KeepPrivate     bool `json:"keep_private"`
	Confirm         bool `json:"confirm"`
	Decline         bool `json:"decline"`
	ProposeChange   bool `json:"propose_change"`
	RecordRepayment bool `json:"record_repayment"`
	SendReminder    bool `json:"send_reminder"`
	MuteReminders   bool `json:"mute_reminders"`
	Forgive         bool `json:"forgive"`
	LinkAccount     bool `json:"link_account" doc:"Record the money given in an account, or link one of your existing transactions"`
	// ResolveDeclinedTransfer: the creator of a declined loan voids or
	// keeps the lending transfer they recorded while it waited.
	ResolveDeclinedTransfer bool `json:"resolve_declined_transfer"`
}

// IOUDetailDTO is one IOU with its calculation, history and actions.
type IOUDetailDTO struct {
	IOUDTO
	SharedTerms         *string                      `json:"shared_terms,omitempty" doc:"Visible to both people"`
	MyNote              *string                      `json:"my_note,omitempty" doc:"Your private note (never shown to the other person)"`
	DeclineReason       *string                      `json:"decline_reason,omitempty"`
	Calculation         IOUCalculationDTO            `json:"calculation"`
	Repayments          []IOURepaymentDTO            `json:"repayments"`
	Forgiven            []IOUForgivenessDTO          `json:"forgiven"`
	Proposals           []IOUProposalDTO             `json:"proposals" doc:"Pending first, then history"`
	Timeline            []LendBorrowTimelineEntryDTO `json:"timeline" doc:"Oldest first"`
	ReadOnly            bool                         `json:"read_only" doc:"Shared history between people who blocked each other: no changes, no reminders"`
	RemindersMuted      bool                         `json:"reminders_muted" doc:"The borrower muted reminders for this loan (the reason is never asked or shown)"`
	LastReminderAt      *time.Time                   `json:"last_reminder_at,omitempty"`
	NextReminderAt      *time.Time                   `json:"next_reminder_at,omitempty" doc:"For the lender: when another reminder may be sent (one per 7 days)"`
	MyTransactionID     *uuid.UUID                   `json:"my_transaction_id,omitempty" doc:"Your own lending transfer for the money given (never the other person's)"`
	Warnings            []string                     `json:"warnings" doc:"linked_transaction_voided, read_only, counterpart_deleted, declined_transfer_open (declined: your lending transfer is still in your account; void or keep it)"`
	GroupID             *uuid.UUID                   `json:"group_id,omitempty" doc:"Group the balance was moved from"`
	GroupSettlementID   *uuid.UUID                   `json:"group_settlement_id,omitempty"`
	ItemLoanID          *uuid.UUID                   `json:"item_loan_id,omitempty" doc:"Item loan this compensates"`
	Actions             IOUActions                   `json:"actions"`
	Notice              string                       `json:"notice" doc:"Recorded by the people involved; Montra never moves money"`
	PendingConversionOf *GroupConversionRef          `json:"pending_conversion,omitempty" doc:"A group balance that moves here when the other person confirms"`
}

// GroupConversionRef describes a group balance being moved to an IOU.
type GroupConversionRef struct {
	GroupID   uuid.UUID `json:"group_id"`
	GroupName string    `json:"group_name"`
}

// LendBorrowTimelineEntryDTO is one timeline entry.
type LendBorrowTimelineEntryDTO struct {
	ID             int64           `json:"id"`
	Kind           string          `json:"kind"`
	ActorIsMe      bool            `json:"actor_is_me"`
	ActorKind      string          `json:"actor_kind" enum:"named,deleted,montra_user" doc:"What the client shows for who did it, as with person.party_kind"`
	ActorName      *string         `json:"actor_name,omitempty" doc:"Only when actor_kind is named"`
	Amount         *apitypes.Money `json:"amount,omitempty"`
	RemainingAfter *apitypes.Money `json:"remaining_after,omitempty" doc:"For money events: the remaining amount right after"`
	RelatedID      *uuid.UUID      `json:"related_id,omitempty"`
	Params         map[string]any  `json:"params"`
	At             time.Time       `json:"at"`
}

// setActor applies the actor's party kind (the name stays only when named).
func (t *LendBorrowTimelineEntryDTO) setActor(deleted bool) {
	ref := partyRef(t.ActorName, deleted)
	t.ActorKind, t.ActorName = ref.PartyKind, ref.Name
}

const noticeText = "Recorded by the people involved. Montra never moves, holds or collects money."

// ListFilter selects IOUs.
type ListFilter struct {
	Tab          string    `query:"tab" enum:"money,settled,all," doc:"money (default): drafts, waiting and open; settled: settled, forgiven and declined"`
	PersonUserID uuid.UUID `query:"person_user_id" doc:"Only records with this person"`
	PersonName   string    `query:"person_name" maxLength:"80" doc:"Only private records with this typed name"`
}

type listed struct {
	r       *row
	waiting []string
}

func (s *Service) listRows(ctx context.Context, tx pgx.Tx, me uuid.UUID, f ListFilter) ([]listed, error) {
	where := []string{"true"}
	args := []any{}
	switch f.Tab {
	case "", "money":
		where = append(where, "i.status in ('draft','pending_confirmation','open')")
	case "settled":
		where = append(where, "i.status in ('settled','forgiven','declined')")
	}
	if f.PersonUserID != uuid.Nil {
		args = append(args, f.PersonUserID)
		where = append(where, "((i.owner_user_id = montra.current_user_id() and i.counterpart_user_id = $1 and not i.counterpart_deleted) or (i.counterpart_user_id = montra.current_user_id() and i.owner_user_id = $1))")
	} else if n := strings.TrimSpace(f.PersonName); n != "" {
		args = append(args, n)
		where = append(where, "(i.owner_user_id = montra.current_user_id() and (i.counterpart_user_id is null or i.counterpart_deleted) and lower(i.counterpart_name) = lower($1))")
	}
	args = append(args, me)
	declined := strings.ReplaceAll(declinedTransferOpen, "$1", "$"+strconv.Itoa(len(args)))
	rows, err := tx.Query(ctx, `select `+iouCols+`,
		exists (select 1 from iou_change_proposals p where p.iou_id = i.id and p.status = 'pending' and p.proposed_by <> montra.current_user_id()),
		exists (select 1 from iou_repayments r where r.iou_id = i.id and r.status = 'reported'),
		(`+declined+`)
		from ious i where `+strings.Join(where, " and ")+`
		order by (i.status = 'open' and i.promise_date is not null) desc, i.promise_date, i.created_at desc limit 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []listed
	for rows.Next() {
		var x row
		var change, reported, declinedTransfer bool
		if err := rows.Scan(&x.ID, &x.Owner, &x.Counterpart, &x.CounterpartName, &x.CounterpartDeleted, &x.Direction, &x.Visibility, &x.Status,
			&x.Currency, &x.Principal, &x.GivenOn, &x.PromiseDate, &x.RateBP, &x.SharedTerms, &x.Timezone, &x.Origin, &x.GroupID,
			&x.GroupSettlementID, &x.ItemLoanID, &x.LenderTx, &x.BorrowerTx, &x.ConfirmedAt, &x.DeclinedAt, &x.DeclineReason, &x.ClosedOn,
			&x.RemindersMutedAt, &x.Version, &x.CreatedAt, &x.UpdatedAt, &x.ShownName, &x.Blocked, &change, &reported, &declinedTransfer); err != nil {
			return nil, err
		}
		l := listed{r: &x, waiting: []string{}}
		// A shared record between people who blocked each other is read-only
		// history: nothing on it waits for an answer that cannot be given.
		if x.Status == iou.StatusPendingConfirmation && x.Owner != me && !x.readOnly() {
			l.waiting = append(l.waiting, "confirm")
		}
		if change && !x.readOnly() {
			l.waiting = append(l.waiting, "review_change")
		}
		if reported && x.Status == iou.StatusOpen && x.actsAsLender(me) && !x.readOnly() {
			l.waiting = append(l.waiting, "confirm_repayment")
		}
		if declinedTransfer {
			l.waiting = append(l.waiting, "resolve_transfer")
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// remainingAll computes every listed IOU's figures in one pass.
func (s *Service) remainingAll(ctx context.Context, tx pgx.Tx, list []listed) (map[uuid.UUID]*iou.Result, error) {
	ids := make([]uuid.UUID, 0, len(list))
	for _, l := range list {
		ids = append(ids, l.r.ID)
	}
	byIOU := map[uuid.UUID][]moneyEvent{}
	if len(ids) > 0 {
		rows, err := tx.Query(ctx, `select iou_id, id, 'repayment', paid_on, amount_minor, created_at from iou_repayments
			where iou_id = any($1) and status = 'confirmed'
			union all
			select iou_id, id, 'forgiveness', forgiven_on, amount_minor, created_at from iou_forgivenesses where iou_id = any($1)
			order by 4, 6, 2`, ids)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var iouID uuid.UUID
			var e moneyEvent
			if err := rows.Scan(&iouID, &e.ID, &e.Kind, &e.Date, &e.Amount, &e.At); err != nil {
				rows.Close()
				return nil, err
			}
			byIOU[iouID] = append(byIOU[iouID], e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	out := map[uuid.UUID]*iou.Result{}
	for _, l := range list {
		r, err := iou.Compute(terms(l.r), toDomain(byIOU[l.r.ID]), s.today(l.r.Timezone))
		if err != nil {
			return nil, apperr.Internal(err)
		}
		out[l.r.ID] = r
	}
	return out, nil
}

func (s *Service) summaryDTO(me uuid.UUID, x *row, r *iou.Result, waiting []string) IOUDTO {
	d := IOUDTO{ID: x.ID, Person: x.person(me), MyRole: x.roleOf(me), Visibility: x.Visibility, Status: x.Status,
		Overdue: iou.IsOverdue(x.Status, x.PromiseDate, s.today(x.Timezone)), Currency: x.Currency, Principal: money(x.Principal, x.Currency),
		Remaining: money(r.Remaining, x.Currency), GivenOn: dateStr(x.GivenOn), PromiseDate: dateStrP(x.PromiseDate), Origin: x.Origin,
		Owned: x.Owner == me, WaitingForMe: waiting, ClosedOn: dateStrP(x.ClosedOn), Version: x.Version, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt}
	if d.WaitingForMe == nil {
		d.WaitingForMe = []string{}
	}
	if x.RateBP != nil {
		bp := int64(*x.RateBP)
		d.InterestRateBP = &bp
	}
	if x.Status == iou.StatusDeclined || x.Status == iou.StatusDraft || x.Status == iou.StatusPendingConfirmation {
		d.Remaining = money(x.Principal, x.Currency) // nothing is owed until it is confirmed
		if x.Status == iou.StatusDeclined {
			d.Remaining = money(0, x.Currency)
		}
	}
	return d
}

// List returns the caller's IOUs (own and shared with them).
func (s *Service) List(ctx context.Context, f ListFilter) ([]IOUDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []IOUDTO{}
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		list, err := s.listRows(ctx, tx, me, f)
		if err != nil {
			return err
		}
		res, err := s.remainingAll(ctx, tx, list)
		if err != nil {
			return err
		}
		for _, l := range list {
			out = append(out, s.summaryDTO(me, l.r, res[l.r.ID], l.waiting))
		}
		return nil
	})
	return out, database.MapError(err)
}

// Get returns one IOU in detail.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*IOUDetailDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *IOUDetailDTO
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		out, err = s.detail(ctx, tx, me, id)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) detail(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (*IOUDetailDTO, error) {
	x, err := loadIOU(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	r, err := s.compute(ctx, tx, x)
	if err != nil {
		return nil, err
	}
	list, err := s.listRows(ctx, tx, me, ListFilter{Tab: "all"})
	if err != nil {
		return nil, err
	}
	waiting := []string{}
	for _, l := range list {
		if l.r.ID == id {
			waiting = l.waiting
		}
	}
	d := &IOUDetailDTO{IOUDTO: s.summaryDTO(me, x, r, waiting), SharedTerms: x.SharedTerms, DeclineReason: x.DeclineReason,
		Calculation: calculationDTO(x, r), ReadOnly: x.readOnly(), RemindersMuted: x.RemindersMutedAt != nil, Warnings: []string{},
		GroupID: x.GroupID, GroupSettlementID: x.GroupSettlementID, ItemLoanID: x.ItemLoanID, Notice: noticeText, MyTransactionID: x.myTx(me)}
	if err := tx.QueryRow(ctx, `select body from lend_borrow_notes where iou_id = $1 and author_user_id = $2`, id, me).Scan(&d.MyNote); err != nil &&
		!database.IsNoRows(err) {
		return nil, err
	}
	if voided, err := finance.LinkedTransactionVoided(ctx, tx, me, d.MyTransactionID); err != nil {
		return nil, err
	} else if voided {
		d.Warnings = append(d.Warnings, "linked_transaction_voided")
	}
	if d.ReadOnly {
		d.Warnings = append(d.Warnings, "read_only")
	}
	if x.CounterpartDeleted {
		d.Warnings = append(d.Warnings, "counterpart_deleted")
	}
	if contains(waiting, "resolve_transfer") {
		d.Warnings = append(d.Warnings, "declined_transfer_open")
	}
	if d.Repayments, err = s.repayments(ctx, tx, me, x, r); err != nil {
		return nil, err
	}
	for _, rp := range d.Repayments {
		if rp.MyTransactionVoided && !contains(d.Warnings, "linked_transaction_voided") {
			d.Warnings = append(d.Warnings, "linked_transaction_voided")
		}
	}
	if d.Forgiven, err = s.forgivenesses(ctx, tx, x, r); err != nil {
		return nil, err
	}
	if d.Proposals, err = s.proposals(ctx, tx, me, x); err != nil {
		return nil, err
	}
	if d.Timeline, err = s.timeline(ctx, tx, me, x, r); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `select max(sent_at) from iou_reminders where iou_id = $1`, id).Scan(&d.LastReminderAt); err != nil {
		return nil, err
	}
	if d.LastReminderAt != nil && x.roleOf(me) == RoleLender {
		next := d.LastReminderAt.Add(reminderGap)
		if next.After(s.now()) {
			d.NextReminderAt = &next
		}
	}
	if x.Origin == "group_conversion" && x.GroupID != nil && x.Status == iou.StatusPendingConfirmation {
		var name string
		if err := tx.QueryRow(ctx, `select name from groups where id = $1`, *x.GroupID).Scan(&name); err == nil {
			d.PendingConversionOf = &GroupConversionRef{GroupID: *x.GroupID, GroupName: name}
		}
	}
	d.Actions = s.actions(me, x, d)
	return d, nil
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Service) actions(me uuid.UUID, x *row, d *IOUDetailDTO) IOUActions {
	// The creator's own transfer of a declined loan is theirs to resolve,
	// whatever happened between the two people since.
	a := IOUActions{ResolveDeclinedTransfer: contains(d.Warnings, "declined_transfer_open")}
	if x.readOnly() {
		return a
	}
	owner := x.Owner == me
	open := x.Status == iou.StatusOpen
	pendingProposal := false
	for _, p := range d.Proposals {
		if p.Status == "pending" {
			pendingProposal = true
		}
	}
	a.Edit = owner && ((!x.shared() && !iou.IsFinal(x.Status)) || (x.shared() && (x.Status == iou.StatusDraft || x.Status == iou.StatusPendingConfirmation)))
	a.Send = owner && x.Status == iou.StatusDraft
	a.KeepPrivate = owner && x.Status == iou.StatusDraft
	a.Confirm = !owner && x.Status == iou.StatusPendingConfirmation
	a.Decline = a.Confirm
	a.ProposeChange = x.shared() && !pendingProposal && (open || (!owner && x.Status == iou.StatusPendingConfirmation))
	a.RecordRepayment = open
	a.Forgive = open && x.actsAsLender(me)
	a.SendReminder = open && x.shared() && x.roleOf(me) == RoleLender && x.RemindersMutedAt == nil && d.NextReminderAt == nil
	a.MuteReminders = x.shared() && x.roleOf(me) == RoleBorrower && !iou.IsFinal(x.Status)
	a.LinkAccount = x.Status != iou.StatusDeclined && x.Status != iou.StatusPendingConfirmation && (d.MyTransactionID == nil ||
		contains(d.Warnings, "linked_transaction_voided"))
	if x.Status == iou.StatusPendingConfirmation && owner {
		a.LinkAccount = d.MyTransactionID == nil
	}
	return a
}

func (s *Service) timeline(ctx context.Context, tx pgx.Tx, me uuid.UUID, x *row, r *iou.Result) ([]LendBorrowTimelineEntryDTO, error) {
	after := map[string]int64{}
	for _, a := range r.Applied {
		after[a.Ref] = a.RemainingAfter
	}
	// What the creator of a declined loan did with their own lending
	// transfer is about their account: only they see it.
	rows, err := tx.Query(ctx, `select e.id, e.kind, e.actor_user_id, montra.lend_borrow_party_name(e.actor_user_id), e.amount_minor,
		e.related_id, e.params, e.created_at from lend_borrow_events e where e.iou_id = $1
		and (e.kind not in ('declined_transfer_voided','declined_transfer_kept') or e.actor_user_id = $2) order by e.id`, x.ID, me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LendBorrowTimelineEntryDTO{}
	for rows.Next() {
		var t LendBorrowTimelineEntryDTO
		var actor *uuid.UUID
		var amt *int64
		if err := rows.Scan(&t.ID, &t.Kind, &actor, &t.ActorName, &amt, &t.RelatedID, &t.Params, &t.At); err != nil {
			return nil, err
		}
		t.ActorIsMe = actor != nil && *actor == me
		t.setActor(actor == nil || (x.CounterpartDeleted && !t.ActorIsMe))
		if amt != nil {
			m := money(*amt, x.Currency)
			t.Amount = &m
		}
		switch t.Kind {
		case "created", "converted_from_group":
			m := money(x.Principal, x.Currency)
			if t.Kind == "created" && t.Amount != nil {
				m = *t.Amount
			}
			t.RemainingAfter = &m
		case "repayment_confirmed", "forgiven":
			if t.RelatedID != nil {
				if v, ok := after[t.RelatedID.String()]; ok {
					m := money(v, x.Currency)
					t.RemainingAfter = &m
				}
			}
		}
		if t.Params == nil {
			t.Params = map[string]any{}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// IOUInput creates an IOU.
type IOUInput struct {
	Direction         string     `json:"direction" enum:"lent,borrowed" doc:"From your side: you lent the money, or you borrowed it"`
	CounterpartUserID *uuid.UUID `json:"counterpart_user_id,omitempty" doc:"A friend on Montra: the record is shared with them unless keep_private"`
	CounterpartName   string     `json:"counterpart_name,omitempty" maxLength:"80" doc:"Name of someone not on Montra (a private record)"`
	KeepPrivate       bool       `json:"keep_private,omitempty" doc:"Keep a record about a friend private (they never see it)"`
	Send              *bool      `json:"send,omitempty" doc:"Shared records: send it for confirmation now (default) or keep it as a draft"`
	Amount            string     `json:"amount" doc:"Decimal amount in currency"`
	Currency          string     `json:"currency" pattern:"^[A-Z]{3}$"`
	GivenOn           string     `json:"given_on,omitempty" doc:"YYYY-MM-DD the money was given (default today)"`
	PromiseDate       string     `json:"promise_date,omitempty" doc:"YYYY-MM-DD it is promised back by"`
	InterestRateBP    *int64     `json:"interest_rate_bp,omitempty" minimum:"1" maximum:"100000" doc:"Optional simple interest a year in basis points (1200 = 12 %)"`
	SharedTerms       string     `json:"shared_terms,omitempty" maxLength:"1000" doc:"Terms both people see"`
	Note              string     `json:"note,omitempty" maxLength:"2000" doc:"Private to you; never shown to the other person"`
	AccountID         *uuid.UUID `json:"account_id,omitempty" doc:"Record the money leaving (lent) or arriving in (borrowed) this account as a lending transfer (never spending or income)"`
	TransactionID     *uuid.UUID `json:"transaction_id,omitempty" doc:"Or link one of your existing transactions instead (for example an imported bank transfer): an expense when you lent, an income when you borrowed, of exactly this amount. It becomes a lending transfer"`
}

// counterpartFor resolves a friend for a new shared record: active, a
// friend and not blocked either way. Anything else answers 404 (blocks are
// not disclosed).
func counterpartFor(ctx context.Context, tx pgx.Tx, me, other uuid.UUID, requireFriend bool) (string, error) {
	if other == me {
		return "", apperr.FieldError("body.counterpart_user_id", "Choose someone other than yourself.")
	}
	var active, blocked, friends bool
	if err := tx.QueryRow(ctx, `select montra.user_is_active($1), montra.is_blocked_between($1, $2), montra.are_connected($2, $1)`, other, me).
		Scan(&active, &blocked, &friends); err != nil {
		return "", err
	}
	if !active || blocked || (requireFriend && !friends) {
		return "", apperr.NotFound("user")
	}
	var name string
	if err := tx.QueryRow(ctx, `select coalesce((select display_name from montra.minimal_profile($1)), $2)`, other, unknownName).Scan(&name); err != nil {
		return "", err
	}
	return name, nil
}

// Create records a new IOU (idempotent).
func (s *Service) Create(ctx context.Context, key string, in IOUInput) (*IOUDetailDTO, bool, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out IOUDetailDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "lend_borrow.iou.create", in, func() (IOUDetailDTO, error) {
			id, err := s.createIOU(ctx, tx, me, in)
			if err != nil {
				return IOUDetailDTO{}, err
			}
			d, err := s.detail(ctx, tx, me, id)
			if err != nil {
				return IOUDetailDTO{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func (s *Service) createIOU(ctx context.Context, tx pgx.Tx, me uuid.UUID, in IOUInput) (uuid.UUID, error) {
	if in.Direction != DirLent && in.Direction != DirBorrowed {
		return uuid.Nil, apperr.FieldError("body.direction", "Choose lent or borrowed.")
	}
	if !validCurrency(in.Currency) {
		return uuid.Nil, apperr.FieldError("body.currency", "Unsupported currency.")
	}
	amount, err := finance.ParseAmount("body.amount", in.Amount, in.Currency)
	if err != nil {
		return uuid.Nil, err
	}
	u, err := finance.LoadUser(ctx, tx, me)
	if err != nil {
		return uuid.Nil, err
	}
	today := s.today(u.Timezone)
	given := today
	if in.GivenOn != "" {
		if given, err = parseDate("body.given_on", in.GivenOn); err != nil {
			return uuid.Nil, err
		}
		if given.After(today) {
			return uuid.Nil, apperr.FieldError("body.given_on", "The date the money was given cannot be in the future.")
		}
	}
	var promise *time.Time
	if in.PromiseDate != "" {
		p, err := parseDate("body.promise_date", in.PromiseDate)
		if err != nil {
			return uuid.Nil, err
		}
		if p.Before(given) {
			return uuid.Nil, apperr.FieldError("body.promise_date", "The promise date must be on or after the date the money was given.")
		}
		promise = &p
	}
	visibility, status, name := VisPrivate, iou.StatusOpen, strings.TrimSpace(in.CounterpartName)
	var counterpart *uuid.UUID
	switch {
	case in.CounterpartUserID != nil:
		n, err := counterpartFor(ctx, tx, me, *in.CounterpartUserID, true)
		if err != nil {
			return uuid.Nil, err
		}
		name, counterpart = n, in.CounterpartUserID
		if !in.KeepPrivate {
			visibility, status = VisShared, iou.StatusPendingConfirmation
			if in.Send != nil && !*in.Send {
				status = iou.StatusDraft
			}
		}
	case name == "":
		return uuid.Nil, apperr.FieldError("body.counterpart_name", "Choose a friend or type a name.")
	}
	if err := caps.Check(ctx, tx, me, "ious", `select count(*) from ious where (owner_user_id = $1 or counterpart_user_id = $1)
		and status in ('draft','pending_confirmation','open')`, MaxOpenIOUs); err != nil {
		return uuid.Nil, err
	}
	var rate *int64
	if in.InterestRateBP != nil {
		if *in.InterestRateBP < 1 || *in.InterestRateBP > 100000 {
			return uuid.Nil, apperr.FieldError("body.interest_rate_bp", "Enter a rate between 0.01 % and 1000 % a year.")
		}
		rate = in.InterestRateBP
	}
	id := uuid.New()
	if _, err := tx.Exec(ctx, `insert into ious (id, owner_user_id, counterpart_user_id, counterpart_name, direction, visibility, status, currency,
		principal_minor, given_on, promise_date, interest_rate_bp, shared_terms, timezone)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		id, me, counterpart, clip(name, 80), in.Direction, visibility, status, in.Currency, amount, given, promise, rate,
		trimOrNil(in.SharedTerms, 1000), u.Timezone); err != nil {
		return uuid.Nil, err
	}
	amt := amount
	if err := event(ctx, tx, me, &id, nil, "created", nil, &amt, map[string]any{"direction": in.Direction}); err != nil {
		return uuid.Nil, err
	}
	if status == iou.StatusPendingConfirmation {
		if err := event(ctx, tx, me, &id, nil, "sent", nil, nil, nil); err != nil {
			return uuid.Nil, err
		}
	}
	if err := setNote(ctx, tx, me, &id, nil, in.Note); err != nil {
		return uuid.Nil, err
	}
	if to, err := targetOf(in.AccountID, in.TransactionID); err != nil {
		return uuid.Nil, err
	} else if to.set() {
		x, err := loadIOU(ctx, tx, id, true)
		if err != nil {
			return uuid.Nil, err
		}
		if err := s.linkPrincipal(ctx, tx, me, x, to); err != nil {
			return uuid.Nil, err
		}
	}
	if err := record(ctx, tx, me, "iou", id, "created", map[string]any{"visibility": visibility, "status": status, "direction": in.Direction}); err != nil {
		return uuid.Nil, err
	}
	if status == iou.StatusPendingConfirmation {
		return id, notify(ctx, tx, me, counterpart, NoticeRecorded, "iou", id)
	}
	return id, nil
}

// linkTarget is where the caller records their own side of a loan or a
// repayment: a new lending transfer in one of their accounts, or one of
// their existing transactions (re-typed to a lending transfer).
type linkTarget struct {
	Account     *uuid.UUID
	Transaction *uuid.UUID
}

func (l linkTarget) set() bool { return l.Account != nil || l.Transaction != nil }

// targetOf accepts an account or an existing transaction, not both.
func targetOf(account, transaction *uuid.UUID) (linkTarget, error) {
	if account != nil && transaction != nil {
		return linkTarget{}, apperr.FieldError("body.transaction_id", "Choose an account or one of your transactions, not both.")
	}
	return linkTarget{Account: account, Transaction: transaction}, nil
}

// requireTarget is targetOf for endpoints that link (one of them is needed).
func requireTarget(account, transaction *uuid.UUID) (linkTarget, error) {
	to, err := targetOf(account, transaction)
	if err == nil && !to.set() {
		err = apperr.FieldError("body.account_id", "Choose an account or one of your transactions.")
	}
	return to, err
}

// linkTx records the caller's side for to: a new lending transfer, or an
// existing transaction of one of the accepted amounts.
func (s *Service) linkTx(ctx context.Context, tx pgx.Tx, me uuid.UUID, to linkTarget, l finance.LendingLink, amounts []finance.LendingAmount) (uuid.UUID, error) {
	if to.Transaction != nil {
		if err := s.Finance.LinkExistingLendingInTx(ctx, tx, me, *to.Transaction, finance.LendingMatch{Direction: l.Direction, Amounts: amounts},
			"body.transaction_id"); err != nil {
			return uuid.Nil, err
		}
		return *to.Transaction, nil
	}
	l.AccountID = *to.Account
	return s.Finance.CreateLendingLinkedInTx(ctx, tx, me, l, "body.account_id")
}

// linkPrincipal records the caller's own lending transfer for the money
// given: the lender's money out, the borrower's money in.
func (s *Service) linkPrincipal(ctx context.Context, tx pgx.Tx, me uuid.UUID, x *row, to linkTarget) error {
	role := x.roleOf(me)
	cur := x.myTx(me)
	if cur != nil {
		voided, err := finance.LinkedTransactionVoided(ctx, tx, me, cur)
		if err != nil {
			return err
		}
		if !voided {
			return apperr.ConflictCode("account_already_linked", "This loan is already recorded in one of your accounts.", nil)
		}
	}
	dir, desc, col := ledger.Outflow, "Lent to "+x.PersonName, "lender_transaction_id"
	if role == RoleBorrower {
		dir, desc, col = ledger.Inflow, "Borrowed from "+x.PersonName, "borrower_transaction_id"
	}
	txID, err := s.linkTx(ctx, tx, me, to, finance.LendingLink{Direction: dir, AmountMinor: x.Principal, Currency: x.Currency, LocalDate: x.GivenOn,
		Description: desc}, []finance.LendingAmount{{AmountMinor: x.Principal, Currency: x.Currency}})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update ious set `+col+` = $2 where id = $1`, x.ID, txID); err != nil {
		return err
	}
	existing := to.Transaction != nil
	if err := event(ctx, tx, me, &x.ID, nil, "account_linked", nil, nil, map[string]any{"existing_transaction": existing}); err != nil {
		return err
	}
	return record(ctx, tx, me, "iou", x.ID, "account_linked", map[string]any{"side": role, "transaction_id": txID, "existing_transaction": existing})
}

// LendBorrowVersionInput carries the version of the record being changed.
type LendBorrowVersionInput struct {
	Version int32 `json:"version"`
}

// IOUConfirmInput confirms a shared IOU.
type IOUConfirmInput struct {
	Version       int32      `json:"version"`
	AccountID     *uuid.UUID `json:"account_id,omitempty" doc:"Also record it in one of your accounts as a lending transfer (never income or spending)"`
	TransactionID *uuid.UUID `json:"transaction_id,omitempty" doc:"Or link one of your existing transactions of exactly this amount (it becomes a lending transfer)"`
}

// IOUDeclineInput declines a shared IOU.
type IOUDeclineInput struct {
	Version int32  `json:"version"`
	Reason  string `json:"reason,omitempty" maxLength:"500" doc:"Optional; shown to the other person"`
}

// mutate runs fn on a locked IOU the caller can see and returns the fresh
// detail.
func (s *Service) mutate(ctx context.Context, id uuid.UUID, version *int32, fn func(tx pgx.Tx, me uuid.UUID, x *row) error) (*IOUDetailDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *IOUDetailDTO
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		x, err := loadIOU(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if version != nil && *version != x.Version {
			return apperr.VersionConflict()
		}
		if err := fn(tx, me, x); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update ious set version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, me, id)
		return err
	})
	return out, database.MapError(err)
}

// Confirm accepts a shared IOU sent to the caller (it opens for both).
func (s *Service) Confirm(ctx context.Context, id uuid.UUID, in IOUConfirmInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if x.Owner == me {
			return apperr.Forbidden()
		}
		if x.readOnly() {
			return errReadOnly()
		}
		if x.Status != iou.StatusPendingConfirmation {
			return apperr.ConflictCode("iou_not_pending", "This loan is not waiting for confirmation.", map[string]string{"status": x.Status})
		}
		to, err := targetOf(in.AccountID, in.TransactionID)
		if err != nil {
			return err
		}
		// Fair use applies to both people: the record already counts for the
		// person confirming it, so the other open ones must leave room.
		if err := caps.Check(ctx, tx, me, "ious", `select count(*) from ious where (owner_user_id = $1 or counterpart_user_id = $1)
			and status in ('draft','pending_confirmation','open') and id <> '`+x.ID.String()+`'::uuid`, MaxOpenIOUs); err != nil {
			return err
		}
		if err := s.openShared(ctx, tx, me, x); err != nil {
			return err
		}
		if to.set() {
			if err := s.linkPrincipal(ctx, tx, me, x, to); err != nil {
				return err
			}
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "iou", x.ID)
	})
}

// openShared moves a pending shared IOU to open (confirmation, or the
// creator accepting the counterpart's suggestion). A group conversion
// records its settlement now.
func (s *Service) openShared(ctx context.Context, tx pgx.Tx, me uuid.UUID, x *row) error {
	if x.Origin == "group_conversion" && x.GroupID != nil {
		if err := s.completeConversion(ctx, tx, me, x); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update ious set status = 'open', confirmed_by = $2, confirmed_at = now() where id = $1`, x.ID, me); err != nil {
		return err
	}
	x.Status = iou.StatusOpen
	if err := event(ctx, tx, me, &x.ID, nil, "confirmed", nil, nil, nil); err != nil {
		return err
	}
	return record(ctx, tx, me, "iou", x.ID, "confirmed", nil)
}

// Decline refuses a shared IOU sent to the caller.
func (s *Service) Decline(ctx context.Context, id uuid.UUID, in IOUDeclineInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if x.Owner == me {
			return apperr.Forbidden()
		}
		if x.readOnly() {
			return errReadOnly()
		}
		if x.Status != iou.StatusPendingConfirmation {
			return apperr.ConflictCode("iou_not_pending", "This loan is not waiting for confirmation.", map[string]string{"status": x.Status})
		}
		reason := trimOrNil(in.Reason, 500)
		if _, err := tx.Exec(ctx, `update ious set status = 'declined', declined_at = now(), decline_reason = $2 where id = $1`, x.ID, reason); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update iou_change_proposals set status = 'withdrawn', decided_by = $2, decided_at = now()
			where iou_id = $1 and status = 'pending'`, x.ID, me); err != nil {
			return err
		}
		if err := event(ctx, tx, me, &x.ID, nil, "declined", nil, nil, nil); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "iou", x.ID, "declined", nil); err != nil {
			return err
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "iou", x.ID)
	})
}

// Send sends a draft to the counterpart for confirmation.
func (s *Service) Send(ctx context.Context, id uuid.UUID, in LendBorrowVersionInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if x.Owner != me {
			return apperr.Forbidden()
		}
		if x.Status != iou.StatusDraft {
			return apperr.ConflictCode("iou_not_draft", "Only a draft can be sent.", map[string]string{"status": x.Status})
		}
		// Sharing needs the friendship now, not only when the draft was made
		// (an unfriended or blocked person answers 404 like at creation).
		if _, err := counterpartFor(ctx, tx, me, *x.Counterpart, true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update ious set status = 'pending_confirmation' where id = $1`, x.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, me, &x.ID, nil, "sent", nil, nil, nil); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "iou", x.ID, "sent", nil); err != nil {
			return err
		}
		return notify(ctx, tx, me, x.Counterpart, NoticeRecorded, "iou", x.ID)
	})
}

// KeepPrivate turns a draft into a private record (the friend never sees it).
func (s *Service) KeepPrivate(ctx context.Context, id uuid.UUID, in LendBorrowVersionInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if x.Owner != me {
			return apperr.Forbidden()
		}
		if x.Status != iou.StatusDraft {
			return apperr.ConflictCode("iou_not_draft", "Only a draft can be kept private.", map[string]string{"status": x.Status})
		}
		if _, err := tx.Exec(ctx, `update ious set visibility = 'private', status = 'open' where id = $1`, x.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, me, &x.ID, nil, "made_private", nil, nil, nil); err != nil {
			return err
		}
		return record(ctx, tx, me, "iou", x.ID, "kept_private", nil)
	})
}

// IOUPatch edits a private IOU, or a shared one before it is confirmed.
// Confirmed shared terms change only through proposals.
type IOUPatch struct {
	Version          int32   `json:"version"`
	Amount           *string `json:"amount,omitempty"`
	GivenOn          *string `json:"given_on,omitempty"`
	PromiseDate      *string `json:"promise_date,omitempty"`
	ClearPromiseDate bool    `json:"clear_promise_date,omitempty"`
	InterestRateBP   *int64  `json:"interest_rate_bp,omitempty" minimum:"1" maximum:"100000"`
	ClearInterest    bool    `json:"clear_interest,omitempty"`
	SharedTerms      *string `json:"shared_terms,omitempty" maxLength:"1000"`
	CounterpartName  *string `json:"counterpart_name,omitempty" maxLength:"80" doc:"Private records about someone not on Montra"`
}

// Update applies a versioned edit.
func (s *Service) Update(ctx context.Context, id uuid.UUID, p IOUPatch) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, &p.Version, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if x.Owner != me {
			return apperr.Forbidden()
		}
		if x.readOnly() {
			return errReadOnly()
		}
		if iou.IsFinal(x.Status) {
			return errFinal(x.Status)
		}
		if x.shared() && x.Status == iou.StatusOpen {
			return apperr.Rule("terms_need_acceptance", "The other person must accept changes to a confirmed loan; propose the change instead.", nil)
		}
		ch, err := s.applyChanges(ctx, tx, x, changeSet{Amount: p.Amount, GivenOn: p.GivenOn, PromiseDate: p.PromiseDate,
			ClearPromiseDate: p.ClearPromiseDate, RateBP: p.InterestRateBP, ClearInterest: p.ClearInterest, SharedTerms: p.SharedTerms}, "body.")
		if err != nil {
			return err
		}
		if p.CounterpartName != nil {
			if x.Counterpart != nil || x.CounterpartDeleted {
				return apperr.FieldError("body.counterpart_name", "The name of a Montra member cannot be changed here.")
			}
			n := strings.TrimSpace(*p.CounterpartName)
			if n == "" {
				return apperr.FieldError("body.counterpart_name", "Type a name.")
			}
			if _, err := tx.Exec(ctx, `update ious set counterpart_name = $2 where id = $1`, x.ID, clip(n, 80)); err != nil {
				return err
			}
			ch["counterpart_name"] = true
		}
		if len(ch) == 0 {
			return nil
		}
		if err := event(ctx, tx, me, &x.ID, nil, "terms_edited", nil, nil, map[string]any{"fields": keys(ch)}); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "iou", x.ID, "updated", ch); err != nil {
			return err
		}
		if x.shared() && x.Status == iou.StatusPendingConfirmation {
			return notify(ctx, tx, me, x.Counterpart, NoticeUpdated, "iou", x.ID)
		}
		return nil
	})
}

// LendBorrowNoteInput sets the caller's private note (empty removes it).
type LendBorrowNoteInput struct {
	Body string `json:"body" maxLength:"2000"`
}

// SetNote writes the caller's private note on an IOU.
func (s *Service) SetNote(ctx context.Context, id uuid.UUID, in LendBorrowNoteInput) (*IOUDetailDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *IOUDetailDTO
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		if _, err := loadIOU(ctx, tx, id, false); err != nil {
			return err
		}
		if err := setNote(ctx, tx, me, &id, nil, in.Body); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, me, id)
		return err
	})
	return out, database.MapError(err)
}

func setNote(ctx context.Context, tx pgx.Tx, me uuid.UUID, iouID, itemID *uuid.UUID, body string) error {
	body = strings.TrimSpace(body)
	col, id := "iou_id", iouID
	if itemID != nil {
		col, id = "item_loan_id", itemID
	}
	if body == "" {
		_, err := tx.Exec(ctx, `delete from lend_borrow_notes where author_user_id = $1 and `+col+` = $2`, me, *id)
		return err
	}
	_, err := tx.Exec(ctx, `insert into lend_borrow_notes (author_user_id, `+col+`, body) values ($1,$2,$3)
		on conflict (author_user_id, `+col+`) where `+col+` is not null do update set body = excluded.body`, me, *id, clip(body, 2000))
	return err
}

// LendBorrowLinkAccountInput records the caller's side in one of their
// accounts (a new lending transfer) or links one of their existing
// transactions (re-typed to a lending transfer). Exactly one is given.
type LendBorrowLinkAccountInput struct {
	AccountID     *uuid.UUID `json:"account_id,omitempty" doc:"Record a new lending transfer in this account"`
	TransactionID *uuid.UUID `json:"transaction_id,omitempty" doc:"Or link this existing transaction of yours (see link-candidates): it becomes a lending transfer, never income or spending"`
}

// LinkAccount records the money given in one of the caller's accounts
// (lender: money out; borrower: money in), or re-records it after the
// earlier transaction was voided.
func (s *Service) LinkAccount(ctx context.Context, id uuid.UUID, in LendBorrowLinkAccountInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, nil, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if x.Status == iou.StatusDeclined || x.Status == iou.StatusDraft && x.Owner != me {
			return errFinal(x.Status)
		}
		if x.Status == iou.StatusPendingConfirmation && x.Owner != me {
			return apperr.ConflictCode("iou_not_confirmed", "Confirm the loan before recording it in your account.", nil)
		}
		to, err := requireTarget(in.AccountID, in.TransactionID)
		if err != nil {
			return err
		}
		return s.linkPrincipal(ctx, tx, me, x, to)
	})
}

// ---------------------------------------------------------------- helpers

func parseDate(field, v string) (time.Time, error) {
	t, err := finance.ParseDate(field, v, time.UTC)
	if err != nil {
		return time.Time{}, err
	}
	return iou.DateOnly(t), nil
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func trimOrNil(s string, n int) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	s = clip(s, n)
	return &s
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for _, k := range []string{"principal_minor", "given_on", "promise_date", "interest_rate_bp", "shared_terms", "counterpart_name"} {
		if _, ok := m[k]; ok {
			out = append(out, k)
		}
	}
	return out
}
