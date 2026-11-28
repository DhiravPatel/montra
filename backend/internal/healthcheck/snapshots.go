package healthcheck

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/healthcalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// Snapshot kinds.
const (
	KindMonthly = "monthly" // saved for the person on the 1st of each month
	KindManual  = "manual"  // saved by the person, at most once a day
)

// maxHistory bounds the snapshots listed and charted (the newest).
const maxHistory = 200

// markOpened records that the person opened the health check: from the
// next 1st on, a monthly snapshot is saved for them (ADR-073).
func markOpened(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	_, err := tx.Exec(ctx, `insert into health_check_activity (user_id) values ($1)
		on conflict (user_id) do update set last_opened_at = now()`, uid)
	return err
}

func nextMonthly(today time.Time) time.Time {
	return time.Date(today.Year(), today.Month()+1, 1, 0, 0, 0, 0, time.UTC)
}

func snapshotStatus(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today time.Time) (HealthSnapshotStatus, error) {
	out := HealthSnapshotStatus{NextMonthlyOn: dateStr(nextMonthly(today))}
	var last *time.Time
	err := tx.QueryRow(ctx, `select exists (select 1 from health_check_snapshots where user_id = $1 and kind = 'manual' and taken_on = $2::date),
		(select max(taken_on) from health_check_snapshots where user_id = $1), (select count(*) from health_check_snapshots where user_id = $1)`,
		uid, dateStr(today)).Scan(&out.SavedToday, &last, &out.Count)
	if last != nil {
		out.LastSnapshot = ptr(last.Format("2006-01-02"))
	}
	return out, err
}

// Get computes the caller's health check and records that they opened it.
func (s *Service) Get(ctx context.Context) (*HealthCheck, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *HealthCheck
	// A write transaction: budget figures refresh their own cache.
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		r, err := s.compute(ctx, tx, uid)
		if err != nil {
			return err
		}
		if err := markOpened(ctx, tx, uid); err != nil {
			return err
		}
		today, _ := time.Parse("2006-01-02", r.dto.AsOf)
		if r.dto.Snapshots, err = snapshotStatus(ctx, tx, uid, today); err != nil {
			return err
		}
		out = &r.dto
		return nil
	})
	return out, database.MapError(err)
}

// Summary feeds the dashboard widget (it does not count as opening the
// health check).
func (s *Service) Summary(ctx context.Context) (*HealthCheckSummary, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *HealthCheckSummary
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		r, err := s.compute(ctx, tx, uid)
		if err != nil {
			return err
		}
		out = &HealthCheckSummary{AsOf: r.dto.AsOf, Headline: r.dto.Headline, Attention: []string{}}
		for _, m := range r.dto.Measures {
			if m.Band == healthcalc.Attention {
				out.Attention = append(out.Attention, m.Key)
			}
		}
		return nil
	})
	return out, database.MapError(err)
}

// stripped is a measure as a snapshot keeps it: figures, band, thresholds,
// formula, aggregate inputs and period; never the records (parts).
func stripped(ms []HealthMeasure) []HealthMeasure {
	out := make([]HealthMeasure, len(ms))
	for i, m := range ms {
		m.Parts = nil
		out[i] = m
	}
	return out
}

type snapshotRow struct {
	id       uuid.UUID
	takenOn  time.Time
	kind     string
	base     string
	version  int32
	headline []byte
	measures []byte
	created  time.Time
}

const snapshotCols = `id, taken_on, kind, base_currency, settings_version, headline, measures, created_at`

func scanSnapshot(r pgx.Row) (snapshotRow, error) {
	var x snapshotRow
	err := r.Scan(&x.id, &x.takenOn, &x.kind, &x.base, &x.version, &x.headline, &x.measures, &x.created)
	return x, err
}

func (x snapshotRow) dto() (HealthSnapshot, error) {
	out := HealthSnapshot{ID: x.id.String(), TakenOn: x.takenOn.Format("2006-01-02"), Kind: x.kind, BaseCurrency: x.base,
		SettingsVersion: x.version, CreatedAt: x.created.UTC().Format(time.RFC3339), Measures: []HealthMeasure{}}
	if err := json.Unmarshal(x.headline, &out.Headline); err != nil {
		return out, err
	}
	err := json.Unmarshal(x.measures, &out.Measures)
	return out, err
}

// insertSnapshot stores r as an immutable snapshot of kind taken on today.
// It reports false when one already exists (the unique index of the kind).
func insertSnapshot(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r *result, kind string, today time.Time) (*snapshotRow, bool, error) {
	hl, err := json.Marshal(r.dto.Headline)
	if err != nil {
		return nil, false, err
	}
	ms, err := json.Marshal(stripped(r.dto.Measures))
	if err != nil {
		return nil, false, err
	}
	var month *string
	if kind == KindMonthly {
		month = ptr(dateStr(time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)))
	}
	row, err := scanSnapshot(tx.QueryRow(ctx, `insert into health_check_snapshots (user_id, kind, taken_on, period_month, base_currency,
		settings_version, good_count, shown_count, headline, measures)
		values ($1,$2,$3::date,$4::date,$5,$6,$7,$8,$9,$10) on conflict do nothing returning `+snapshotCols,
		uid, kind, dateStr(today), month, r.dto.BaseCurrency, r.dto.SettingsVersion, r.dto.Headline.Good, r.dto.Headline.Shown, hl, ms))
	if database.IsNoRows(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &row, true, nil
}

// CreateSnapshot saves the caller's health check as it is now (at most
// once per local day; idempotent per key).
func (s *Service) CreateSnapshot(ctx context.Context, key string) (*HealthSnapshot, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out HealthSnapshot
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "health_check.snapshot.create", struct{}{}, func() (HealthSnapshot, error) {
			r, err := s.compute(ctx, tx, uid)
			if err != nil {
				return HealthSnapshot{}, err
			}
			today, _ := time.Parse("2006-01-02", r.dto.AsOf)
			if err := markOpened(ctx, tx, uid); err != nil {
				return HealthSnapshot{}, err
			}
			row, ok, err := insertSnapshot(ctx, tx, uid, r, KindManual, today)
			if err != nil {
				return HealthSnapshot{}, err
			}
			if !ok {
				return HealthSnapshot{}, apperr.ConflictCode("health_snapshot_saved_today", "You already saved a snapshot today. You can save another tomorrow.",
					map[string]string{"next_on": dateStr(today.AddDate(0, 0, 1))})
			}
			if err := record(ctx, tx, uid, "health_check_snapshot", row.id, "created", map[string]any{"kind": KindManual, "taken_on": dateStr(today),
				"good": r.dto.Headline.Good, "shown": r.dto.Headline.Shown}); err != nil {
				return HealthSnapshot{}, err
			}
			return row.dto()
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// ListSnapshots lists the caller's snapshots, newest first.
func (s *Service) ListSnapshots(ctx context.Context, limit int) ([]HealthSnapshotListItem, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > maxHistory {
		limit = maxHistory
	}
	out := []HealthSnapshotListItem{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+snapshotCols+` from health_check_snapshots where user_id = $1
			order by taken_on desc, created_at desc, id limit $2`, uid, limit)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (snapshotRow, error) { return scanSnapshot(r) })
		if err != nil {
			return err
		}
		for _, x := range list {
			item := HealthSnapshotListItem{ID: x.id.String(), TakenOn: x.takenOn.Format("2006-01-02"), Kind: x.kind}
			if err := json.Unmarshal(x.headline, &item.Headline); err != nil {
				return err
			}
			out = append(out, item)
		}
		return nil
	})
	return out, database.MapError(err)
}

// GetSnapshot returns one of the caller's snapshots (404 for anyone else's).
func (s *Service) GetSnapshot(ctx context.Context, id uuid.UUID) (*HealthSnapshot, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out HealthSnapshot
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		row, err := scanSnapshot(tx.QueryRow(ctx, `select `+snapshotCols+` from health_check_snapshots where id = $1 and user_id = $2`, id, uid))
		if database.IsNoRows(err) {
			return apperr.NotFound("snapshot")
		}
		if err != nil {
			return err
		}
		out, err = row.dto()
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// History returns one measure today and in each snapshot (oldest first).
func (s *Service) History(ctx context.Context, key string) (*HealthMeasureHistory, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if !healthcalc.IsKey(key) {
		return nil, apperr.NotFound("measure")
	}
	out := &HealthMeasureHistory{Key: key, Points: []HealthHistoryPoint{}}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		r, err := s.compute(ctx, tx, uid)
		if err != nil {
			return err
		}
		for _, m := range r.dto.Measures {
			if m.Key == key {
				out.Current = m
			}
		}
		if err := markOpened(ctx, tx, uid); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select `+snapshotCols+` from health_check_snapshots where user_id = $1
			order by taken_on desc, created_at desc, id limit $2`, uid, maxHistory)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (snapshotRow, error) { return scanSnapshot(r) })
		if err != nil {
			return err
		}
		for i := len(list) - 1; i >= 0; i-- {
			x := list[i]
			var ms []HealthMeasure
			if err := json.Unmarshal(x.measures, &ms); err != nil {
				return err
			}
			for _, m := range ms {
				if m.Key != key {
					continue
				}
				out.Points = append(out.Points, HealthHistoryPoint{SnapshotID: x.id.String(), TakenOn: x.takenOn.Format("2006-01-02"), Kind: x.kind,
					Band: m.Band, Reason: m.Reason, ValueBP: m.ValueBP, ValueMonths: m.ValueMonths, ValueDays: m.ValueDays,
					UncategorizedBP: m.UncategorizedBP, ValueCount: m.ValueCount, ValueOf: m.ValueOf, Thresholds: m.Thresholds})
			}
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}
