package yearreview

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/recap"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// YearReviewSettings are the person's Year in Review settings.
type YearReviewSettings struct {
	YearlyNotification  bool  `json:"yearly_notification" doc:"\"Your year in review is ready.\" on 1 January (on unless turned off)"`
	MonthlyNotification bool  `json:"monthly_notification" doc:"\"Your monthly recap is ready.\" on the 1st for the previous month (off unless turned on)"`
	DashboardPinned     bool  `json:"dashboard_pinned" doc:"Keep the dashboard card all year (otherwise 1 December–31 January only)"`
	Version             int32 `json:"version" doc:"0 until the first save"`
}

// YearReviewSettingsInput replaces the settings.
type YearReviewSettingsInput struct {
	YearlyNotification  bool  `json:"yearly_notification"`
	MonthlyNotification bool  `json:"monthly_notification"`
	DashboardPinned     bool  `json:"dashboard_pinned"`
	Version             int32 `json:"version" minimum:"0" doc:"The version you read (0 before the first save)"`
}

// YearReviewOverview lists the recaps that can be opened and the settings.
type YearReviewOverview struct {
	Today          string             `json:"today" doc:"Your local date"`
	Timezone       string             `json:"timezone"`
	HasData        bool               `json:"has_data" doc:"You have recorded transactions (otherwise there is nothing to recap yet)"`
	Featured       *YearReviewPeriod  `json:"featured,omitempty" doc:"The recap to lead with: this year in December, last year in January, otherwise last month. Absent without data"`
	Years          []YearReviewPeriod `json:"years" doc:"Calendar years that are open, newest first"`
	FinancialYears []YearReviewPeriod `json:"financial_years" doc:"Financial years (April–March) that are open, newest first"`
	Months         []YearReviewPeriod `json:"months" doc:"The last 24 months that are open, newest first"`
	NextYearOpens  string             `json:"next_year_opens_on" doc:"When this calendar year's recap opens (1 December)"`
	InSeason       bool               `json:"in_season" doc:"1 December to 31 January"`
	DashboardCard  bool               `json:"dashboard_card" doc:"Show the dashboard card: in season or pinned, and there is a recap to open"`
	Settings       YearReviewSettings `json:"settings"`
}

func loadSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID, out *YearReviewSettings, lock bool) error {
	q := `select yearly_notification, monthly_notification, dashboard_pinned, version from year_review_settings where user_id = $1`
	if lock {
		q += ` for update`
	}
	*out = YearReviewSettings{YearlyNotification: true}
	err := tx.QueryRow(ctx, q, uid).Scan(&out.YearlyNotification, &out.MonthlyNotification, &out.DashboardPinned, &out.Version)
	if database.IsNoRows(err) {
		return nil
	}
	return err
}

// firstTracked is the person's first posted transaction date (any kind
// except an opening balance), or nil.
func firstTracked(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*time.Time, error) {
	var d *time.Time
	err := tx.QueryRow(ctx, `select min(local_date) from transactions where user_id = $1 and deleted_at is null and status = 'posted'
		and type <> 'opening_balance'`, uid).Scan(&d)
	return d, err
}

func periodList(ps []recap.Period, today time.Time) []YearReviewPeriod {
	out := make([]YearReviewPeriod, 0, len(ps))
	for _, p := range ps {
		out = append(out, periodDTO(p, today))
	}
	return out
}

// Overview lists the caller's recaps that can be opened today.
func (s *Service) Overview(ctx context.Context) (*YearReviewOverview, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := &YearReviewOverview{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today := recap.Today(s.now(), u.Loc)
		out.Today, out.Timezone = recap.DateString(today), u.Timezone
		out.NextYearOpens = recap.DateString(recap.Year(today.Year()).AvailableFrom())
		out.InSeason = recap.DashboardSeason(today)
		if err := loadSettings(ctx, tx, uid, &out.Settings, false); err != nil {
			return err
		}
		first, err := firstTracked(ctx, tx, uid)
		if err != nil {
			return err
		}
		years, fys, months := recap.Periods(today, first)
		out.Years, out.FinancialYears, out.Months = periodList(years, today), periodList(fys, today), periodList(months, today)
		out.HasData = first != nil
		if f := recap.Featured(today); first != nil && f.Available(today) {
			if _, to := f.Bounds(); !to.Before(recap.Day(*first)) {
				d := periodDTO(f, today)
				out.Featured = &d
			}
		}
		out.DashboardCard = out.Featured != nil && (out.InSeason || out.Settings.DashboardPinned)
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// UpdateSettings replaces the caller's settings (optimistic version).
func (s *Service) UpdateSettings(ctx context.Context, in YearReviewSettingsInput) (*YearReviewSettings, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := &YearReviewSettings{}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := loadSettings(ctx, tx, uid, out, true); err != nil {
			return err
		}
		if out.Version != in.Version {
			return apperr.VersionConflict()
		}
		if err := tx.QueryRow(ctx, `insert into year_review_settings (user_id, yearly_notification, monthly_notification, dashboard_pinned)
			values ($1,$2,$3,$4) on conflict (user_id) do update set yearly_notification = excluded.yearly_notification,
			monthly_notification = excluded.monthly_notification, dashboard_pinned = excluded.dashboard_pinned,
			version = year_review_settings.version + 1
			returning yearly_notification, monthly_notification, dashboard_pinned, version`,
			uid, in.YearlyNotification, in.MonthlyNotification, in.DashboardPinned).
			Scan(&out.YearlyNotification, &out.MonthlyNotification, &out.DashboardPinned, &out.Version); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "year_review_settings", Action: "updated",
			Changes: map[string]any{"yearly_notification": in.YearlyNotification, "monthly_notification": in.MonthlyNotification,
				"dashboard_pinned": in.DashboardPinned}})
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}
