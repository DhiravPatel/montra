package giftregister

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/giftcalc"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/outbox"
)

// Job types.
const (
	// JobReminders (hourly) tells register owners about events 3 days
	// away (their local date), once per event date.
	JobReminders = "gift_register.reminders"
	// JobEvaluateSeasons re-evaluates a register's season alerts (outbox,
	// coalesced).
	JobEvaluateSeasons = "gift_register.evaluate_seasons"
	// JobNotifyInvite tells an invited friend (outbox).
	JobNotifyInvite = "gift_register.notify_invite"
	// JobNotifyInviteAnswer tells the owner their invitation was accepted or
	// declined (outbox).
	JobNotifyInviteAnswer = "gift_register.notify_invite_answer"
)

// NotificationCategory is the preference category of every Gift Register
// notification.
const NotificationCategory = "gift_register"

// Notification texts (docs/PENDING_FEATURE.md §3.8): no names, no amounts;
// deep links carry IDs only.
const (
	TitleEventSoon    = "An event in your gift register is in 3 days."
	TitleSeason80     = "Your gift season budget is 80 % used."
	TitleSeason100    = "Your gift season budget is fully used."
	TitleInvite       = "You're invited to co-edit a gift register."
	TitleInviteAccept = "Your gift register invitation was accepted."
	TitleInviteDecl   = "Your gift register invitation was declined."
	bodyOpenRegister  = "Open the gift register to see it."
	bodyAnswerInvite  = "Open Gifts to accept or decline."
	reminderDaysAhead = 3
	scanBatch         = 1000
)

// RegisterJobs registers the Gift Register jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { return s.Reminders(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
	reg.Register(JobEvaluateSeasons, func(ctx context.Context, j jobs.Job) error {
		var p struct {
			RegisterID uuid.UUID `json:"register_id"`
		}
		if err := j.Decode(&p); err != nil {
			return jobs.Permanent(err)
		}
		return s.EvaluateSeasons(ctx, p.RegisterID)
	}, jobs.WithTimeout(2*time.Minute), jobs.WithConcurrency(2))
	reg.Register(JobNotifyInvite, func(ctx context.Context, j jobs.Job) error {
		var p struct {
			InvitationID uuid.UUID `json:"invitation_id"`
		}
		if err := j.Decode(&p); err != nil {
			return jobs.Permanent(err)
		}
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return notifyInvite(ctx, tx, p.InvitationID) })
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(2))
	reg.Register(JobNotifyInviteAnswer, func(ctx context.Context, j jobs.Job) error {
		var p struct {
			InvitationID uuid.UUID `json:"invitation_id"`
		}
		if err := j.Decode(&p); err != nil {
			return jobs.Permanent(err)
		}
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return notifyInviteAnswer(ctx, tx, p.InvitationID) })
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(2))
}

// OutboxRoutes maps Gift Register events to jobs.
func OutboxRoutes(relay *outbox.Relay) {
	relay.On(EventChanged, func(e outbox.Stored) []jobs.Spec {
		var p struct {
			RegisterID uuid.UUID `json:"register_id"`
		}
		if json.Unmarshal(e.Payload, &p) != nil || p.RegisterID == uuid.Nil {
			return nil
		}
		return []jobs.Spec{{Type: JobEvaluateSeasons, UserID: e.UserID, Payload: map[string]any{"register_id": p.RegisterID},
			RunAfter: time.Now().Add(5 * time.Second), CoalesceQueued: true}}
	})
	for event, job := range map[string]string{EventInvited: JobNotifyInvite, EventInvitationAnswered: JobNotifyInviteAnswer} {
		relay.On(event, func(e outbox.Stored) []jobs.Spec {
			var p struct {
				InvitationID uuid.UUID `json:"invitation_id"`
			}
			if json.Unmarshal(e.Payload, &p) != nil || p.InvitationID == uuid.Nil {
				return nil
			}
			return []jobs.Spec{{Type: job, UserID: e.UserID, Payload: map[string]any{"invitation_id": p.InvitationID},
				DedupeKey: job + ":" + strconv.FormatInt(e.ID, 10)}}
		})
	}
}

// notifyInvite tells the invited friend, while the invitation is still
// pending (no names, no amounts).
func notifyInvite(ctx context.Context, tx pgx.Tx, invitationID uuid.UUID) error {
	var invitee uuid.UUID
	err := tx.QueryRow(ctx, `select i.invitee_user_id from gift_register_invitations i join users u on u.id = i.invitee_user_id
		where i.id = $1 and i.status = 'pending' and u.status = 'active'
		  and not montra.is_blocked_between(i.invitee_user_id, coalesce(i.invited_by, i.invitee_user_id))`, invitationID).Scan(&invitee)
	if database.IsNoRows(err) {
		return nil // answered, withdrawn or gone meanwhile
	}
	if err != nil {
		return err
	}
	id := invitationID
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: invitee, Category: NotificationCategory,
		EventType: "gift_register_co_editor_invited", Title: TitleInvite, Body: bodyAnswerInvite, DeepLink: "/gifts/invitations",
		EntityType: "gift_register_invitation", EntityID: &id, DedupeKey: "gift_register_invite:" + id.String()})
	return err
}

// notifyInviteAnswer tells the owner their invitation was accepted or
// declined (no names).
func notifyInviteAnswer(ctx context.Context, tx pgx.Tx, invitationID uuid.UUID) error {
	var owner, registerID uuid.UUID
	var status string
	err := tx.QueryRow(ctx, `select r.owner_user_id, r.id, i.status from gift_register_invitations i join gift_registers r on r.id = i.register_id
		join users u on u.id = r.owner_user_id where i.id = $1 and i.status in ('accepted','declined') and u.status = 'active'`,
		invitationID).Scan(&owner, &registerID, &status)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	title := TitleInviteAccept
	if status == InviteDeclined {
		title = TitleInviteDecl
	}
	rid := registerID
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: owner, Category: NotificationCategory,
		EventType: "gift_register_invitation_" + status, Title: title, Body: bodyOpenRegister, DeepLink: "/gifts/settings",
		EntityType: "gift_register", EntityID: &rid, DedupeKey: "gift_register_invite_answer:" + invitationID.String()})
	return err
}

// Reminders tells each register owner (never the co-editor) about events
// 3 days away in their own time zone, once per event date. The text names
// no family, event or amount.
func (s *Service) Reminders(ctx context.Context) error {
	now := s.now()
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		// Candidates span every time zone (UTC date + 2..4); each is checked
		// against the owner's own local date.
		rows, err := tx.Query(ctx, `select e.id, e.event_date, r.owner_user_id, coalesce(p.timezone, 'UTC') from gift_events e
			join gift_registers r on r.id = e.register_id join users u on u.id = r.owner_user_id
			left join user_preferences p on p.user_id = r.owner_user_id
			where e.event_date between ($1::timestamptz at time zone 'UTC')::date + 2 and ($1::timestamptz at time zone 'UTC')::date + 4
			  and e.reminder_notified_for is distinct from e.event_date and u.status = 'active'
			order by e.event_date limit $2`, now, scanBatch)
		if err != nil {
			return err
		}
		type due struct {
			id, owner uuid.UUID
			date      time.Time
			tz        string
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
			var d due
			err := r.Scan(&d.id, &d.date, &d.owner, &d.tz)
			return d, err
		})
		if err != nil {
			return err
		}
		for _, d := range list {
			loc, err := time.LoadLocation(d.tz)
			if err != nil {
				loc = time.UTC
			}
			l := now.In(loc)
			local := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
			if !local.AddDate(0, 0, reminderDaysAhead).Equal(d.date) {
				continue
			}
			if _, err := tx.Exec(ctx, `update gift_events set reminder_notified_for = event_date where id = $1`, d.id); err != nil {
				return err
			}
			id := d.id
			if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: d.owner, Category: NotificationCategory,
				EventType: "gift_event_soon", Title: TitleEventSoon, Body: bodyOpenRegister, DeepLink: "/gifts/events/" + id.String(),
				EntityType: "gift_event", EntityID: &id, DedupeKey: "gift_event_soon:" + id.String() + ":" + dateStr(d.date)}); err != nil {
				return err
			}
		}
		return nil
	})
}

// EvaluateSeasons raises the 80 % and 100 % alerts of a register's seasons
// as budget alerts (docs/DECISIONS.md ADR-057): one row per person who can
// open the register (the owner and the co-editor), once per season,
// currency and level, so they appear in GET /budget-alerts and the
// dashboard alerts card and are snoozed and dismissed like any budget
// alert. Only the owner is notified (§3.8), unless they snoozed the
// season's alerts. Levels no longer reached are cleared, so they can be
// raised again later; rows of someone who can no longer open the register
// are removed.
func (s *Service) EvaluateSeasons(ctx context.Context, registerID uuid.UUID) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		var owner uuid.UUID
		var co *uuid.UUID
		var active bool
		err := tx.QueryRow(ctx, `select r.owner_user_id, u.status = 'active',
			case when c.status = 'active' and not montra.is_blocked_between(r.owner_user_id, r.co_editor_user_id) then r.co_editor_user_id end
			from gift_registers r join users u on u.id = r.owner_user_id left join users c on c.id = r.co_editor_user_id
			where r.id = $1`, registerID).Scan(&owner, &active, &co)
		if database.IsNoRows(err) || (err == nil && !active) {
			return nil
		}
		if err != nil {
			return err
		}
		recipients := []uuid.UUID{owner}
		if co != nil {
			recipients = append(recipients, *co)
		}
		if _, err := tx.Exec(ctx, `delete from budget_alerts a using gift_seasons s where a.gift_season_id = s.id and s.register_id = $1
			and a.user_id <> all($2::uuid[])`, registerID, recipients); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select id, starts_on, ends_on from gift_seasons where register_id = $1`, registerID)
		if err != nil {
			return err
		}
		type season struct {
			id         uuid.UUID
			start, end time.Time
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (season, error) {
			var x season
			err := r.Scan(&x.id, &x.start, &x.end)
			return x, err
		})
		if err != nil {
			return err
		}
		for _, x := range list {
			if err := s.evaluateSeason(ctx, tx, registerID, owner, recipients, x.id, x.start, x.end); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) evaluateSeason(ctx context.Context, tx pgx.Tx, registerID, owner uuid.UUID, recipients []uuid.UUID, id uuid.UUID,
	start, end time.Time) error {
	us, _, err := usage(ctx, tx, registerID, id, start, end)
	if err != nil {
		return err
	}
	if err := clearStaleAlerts(ctx, tx, id, us); err != nil {
		return err
	}
	for _, u := range us {
		for _, t := range u.Reached {
			for _, uid := range recipients {
				var alertID uuid.UUID
				err := tx.QueryRow(ctx, `insert into budget_alerts (gift_season_id, user_id, period_start, kind, threshold, spent_minor, limit_minor, currency)
					values ($1,$2,$3,'threshold',$4,$5,$6,$7)
					on conflict (gift_season_id, user_id, currency, threshold) where gift_season_id is not null do nothing returning id`,
					id, uid, start, t, u.UsedMinor, u.BudgetMinor, u.Currency).Scan(&alertID)
				if database.IsNoRows(err) {
					continue // raised before
				}
				if err != nil {
					return err
				}
				if uid != owner {
					continue // the co-editor sees it in their alerts; only the owner is notified
				}
				// A snoozed season stays quiet, as a snoozed budget does (the
				// service clock decides whether the snooze is still on).
				var snoozed bool
				if err := tx.QueryRow(ctx, `select exists (select 1 from budget_alerts where gift_season_id = $1 and user_id = $2 and status = 'snoozed'
					and snoozed_until > $3)`, id, uid, s.now()).Scan(&snoozed); err != nil {
					return err
				}
				if snoozed {
					continue
				}
				title := TitleSeason80
				if t >= 100 {
					title = TitleSeason100
				}
				sid := id
				if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: NotificationCategory,
					EventType: "gift_season_" + strconv.Itoa(int(t)), Title: title, Body: bodyOpenRegister, DeepLink: "/gifts/seasons/" + sid.String(),
					EntityType: "gift_season", EntityID: &sid, Priority: map[bool]string{true: "high", false: "normal"}[t >= 100],
					DedupeKey: "gift_season_alert:" + alertID.String()}); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `update budget_alerts set notified_at = now() where id = $1`, alertID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// clearStaleAlerts removes a season's alerts whose level is no longer
// reached (or whose currency has no budget any more), so they can be raised
// again. Under RLS (an API request) it reaches the caller's own rows; the
// worker's next evaluation clears everyone's.
func clearStaleAlerts(ctx context.Context, tx pgx.Tx, seasonID uuid.UUID, us []giftcalc.Usage) error {
	for _, u := range us {
		reached := map[int16]bool{}
		for _, t := range u.Reached {
			reached[t] = true
		}
		for _, t := range giftcalc.Thresholds {
			if reached[t] {
				continue
			}
			if _, err := tx.Exec(ctx, `delete from budget_alerts where gift_season_id = $1 and currency = $2 and threshold = $3`,
				seasonID, u.Currency, t); err != nil {
				return err
			}
		}
	}
	_, err := tx.Exec(ctx, `delete from budget_alerts a where a.gift_season_id = $1
		and not exists (select 1 from gift_season_budgets b where b.season_id = a.gift_season_id and b.currency = a.currency)`, seasonID)
	return err
}
