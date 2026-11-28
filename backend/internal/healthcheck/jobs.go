package healthcheck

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

// JobSnapshots saves the monthly snapshot of everyone who has opened the
// health check (scheduled hourly, docs/BACKGROUND_JOBS.md).
const JobSnapshots = "health_check.snapshots"

// NotificationCategory is the notification category (its own, so it can be turned off).
const NotificationCategory = "health_check"

// EventMonthlyReady is the notification kind.
const EventMonthlyReady = "monthly_ready"

// Safe notification texts (R4): no figure, band or name.
const (
	textMonthlyReady = "Your monthly health check is ready."
	bodyMonthlyReady = "Open it to see how each measure has moved."
)

const (
	snapshotBatch  = 200
	maxUsersPerRun = 20000
)

// RegisterJobs registers the snapshot job (worker, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobSnapshots, func(ctx context.Context, _ jobs.Job) error { _, err := s.MonthlySnapshots(ctx); return err },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
}

type snapshotUser struct {
	id     uuid.UUID
	tz     string
	notify bool
}

// MonthlySnapshots saves one snapshot per person per local month, from the
// 1st (a missed run catches up later in the same month), for every active
// person who opened the health check before this month began (ADR-073:
// opening it once is the opt-in; nobody who never looked gets snapshots).
// People are walked in id order in bounded batches, so one failure never
// blocks the others (the next hourly run retries them). It reports how
// many snapshots it saved.
func (s *Service) MonthlySnapshots(ctx context.Context) (int, error) {
	if s.ReadDB == nil {
		slog.WarnContext(ctx, "health check: no RLS read pool; monthly snapshots skipped")
		return 0, nil
	}
	saved, seen := 0, 0
	after := uuid.Nil
	for seen < maxUsersPerRun {
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < 30*time.Second {
			break
		}
		var users []snapshotUser
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select a.user_id, p.timezone, coalesce(st.notify_monthly, false)
				from health_check_activity a join users u on u.id = a.user_id join user_preferences p on p.user_id = a.user_id
				left join health_check_settings st on st.user_id = a.user_id
				where u.status = 'active' and a.user_id > $3
				and (a.first_opened_at at time zone p.timezone)::date < date_trunc('month', ($1::timestamptz) at time zone p.timezone)::date
				and not exists (select 1 from health_check_snapshots x where x.user_id = a.user_id and x.kind = 'monthly'
				     and x.period_month = date_trunc('month', ($1::timestamptz) at time zone p.timezone)::date)
				order by a.user_id limit $2`, s.now(), snapshotBatch, after)
			if err != nil {
				return err
			}
			users, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (snapshotUser, error) {
				var u snapshotUser
				err := r.Scan(&u.id, &u.tz, &u.notify)
				return u, err
			})
			return err
		})
		if err != nil {
			return saved, err
		}
		if len(users) == 0 {
			break
		}
		for _, u := range users {
			seen++
			ok, err := s.monthlyFor(ctx, u)
			if err != nil {
				slog.ErrorContext(ctx, "health check: monthly snapshot failed", "user_id", u.id, "error", err)
				continue
			}
			if ok {
				saved++
			}
		}
		after = users[len(users)-1].id
	}
	return saved, nil
}

// monthlyFor computes one person's measures as that person (RLS) and
// stores the snapshot with the optional notice in one system transaction.
func (s *Service) monthlyFor(ctx context.Context, u snapshotUser) (bool, error) {
	var r *result
	err := s.ReadDB.WithUserTx(ctx, u.id, func(tx pgx.Tx) error {
		var err error
		r, err = s.compute(ctx, tx, u.id)
		return err
	})
	if err != nil {
		return false, database.MapError(err)
	}
	today, _ := time.Parse("2006-01-02", r.dto.AsOf)
	var saved bool
	err = s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		row, ok, err := insertSnapshot(ctx, tx, u.id, r, KindMonthly, today)
		if err != nil || !ok {
			return err
		}
		saved = true
		if !r.st.notify {
			return nil
		}
		id := row.id
		_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: u.id, Category: NotificationCategory, EventType: EventMonthlyReady,
			Title: textMonthlyReady, Body: bodyMonthlyReady, DeepLink: "/health", EntityType: "health_check_snapshot", EntityID: &id,
			DedupeKey: "health_check:" + EventMonthlyReady + ":" + u.id.String() + ":" + today.Format("2006-01")})
		return database.MapError(err)
	})
	return saved, err
}
