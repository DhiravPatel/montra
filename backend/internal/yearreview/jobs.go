package yearreview

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/recap"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
)

// Job types.
const (
	JobNotify = "year_review.notify" // "Your year in review is ready." on 1 January; the opt-in monthly recap on the 1st (hourly)
)

// Category is the notification category (preferences, quiet hours).
const Category = "year_in_review"

// Notification texts (spec §8.3): safe, with no amounts, merchants or
// names. The deep link carries the period key only.
const (
	YearlyTitle  = "Your year in review is ready."
	YearlyBody   = "Open Montra to see your year."
	YearlyEvent  = "year_review_ready"
	MonthlyTitle = "Your monthly recap is ready."
	MonthlyBody  = "Open Montra to see last month."
	MonthlyEvent = "month_review_ready"
	linkPrefix   = "/year-in-review/"
)

// RegisterJobs registers the Year in Review jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobNotify, func(ctx context.Context, _ jobs.Job) error { return s.Notify(ctx) },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
}

// Notify sends the recap notifications, each once per person and period
// (durable sent-markers in year_review_notifications): "Your year in
// review is ready." from 9:00 on 1 January (catching up until 7 January)
// unless turned off, and, for people who turned it on, "Your monthly recap
// is ready." from 9:00 on the 1st (until the 3rd). Only active people with
// a recorded transaction the recap shows in the period are notified (an
// empty recap, or one with only transfers, is not "ready").
func (s *Service) Notify(ctx context.Context) error {
	now := s.now()
	// Every time zone (UTC−12 to UTC+14) is in its first days of a month
	// (the 1st to the 7th) only between the 28th and the 8th in UTC: skip
	// the rest of the month.
	if d := now.UTC().Day(); d > 8 && d < 28 {
		return nil
	}
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		type person struct {
			uid             uuid.UUID
			tz              string
			yearly, monthly bool
		}
		rows, err := tx.Query(ctx, `select u.id, p.timezone, coalesce(st.yearly_notification, true), coalesce(st.monthly_notification, false)
			from users u join user_preferences p on p.user_id = u.id left join year_review_settings st on st.user_id = u.id
			where u.status = 'active' and (coalesce(st.yearly_notification, true) or coalesce(st.monthly_notification, false))`)
		if err != nil {
			return err
		}
		ps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (person, error) {
			var p person
			err := r.Scan(&p.uid, &p.tz, &p.yearly, &p.monthly)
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
			local := now.In(loc)
			if per, ok := recap.YearlyDue(local); ok && p.yearly {
				if err := notifyOnce(ctx, tx, p.uid, per, YearlyTitle, YearlyBody, YearlyEvent); err != nil {
					return err
				}
			}
			if per, ok := recap.MonthlyDue(local); ok && p.monthly {
				if err := notifyOnce(ctx, tx, p.uid, per, MonthlyTitle, MonthlyBody, MonthlyEvent); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// hasDataSQL reports whether a period has a recorded transaction that a
// recap shows: income, spending, a refund, a reimbursement, a settle-up,
// or Cash Drawer unexplained cash. Transfers (between accounts, lending,
// kitty), opening balances and other balance adjustments are never a
// recap figure, so a period with only those is not "ready".
const hasDataSQL = `select exists (select 1 from transactions t where t.user_id = $1 and t.deleted_at is null and t.status = 'posted'
	and t.local_date between $2::date and $3::date
	and (t.type in ('income','expense','group_expense','refund','reimbursement','settlement')
		or (t.type = 'adjustment' and exists (select 1 from cash_count_transactions x where x.transaction_id = t.id and x.role = 'unexplained'))))`

// notifyOnce writes the sent-marker and, when it is new and the period has
// data, the notification.
func notifyOnce(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p recap.Period, title, body, event string) error {
	from, to := p.Bounds()
	var has bool
	if err := tx.QueryRow(ctx, hasDataSQL, uid, recap.DateString(from), recap.DateString(to)).Scan(&has); err != nil {
		return err
	}
	if !has {
		return nil
	}
	tag, err := tx.Exec(ctx, `insert into year_review_notifications (user_id, period_key) values ($1,$2) on conflict do nothing`, uid, p.Key())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: Category, EventType: event,
		Title: title, Body: body, DeepLink: linkPrefix + p.Key(), Priority: "normal",
		DedupeKey: "year_review:" + uid.String() + ":" + p.Key()})
	return database.MapError(err)
}
