// Package weeklyreview implements the Weekly Review (docs/WAVE4_FEATURES.md
// §6, docs/FEATURES.md §3.54, ADR-074): a guided weekly tidy-up that lists
// what needs attention in the person's own records, each task with a count
// and a link to the exact screen and filter the count comes from, the week
// in numbers, finishing the week with a snapshot and a private note, a
// streak of weeks finished in a row, and an optional weekly reminder.
//
// Tasks are computed live on every read (R1): each one is a TaskProvider
// wired in internal/app/weeklyreview_wiring.go that reuses the read path of
// the screen it links to, so the count always equals what that screen
// shows. This package depends on none of those features. A task whose
// count is zero is not shown, unless it had something to do earlier in
// the same week: then it is shown ticked (done). The tone is neutral (R2):
// counts and links only. One review per week; finishing is idempotent; a
// finished review is immutable except its note (R3). Everything is private
// to its owner: another person's review answers 404.
package weeklyreview

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/reviewcalc"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// Task codes: stable identifiers of the tasks, in display order.
const (
	TaskUncategorized    = "uncategorized_transactions" // expenses and incomes without a category
	TaskOldPending       = "old_pending_transactions"   // pending transactions dated 7 or more days ago
	TaskReceipts         = "receipts_to_review"         // receipts waiting to be reviewed
	TaskTransfers        = "possible_transfers"         // expense + income pairs that look like transfers
	TaskDuplicates       = "possible_duplicates"        // active "possible duplicate" insights
	TaskBillsDue         = "bills_due"                  // bills due in the next 7 days or overdue
	TaskBudgets          = "budgets_near_limit"         // budgets over or close to the limit
	TaskRenewals         = "subscriptions_renewing"     // subscriptions renewing this week
	TaskGoalsBehind      = "goals_behind"               // goals behind their pace
	TaskIOUs             = "ious_waiting"               // IOUs waiting for the person's answer
	TaskClaimDrafts      = "claim_drafts"               // reimbursement claims still in draft
	TaskPlannedPastDue   = "planned_past_due"           // planned items whose date has passed
	TaskForecastLowDays  = "forecast_low_days"          // days in the forecast with a low balance
	maxNoteRunes         = 1000
	historyPageMax       = 100
	historyPageDefault   = 30
	statusOpen           = "open"
	statusDone           = "done"
	statusSkipped        = "skipped"
	reviewOpen           = "open"
	reviewFinished       = "finished"
	pendingAgeDays       = 7
	billsDueWithinDays   = 7
	auditEntityReview    = "weekly_review"
	auditEntitySettings  = "weekly_review_settings"
	auditEntityTaskMarks = "weekly_review_task"
)

// TaskCodes lists every task code in display order (the contract enum).
var TaskCodes = []string{TaskUncategorized, TaskOldPending, TaskReceipts, TaskTransfers, TaskDuplicates, TaskBillsDue, TaskBudgets,
	TaskRenewals, TaskGoalsBehind, TaskIOUs, TaskClaimDrafts, TaskPlannedPastDue, TaskForecastLowDays}

// PendingAgeDays and BillsDueWithinDays are the fixed windows of two tasks.
const (
	PendingAgeDays     = pendingAgeDays
	BillsDueWithinDays = billsDueWithinDays
)

// Week is the review week a task is computed for: local calendar dates
// (midnight UTC values) in the person's time zone and week start.
type Week struct {
	Start, End, Today time.Time
	Timezone          string
	WeekStart         time.Weekday
}

// TaskCount is a provider's answer: how many things need attention and the
// web path of the screen and filter that lists exactly them (IDs and
// filter values only). Mobile maps the same paths.
type TaskCount struct {
	Count int
	Link  string
}

// TaskProvider computes one task for the person inside their RLS
// transaction. A feature the person does not use answers 0.
type TaskProvider struct {
	Code  string
	Count func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, w Week) (TaskCount, error)
}

// Numbers computes the week in numbers for the week and the week before
// (wired to the analytics service; nil leaves it empty).
type Numbers func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, w Week) ([]WeekCurrencyNumbers, error)

// Service implements the Weekly Review.
type Service struct {
	DB  *database.DB
	Now func() time.Time // injectable clock (tests)
	// Tasks are the task providers in display order, wired in
	// internal/app/weeklyreview_wiring.go. Append only; unknown codes are
	// ignored.
	Tasks []TaskProvider
	// Numbers is the week in numbers (analytics), shown in the app only.
	Numbers Numbers
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func userCtx(ctx context.Context) (uuid.UUID, error) { return identity.UserID(ctx) }

func dateStr(t time.Time) string { return t.Format(reviewcalc.DateLayout) }

func knownTask(code string) bool {
	for _, c := range TaskCodes {
		if c == code {
			return true
		}
	}
	return false
}

// prefs are the person's calendar preferences.
type prefs struct {
	tz        string
	loc       *time.Location
	weekStart time.Weekday
}

func loadPrefs(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (prefs, error) {
	var p prefs
	var ws int16
	if err := tx.QueryRow(ctx, `select timezone, week_start from user_preferences where user_id = $1`, uid).Scan(&p.tz, &ws); err != nil {
		return p, err
	}
	loc, err := time.LoadLocation(p.tz)
	if err != nil {
		loc, p.tz = time.UTC, "UTC"
	}
	p.loc, p.weekStart = loc, time.Weekday(ws)
	return p, nil
}

// currentWeek is the person's review week now.
func (s *Service) currentWeek(p prefs) Week {
	w := reviewcalc.Current(s.now(), p.loc, p.weekStart)
	return Week{Start: w.Start, End: w.End, Today: reviewcalc.LocalDate(s.now(), p.loc), Timezone: p.tz, WeekStart: p.weekStart}
}

func (w Week) calc() reviewcalc.Week { return reviewcalc.Week{Start: w.Start, End: w.End} }

// cleanNote cleans the optional private note: at most 1000 characters,
// never a card number, CVV, PIN, OTP or password. Empty returns nil.
func cleanNote(field, s string) (*string, error) {
	out, err := textsafe.Clean(s, 0, maxNoteRunes)
	if err != nil {
		code, params := textsafe.Problem(err, 0, maxNoteRunes)
		if code == textsafe.CodeTooLong {
			return nil, apperr.FieldCode(field, code, "Keep the note to 1000 characters.", params)
		}
		return nil, apperr.FieldCode(field, code, "This text contains characters that are not allowed.", nil)
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return nil, nil
	}
	if textsafe.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret,
			"Never store card or account numbers, CVVs, PINs, OTPs or passwords here.", nil)
	}
	return &out, nil
}

func record(ctx context.Context, tx pgx.Tx, uid uuid.UUID, entity string, id *uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: entity, EntityID: id, Action: action, Changes: changes})
}

// lockUser serialises the person's review writes (finish, skip).
func lockUser(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('weekly_review:' || $1::text, 0))`, uid)
	return err
}

type memoKey struct{}

// withMemo gives one review computation a cache for reads that several
// providers share (Memo).
func withMemo(ctx context.Context) context.Context {
	if _, ok := ctx.Value(memoKey{}).(map[string]any); ok {
		return ctx
	}
	return context.WithValue(ctx, memoKey{}, map[string]any{})
}

// Memo returns what fn computes, once per review computation for key:
// providers that read the same expensive figure (the forecast's low days
// and planned items past their date) share one computation. Outside a
// review computation it simply calls fn.
func Memo[T any](ctx context.Context, key string, fn func() (T, error)) (T, error) {
	m, ok := ctx.Value(memoKey{}).(map[string]any)
	if !ok {
		return fn()
	}
	if v, ok := m[key].(T); ok {
		return v, nil
	}
	v, err := fn()
	if err == nil {
		m[key] = v
	}
	return v, err
}
