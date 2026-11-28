package forecast

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
)

// JobAlerts computes the forecast once a day for everyone who turned an
// alert on (R7) and sends the low-balance and planned-item notices
// (scheduled hourly, docs/BACKGROUND_JOBS.md).
const JobAlerts = "forecast.alerts"

// Category is the notification category (preferences, quiet hours).
const Category = "forecast"

// Notification kinds.
const (
	EventLowBalance     = "low_balance"
	EventPlannedOverdue = "planned_item_overdue"
)

// Safe notification texts (docs/WAVE4_FEATURES.md §1): never an amount, an
// account or a label; deep links carry no values.
const (
	textLowBalance     = "A balance may run low in the coming days."
	bodyLowBalance     = "Open the forecast to see which days."
	textPlannedOverdue = "A planned item's date has passed."
	bodyPlannedOverdue = "Open planned items to mark it done or remove it."
)

const (
	// alertLeadDays: a low stretch is announced once it begins within this
	// many days ("the coming days").
	alertLeadDays   = 14
	alertBatch      = 200
	maxUsersPerRun  = 20000
	maxPlannedAlert = 200
)

// RegisterJobs registers the forecast job (worker, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobAlerts, func(ctx context.Context, _ jobs.Job) error { _, err := s.Alerts(ctx); return err },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
}

type alertUser struct {
	id           uuid.UUID
	tz           string
	low, planned bool
}

// Alerts runs the daily pass for every active person who turned an alert
// on and has not been processed yet on their local today. It walks people
// in id order in bounded batches (a keyset cursor, so one person's failure
// never blocks the others; the next hourly run retries them) and stops
// when the job's deadline is near. It reports how many people it processed.
func (s *Service) Alerts(ctx context.Context) (int, error) {
	done, seen := 0, 0
	after := uuid.Nil
	for seen < maxUsersPerRun {
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < 30*time.Second {
			break
		}
		var users []alertUser
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select st.user_id, p.timezone, st.alert_low_balance, st.alert_planned_overdue
				from forecast_settings st join users u on u.id = st.user_id join user_preferences p on p.user_id = st.user_id
				where (st.alert_low_balance or st.alert_planned_overdue) and u.status = 'active' and st.user_id > $3
				and not exists (select 1 from forecast_alert_runs r where r.user_id = st.user_id
				     and r.run_date = (($1::timestamptz) at time zone p.timezone)::date)
				order by st.user_id limit $2`, s.now(), alertBatch, after)
			if err != nil {
				return err
			}
			users, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (alertUser, error) {
				var u alertUser
				err := r.Scan(&u.id, &u.tz, &u.low, &u.planned)
				return u, err
			})
			return err
		})
		if err != nil {
			return done, err
		}
		if len(users) == 0 {
			break
		}
		for _, u := range users {
			seen++
			if err := s.alertUser(ctx, u); err != nil {
				slog.ErrorContext(ctx, "forecast: daily alerts failed", "user_id", u.id, "error", err)
				continue
			}
			done++
		}
		after = users[len(users)-1].id
	}
	return done, nil
}

// lowStretch is one account's low stretch that begins in the coming days.
type lowStretch struct {
	account  uuid.UUID
	from, to time.Time
}

// alertUser processes one person: their forecast is computed as that
// person (RLS) through ReadDB, then the notices and the day's run marker
// are written in one system transaction.
func (s *Service) alertUser(ctx context.Context, u alertUser) error {
	loc, err := time.LoadLocation(u.tz)
	if err != nil {
		loc = time.UTC
	}
	today := s.today(loc)
	var stretches []lowStretch
	if u.low {
		if s.ReadDB == nil {
			slog.WarnContext(ctx, "forecast: no RLS read pool; low-balance alerts skipped")
		} else {
			err := s.ReadDB.WithUserReadTx(ctx, u.id, func(tx pgx.Tx) error {
				c, err := s.compute(ctx, tx, u.id, options{})
				if err != nil {
					return err
				}
				for i, a := range c.res.Accounts {
					for _, st := range a.Stretches {
						if st.From.After(c.today.AddDate(0, 0, alertLeadDays)) {
							break
						}
						stretches = append(stretches, lowStretch{account: c.accounts[i].ID, from: st.From, to: st.To})
					}
				}
				return nil
			})
			if err != nil {
				return database.MapError(err)
			}
		}
	}
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		for _, st := range stretches {
			if err := lowAlert(ctx, tx, u.id, st); err != nil {
				return err
			}
		}
		if u.planned {
			rows, err := tx.Query(ctx, `update forecast_planned_items set overdue_notified_at = now()
				where id in (select id from forecast_planned_items where user_id = $1 and status = 'open' and planned_on < $2
					and overdue_notified_at is null order by planned_on, id limit $3)
				returning id`, u.id, today, maxPlannedAlert)
			if err != nil {
				return err
			}
			ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			if err != nil {
				return err
			}
			for _, id := range ids {
				id := id
				if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: u.id, Category: Category, EventType: EventPlannedOverdue,
					Title: textPlannedOverdue, Body: bodyPlannedOverdue, DeepLink: "/forecast/planned", EntityType: "forecast_planned_item", EntityID: &id,
					DedupeKey: "forecast:" + EventPlannedOverdue + ":" + id.String()}); err != nil {
					return database.MapError(err)
				}
			}
		}
		// Announced stretches that ended long ago are no longer needed to
		// tell stretches apart.
		if _, err := tx.Exec(ctx, `delete from forecast_low_alerts where user_id = $1 and stretch_end < $2::date - 180`, u.id, today); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into forecast_alert_runs (user_id, run_date) values ($1,$2)
			on conflict (user_id) do update set run_date = excluded.run_date, ran_at = now()`, u.id, today)
		return err
	})
}

// lowAlert sends the low-balance notice at most once per account per low
// stretch: a stretch that overlaps or touches one already announced is the
// same stretch (it may grow or shrink as days pass), so its stored span is
// widened and nothing is sent.
func lowAlert(ctx context.Context, tx pgx.Tx, uid uuid.UUID, st lowStretch) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `select id from forecast_low_alerts where user_id = $1 and account_id = $2
		and stretch_start <= $4::date + 1 and stretch_end >= $3::date - 1 order by stretch_start limit 1 for update`,
		uid, st.account, st.from, st.to).Scan(&id)
	if err == nil {
		_, err = tx.Exec(ctx, `update forecast_low_alerts set stretch_start = least(stretch_start, $2), stretch_end = greatest(stretch_end, $3),
			seen_at = now() where id = $1`, id, st.from, st.to)
		return err
	}
	if !database.IsNoRows(err) {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into forecast_low_alerts (user_id, account_id, stretch_start, stretch_end) values ($1,$2,$3,$4)`,
		uid, st.account, st.from, st.to); err != nil {
		return err
	}
	account := st.account
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: Category, EventType: EventLowBalance,
		Title: textLowBalance, Body: bodyLowBalance, DeepLink: "/forecast", EntityType: "account", EntityID: &account,
		DedupeKey: "forecast:" + EventLowBalance + ":" + st.account.String() + ":" + dateStr(st.from)})
	return database.MapError(err)
}
