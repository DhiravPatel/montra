// Package kitty implements Kitty — Group Pool (docs/PENDING_FEATURE.md §1,
// ADR-055): a group collects money up front into a pool held by one member,
// spends from it and closes it fairly. Cash on hand, positions and the
// close plan are derived on every read from contributions, kitty-paid group
// expenses and ledger entries (domain/kitty); nothing is cached. Montra
// never holds, collects or moves money: every amount is reported by the
// people involved, and the holder confirms what they received.
package kitty

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	dk "montra/backend/internal/domain/kitty"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/groups"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/outbox"
)

// Service implements kitties.
type Service struct {
	DB      *database.DB
	Finance *finance.Service
	Groups  *groups.Service
	Now     func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// States.
const (
	StateDraft      = "draft"
	StateCollecting = "collecting"
	StateActive     = "active"
	StateClosing    = "closing"
	StateClosed     = "closed"
	StateCancelled  = "cancelled"
)

// Limits (fair use, the same for everyone).
const (
	maxOpenPerGroup = 20
	maxMembers      = 100
	maxListed       = 500
	deletedName     = "Deleted member"
)

// kittyRow is a kitty as stored.
type kittyRow struct {
	ID                   uuid.UUID
	GroupID              uuid.UUID
	CreatedBy            *uuid.UUID
	Name                 string
	Currency             string
	Holder               uuid.UUID
	HolderAcceptedAt     *time.Time
	HolderDeclinedAt     *time.Time
	StartRequested       bool
	State                string
	PledgeMethod         string
	AlertLevel           *int64
	LowAlertedAt         *time.Time
	CloseRule            string
	UnexplainedTreatment string
	TopUpBasis           string
	Repeat               string
	RepeatLeftover       string
	SeriesID             uuid.UUID
	PeriodNumber         int32
	PeriodStart          *time.Time
	PeriodEnd            *time.Time
	PreviousKittyID      *uuid.UUID
	RolloverTarget       *uuid.UUID
	TreatDescription     *string
	TreatExpenseID       *uuid.UUID
	ClosePlan            []byte
	CloseRound           int32
	TreatFXRate          *string
	TreatFXRateAt        *time.Time
	StartedAt            *time.Time
	ActiveAt             *time.Time
	ClosingAt            *time.Time
	ClosedAt             *time.Time
	CancelledAt          *time.Time
	Version              int32
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

const kittyCols = `k.id, k.group_id, k.created_by, k.name, k.currency, k.holder_user_id, k.holder_accepted_at, k.holder_declined_at,
	k.start_requested, k.state, k.pledge_method, k.alert_level_minor, k.low_balance_alerted_at, k.close_rule, k.unexplained_treatment,
	k.top_up_basis, k.repeat, k.repeat_leftover, k.series_id, k.period_number, k.period_start, k.period_end, k.previous_kitty_id,
	k.rollover_target_kitty_id, k.treat_description, k.treat_expense_id, k.close_plan, k.close_round, k.treat_fx_rate::text, k.treat_fx_rate_at, k.started_at, k.active_at, k.closing_at, k.closed_at,
	k.cancelled_at, k.version, k.created_at, k.updated_at`

func scanKitty(r pgx.Row) (*kittyRow, error) {
	var k kittyRow
	err := r.Scan(k.dest()...)
	return &k, err
}

// dest lists the scan targets in kittyCols order.
func (k *kittyRow) dest() []any {
	return []any{&k.ID, &k.GroupID, &k.CreatedBy, &k.Name, &k.Currency, &k.Holder, &k.HolderAcceptedAt, &k.HolderDeclinedAt, &k.StartRequested,
		&k.State, &k.PledgeMethod, &k.AlertLevel, &k.LowAlertedAt, &k.CloseRule, &k.UnexplainedTreatment, &k.TopUpBasis, &k.Repeat,
		&k.RepeatLeftover, &k.SeriesID, &k.PeriodNumber, &k.PeriodStart, &k.PeriodEnd, &k.PreviousKittyID, &k.RolloverTarget,
		&k.TreatDescription, &k.TreatExpenseID, &k.ClosePlan, &k.CloseRound, &k.TreatFXRate, &k.TreatFXRateAt, &k.StartedAt, &k.ActiveAt, &k.ClosingAt,
		&k.ClosedAt, &k.CancelledAt, &k.Version, &k.CreatedAt, &k.UpdatedAt}
}

// loadKitty reads a kitty the caller may see (RLS), optionally locking it.
// Anything else answers 404.
func loadKitty(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock bool) (*kittyRow, error) {
	q := `select ` + kittyCols + ` from kitties k where k.id = $1`
	if lock {
		q += ` for update of k`
	}
	k, err := scanKitty(tx.QueryRow(ctx, q, id))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("kitty")
	}
	return k, err
}

func (k *kittyRow) open() bool { return k.State == StateCollecting || k.State == StateActive }

func (k *kittyRow) final() bool { return k.State == StateClosed || k.State == StateCancelled }

// awaitingRule: closing, but no plan is frozen (a donate/treat was declined
// or a holder replacement changed the cash): the holder or an admin
// chooses the close rule again. Nothing else happens until they do.
func (k *kittyRow) awaitingRule() bool { return k.State == StateClosing && len(k.ClosePlan) == 0 }

// replannable: the close rule may (still) be chosen: an open kitty, or a
// closing one whose plan has no settlements yet.
func (k *kittyRow) replannable() bool { return k.open() || k.awaitingRule() || k.treatPending() }

// actor is the caller's relationship to a kitty.
type actor struct {
	ID      uuid.UUID
	Group   *groups.GroupInfo
	Member  bool // in the kitty
	Holder  bool
	Admin   bool // group owner or admin
	Creator bool
	// HolderDeleted: the holder deleted their account (a group admin may
	// ask another member to take over: a replacement handover).
	HolderDeleted bool
}

// privileged: the holder and group admins see who has not paid and every
// member's contributions (spec §1.8).
func (a actor) privileged() bool { return a.Holder || a.Admin }

// access loads a kitty and the caller's role in it (404 for anyone who
// may not see it, including non-members of the group).
func (s *Service) access(ctx context.Context, tx pgx.Tx, me, id uuid.UUID, lock bool) (*kittyRow, actor, error) {
	k, err := loadKitty(ctx, tx, id, lock)
	if err != nil {
		return nil, actor{}, err
	}
	g, err := s.Groups.MemberInTx(ctx, tx, k.GroupID)
	if err != nil {
		return nil, actor{}, apperr.NotFound("kitty")
	}
	a := actor{ID: me, Group: g, Holder: k.Holder == me, Admin: g.Role == "owner" || g.Role == "admin", Creator: k.CreatedBy != nil && *k.CreatedBy == me}
	if err := tx.QueryRow(ctx, `select exists (select 1 from kitty_members where kitty_id = $1 and user_id = $2)`, k.ID, me).Scan(&a.Member); err != nil {
		return nil, actor{}, err
	}
	if !a.Holder {
		if a.HolderDeleted, err = holderDeleted(ctx, tx, k); err != nil {
			return nil, actor{}, err
		}
	}
	return k, a, nil
}

// holderDeleted reports whether the kitty's holder deleted their account.
func holderDeleted(ctx context.Context, tx pgx.Tx, k *kittyRow) (bool, error) {
	return accountDeleted(ctx, tx, k.GroupID, k.Holder)
}

// accountDeleted reports whether uid deleted their account: account
// deletion ends their group membership as "Deleted member" and the account
// is no longer active. It works for a member's request (the account check
// goes through montra.user_is_active) and for the worker (no user).
func accountDeleted(ctx context.Context, tx pgx.Tx, groupID, uid uuid.UUID) (bool, error) {
	var system bool
	if err := tx.QueryRow(ctx, `select montra.current_user_id() is null`).Scan(&system); err != nil {
		return false, err
	}
	active := `montra.user_is_active($2)`
	if system {
		active = `exists (select 1 from users u where u.id = $2 and u.status = 'active')`
	}
	var deleted bool
	err := tx.QueryRow(ctx, `select exists (select 1 from group_members m where m.group_id = $1 and m.user_id = $2 and m.status = 'left'
		and m.display_name_snapshot = 'Deleted member') and not `+active, groupID, uid).Scan(&deleted)
	return deleted, err
}

// checkVersion refuses a stale edit.
func checkVersion(k *kittyRow, v int32) error {
	if v != k.Version {
		return apperr.VersionConflict()
	}
	return nil
}

func bump(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `update kitties set version = version + 1 where id = $1`, id)
	return err
}

func errState(state string) error {
	return apperr.ConflictCode("kitty_state", "This kitty can't do that in its current state.", map[string]string{"state": state})
}

func requireOpen(k *kittyRow) error {
	if !k.open() {
		return errState(k.State)
	}
	return nil
}

func requireGroupActive(a actor) error {
	if !a.Group.Active {
		return apperr.ConflictCode("group_archived", "This group is archived; restore it to make changes.", nil)
	}
	return nil
}

// cleanName applies the text-safety rules used for user-entered names.
func cleanName(field, s string, maxRunes int) (string, error) {
	out, err := textsafe.Clean(s, 1, maxRunes)
	if err != nil {
		code, params := textsafe.Problem(err, 1, maxRunes)
		return "", apperr.FieldCode(field, code, "Enter a name of up to "+itoa(maxRunes)+" characters.", params)
	}
	if textsafe.Secret(out) {
		return "", apperr.FieldCode(field, textsafe.CodeContainsSecret, "Never enter card numbers, CVVs, PINs, OTPs or passwords.", nil)
	}
	return out, nil
}

// safeName cleans a stored name for a notification (never fails).
func safeName(s, fallback string) string {
	out, err := textsafe.Clean(s, 1, 80)
	if err != nil || textsafe.Secret(out) {
		return fallback
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func money(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func dateStrP(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := dateStr(*t)
	return &v
}

// today is the group's local date.
func (s *Service) today(tz string) time.Time {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	n := s.now().In(loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// ---------------------------------------------------------------- ledger

// ledger is a kitty's derived figures.
type ledger struct {
	order   []uuid.UUID
	members map[uuid.UUID]*dk.Member
	inKitty map[uuid.UUID]bool // listed in kitty_members
	parts   dk.CashParts
	cash    int64
	pledged map[uuid.UUID]int64
	pending map[uuid.UUID]int64 // reported (unconfirmed) contributions
}

func (l *ledger) get(id uuid.UUID) *dk.Member {
	m, ok := l.members[id]
	if !ok {
		m = &dk.Member{UserID: id}
		l.members[id] = m
		l.order = append(l.order, id)
	}
	return m
}

func (l *ledger) list() []dk.Member {
	out := make([]dk.Member, 0, len(l.order))
	for _, id := range l.order {
		out = append(out, *l.members[id])
	}
	return out
}

func (l *ledger) net(id uuid.UUID) int64 {
	if m, ok := l.members[id]; ok {
		return m.Net()
	}
	return 0
}

// loadLedger derives a kitty's positions and cash on hand. exclude leaves
// one kitty expense out (to work out the cash available before it).
func loadLedger(ctx context.Context, tx pgx.Tx, k *kittyRow, exclude *uuid.UUID) (*ledger, error) {
	l := &ledger{members: map[uuid.UUID]*dk.Member{}, inKitty: map[uuid.UUID]bool{}, pledged: map[uuid.UUID]int64{}, pending: map[uuid.UUID]int64{}}
	rows, err := tx.Query(ctx, `select m.user_id, coalesce(gm.status <> 'active', true) from kitty_members m
		left join group_members gm on gm.group_id = m.group_id and gm.user_id = m.user_id
		where m.kitty_id = $1 order by m.joined_at, m.user_id`, k.ID)
	if err != nil {
		return nil, err
	}
	type mem struct {
		id   uuid.UUID
		left bool
	}
	ms, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (mem, error) {
		var m mem
		err := r.Scan(&m.id, &m.left)
		return m, err
	})
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		l.get(m.id).Left = m.left
		l.inKitty[m.id] = true
	}
	ex := uuid.Nil
	if exclude != nil {
		ex = *exclude
	}
	// One pass over every record kind: (kind, user, a, b, c).
	rows, err = tx.Query(ctx, `
		select 'c', contributor_user_id, coalesce(sum(amount_minor) filter (where status = 'confirmed'), 0)::bigint,
			coalesce(sum(amount_minor) filter (where status = 'reported'), 0)::bigint, 0::bigint
			from kitty_contributions where kitty_id = $1 group by contributor_user_id
		union all
		select 's', sh.user_id, sum(sh.share_minor)::bigint, 0, 0 from kitty_expense_shares sh
			join kitty_expenses ke on ke.expense_id = sh.expense_id
			join group_expenses e on e.id = ke.expense_id and e.payer_kitty_id = ke.kitty_id and e.status <> 'deleted'
			where ke.kitty_id = $1 and ke.expense_id <> $2 group by sh.user_id
		union all
		select 'x', coalesce(ke.advance_user_id, '00000000-0000-0000-0000-000000000000'::uuid), sum(ke.amount_minor)::bigint,
			sum(ke.advance_minor)::bigint, 0 from kitty_expenses ke
			join group_expenses e on e.id = ke.expense_id and e.payer_kitty_id = ke.kitty_id and e.status <> 'deleted'
			where ke.kitty_id = $1 and ke.expense_id <> $2 group by ke.advance_user_id
		union all
		select 'p', user_id, sum(amount_minor)::bigint, 0, 0 from kitty_pledges where kitty_id = $1 group by user_id
		union all
		select 'e:' || kind, user_id, sum(position_delta)::bigint, sum(advance_delta)::bigint, sum(cash_delta)::bigint
			from kitty_entries where kitty_id = $1 group by kind, user_id`, k.ID, ex)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var uid uuid.UUID
		var a, b, c int64
		if err := rows.Scan(&kind, &uid, &a, &b, &c); err != nil {
			return nil, err
		}
		switch {
		case kind == "c":
			l.get(uid).Contributed += a
			l.parts.Contributions += a
			if b != 0 {
				l.pending[uid] += b
			}
		case kind == "s":
			l.get(uid).Shares += a
		case kind == "x":
			l.parts.Expenses += a
			l.parts.Advances += b
			if b != 0 {
				l.get(uid).Advances += b
			}
		case kind == "p":
			l.pledged[uid] += a
		case strings.HasPrefix(kind, "e:"):
			m := l.get(uid)
			m.Adjustments += a
			m.Advances += b
			switch strings.TrimPrefix(kind, "e:") {
			case "discrepancy":
				l.parts.Discrepancies += c
			case "refund":
				l.parts.Refunds -= c
			case "top_up":
				l.parts.TopUps += c
			case "carry_in", "carry_out":
				l.parts.Carry += c
			default:
				l.parts.Other += c
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	l.cash = dk.Cash(l.list())
	if l.cash != l.parts.Total() {
		// Both views are sums of the same records; a difference means the
		// records are inconsistent, never a rounding question.
		return nil, apperr.Internal(errors.New("kitty ledger does not reconcile"))
	}
	return l, nil
}

// --------------------------------------------------------------- history

// event appends a history entry visible to every member.
func event(ctx context.Context, tx pgx.Tx, k *kittyRow, actor *uuid.UUID, kind string, subject *uuid.UUID, related *uuid.UUID, amount *int64,
	params map[string]any) error {
	if params == nil {
		params = map[string]any{}
	}
	_, err := tx.Exec(ctx, `insert into kitty_events (kitty_id, group_id, actor_user_id, kind, subject_user_id, related_id, amount_minor, params)
		values ($1,$2,$3,$4,$5,$6,$7,$8)`, k.ID, k.GroupID, actor, kind, subject, related, amount, params)
	return err
}

// record writes the audit event for a change.
func record(ctx context.Context, tx pgx.Tx, actor *uuid.UUID, k *kittyRow, entityType string, id uuid.UUID, action string, changes map[string]any) error {
	gid := k.GroupID
	kind := "user"
	if actor == nil {
		kind = "system"
	}
	return audit.Record(ctx, tx, audit.Event{UserID: actor, ActorUserID: actor, ActorKind: kind, GroupID: &gid, EntityType: entityType, EntityID: &id,
		Action: action, Changes: changes})
}

// entry appends a ledger entry (cash = position + advance by construction).
func entry(ctx context.Context, tx pgx.Tx, k *kittyRow, user uuid.UUID, kind string, pos, adv int64, ref entryRef, by *uuid.UUID) error {
	if pos == 0 && adv == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `insert into kitty_entries (kitty_id, group_id, user_id, kind, position_delta, advance_delta, cash_delta,
		discrepancy_id, settlement_id, move_id, related_kitty_id, created_by) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		k.ID, k.GroupID, user, kind, pos, adv, pos+adv, ref.discrepancy, ref.settlement, ref.move, ref.kitty, by)
	return err
}

type entryRef struct {
	discrepancy, settlement, move, kitty *uuid.UUID
}

// ---------------------------------------------------------- notifications

// Notification kinds (safe texts in jobs.go, spec §1.9).
const (
	NoticeAdded           = "kitty_added"
	NoticeAskedToHold     = "kitty_asked_to_hold"
	NoticeContribWaiting  = "kitty_contribution_waiting"
	NoticeContribOK       = "kitty_contribution_confirmed"
	NoticeContribDisputed = "kitty_contribution_disputed"
	NoticeLowBalance      = "kitty_low_balance"
	NoticeTopUp           = "kitty_top_up_requested"
	NoticeClosing         = "kitty_closing"
	NoticeClosed          = "kitty_closed"
	NoticeTreatDeclined   = "kitty_treat_declined"
	NoticeRuleNeeded      = "kitty_close_rule_needed"
	NoticeSettleResolved  = "kitty_settlement_resolved"
)

// EventNotify asks the worker to notify kitty members.
const EventNotify = "kitty.notify"

// notify queues a notification for recipients (never the actor).
func notify(ctx context.Context, tx pgx.Tx, k *kittyRow, actor *uuid.UUID, kind string, recipients []uuid.UUID) error {
	out := make([]uuid.UUID, 0, len(recipients))
	seen := map[uuid.UUID]bool{}
	for _, r := range recipients {
		if seen[r] || (actor != nil && *actor == r) {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil
	}
	gid := k.GroupID
	return outbox.Emit(ctx, tx, outbox.Event{Type: EventNotify, AggregateType: "kitty", AggregateID: k.ID, UserID: actor, GroupID: &gid,
		Payload: map[string]any{"kind": kind, "recipients": out}})
}

// memberIDs lists the kitty's members who are active in the group.
func memberIDs(ctx context.Context, tx pgx.Tx, k *kittyRow) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `select m.user_id from kitty_members m join group_members gm on gm.group_id = m.group_id and gm.user_id = m.user_id
		and gm.status = 'active' where m.kitty_id = $1 order by m.joined_at, m.user_id`, k.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// holderAndAdmins lists the holder and the group's admins.
func holderAndAdmins(ctx context.Context, tx pgx.Tx, k *kittyRow) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `select user_id from group_members where group_id = $1 and status = 'active' and role in ('owner','admin')`, k.GroupID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	return append([]uuid.UUID{k.Holder}, ids...), nil
}

// checkLowBalance sends the low-balance alert once when cash on hand drops
// below the alert level, and re-arms it when cash is back at or above it.
func checkLowBalance(ctx context.Context, tx pgx.Tx, k *kittyRow, cash int64, actor *uuid.UUID) error {
	if k.AlertLevel == nil || !k.open() {
		return nil
	}
	low := cash < *k.AlertLevel
	switch {
	case low && k.LowAlertedAt == nil:
		now := time.Now()
		k.LowAlertedAt = &now
		if _, err := tx.Exec(ctx, `update kitties set low_balance_alerted_at = now() where id = $1`, k.ID); err != nil {
			return err
		}
		amt := cash
		if err := event(ctx, tx, k, nil, "low_balance", nil, nil, &amt, nil); err != nil {
			return err
		}
		to, err := holderAndAdmins(ctx, tx, k)
		if err != nil {
			return err
		}
		return notify(ctx, tx, k, nil, NoticeLowBalance, to)
	case !low && k.LowAlertedAt != nil:
		k.LowAlertedAt = nil
		_, err := tx.Exec(ctx, `update kitties set low_balance_alerted_at = null where id = $1`, k.ID)
		return err
	}
	_ = actor
	return nil
}
