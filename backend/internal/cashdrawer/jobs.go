package cashdrawer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/cashcount"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/jobs"
)

// Job types (scheduled hourly, docs/BACKGROUND_JOBS.md).
const (
	JobReminders      = "cash_drawer.reminders"       // "Time to count your cash" at the chosen frequency
	JobEnvelopeResets = "cash_drawer.envelope_resets" // monthly envelope resets
)

// Notification identity of the count reminder. The text never carries an
// amount or an account name; the deep link carries the account id only.
const (
	NotificationCategory  = "recurring"
	NotificationEventType = "cash_count_due"
	reminderTitle         = "Time to count your cash"
	reminderBody          = "Open Cash Drawer to count it and keep your cash balance right."
)

// RegisterJobs registers the Cash Drawer jobs (worker, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { return s.Reminders(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
	reg.Register(JobEnvelopeResets, func(ctx context.Context, _ jobs.Job) error { return s.EnvelopeResets(ctx) },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
}

// maxPerRun bounds one run (the next run continues).
const maxPerRun = 5000

// Reminders sends each due count reminder once: when a period has passed
// since the later of the last count and the moment reminders were turned
// on, and nothing was sent for that due time yet. Only active cash
// accounts of active users are reminded.
func (s *Service) Reminders(ctx context.Context) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select st.account_id, st.user_id, st.reminder_frequency, st.reminder_set_at, st.last_reminded_at,
				(select max(c.counted_at) from cash_counts c where c.account_id = st.account_id and c.envelope_id is null)
			from cash_drawer_settings st join financial_accounts a on a.id = st.account_id join users u on u.id = st.user_id
			where st.reminder_frequency <> 'off' and a.status = 'active' and a.account_type = 'cash' and u.status = 'active'
			order by st.account_id limit $1`, maxPerRun)
		if err != nil {
			return err
		}
		type due struct {
			account, user uuid.UUID
			freq          string
			setAt, sent   *time.Time
			counted       *time.Time
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
			var d due
			err := r.Scan(&d.account, &d.user, &d.freq, &d.setAt, &d.sent, &d.counted)
			return d, err
		})
		if err != nil {
			return err
		}
		now := s.now()
		sent := 0
		for _, d := range list {
			next := NextReminder(d.freq, d.counted, d.setAt)
			if next == nil || now.Before(*next) || (d.sent != nil && !d.sent.Before(*next)) {
				continue
			}
			id := d.account
			if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: d.user, Category: NotificationCategory,
				EventType: NotificationEventType, Title: reminderTitle, Body: reminderBody, DeepLink: "/accounts/" + id.String() + "/cash",
				EntityType: "account", EntityID: &id, DedupeKey: "cash_count_due:" + id.String() + ":" + next.UTC().Format(time.RFC3339)}); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update cash_drawer_settings set last_reminded_at = $2 where account_id = $1`, id, now); err != nil {
				return err
			}
			sent++
		}
		if sent > 0 {
			slog.InfoContext(ctx, "cash count reminders sent", slog.Int("count", sent))
		}
		return nil
	})
}

// EnvelopeResets runs the monthly reset of envelopes that ask for one, once
// per month (the person's month start): every leftover stays or returns to
// Unassigned first, then the envelopes are filled from Unassigned by their
// targets (never pushing Unassigned below zero). Moves are keyed by envelope,
// reason and month, so a retry never moves money twice.
//
// Only envelopes that may be due are considered (last reset before the
// latest month any time zone is in), least recently reset first, so a
// run bounded by maxPerRun never starves the same accounts. Each account
// resets in its own transaction; one that fails is logged and retried by
// the next run without holding back the others.
func (s *Service) EnvelopeResets(ctx context.Context) error {
	var accounts []uuid.UUID
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select e.account_id from cash_envelopes e join financial_accounts a on a.id = e.account_id
			where e.status = 'active' and e.reset_monthly and a.status = 'active' and a.account_type = 'cash'
			  and (e.last_reset_period is null or e.last_reset_period < to_char($2::timestamptz at time zone 'UTC' + interval '14 hours', 'YYYY-MM'))
			group by e.account_id order by min(coalesce(e.last_reset_period, '')), e.account_id limit $1`, maxPerRun, s.now())
		if err != nil {
			return err
		}
		accounts, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	if err != nil {
		return err
	}
	var failed []error
	for _, id := range accounts {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return s.resetAccount(ctx, tx, id) }); err != nil {
			slog.ErrorContext(ctx, "cash envelope reset failed", slog.String("account_id", id.String()), slog.Any("error", err))
			failed = append(failed, err)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("cash envelope resets: %d of %d accounts failed: %w", len(failed), len(accounts), errors.Join(failed...))
	}
	return nil
}

func (s *Service) resetAccount(ctx context.Context, tx pgx.Tx, accountID uuid.UUID) error {
	var a cashAccount
	var uid uuid.UUID
	if err := tx.QueryRow(ctx, `select id, name, currency, status, user_id from financial_accounts where id = $1 for update`, accountID).
		Scan(&a.ID, &a.Name, &a.Currency, &a.Status, &uid); err != nil {
		return err
	}
	if a.Status != "active" { // archived or closed since it was picked
		return nil
	}
	period, err := currentPeriod(ctx, tx, uid, s.now())
	if err != nil {
		return err
	}
	_, envs, unassigned, err := board(ctx, tx, &a, false)
	if err != nil {
		return err
	}
	// Every leftover returns to Unassigned before any envelope is filled, so
	// an envelope's fill never depends on the board order (an envelope
	// listed first can use what one listed later gives back).
	var due []envRow
	for _, e := range envs {
		if e.Status == "active" && e.ResetMonthly && (e.period == nil || *e.period < period) {
			due = append(due, e)
		}
	}
	var returned, filled int64
	for i, e := range due {
		plan, err := cashcount.PlanReset(e.balance, 0, unassigned, e.ResetLeftover)
		if err != nil {
			return err
		}
		if plan.Return > 0 {
			if _, err := tx.Exec(ctx, `insert into cash_envelope_moves (user_id, account_id, from_envelope_id, amount_minor, reason, reset_period)
				values ($1,$2,$3,$4,'reset_return',$5) on conflict do nothing`, uid, a.ID, e.ID, plan.Return, period); err != nil {
				return err
			}
			unassigned += plan.Return
			returned += plan.Return
			due[i].balance -= plan.Return
		}
	}
	for _, e := range due {
		var target int64
		if e.target != nil {
			target = *e.target
		}
		plan, err := cashcount.PlanReset(e.balance, target, unassigned, e.ResetLeftover)
		if err != nil {
			return err
		}
		if plan.Fill > 0 {
			if _, err := tx.Exec(ctx, `insert into cash_envelope_moves (user_id, account_id, to_envelope_id, amount_minor, reason, reset_period)
				values ($1,$2,$3,$4,'reset_fill',$5) on conflict do nothing`, uid, a.ID, e.ID, plan.Fill, period); err != nil {
				return err
			}
			unassigned -= plan.Fill
			filled += plan.Fill
		}
		if _, err := tx.Exec(ctx, `update cash_envelopes set last_reset_period = $2 where id = $1`, e.ID, period); err != nil {
			return err
		}
	}
	reset := len(due)
	if reset == 0 {
		return nil
	}
	// The reset moves money between envelopes (not transactions): audited
	// like the person's own moves, with the system as the actor.
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorKind: "system", EntityType: "cash_drawer", EntityID: &a.ID, Action: "envelopes_reset",
		Changes: map[string]any{"period": period, "envelopes": reset, "returned_minor": returned, "filled_minor": filled}})
}
