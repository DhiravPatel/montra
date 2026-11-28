package weeklyreview

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/reviewcalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// Reminder defaults (until the person saves their settings): Sunday 18:00,
// off.
const (
	defaultReminderWeekday = time.Sunday
	defaultReminderMinute  = 18 * 60
)

type settingsRow struct {
	enabled bool
	weekday time.Weekday
	minute  int
	version int32
}

func loadSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (settingsRow, error) {
	st := settingsRow{weekday: defaultReminderWeekday, minute: defaultReminderMinute}
	var wd, minute int16
	err := tx.QueryRow(ctx, `select reminder_enabled, reminder_weekday, reminder_minute, version from weekly_review_settings where user_id = $1`, uid).
		Scan(&st.enabled, &wd, &minute, &st.version)
	if database.IsNoRows(err) {
		return st, nil
	}
	st.weekday, st.minute = time.Weekday(wd), int(minute)
	return st, err
}

func settingsDTO(st settingsRow, tz string) *WeeklyReviewSettings {
	return &WeeklyReviewSettings{ReminderEnabled: st.enabled, ReminderWeekday: weekdayName(st.weekday), ReminderTime: reviewcalc.FormatTime(st.minute),
		Timezone: tz, Version: st.version}
}

// GetSettings returns the caller's reminder settings.
func (s *Service) GetSettings(ctx context.Context) (*WeeklyReviewSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *WeeklyReviewSettings
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		p, err := loadPrefs(ctx, tx, uid)
		if err != nil {
			return err
		}
		st, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		out = settingsDTO(st, p.tz)
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// SaveSettings saves the reminder settings (optimistic version; 0 before
// the first save).
func (s *Service) SaveSettings(ctx context.Context, in WeeklyReviewSettingsInput) (*WeeklyReviewSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	wd, ok := parseWeekday(in.ReminderWeekday)
	if !ok {
		return nil, apperr.FieldError("body.reminder_weekday", "Choose a day of the week.")
	}
	minute, err := reviewcalc.ParseTime(in.ReminderTime)
	if err != nil {
		return nil, apperr.FieldError("body.reminder_time", "Choose a time on the hour or at :15, :30 or :45 (HH:MM).")
	}
	var out *WeeklyReviewSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		if cur.version != in.Version {
			return apperr.VersionConflict()
		}
		if in.Version == 0 {
			_, err = tx.Exec(ctx, `insert into weekly_review_settings (user_id, reminder_enabled, reminder_weekday, reminder_minute) values ($1,$2,$3,$4)`,
				uid, in.ReminderEnabled, int16(wd), int16(minute))
		} else {
			_, err = tx.Exec(ctx, `update weekly_review_settings set reminder_enabled = $2, reminder_weekday = $3, reminder_minute = $4,
				version = version + 1 where user_id = $1`, uid, in.ReminderEnabled, int16(wd), int16(minute))
		}
		if database.IsUniqueViolation(err, "weekly_review_settings_pkey") {
			return apperr.VersionConflict()
		}
		if err != nil {
			return err
		}
		if err := record(ctx, tx, uid, auditEntitySettings, &uid, "updated", map[string]any{"reminder_enabled": in.ReminderEnabled,
			"reminder_weekday": weekdayName(wd), "reminder_time": reviewcalc.FormatTime(minute)}); err != nil {
			return err
		}
		p, err := loadPrefs(ctx, tx, uid)
		if err != nil {
			return err
		}
		st, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		out = settingsDTO(st, p.tz)
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}
