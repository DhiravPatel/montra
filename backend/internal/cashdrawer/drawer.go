package cashdrawer

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// Reminder frequencies.
const (
	FrequencyOff      = "off"
	FrequencyWeekly   = "weekly"
	FrequencyBiweekly = "biweekly"
	FrequencyMonthly  = "monthly"
)

// NextReminder is when a count reminder is due: one period after the
// later of the last count and the moment reminders were turned on. Off
// (or never set) has none.
func NextReminder(frequency string, lastCounted, setAt *time.Time) *time.Time {
	if frequency == FrequencyOff || setAt == nil {
		return nil
	}
	base := *setAt
	if lastCounted != nil && lastCounted.After(base) {
		base = *lastCounted
	}
	var next time.Time
	switch frequency {
	case FrequencyWeekly:
		next = base.AddDate(0, 0, 7)
	case FrequencyBiweekly:
		next = base.AddDate(0, 0, 14)
	case FrequencyMonthly:
		next = base.AddDate(0, 1, 0)
	default:
		return nil
	}
	return &next
}

// CashLastCountDTO summarizes the latest whole-drawer count.
type CashLastCountDTO struct {
	ID         uuid.UUID      `json:"id"`
	CountedAt  time.Time      `json:"counted_at"`
	Status     string         `json:"status" enum:"matched,open,resolved,left"`
	Total      apitypes.Money `json:"total"`
	Difference apitypes.Money `json:"difference"`
}

// CashEnvelopeBriefDTO is an envelope on the drawer summary.
type CashEnvelopeBriefDTO struct {
	ID            uuid.UUID       `json:"id"`
	Name          string          `json:"name"`
	Color         string          `json:"color"`
	Balance       apitypes.Money  `json:"balance"`
	MonthlyTarget *apitypes.Money `json:"monthly_target,omitempty"`
	Negative      bool            `json:"negative"`
}

// CashDrawerDTO is one cash account's drawer: balance, last count, reminder
// and envelopes.
type CashDrawerDTO struct {
	AccountID         uuid.UUID              `json:"account_id"`
	AccountName       string                 `json:"account_name"`
	Currency          string                 `json:"currency"`
	Status            string                 `json:"status" enum:"active,archived,closed"`
	Balance           apitypes.Money         `json:"balance" doc:"Tracked balance (all entries, as on the accounts list)"`
	LastCountedAt     *time.Time             `json:"last_counted_at,omitempty"`
	LastCount         *CashLastCountDTO      `json:"last_count,omitempty"`
	ReminderFrequency string                 `json:"reminder_frequency" enum:"off,weekly,biweekly,monthly"`
	NextReminderAt    *time.Time             `json:"next_reminder_at,omitempty"`
	SettingsVersion   int32                  `json:"settings_version" doc:"Send with PATCH .../settings; 0 before the first change"`
	Envelopes         []CashEnvelopeBriefDTO `json:"envelopes" doc:"Active envelopes by position"`
	Unassigned        apitypes.Money         `json:"unassigned"`
}

func drawerOf(ctx context.Context, tx pgx.Tx, a *cashAccount) (CashDrawerDTO, error) {
	b, envs, _, err := board(ctx, tx, a, false)
	if err != nil {
		return CashDrawerDTO{}, err
	}
	d := CashDrawerDTO{AccountID: a.ID, AccountName: a.Name, Currency: a.Currency, Status: a.Status, Balance: b.Balance, Unassigned: b.Unassigned,
		ReminderFrequency: FrequencyOff, Envelopes: []CashEnvelopeBriefDTO{}}
	for _, e := range envs {
		if e.Status == "active" {
			d.Envelopes = append(d.Envelopes, CashEnvelopeBriefDTO{ID: e.ID, Name: e.Name, Color: e.Color, Balance: e.Balance, MonthlyTarget: e.MonthlyTarget,
				Negative: e.Negative})
		}
	}
	var lc CashLastCountDTO
	var total, diff int64
	err = tx.QueryRow(ctx, `select id, counted_at, status, total_minor, difference_minor from cash_counts
		where account_id = $1 and envelope_id is null order by counted_at desc, id desc limit 1`, a.ID).Scan(&lc.ID, &lc.CountedAt, &lc.Status, &total, &diff)
	if err != nil && !database.IsNoRows(err) {
		return CashDrawerDTO{}, err
	}
	if err == nil {
		lc.Total, lc.Difference = m(total, a.Currency), m(diff, a.Currency)
		d.LastCount, d.LastCountedAt = &lc, &lc.CountedAt
	}
	var setAt *time.Time
	err = tx.QueryRow(ctx, `select reminder_frequency, reminder_set_at, version from cash_drawer_settings where account_id = $1`, a.ID).
		Scan(&d.ReminderFrequency, &setAt, &d.SettingsVersion)
	if err != nil && !database.IsNoRows(err) {
		return CashDrawerDTO{}, err
	}
	d.NextReminderAt = NextReminder(d.ReminderFrequency, d.LastCountedAt, setAt)
	return d, nil
}

// Drawers lists the caller's active cash accounts as drawers (the
// cash_drawer dashboard widget).
func (s *Service) Drawers(ctx context.Context) ([]CashDrawerDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []CashDrawerDTO{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select id, name, currency, status from financial_accounts where user_id = $1 and account_type = 'cash'
			and status = 'active' order by display_order, created_at, id limit 50`, uid)
		if err != nil {
			return err
		}
		accts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (cashAccount, error) {
			var a cashAccount
			err := r.Scan(&a.ID, &a.Name, &a.Currency, &a.Status)
			return a, err
		})
		if err != nil {
			return err
		}
		for i := range accts {
			d, err := drawerOf(ctx, tx, &accts[i])
			if err != nil {
				return err
			}
			out = append(out, d)
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// Drawer returns one cash account's drawer.
func (s *Service) Drawer(ctx context.Context, accountID uuid.UUID) (*CashDrawerDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out CashDrawerDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		a, err := loadCashAccount(ctx, tx, uid, accountID, false)
		if err != nil {
			return err
		}
		out, err = drawerOf(ctx, tx, a)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// CashDrawerSettingsPatch changes a drawer's count reminder.
type CashDrawerSettingsPatch struct {
	Version           int32  `json:"version" minimum:"0" doc:"settings_version from the drawer (0 before the first change)"`
	ReminderFrequency string `json:"reminder_frequency" enum:"off,weekly,biweekly,monthly"`
}

// UpdateSettings sets the count reminder. Turning it on (or changing the
// frequency) starts the period from now unless a later count does.
func (s *Service) UpdateSettings(ctx context.Context, accountID uuid.UUID, p CashDrawerSettingsPatch) (*CashDrawerDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out CashDrawerDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		a, err := loadCashAccount(ctx, tx, uid, accountID, true)
		if err != nil {
			return err
		}
		var version int32
		var freq string
		err = tx.QueryRow(ctx, `select version, reminder_frequency from cash_drawer_settings where account_id = $1 for update`, a.ID).Scan(&version, &freq)
		switch {
		case database.IsNoRows(err):
			if p.Version != 0 {
				return apperr.VersionConflict()
			}
			if _, err := tx.Exec(ctx, `insert into cash_drawer_settings (account_id, user_id, reminder_frequency, reminder_set_at)
				values ($1,$2,$3,case when $3 <> 'off' then $4::timestamptz end)`, a.ID, uid, p.ReminderFrequency, s.now()); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			if p.Version != version {
				return apperr.VersionConflict()
			}
			if _, err := tx.Exec(ctx, `update cash_drawer_settings set reminder_frequency = $2,
				reminder_set_at = case when $2 = 'off' then reminder_set_at when $2 <> $3 or reminder_set_at is null then $4::timestamptz else reminder_set_at end,
				version = version + 1 where account_id = $1`, a.ID, p.ReminderFrequency, freq, s.now()); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "cash_drawer", EntityID: &a.ID, Action: "settings_updated",
			Changes: map[string]any{"reminder_frequency": p.ReminderFrequency}}); err != nil {
			return err
		}
		out, err = drawerOf(ctx, tx, a)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}
