package investments

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/invcalc"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
)

// Job types (scheduled hourly, docs/BACKGROUND_JOBS.md).
const (
	JobSnapshots = "investments.net_worth_snapshots" // each person's net worth once per local day (idempotent upsert)
	JobReminders = "investments.reminders"           // maturity in 30 and 7 days; the opt-in monthly value reminder
)

// Category is the notification category (preferences, quiet hours).
const Category = "investments"

// Safe notification texts (docs/WAVE3_FEATURES.md §3.4): never an amount,
// a label or an institution; deep links carry IDs only.
const (
	textMatures7     = "A deposit matures in 7 days."
	textMatures30    = "A deposit matures in 30 days."
	bodyMatures      = "Open Investments to record the payout or a renewal."
	textValueUpdate  = "Time to update your investment values."
	bodyValueUpdate  = "Open Investments to record today's values."
	maxUsersPerRun   = 20000 // people per snapshot run (hourly), in batches of snapshotBatch
	snapshotBatch    = 500
	maxRemindersScan = 5000
)

// RegisterJobs registers the Investments jobs (worker, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobSnapshots, func(ctx context.Context, _ jobs.Job) error { _, err := s.Snapshots(ctx); return err },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { return s.Reminders(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
}

// Snapshots takes today's net-worth snapshot for every active person who
// has an open account or a holding and none yet for their local today. It
// walks people in id order in bounded batches (a keyset cursor, so a person
// whose snapshot fails is passed over instead of blocking everyone after
// them; the next run retries them) and stops after maxUsersPerRun people or
// when the job's deadline is near. Each person is computed as that person
// (RLS) through ReadDB; without one the worker takes none (fail closed). It
// reports how many people it took.
func (s *Service) Snapshots(ctx context.Context) (int, error) {
	if s.ReadDB == nil {
		slog.WarnContext(ctx, "investments: no RLS read pool; net-worth snapshots skipped")
		return 0, nil
	}
	done, seen := 0, 0
	after := uuid.Nil
	for seen < maxUsersPerRun {
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < 30*time.Second {
			break
		}
		var users []uuid.UUID
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select u.id from users u join user_preferences p on p.user_id = u.id
				where u.status = 'active' and u.id > $3
				and (exists (select 1 from financial_accounts a where a.user_id = u.id and a.status <> 'closed')
				     or exists (select 1 from investment_holdings h where h.user_id = u.id and h.archived_at is null))
				and not exists (select 1 from net_worth_snapshots n where n.user_id = u.id
				     and n.snapshot_date = (($1::timestamptz) at time zone p.timezone)::date)
				order by u.id limit $2`, s.now(), snapshotBatch, after)
			if err != nil {
				return err
			}
			users, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			return err
		})
		if err != nil {
			return done, err
		}
		if len(users) == 0 {
			break
		}
		for _, uid := range users {
			seen++
			if _, err := s.SnapshotUser(ctx, uid); err != nil {
				// One person's failure must not stop the others; the next run retries.
				slog.ErrorContext(ctx, "investments: snapshot failed", "user_id", uid, "error", err)
				continue
			}
			done++
		}
		after = users[len(users)-1]
	}
	return done, nil
}

// Reminders sends each maturity reminder (30 and 7 days before, for FD,
// RD and PPF) and the opt-in monthly value reminder exactly once: a
// reminder is sent only when its marker row is inserted.
func (s *Service) Reminders(ctx context.Context) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select h.id, h.user_id, h.maturity_date, p.timezone from investment_holdings h
			join users u on u.id = h.user_id join user_preferences p on p.user_id = h.user_id
			where h.status = 'active' and h.archived_at is null and h.holding_type in ('fd','rd','ppf') and u.status = 'active'
			and h.maturity_date between $2::date - 2 and $2::date + 32
			order by h.maturity_date limit $1`, maxRemindersScan, invcalc.Day(s.now().UTC()))
		if err != nil {
			return err
		}
		type due struct {
			id, user uuid.UUID
			date     time.Time
			tz       string
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
			var d due
			err := r.Scan(&d.id, &d.user, &d.date, &d.tz)
			return d, err
		})
		if err != nil {
			return err
		}
		for _, d := range list {
			left := invcalc.DaysBetween(s.todayIn(d.tz), d.date)
			var kind, title string
			switch left {
			case 30:
				kind, title = "maturity_30", textMatures30
			case 7:
				kind, title = "maturity_7", textMatures7
			default:
				continue
			}
			if err := s.remind(ctx, tx, d.user, kind, d.id, dateStr(d.date), title, bodyMatures, "/investments/holdings/"+d.id.String(),
				"investment_holding", &d.id); err != nil {
				return err
			}
		}
		// Monthly: people who opted in before this month started and hold
		// something active get one reminder per local month.
		rows, err = tx.Query(ctx, `select st.user_id, p.timezone, st.updated_at from investment_settings st
			join users u on u.id = st.user_id join user_preferences p on p.user_id = st.user_id
			where st.value_reminder and u.status = 'active'
			and exists (select 1 from investment_holdings h where h.user_id = st.user_id and h.status = 'active' and h.archived_at is null)
			order by st.user_id limit $1`, maxRemindersScan)
		if err != nil {
			return err
		}
		type opted struct {
			user  uuid.UUID
			tz    string
			since time.Time
		}
		ops, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (opted, error) {
			var o opted
			err := r.Scan(&o.user, &o.tz, &o.since)
			return o, err
		})
		if err != nil {
			return err
		}
		for _, o := range ops {
			loc := s.loc(o.tz)
			n := s.now().In(loc)
			monthStart := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, loc)
			if !o.since.Before(monthStart) {
				continue
			}
			uid := o.user
			if err := s.remind(ctx, tx, o.user, "value_update", o.user, n.Format("2006-01"), textValueUpdate, bodyValueUpdate, "/investments",
				"investments", &uid); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) loc(tz string) *time.Location {
	l, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC
	}
	return l
}

func (s *Service) todayIn(tz string) time.Time { return s.today(s.loc(tz)) }

// remind inserts the marker and, only when it is new, the notification.
func (s *Service) remind(ctx context.Context, tx pgx.Tx, uid uuid.UUID, kind string, ref uuid.UUID, dueKey, title, body, link, entity string,
	entityID *uuid.UUID) error {
	tag, err := tx.Exec(ctx, `insert into investment_reminders (user_id, kind, ref_id, due_key) values ($1,$2,$3,$4) on conflict do nothing`,
		uid, kind, ref, dueKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: Category, EventType: kind, Title: title, Body: body,
		DeepLink: link, EntityType: entity, EntityID: entityID, DedupeKey: "investments:" + kind + ":" + ref.String() + ":" + dueKey})
	return database.MapError(err)
}

// ---------------------------------------------------------------- settings

// InvestmentSettings are the Investments options.
type InvestmentSettings struct {
	ValueReminder bool  `json:"value_reminder" doc:"Monthly \"Time to update your investment values.\" (off by default)"`
	Version       int32 `json:"version" doc:"0 until you first save the settings"`
}

// InvestmentSettingsInput saves the settings.
type InvestmentSettingsInput struct {
	ValueReminder bool  `json:"value_reminder"`
	Version       int32 `json:"version" minimum:"0"`
}

func loadSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (InvestmentSettings, error) {
	var st InvestmentSettings
	err := tx.QueryRow(ctx, `select value_reminder, version from investment_settings where user_id = $1`, uid).Scan(&st.ValueReminder, &st.Version)
	if database.IsNoRows(err) {
		return st, nil
	}
	return st, err
}

// GetSettings returns the caller's settings.
func (s *Service) GetSettings(ctx context.Context) (*InvestmentSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out InvestmentSettings
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = loadSettings(ctx, tx, uid)
		return err
	})
	return &out, database.MapError(err)
}

// SaveSettings saves the settings (optimistic version; 0 before the first save).
func (s *Service) SaveSettings(ctx context.Context, in InvestmentSettingsInput) (*InvestmentSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out InvestmentSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		if cur.Version != in.Version {
			return apperr.VersionConflict()
		}
		if in.Version == 0 {
			_, err = tx.Exec(ctx, `insert into investment_settings (user_id, value_reminder) values ($1,$2)`, uid, in.ValueReminder)
		} else {
			_, err = tx.Exec(ctx, `update investment_settings set value_reminder = $2, version = version + 1 where user_id = $1`, uid, in.ValueReminder)
		}
		if database.IsUniqueViolation(err, "investment_settings_pkey") {
			return apperr.VersionConflict()
		}
		if err != nil {
			return err
		}
		if err := record(ctx, tx, uid, "investment_settings", uid, "updated", map[string]any{"value_reminder": in.ValueReminder}); err != nil {
			return err
		}
		out, err = loadSettings(ctx, tx, uid)
		return err
	})
	return &out, database.MapError(err)
}

// ---------------------------------------------------------------- calendar

// CalendarEntry is a deposit maturity for the planning calendar.
type CalendarEntry struct {
	Date     time.Time
	Title    string // the holding's label (shown in the app only, never in notifications)
	Amount   *apitypes.Money
	Status   string // expected | paid (matured or renewed)
	EntityID uuid.UUID
}

// CalendarInTx lists maturity dates of the caller's FD, RD and PPF
// holdings between from and to (inclusive) that are not archived.
func (s *Service) CalendarInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CalendarEntry, error) {
	rows, err := tx.Query(ctx, `select `+holdingCols+holdingFrom+` where h.user_id = $1 and h.archived_at is null and h.holding_type in ('fd','rd','ppf')
		and h.status in ('active','matured','renewed') and h.maturity_date between $2 and $3 order by h.maturity_date limit 500`, uid, from, to)
	if err != nil {
		return nil, err
	}
	out := []CalendarEntry{}
	for rows.Next() {
		h, err := scanHolding(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		e := CalendarEntry{Date: *h.MaturityDate, Title: h.Label, Status: "expected", EntityID: h.ID}
		if h.Status != StatusActive {
			e.Status = "paid"
		}
		if m := maturityOf(h); m != nil {
			v := m.Value
			e.Amount = &v
		}
		out = append(out, e)
	}
	rows.Close()
	return out, rows.Err()
}
