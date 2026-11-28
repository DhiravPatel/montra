package loans

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
)

// Job types.
const (
	JobReminders = "loans.reminders" // EMI due in 3 days, overdue, schedule changed (hourly)
)

// Category is the notification category (preferences, quiet hours).
const Category = "loans"

// Reminder kinds (loan_reminders.kind) and their safe texts (spec §1.7):
// never an amount, a lender or a note. Deep links carry IDs only.
const (
	RemindDueSoon         = "due_soon"
	RemindOverdue         = "overdue"
	RemindScheduleChanged = "schedule_changed"
)

var remindTexts = map[string][2]string{
	RemindDueSoon:         {"An EMI is due in 3 days.", "Open Loans to see it."},
	RemindOverdue:         {"An EMI is overdue.", "Open Loans to link the payment or see what is due."},
	RemindScheduleChanged: {"Your loan schedule changed.", "Open Loans to see the new schedule."},
}

// overdueWindowDays: an overdue reminder is sent at most this long after
// the due date (a loan added late does not remind about old installments).
const overdueWindowDays = 7

// RegisterJobs registers the loans jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { return s.Reminders(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
}

// Reminders sends each EMI reminder exactly once (durable sent-markers in
// loan_reminders): due in 3 days and overdue (from the day after the due
// date, for installments due after the loan was added) for open loans of
// active users, in each person's time zone; and "schedule changed" once
// per schedule version after a change.
func (s *Service) Reminders(ctx context.Context) error {
	// The window is taken from the service clock (a day of margin either
	// side covers every time zone); each person's own today decides below.
	today := s.today(time.UTC)
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		type due struct {
			loanID, uid    uuid.UUID
			number         int
			dueOn, created time.Time
			installment    int64
			paid           int64
			paidThrough    int
			tz             string
		}
		rows, err := tx.Query(ctx, `select i.loan_id, l.user_id, i.number, i.due_on, l.created_at, i.installment_minor,
			coalesce((select sum(k.amount_minor) from loan_installment_links k join transactions t on t.id = k.transaction_id
			  where k.loan_id = i.loan_id and k.installment_number = i.number and k.removed_at is null and t.status = 'posted'
			  and t.deleted_at is null), 0)::bigint,
			l.paid_through, p.timezone
			from loan_installments i join loans l on l.id = i.loan_id
			join users u on u.id = l.user_id and u.status = 'active'
			join user_preferences p on p.user_id = l.user_id
			where l.status = 'active' and l.archived_at is null and i.number > l.paid_through and i.installment_minor > 0
			  and i.kind in ('installment','final','moratorium_interest_paid')
			  and i.due_on between $1::date and $2::date`, today.AddDate(0, 0, -overdueWindowDays-2), today.AddDate(0, 0, 5))
		if err != nil {
			return err
		}
		var list []due
		for rows.Next() {
			var d due
			var n, pt int16
			if err := rows.Scan(&d.loanID, &d.uid, &n, &d.dueOn, &d.created, &d.installment, &d.paid, &pt, &d.tz); err != nil {
				rows.Close()
				return err
			}
			d.number, d.paidThrough, d.dueOn = int(n), int(pt), loancalc.Day(d.dueOn)
			list = append(list, d)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, d := range list {
			if d.paid >= d.installment {
				continue
			}
			loc, err := time.LoadLocation(d.tz)
			if err != nil {
				loc = time.UTC
			}
			today := s.today(loc)
			added := loancalc.Day(d.created.In(loc))
			switch {
			case d.dueOn.Equal(today.AddDate(0, 0, 3)):
				err = remind(ctx, tx, d.uid, d.loanID, RemindDueSoon, d.number, 0)
			case today.After(d.dueOn) && !today.After(d.dueOn.AddDate(0, 0, overdueWindowDays)) && !d.dueOn.Before(added):
				err = remind(ctx, tx, d.uid, d.loanID, RemindOverdue, d.number, 0)
			}
			if err != nil {
				return err
			}
		}
		// Schedule changed: once per version after the first.
		rows, err = tx.Query(ctx, `select l.id, l.user_id, l.schedule_version from loans l join users u on u.id = l.user_id and u.status = 'active'
			where l.schedule_version > 1 and l.archived_at is null
			  and not exists (select 1 from loan_reminders r where r.loan_id = l.id and r.kind = 'schedule_changed'
			    and r.schedule_version >= l.schedule_version)`)
		if err != nil {
			return err
		}
		type changed struct {
			id, uid uuid.UUID
			version int
		}
		var ch []changed
		for rows.Next() {
			var c changed
			if err := rows.Scan(&c.id, &c.uid, &c.version); err != nil {
				rows.Close()
				return err
			}
			ch = append(ch, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, c := range ch {
			if err := remind(ctx, tx, c.uid, c.id, RemindScheduleChanged, 0, c.version); err != nil {
				return err
			}
		}
		return nil
	})
}

// remind writes the sent-marker and, when it is new, the notification.
func remind(ctx context.Context, tx pgx.Tx, uid, loanID uuid.UUID, kind string, number, version int) error {
	tag, err := tx.Exec(ctx, `insert into loan_reminders (loan_id, user_id, kind, installment_number, schedule_version) values ($1,$2,$3,$4,$5)
		on conflict (loan_id, kind, installment_number, schedule_version) do nothing`, loanID, uid, kind, number, version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	text := remindTexts[kind]
	id := loanID
	priority := "normal"
	if kind == RemindOverdue {
		priority = "high"
	}
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: Category, EventType: "loan_" + kind,
		Title: text[0], Body: text[1], DeepLink: "/loans/" + loanID.String(), EntityType: "loan", EntityID: &id, Priority: priority,
		DedupeKey: "loans:" + kind + ":" + loanID.String() + ":" + itoa(number) + ":" + itoa(version)})
	return database.MapError(err)
}
