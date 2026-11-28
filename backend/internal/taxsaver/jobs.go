package taxsaver

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/taxcalc"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
)

// Job types.
const (
	JobReminders = "tax_saver.reminders" // "Time to gather your investment proofs." in December and January (hourly)
)

// Category is the notification category (preferences, quiet hours).
const Category = "tax_saver"

// Reminder texts (spec §6.2): safe, with no amounts or names. The deep link
// carries no IDs at all.
const (
	ReminderTitle = "Time to gather your investment proofs."
	ReminderBody  = "Open Tax Saver to see your deductions and attach proofs."
	ReminderEvent = "tax_saver_proofs_reminder"
	reminderLink  = "/tax-saver"
)

// reminderHour: the reminder is sent from this hour of the person's day.
const reminderHour = 9

// RegisterJobs registers the Tax Saver jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { return s.Reminders(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
}

// Reminders sends "Time to gather your investment proofs." once in December
// and once in January of each financial year (durable sent-markers in
// tax_saver_reminders), from 9:00 in each person's time zone, to active
// people who use the Tax Saver and have not turned the reminder off.
func (s *Service) Reminders(ctx context.Context) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		type person struct {
			uid uuid.UUID
			tz  string
		}
		rows, err := tx.Query(ctx, `select st.user_id, p.timezone from tax_saver_settings st join users u on u.id = st.user_id and u.status = 'active'
			join user_preferences p on p.user_id = st.user_id where st.reminders_enabled`)
		if err != nil {
			return err
		}
		ps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (person, error) {
			var p person
			err := r.Scan(&p.uid, &p.tz)
			return p, err
		})
		if err != nil {
			return err
		}
		for _, p := range ps {
			loc, err := time.LoadLocation(p.tz)
			if err != nil {
				loc = time.UTC
			}
			local := s.now().In(loc)
			month, ok := taxcalc.ReminderMonth(local)
			if !ok || local.Hour() < reminderHour {
				continue
			}
			if err := remind(ctx, tx, p.uid, taxcalc.FYStart(local), month); err != nil {
				return err
			}
		}
		return nil
	})
}

// remind writes the sent-marker and, when it is new, the notification.
func remind(ctx context.Context, tx pgx.Tx, uid uuid.UUID, fy, month int) error {
	tag, err := tx.Exec(ctx, `insert into tax_saver_reminders (user_id, fy_start, month) values ($1,$2,$3) on conflict do nothing`, uid, fy, month)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: Category, EventType: ReminderEvent,
		Title: ReminderTitle, Body: ReminderBody, DeepLink: reminderLink, Priority: "normal",
		DedupeKey: "tax_saver:proofs:" + uid.String() + ":" + itoa(fy) + ":" + itoa(month)})
	return database.MapError(err)
}
