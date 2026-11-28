// Package yearreview implements Year in Review (docs/WAVE3_FEATURES.md §8,
// docs/FEATURES.md §3.48, ADR-065): a deterministic monthly and yearly
// money recap for a calendar year, a financial year (April–March) or any
// month, shown as story screens and a single-page summary, with a share
// card the device renders (nothing is uploaded).
//
// Nothing here computes a money figure of its own. Money in, money out,
// the savings rate, top categories and merchants, the monthly series and
// unexplained cash are the Analytics endpoints' figures for the same
// period (through Ledger); every other figure is a read function of the
// feature that owns it (through Sources and CardInterest). Both are wired
// in internal/app: this package imports no other feature package. A
// section with no data is hidden, never shown as zero. Recaps are
// computed on request and never cached, so a recap can never disagree
// with Analytics. Only the settings and the notification sent-markers are
// stored. Everything is private to its owner.
package yearreview

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/database"
)

// CurrencyTotals are one currency's cash-flow figures for a period, as
// /analytics/cash-flow totals[] reports them (minor units).
type CurrencyTotals struct {
	Currency      string
	Income        int64
	NetExpense    int64
	NetCashFlow   int64
	SavingsRateBP *int64
	Count         int64
	// Unexplained is the Cash Drawer's unexplained cash (missing cash
	// positive, extra cash negative): never part of spending.
	Unexplained int64
}

// MonthFigure is one month's net spending in one currency (the monthly
// series of /analytics/cash-flow).
type MonthFigure struct {
	Month      time.Time // the month's first day
	Currency   string
	NetExpense int64
}

// CashFlowFigures is /analytics/cash-flow for a period with monthly
// buckets.
type CashFlowFigures struct {
	View   string // reimbursement view: net or gross
	Totals []CurrencyTotals
	Months []MonthFigure
}

// RankedFigure is one ranked category or merchant (largest first within
// its currency).
type RankedFigure struct {
	ID        *uuid.UUID
	Name      string
	SystemKey *string
	Color     *string
	Currency  string
	Minor     int64
	Count     int64
	ShareBP   int64
}

// SpendFigures are the days with spending in a period and the person's
// first tracked day.
type SpendFigures struct {
	Days         []time.Time
	FirstTracked *time.Time
}

// Ledger reads the Analytics figures for a period (inclusive local dates)
// as the caller identified by ctx, through the Analytics service functions
// behind the endpoints (wired in internal/app).
type Ledger interface {
	CashFlow(ctx context.Context, from, to time.Time) (*CashFlowFigures, error)
	TopCategories(ctx context.Context, from, to time.Time) ([]RankedFigure, error)
	TopMerchants(ctx context.Context, from, to time.Time, limit int) ([]RankedFigure, error)
	SpendDays(ctx context.Context, from, to time.Time) (*SpendFigures, error)
}

// CountedFigure is an amount in one currency with how many records make it.
type CountedFigure struct {
	Currency string
	Minor    int64
	Count    int
	// Extra is a second count where a figure has one (subscriptions paid).
	Extra int
}

// GroupFigures are group expenses split and settle-ups done.
type GroupFigures struct {
	ExpensesSplit int
	SettleUps     int
}

// NetWorthPoint is net worth per currency on one date.
type NetWorthPoint struct {
	Date   time.Time
	Live   bool
	Totals map[string]int64
}

// Sources read the other features' figures for a period inside the
// person's RLS transaction (wired in internal/app; a nil source hides its
// section).
type Sources struct {
	// Subscriptions: linked payments per currency (Count payments, Extra
	// subscriptions) and how many subscriptions were cancelled.
	Subscriptions func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CountedFigure, int, error)
	// GoalsReached counts goals reached (tz is the person's time zone).
	GoalsReached func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, tz string, from, to time.Time) (int, error)
	// Kept is Think Twice Kept per currency (Count items).
	Kept func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CountedFigure, error)
	// Groups counts group expenses split and settle-ups done.
	Groups func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) (GroupFigures, error)
	// LoanInterest is interest paid per loan (Count 1 each).
	LoanInterest func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CountedFigure, error)
	// NetWorth is net worth at the start and end of the period (nil when
	// there is no such point).
	NetWorth func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) (start, end *NetWorthPoint, err error)
	// Recovered is what payers paid back on reimbursement claims per
	// currency (Count claims).
	Recovered func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CountedFigure, error)
}

// CardInterest is the interest charged on one credit card in a period.
type CardInterest struct {
	CardID        uuid.UUID
	Currency      string
	InterestMinor int64
}

// CardInterestSource supplies interest charged on the person's credit
// cards from from to to (inclusive local dates) inside their RLS
// transaction. Credit Card Manager implements it through an adapter in
// internal/app; while Service.CardInterest is nil the card-interest
// section is hidden.
type CardInterestSource interface {
	CardInterestInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CardInterest, error)
}

// Service implements Year in Review.
type Service struct {
	DB           *database.DB
	Ledger       Ledger
	Sources      Sources
	CardInterest CardInterestSource
	Now          func() time.Time // injectable clock (tests)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
