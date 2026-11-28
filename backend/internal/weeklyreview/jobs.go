package weeklyreview

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/reviewcalc"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
)

// JobReminders sends the optional weekly reminder (scheduled every 15
// minutes, docs/BACKGROUND_JOBS.md) and removes old task marks.
const JobReminders = "weekly_review.reminders"

// Category is the notification category (preferences, quiet hours).
const Category = "weekly_review"

// EventReady is the reminder's notification kind.
const EventReady = "review_ready"

// Safe notification texts (docs/WAVE4_FEATURES.md §6): no counts, amounts
// or names; the deep link carries no values.
const (
	textReady = "Your weekly review is ready"
	bodyReady = "Open it when you have a few minutes."
	linkReady = "/review"
)

const (
	reminderBatch     = 500
	maxRemindersRun   = 20000
	markRetentionDays = 70
)

// RegisterJobs registers the reminder job (worker, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { _, err := s.Reminders(ctx); return err },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
}

type reminderUser struct {
	id        uuid.UUID
	tz        string
	weekStart time.Weekday
	reminder  reviewcalc.Reminder
	last      *time.Time
}

// Reminders sends "Your weekly review is ready" to everyone whose reminder
// is due now (their chosen weekday, at or after their chosen local time,
// until that day ends) and who has not had one for the current week and
// has not finished it yet: at most one per person per week. It walks
// people in id order in bounded batches (one person's failure never blocks
// the others) and reports how many reminders it sent.
func (s *Service) Reminders(ctx context.Context) (int, error) {
	sent, seen := 0, 0
	after := uuid.Nil
	now := s.now()
	for seen < maxRemindersRun {
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < 30*time.Second {
			break
		}
		var users []reminderUser
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select st.user_id, p.timezone, p.week_start, st.reminder_weekday, st.reminder_minute, st.last_reminded_week
				from weekly_review_settings st join users u on u.id = st.user_id join user_preferences p on p.user_id = st.user_id
				where st.reminder_enabled and u.status = 'active' and st.user_id > $1 order by st.user_id limit $2`, after, reminderBatch)
			if err != nil {
				return err
			}
			users, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (reminderUser, error) {
				var u reminderUser
				var ws, wd, minute int16
				err := r.Scan(&u.id, &u.tz, &ws, &wd, &minute, &u.last)
				u.weekStart, u.reminder = time.Weekday(ws), reviewcalc.Reminder{Weekday: time.Weekday(wd), Minute: int(minute)}
				return u, err
			})
			return err
		})
		if err != nil {
			return sent, err
		}
		if len(users) == 0 {
			break
		}
		for _, u := range users {
			seen++
			ok, err := s.remind(ctx, u, now)
			if err != nil {
				slog.ErrorContext(ctx, "weekly review: reminder failed", "user_id", u.id, "error", err)
				continue
			}
			if ok {
				sent++
			}
		}
		after = users[len(users)-1].id
	}
	// Task marks are only needed for the current week.
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `delete from weekly_review_task_marks where week_start < ($1::timestamptz at time zone 'UTC')::date - $2::int`,
			now, markRetentionDays)
		return err
	})
	return sent, err
}

// remind sends one person's reminder when it is due.
func (s *Service) remind(ctx context.Context, u reminderUser, now time.Time) (bool, error) {
	loc, err := time.LoadLocation(u.tz)
	if err != nil {
		loc = time.UTC
	}
	if !reviewcalc.ReminderDue(now, loc, u.reminder) {
		return false, nil
	}
	w := reviewcalc.Current(now, loc, u.weekStart)
	if u.last != nil && !u.last.Before(w.Start) {
		return false, nil // already sent for this week
	}
	sent := false
	err = s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		// Re-check under the row lock so overlapping runs never send twice.
		var last *time.Time
		var enabled bool
		if err := tx.QueryRow(ctx, `select reminder_enabled, last_reminded_week from weekly_review_settings where user_id = $1 for update`, u.id).
			Scan(&enabled, &last); err != nil {
			return err
		}
		if !enabled || (last != nil && !last.Before(w.Start)) {
			return nil
		}
		fs, err := loadFinished(ctx, tx, u.id)
		if err != nil {
			return err
		}
		if reviewcalc.IsFinished(finishedStarts(fs), w, u.weekStart) {
			return nil // nothing to remind about
		}
		if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: u.id, Category: Category, EventType: EventReady,
			Title: textReady, Body: bodyReady, DeepLink: linkReady, EntityType: "weekly_review",
			DedupeKey: "weekly_review:" + EventReady + ":" + dateStr(w.Start)}); err != nil {
			return database.MapError(err)
		}
		if _, err := tx.Exec(ctx, `update weekly_review_settings set last_reminded_week = $2, last_reminded_at = now() where user_id = $1`,
			u.id, w.Start); err != nil {
			return err
		}
		sent = true
		return nil
	})
	return sent, err
}
