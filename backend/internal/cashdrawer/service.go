// Package cashdrawer implements Cash Drawer (docs/PENDING_FEATURE.md §7):
// counting a cash account's notes and coins, comparing the count with the
// tracked balance and resolving the difference (forgotten expenses or
// incomes, an unexplained balance adjustment, or leaving it), ATM
// withdrawal and deposit shortcuts, envelopes inside one cash account,
// count reminders and the cash-leak report.
//
// The counting and envelope arithmetic is domain/cashcount; transactions,
// transfers and adjustments go through the finance service so the ledger,
// audit trail and events stay the same as everywhere else. Everything is
// owner-only: another person's drawer answers 404.
package cashdrawer

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cashcount"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// Service is the Cash Drawer application service.
type Service struct {
	DB      *database.DB
	Finance *finance.Service
	Now     func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// cashAccount is a cash account loaded for the caller.
type cashAccount struct {
	ID       uuid.UUID
	Name     string
	Currency string
	Status   string
}

// loadCashAccount loads one of the caller's cash accounts (locked for
// update when lock is set). Someone else's account, or a household account
// shared with the caller, answers 404; any other account type answers
// not_cash_account; writes refuse archived and closed accounts.
func loadCashAccount(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, write bool) (*cashAccount, error) {
	q := `select id, name, currency, status, account_type from financial_accounts where id = $1 and user_id = $2`
	if write {
		q += ` for update`
	}
	var a cashAccount
	var typ string
	if err := tx.QueryRow(ctx, q, id, uid).Scan(&a.ID, &a.Name, &a.Currency, &a.Status, &typ); err != nil {
		if database.IsNoRows(err) {
			return nil, apperr.NotFound("account")
		}
		return nil, err
	}
	if typ != "cash" {
		return nil, apperr.Rule("not_cash_account", "Cash Drawer works on cash accounts only.", map[string]string{"account_type": typ})
	}
	if write && a.Status != "active" {
		return nil, apperr.Rule("account_inactive", "This account is archived or closed. Restore it to use Cash Drawer.", nil)
	}
	return &a, nil
}

// balanceAt is the account's tracked balance from the ledger, as of a
// local date (nil: every entry, the balance the accounts list shows).
func balanceAt(ctx context.Context, tx pgx.Tx, accountID uuid.UUID, date *string) (int64, error) {
	var b int64
	err := tx.QueryRow(ctx, `select coalesce(sum(amount_minor), 0)::bigint from account_ledger_entries
		where account_id = $1 and ($2::date is null or effective_date <= $2::date)`, accountID, date).Scan(&b)
	return b, err
}

// localToday is today's date (YYYY-MM-DD) in the caller's time zone.
func localToday(ctx context.Context, tx pgx.Tx, uid uuid.UUID, now time.Time) (string, *time.Location, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return "", nil, err
	}
	return now.In(u.Loc).Format("2006-01-02"), u.Loc, nil
}

func m(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

// countErr maps a domain counting error on line i to a field error.
func countErr(err error) error {
	var le *cashcount.LineError
	field := "body.lines"
	if errors.As(err, &le) {
		field = "body.lines[" + strconv.Itoa(le.Index) + "]"
		err = le.Err
	}
	switch {
	case errors.Is(err, cashcount.ErrDuplicate):
		return apperr.FieldError(field, "This denomination is listed twice.")
	case errors.Is(err, cashcount.ErrInvalidQuantity):
		return apperr.FieldError(field+".quantity", "Enter how many pieces, from 0 to 1,000,000.")
	case errors.Is(err, cashcount.ErrInvalidValue):
		return apperr.FieldError(field+".value", "Enter a positive denomination.")
	case errors.Is(err, cashcount.ErrInvalidKind):
		return apperr.FieldError(field+".kind", "Choose note or coin.")
	case errors.Is(err, cashcount.ErrTooMany):
		return apperr.FieldError("body.lines", "A count can list at most 60 denominations.")
	case errors.Is(err, cashcount.ErrTotalOutOfRange):
		return apperr.FieldError(field, "The total is too large.")
	}
	return err
}
