package forecast

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
)

// SafeFigure is one currency's safe-to-spend result as other features read it.
type SafeFigure struct {
	Currency string
	// AmountMinor is balance − outflows − buffers and may be negative (a
	// shortfall: Short is true and −AmountMinor is what is missing).
	AmountMinor int64
	Short       bool
	// Before is the next income day, or the last forecast day.
	Before time.Time
}

// Summary is the forecast in figures, for features that read it through
// wiring (the Weekly Review and the Money Health Check).
type Summary struct {
	Today       time.Time
	HorizonDays int
	HasAccounts bool
	// LowDays is the number of days in the horizon on which at least one
	// account is under its buffer; LowAccounts how many accounts have a low
	// day; FirstLowOn the first low day.
	LowDays     int
	LowAccounts int
	FirstLowOn  *time.Time
	// Safe has one figure per currency of the spending accounts.
	Safe []SafeFigure
	// Excluded counts items left out of the totals (amount unknown, no
	// account, and so on); OpenPlannedPastDue the planned items whose date
	// has passed and that are still open ("did this happen?").
	Excluded           int
	OpenPlannedPastDue int
}

// SummaryInTx computes uid's forecast with their saved settings inside tx
// (their RLS transaction) and returns its figures. It saves nothing.
func (s *Service) SummaryInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (Summary, error) {
	c, err := s.compute(ctx, tx, uid, options{})
	if err != nil {
		return Summary{}, err
	}
	out := Summary{Today: c.today, HorizonDays: c.dto.HorizonDays, HasAccounts: c.dto.HasAccounts, LowDays: c.res.LowDays,
		FirstLowOn: c.res.FirstLowOn, Excluded: c.dto.ExcludedCounts.Total, Safe: make([]SafeFigure, 0, len(c.res.Safe))}
	for _, a := range c.res.Accounts {
		if a.LowDays > 0 {
			out.LowAccounts++
		}
	}
	for _, f := range c.res.Safe {
		out.Safe = append(out.Safe, SafeFigure{Currency: f.Currency, AmountMinor: f.Amount, Short: f.Short, Before: f.Before})
	}
	if err := tx.QueryRow(ctx, `select count(*) from forecast_planned_items where user_id = $1 and status = 'open' and planned_on < $2`,
		uid, c.today).Scan(&out.OpenPlannedPastDue); err != nil {
		return Summary{}, err
	}
	return out, nil
}

// LowDaysInTx is the number of days in uid's saved horizon on which at
// least one of their accounts is projected under its buffer (0 when none),
// computed inside tx (their RLS transaction).
func (s *Service) LowDaysInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (int, error) {
	sum, err := s.SummaryInTx(ctx, tx, uid)
	return sum.LowDays, err
}

// CalendarEntry is the start of a low stretch for the planning calendar
// (kind low_balance, entity account).
type CalendarEntry struct {
	Date        time.Time // the first low day of the stretch
	AccountID   uuid.UUID
	AccountName string // shown in the app only, never in notifications
	Days        int
	Lowest      apitypes.Money
}

// CalendarInTx lists the low stretches of uid's accounts that begin
// between from and to (inclusive, local dates at UTC midnight), one entry
// per account and stretch on its first low day. The forecast reaches at
// most 90 days from today, so later ranges have none.
func (s *Service) CalendarInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CalendarEntry, error) {
	u, err := s.userToday(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	if to.Before(u) || from.After(u.AddDate(0, 0, MaxHorizonDays)) {
		return []CalendarEntry{}, nil
	}
	c, err := s.compute(ctx, tx, uid, options{horizon: MaxHorizonDays})
	if err != nil {
		return nil, err
	}
	out := []CalendarEntry{}
	for i, a := range c.res.Accounts {
		for _, st := range a.Stretches {
			if st.From.Before(from) || st.From.After(to) {
				continue
			}
			out = append(out, CalendarEntry{Date: st.From, AccountID: c.accounts[i].ID, AccountName: c.accounts[i].Name, Days: st.Days,
				Lowest: money(st.Lowest, a.Currency)})
		}
	}
	return out, nil
}

// CardAccountsInTx returns the IDs of uid's credit card accounts (any
// status) inside tx, for wiring that needs to know whether a liability
// sits on a card (a loan on a card is billed on that card's statement).
func CardAccountsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := tx.Query(ctx, `select id from financial_accounts where user_id = $1 and account_type = 'credit_card'`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
