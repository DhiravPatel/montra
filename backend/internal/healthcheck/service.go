// Package healthcheck implements the Money Health Check
// (docs/WAVE4_FEATURES.md §5, docs/FEATURES.md §3.53, ADR-073): a short
// checklist of measures of the person's own money (Cushion, Savings rate,
// Debt load, Card utilization, Budgets kept, Bills on time, Cover on
// record, Records up to date), each with its figure, how it was worked
// out, its band against thresholds the person can change, and its history
// from monthly and on-demand snapshots.
//
// There is no hidden score (R1): the headline is "x of y measures in the
// good band". The arithmetic is pure (internal/domain/healthcalc). Every
// input arrives through the Sources hooks wired in
// internal/app/healthcheck_wiring.go, inside the person's RLS transaction,
// so this package depends on none of the features it reads. Only the
// person's base currency is counted; figures in other currencies are
// listed as not included and never converted. Nothing here is advice.
package healthcheck

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// Account is one of the person's active accounts with its tracked balance.
type Account struct {
	ID        uuid.UUID
	Name      string
	Type      string
	Currency  string
	Liability bool
	Balance   int64
}

// Category is one of the person's active spending categories.
type Category struct {
	ID       uuid.UUID
	ParentID *uuid.UUID
	Name     string
}

// Flow is one currency's income and spending in a window, as analytics
// counts them (transfers excluded, refunds reduce spending, the person's
// reimbursement view). Counted is the number of counted transactions.
type Flow struct {
	Currency string
	Income   int64
	Spending int64
	Counted  int64
}

// BudgetPeriod is one closed period of a personal budget.
type BudgetPeriod struct {
	BudgetID uuid.UUID
	Currency string
	Start    time.Time
	End      time.Time
	Limit    int64
	Spent    int64
}

// BillDue is one occurrence of a personal bill that fell due.
type BillDue struct {
	BillID   uuid.UUID
	Currency string
	DueOn    time.Time
	Paid     bool
	PaidOn   *time.Time // nil when the payment date is unknown
}

// Loan is one open loan.
type Loan struct {
	ID       uuid.UUID
	Label    string
	Currency string
	EMI      int64
	// OnCard: the loan sits on a credit card account (a card EMI), so it is
	// billed on that card's statement and counted once, in its minimum due.
	OnCard bool
	// Paused: a moratorium covers the current installment.
	Paused bool
}

// Card is one managed, active credit card.
type Card struct {
	ID          uuid.UUID
	Name        string
	Currency    string
	Outstanding int64
	Limit       *int64
	// MinimumDue is the minimum due of the newest recorded statement (nil
	// when no statement is recorded).
	MinimumDue *int64
}

// Cover is the cover on record (Insurance Tracker).
type Cover struct {
	HasHealth bool
	HasLife   bool
}

// Activity is how up to date the records are.
type Activity struct {
	LastOn        *time.Time
	Categorizable int64
	Uncategorized int64
}

// Sources are the readers the measures use, wired in
// internal/app/healthcheck_wiring.go. Each runs inside the caller's RLS
// transaction. A nil source makes its measures "not enough data" (reason
// source_unavailable); nil Accounts or Categories read as none.
type Sources struct {
	Accounts   func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Account, error)
	Categories func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Category, error)
	// CashFlow returns one Flow per currency for the window from..to (local
	// dates at UTC midnight, inclusive), limited to the categories when any
	// are given, and the reimbursement view used (net or gross).
	CashFlow func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time, categories []uuid.UUID) ([]Flow, string, error)
	// Budgets returns up to periods closed periods of each active budget.
	Budgets func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, periods int) ([]BudgetPeriod, error)
	Bills   func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]BillDue, error)
	Loans   func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Loan, error)
	Cards   func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]Card, error)
	Cover   func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*Cover, error)
	// Activity reads the latest transaction date on or before to and the
	// categorized share of from..to.
	Activity func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) (Activity, error)
}

// Service implements the Money Health Check.
type Service struct {
	DB *database.DB
	// ReadDB is an RLS-enforcing (montra_app) pool the worker uses to
	// compute each person's measures as that person for the monthly
	// snapshot (the sources rely on row-level security). The API leaves it
	// nil and uses DB; a worker without one saves no monthly snapshots
	// (fail closed).
	ReadDB  *database.DB
	Now     func() time.Time // injectable clock (tests)
	Sources Sources
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

// localDay is t's calendar date in loc at UTC midnight.
func localDay(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

func dateStr(t time.Time) string { return finance.LocalDateString(t) }

func money(minor int64, cur string) *apitypes.Money {
	m := apitypes.M(minor, cur)
	return &m
}

func ptr[T any](v T) *T { return &v }

func record(ctx context.Context, tx pgx.Tx, uid uuid.UUID, entity string, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: entity, EntityID: &id, Action: action, Changes: changes})
}
