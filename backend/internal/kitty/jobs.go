package kitty

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	dk "montra/backend/internal/domain/kitty"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/outbox"
)

// Job types.
const (
	JobNotify = "kitty.notify" // safe notifications to kitty members
	JobSweep  = "kitty.sweep"  // closes due monthly periods; low-balance alerts
)

// Category is the notification category (preferences, quiet hours).
const Category = "kitty"

// notice is a safe text (spec §1.9): never an amount, a merchant or a note.
// %g is the group name and %k the kitty name, both cleaned with the
// text-safety rules. direct notices reach a member whatever their group
// notification level (they ask that person to act).
type notice struct {
	title, body string
	priority    string
	direct      bool
}

var notices = map[string]notice{
	NoticeAdded:           {"You've been added to a kitty in %g.", "Open the kitty to see your pledge.", "normal", false},
	NoticeAskedToHold:     {"You've been asked to hold a kitty in %g.", "Open the kitty to accept or decline.", "high", true},
	NoticeContribWaiting:  {"A contribution is waiting for your confirmation.", "Open the kitty to confirm it.", "high", true},
	NoticeContribOK:       {"Your kitty contribution was confirmed.", "Open the kitty to see it.", "normal", true},
	NoticeContribDisputed: {"Your kitty contribution was marked not received.", "Open the kitty to see what happened.", "high", true},
	// The holder and admins get the low-balance alert whatever their group
	// notification level (spec §1.9): it asks them to act.
	NoticeLowBalance:     {"%k is running low.", "Open the kitty to request a top-up.", "high", true},
	NoticeTopUp:          {"A top-up was requested for %k.", "Open the kitty to see your share.", "high", false},
	NoticeClosing:        {"%k is closing. Check your settle-up.", "Open the close plan to see your part.", "high", false},
	NoticeClosed:         {"%k is closed.", "Its history stays in the group.", "normal", false},
	NoticeTreatDeclined:  {"The treat for %k was declined.", "The holder or an admin will choose another close rule.", "high", false},
	NoticeRuleNeeded:     {"%k needs a close rule.", "Open the close plan to choose one.", "high", true},
	NoticeSettleResolved: {"A settle-up in %k was resolved.", "Someone deleted their account. Open the kitty to see what changed.", "high", false},
}

// Texts returns every notification text (for tests and docs).
func Texts() map[string][2]string {
	out := map[string][2]string{}
	for k, n := range notices {
		out[k] = [2]string{n.title, n.body}
	}
	return out
}

type notifyPayload struct {
	Kind       string      `json:"kind"`
	Recipients []uuid.UUID `json:"recipients"`
	KittyID    uuid.UUID   `json:"kitty_id"`
	ActorID    *uuid.UUID  `json:"actor_id,omitempty"`
	EventID    int64       `json:"event_id"`
}

// RegisterJobs registers kitty jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobNotify, func(ctx context.Context, j jobs.Job) error {
		var p notifyPayload
		if err := j.Decode(&p); err != nil || p.Kind == "" {
			return jobs.Permanent(err)
		}
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return deliver(ctx, tx, p) })
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(4))
	reg.Register(JobSweep, func(ctx context.Context, _ jobs.Job) error { return s.Sweep(ctx) },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
}

// OutboxRoutes maps kitty events to the notify job.
func OutboxRoutes(relay *outbox.Relay) {
	relay.On(EventNotify, func(e outbox.Stored) []jobs.Spec {
		var p notifyPayload
		if e.AggregateID == nil || json.Unmarshal(e.Payload, &p) != nil || p.Kind == "" || len(p.Recipients) == 0 {
			return nil
		}
		p.KittyID, p.ActorID, p.EventID = *e.AggregateID, e.UserID, e.ID
		return []jobs.Spec{{Type: JobNotify, Payload: p, DedupeKey: "kitty.notify:" + strconv.FormatInt(e.ID, 10)}}
	})
}

// deliver re-checks at send time that each recipient is still an active
// member of the group, honours their group notification level, and creates
// the notification. Deep links carry IDs only.
func deliver(ctx context.Context, tx pgx.Tx, p notifyPayload) error {
	n, ok := notices[p.Kind]
	if !ok {
		return nil
	}
	var groupID uuid.UUID
	var groupName, kittyName, groupStatus string
	err := tx.QueryRow(ctx, `select k.group_id, g.name, k.name, g.status from kitties k join groups g on g.id = k.group_id where k.id = $1`, p.KittyID).
		Scan(&groupID, &groupName, &kittyName, &groupStatus)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if groupStatus == "deleted" {
		return nil
	}
	title := strings.NewReplacer("%g", safeName(groupName, "your group"), "%k", safeName(kittyName, "A kitty")).Replace(n.title)
	link := "/groups/" + groupID.String() + "/kitties/" + p.KittyID.String()
	kid := p.KittyID
	for _, uid := range p.Recipients {
		if p.ActorID != nil && *p.ActorID == uid {
			continue
		}
		var level string
		err := tx.QueryRow(ctx, `select m.notification_level from group_members m join users u on u.id = m.user_id and u.status = 'active'
			where m.group_id = $1 and m.user_id = $2 and m.status = 'active'`, groupID, uid).Scan(&level)
		if err != nil {
			continue // no longer an active member (or account gone)
		}
		important := n.priority == "high"
		if !n.direct && (level == "none" || (level == "important" && !important)) {
			continue
		}
		gid := groupID
		if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: Category, EventType: p.Kind, Title: title,
			Body: n.body, DeepLink: link, EntityType: "kitty", EntityID: &kid, GroupID: &gid, Priority: n.priority,
			DedupeKey: "kitty:" + strconv.FormatInt(p.EventID, 10) + ":" + uid.String()}); err != nil {
			return err
		}
	}
	return nil
}

// Sweep closes monthly periods that ended (carry over or return, as the
// group chose) and keeps low-balance alerts in step, in bounded batches.
func (s *Service) Sweep(ctx context.Context) error {
	for i := 0; i < 50; i++ {
		var ids []uuid.UUID
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select k.id from kitties k join groups g on g.id = k.group_id
				where k.repeat = 'monthly' and k.state in ('collecting','active') and g.status = 'active'
				and k.period_end < (now() at time zone g.timezone)::date order by k.period_end, k.id limit 50`)
			if err != nil {
				return err
			}
			ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			return err
		})
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			break
		}
		for _, id := range ids {
			if err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return s.closePeriod(ctx, tx, id) }); err != nil {
				return err
			}
		}
	}
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+kittyCols+` from kitties k where k.state in ('collecting','active')
			and (k.alert_level_minor is not null or k.low_balance_alerted_at is not null) order by k.id limit 2000`)
		if err != nil {
			return err
		}
		ks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*kittyRow, error) { return scanKitty(r) })
		if err != nil {
			return err
		}
		for _, k := range ks {
			l, err := loadLedger(ctx, tx, k, nil)
			if err != nil {
				return err
			}
			if err := checkLowBalance(ctx, tx, k, l.cash, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

// closePeriod ends one monthly period: the next period starts collecting
// with the same members, pledges and holder; reported contributions and a
// pending handover move on or are cancelled; the leftover is carried over
// or returned (a by-usage close plan).
func (s *Service) closePeriod(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	k, err := loadKitty(ctx, tx, id, true)
	if err != nil {
		return err
	}
	if k.Repeat != "monthly" || !k.open() || k.PeriodEnd == nil {
		return nil
	}
	nk, err := s.nextPeriod(ctx, tx, k)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update kitty_contributions set kitty_id = $2, version = version + 1 where kitty_id = $1 and status = 'reported'`, k.ID, nk.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update kitty_handovers set status = 'cancelled', decided_at = now(), version = version + 1 where kitty_id = $1 and status = 'pending'`,
		k.ID); err != nil {
		return err
	}
	if err := event(ctx, tx, k, nil, "period_closed", nil, &nk.ID, nil, map[string]any{"leftover": k.RepeatLeftover}); err != nil {
		return err
	}
	if k.RepeatLeftover == "carry_over" {
		l, err := loadLedger(ctx, tx, k, nil)
		if err != nil {
			return err
		}
		return s.startCloseCarry(ctx, tx, k, nk, l)
	}
	return s.startClose(ctx, tx, nil, k, closeChoice{rule: dk.RuleByUsage})
}

// nextPeriod starts the period after k's (monthly kitties): it collects at
// once with the same members, initial pledges, holder and holder account.
func (s *Service) nextPeriod(ctx context.Context, tx pgx.Tx, k *kittyRow) (*kittyRow, error) {
	if k.Repeat != "monthly" || k.PeriodEnd == nil {
		return nil, apperr.FieldError("body.rollover_target_kitty_id", "Choose the kitty to roll the leftover into.")
	}
	start := k.PeriodEnd.AddDate(0, 0, 1)
	end := lastOfMonth(start)
	next := uuid.New()
	if _, err := tx.Exec(ctx, `insert into kitties (id, group_id, created_by, name, currency, holder_user_id, holder_accepted_at, state, pledge_method,
		alert_level_minor, close_rule, unexplained_treatment, top_up_basis, repeat, repeat_leftover, series_id, period_number, period_start, period_end,
		previous_kitty_id, started_at)
		select $2, group_id, created_by, name, currency, holder_user_id, now(), 'collecting', pledge_method, alert_level_minor, close_rule,
			unexplained_treatment, top_up_basis, repeat, repeat_leftover, series_id, period_number + 1, $3, $4, id, now() from kitties where id = $1`,
		k.ID, next, start, end); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into kitty_members (kitty_id, group_id, user_id, pledge_shares)
		select $2, m.group_id, m.user_id, m.pledge_shares from kitty_members m join group_members gm on gm.group_id = m.group_id and gm.user_id = m.user_id
		and gm.status = 'active' where m.kitty_id = $1`, k.ID, next); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into kitty_pledges (kitty_id, group_id, user_id, kind, amount_minor)
		select $2, p.group_id, p.user_id, 'initial', p.amount_minor from kitty_pledges p join kitty_members m on m.kitty_id = $2 and m.user_id = p.user_id
		where p.kitty_id = $1 and p.kind = 'initial'`, k.ID, next); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into kitty_holder_accounts (kitty_id, user_id, account_id)
		select $2, user_id, account_id from kitty_holder_accounts where kitty_id = $1 on conflict do nothing`, k.ID, next); err != nil {
		return nil, err
	}
	nk, err := loadKitty(ctx, tx, next, true)
	if err != nil {
		return nil, err
	}
	if err := event(ctx, tx, nk, nil, "period_started", nil, &k.ID, nil, map[string]any{"period_number": nk.PeriodNumber}); err != nil {
		return nil, err
	}
	return nk, nil
}

// startCloseCarry closes a period by rolling it over into the next one.
func (s *Service) startCloseCarry(ctx context.Context, tx pgx.Tx, k, next *kittyRow, l *ledger) error {
	p, err := planFor(k, l, dk.RuleRollOver)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(storedPlan{Plan: p, At: s.now().UTC()})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update kitties set state = 'closing', closing_at = now(), close_plan = $2, rollover_target_kitty_id = $3, version = version + 1
		where id = $1`, k.ID, raw, next.ID); err != nil {
		return err
	}
	k.State, k.ClosePlan, k.CloseRule = StateClosing, raw, dk.RuleRollOver
	return s.carry(ctx, tx, nil, k, next, l)
}
