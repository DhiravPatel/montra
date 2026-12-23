package renewals

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
)

// JobReminders sends the renewal reminders (scheduled hourly,
// docs/BACKGROUND_JOBS.md).
const JobReminders = "renewals.reminders"

// Category is the notification category (preferences, quiet hours).
const Category = "renewals"

// Safe notification texts: never the label, the holder or any part of the
// number; the deep link carries the document ID only.
const (
	bodyRemind = "Open Renewals to see which one and note where to renew it."

	reminderBatch   = 500
	maxReminderScan = 200000 // documents per run, in batches of reminderBatch
	// lookAhead bounds the scan: the furthest a reminder can come
	// (the largest remind_days_before) and the latest an expired one may
	// still go out.
	lookAhead = 180
)

func reminderTitle(kind string, daysLeft int) string {
	switch kind {
	case RemindExpired:
		if daysLeft == 0 {
			return "A document expires today."
		}
		return "A document has expired."
	case Remind7, RemindSoon:
		if daysLeft == 1 {
			return "A document expires tomorrow."
		}
		return "A document expires in " + strconv.Itoa(daysLeft) + " days."
	}
	return "A document is due for renewal."
}

// RegisterJobs registers the Renewals jobs (worker, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { return s.Reminders(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
}

type reminderRow struct {
	id, user   uuid.UUID
	expires    time.Time
	remindDays int
	tz         string
}

// Reminders sends each due reminder exactly once per expiry date, on the
// person's own calendar (DueReminder has the windows). A reminder is sent
// only when its marker row is inserted. Documents that are archived or
// have reminders off, and people who are not active, get none. It walks
// the documents whose expiry date is near, in (expires_on, id) order in
// bounded batches (a keyset cursor), one transaction per batch.
func (s *Service) Reminders(ctx context.Context) error {
	now := s.now().UTC()
	// A day of slack either side covers every time zone.
	lo := now.AddDate(0, 0, -expiredGraceDays-1).Format("2006-01-02")
	hi := now.AddDate(0, 0, lookAhead+1).Format("2006-01-02")
	afterDate, afterID := lo, uuid.Nil
	for seen := 0; seen < maxReminderScan; {
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < 20*time.Second {
			return nil
		}
		var n int
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select d.id, d.user_id, d.expires_on, d.remind_days_before, pr.timezone
				from renewal_documents d join users u on u.id = d.user_id join user_preferences pr on pr.user_id = d.user_id
				where d.archived_at is null and d.reminders_on and u.status = 'active'
				  and (d.expires_on, d.id) > ($1::date, $2) and d.expires_on <= $3::date
				order by d.expires_on, d.id limit $4`, afterDate, afterID, hi, reminderBatch)
			if err != nil {
				return err
			}
			list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (reminderRow, error) {
				var x reminderRow
				err := r.Scan(&x.id, &x.user, &x.expires, &x.remindDays, &x.tz)
				return x, err
			})
			if err != nil {
				return err
			}
			n = len(list)
			for i := range list {
				if err := s.remindDocument(ctx, tx, &list[i]); err != nil {
					return err
				}
			}
			if n > 0 {
				afterDate, afterID = dateStr(list[n-1].expires), list[n-1].id
			}
			return nil
		})
		if err != nil {
			return database.MapError(err)
		}
		seen += n
		if n < reminderBatch {
			return nil
		}
	}
	return nil
}

func (s *Service) remindDocument(ctx context.Context, tx pgx.Tx, x *reminderRow) error {
	loc, err := time.LoadLocation(x.tz)
	if err != nil {
		loc = time.UTC
	}
	today := s.today(loc)
	kind := DueReminder(x.expires, today, x.remindDays)
	if kind == "" {
		return nil
	}
	dueKey := dateStr(x.expires)
	tag, err := tx.Exec(ctx, `insert into renewal_reminders (user_id, document_id, kind, due_key) values ($1,$2,$3,$4) on conflict do nothing`,
		x.user, x.id, kind, x.expires)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: x.user, Category: Category, EventType: kind,
		Title: reminderTitle(kind, DaysBetween(today, x.expires)), Body: bodyRemind, DeepLink: "/renewals/" + x.id.String(),
		EntityType: "renewal_document", EntityID: &x.id, DedupeKey: "renewals:" + kind + ":" + x.id.String() + ":" + dueKey})
	return database.MapError(err)
}
