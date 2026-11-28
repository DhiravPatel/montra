package weeklyreview

import (
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/apitypes"
)

// weekdayNames are the wire names of weekdays (index = time.Weekday).
var weekdayNames = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func weekdayName(d time.Weekday) string { return weekdayNames[int(d)%7] }

func parseWeekday(s string) (time.Weekday, bool) {
	for i, n := range weekdayNames {
		if n == s {
			return time.Weekday(i), true
		}
	}
	return 0, false
}

// WeeklyReviewWeek is a review week in the person's time zone.
type WeeklyReviewWeek struct {
	Start        string `json:"start" doc:"First day (YYYY-MM-DD, local)"`
	End          string `json:"end" doc:"Last day (start + 6)"`
	Timezone     string `json:"timezone"`
	WeekStartsOn string `json:"week_starts_on" enum:"sunday,monday,tuesday,wednesday,thursday,friday,saturday" doc:"Your week start preference (for a finished review: when it was finished)"`
}

// WeeklyReviewTask is one task of the review.
type WeeklyReviewTask struct {
	Code   string `json:"code" enum:"uncategorized_transactions,old_pending_transactions,receipts_to_review,possible_transfers,possible_duplicates,bills_due,budgets_near_limit,subscriptions_renewing,goals_behind,ious_waiting,claim_drafts,planned_past_due,forecast_low_days" doc:"Stable task code; clients localize by it. New codes may be added; clients skip codes they do not know"`
	Count  int    `json:"count" doc:"How many things need attention now: exactly what the linked screen shows with the linked filter (0 when done)"`
	Status string `json:"status" enum:"open,done,skipped" doc:"open: something to do; done: it had something to do this week and now has nothing (ticked by itself); skipped: marked \"not this week\" (the count is still live)"`
	Link   string `json:"link" doc:"Web path of the screen and filter the count comes from (filter values only, no names); mobile maps the same paths"`
}

// WeeklyReviewStreak is the run of weeks finished in a row.
type WeeklyReviewStreak struct {
	Weeks            int     `json:"weeks" doc:"Consecutive finished weeks ending with this week, or with last week while this one is open; a missed week resets it to 0"`
	FinishedThisWeek bool    `json:"finished_this_week"`
	Since            *string `json:"since,omitempty" doc:"Start of the first week of the run"`
	Longest          int     `json:"longest" doc:"The longest run of finished weeks"`
}

// WeekCategoryNumbers is one of the week's largest spending categories.
type WeekCategoryNumbers struct {
	CategoryID *uuid.UUID     `json:"category_id,omitempty" doc:"Absent for uncategorized"`
	Name       string         `json:"name"`
	SystemKey  *string        `json:"system_key,omitempty"`
	Amount     apitypes.Money `json:"amount" doc:"Net spending (subcategories included)"`
	ShareBP    int64          `json:"share_bp" doc:"Share of the week's net spending in this currency, basis points"`
	Link       string         `json:"link" doc:"The transactions counted"`
}

// WeekLargestTransaction is the week's largest spending transaction in one
// currency.
type WeekLargestTransaction struct {
	TransactionID uuid.UUID      `json:"transaction_id"`
	LocalDate     string         `json:"local_date"`
	Description   *string        `json:"description,omitempty"`
	MerchantName  *string        `json:"merchant_name,omitempty"`
	CategoryName  *string        `json:"category_name,omitempty"`
	Amount        apitypes.Money `json:"amount" doc:"An expense, or your share of a group expense"`
	Link          string         `json:"link"`
}

// WeekCurrencyNumbers is the week in numbers in one currency (never added
// to another currency).
type WeekCurrencyNumbers struct {
	Currency         string                  `json:"currency"`
	Spending         apitypes.Money          `json:"spending" doc:"Net spending this week (refunds reduce it; transfers excluded)"`
	PreviousSpending apitypes.Money          `json:"previous_spending" doc:"Net spending the week before"`
	SpendingChange   apitypes.Money          `json:"spending_change" doc:"spending − previous_spending"`
	Income           apitypes.Money          `json:"income"`
	PreviousIncome   apitypes.Money          `json:"previous_income"`
	IncomeChange     apitypes.Money          `json:"income_change" doc:"income − previous_income"`
	TopCategories    []WeekCategoryNumbers   `json:"top_categories" doc:"The three largest spending categories"`
	Largest          *WeekLargestTransaction `json:"largest_transaction,omitempty"`
}

// WeekNumbers is "the week in numbers": in the app only, never in a
// notification.
type WeekNumbers struct {
	From         string                `json:"from"`
	To           string                `json:"to"`
	PreviousFrom string                `json:"previous_from"`
	PreviousTo   string                `json:"previous_to"`
	Currencies   []WeekCurrencyNumbers `json:"currencies"`
	Notes        []string              `json:"notes" doc:"English; localize by note_codes"`
	NoteCodes    []string              `json:"note_codes" enum:"posted_only,excludes_transfers_adjustments,refunds_reduce_spending,currencies_separate"`
}

var numberNotes = []string{
	"Posted transactions only, as on the analytics screens.",
	"Transfers and balance adjustments are not spending or income.",
	"Refunds reduce spending.",
	"Each currency is shown on its own and never added to another.",
}

var numberNoteCodes = []string{"posted_only", "excludes_transfers_adjustments", "refunds_reduce_spending", "currencies_separate"}

// WeeklyReview is this week's review.
type WeeklyReview struct {
	Week           WeeklyReviewWeek    `json:"week"`
	Today          string              `json:"today"`
	Status         string              `json:"status" enum:"open,finished" doc:"finished once this week's review is finished"`
	Tasks          []WeeklyReviewTask  `json:"tasks" doc:"Tasks with something to do (open or skipped) and those done this week, in a fixed order. A task with nothing to do that had nothing to do all week is not listed"`
	OpenTasks      int                 `json:"open_tasks"`
	DoneTasks      int                 `json:"done_tasks"`
	SkippedTasks   int                 `json:"skipped_tasks"`
	Streak         WeeklyReviewStreak  `json:"streak"`
	Numbers        WeekNumbers         `json:"numbers"`
	FinishedReview *WeeklyReviewRecord `json:"finished_review,omitempty" doc:"This week's finished review"`
}

// WeeklyReviewSummary is the dashboard widget weekly_review.
type WeeklyReviewSummary struct {
	Week      WeeklyReviewWeek   `json:"week"`
	Status    string             `json:"status" enum:"open,finished"`
	OpenTasks int                `json:"open_tasks" doc:"Tasks with something to do and not marked \"not this week\""`
	Streak    WeeklyReviewStreak `json:"streak"`
}

// WeeklyReviewSnapshotTask is a task as it was when the review was finished.
type WeeklyReviewSnapshotTask struct {
	Code   string `json:"code" doc:"A task code (see WeeklyReviewTask.code)"`
	Count  int    `json:"count"`
	Status string `json:"status" enum:"open,done,skipped"`
}

// WeeklyReviewRecord is a finished review.
type WeeklyReviewRecord struct {
	ID            uuid.UUID                  `json:"id"`
	Week          WeeklyReviewWeek           `json:"week" doc:"The week as it was when finished"`
	CountsFor     WeeklyReviewWeek           `json:"counts_for_week" doc:"The week it counts for under your current week start: the one sharing at least four of its days (the same week unless you changed your week start)"`
	FinishedAt    time.Time                  `json:"finished_at"`
	Tasks         []WeeklyReviewSnapshotTask `json:"tasks" doc:"Snapshot of the tasks when it was finished"`
	OpenTasks     int                        `json:"open_tasks" doc:"How many still had something to do"`
	Note          *string                    `json:"note,omitempty" doc:"Your private note"`
	NoteUpdatedAt *time.Time                 `json:"note_updated_at,omitempty"`
	Version       int32                      `json:"version" doc:"Changes when the note is edited"`
	Numbers       *WeekNumbers               `json:"numbers,omitempty" doc:"The week in numbers for that week, computed now from your records (GET of one review only)"`
}

// WeeklyReviewListItem is a finished review in the list.
type WeeklyReviewListItem struct {
	ID         uuid.UUID `json:"id"`
	WeekStart  string    `json:"week_start"`
	WeekEnd    string    `json:"week_end"`
	FinishedAt time.Time `json:"finished_at"`
	TaskCount  int       `json:"task_count" doc:"Tasks shown when it was finished"`
	OpenTasks  int       `json:"open_tasks"`
	HasNote    bool      `json:"has_note"`
}

// WeeklyReviewFinishInput finishes this week's review.
type WeeklyReviewFinishInput struct {
	WeekStart string `json:"week_start" format:"date" doc:"The week you are finishing (week.start of GET /weekly-review); a week that has ended answers 409 review_week_changed"`
	Note      string `json:"note,omitempty" maxLength:"4000" doc:"Optional private note, at most 1000 characters"`
}

// WeeklyReviewTaskInput marks or unmarks a task "not this week".
type WeeklyReviewTaskInput struct {
	WeekStart string `json:"week_start" format:"date" doc:"week.start of GET /weekly-review"`
}

// WeeklyReviewNoteInput edits a finished review's note.
type WeeklyReviewNoteInput struct {
	Note    string `json:"note" maxLength:"4000" doc:"At most 1000 characters; \"\" removes the note"`
	Version int32  `json:"version" minimum:"1"`
}

// WeeklyReviewSettings are the reminder settings.
type WeeklyReviewSettings struct {
	ReminderEnabled bool   `json:"reminder_enabled" doc:"\"Your weekly review is ready\" once a week (off by default); no counts or names. Not sent for a week already finished"`
	ReminderWeekday string `json:"reminder_weekday" enum:"sunday,monday,tuesday,wednesday,thursday,friday,saturday"`
	ReminderTime    string `json:"reminder_time" doc:"HH:MM local time, on a quarter hour (sent within 15 minutes)"`
	Timezone        string `json:"timezone" doc:"Your time zone (profile)"`
	Version         int32  `json:"version" doc:"0 until you first save the settings"`
}

// WeeklyReviewSettingsInput saves the reminder settings.
type WeeklyReviewSettingsInput struct {
	ReminderEnabled bool   `json:"reminder_enabled"`
	ReminderWeekday string `json:"reminder_weekday" enum:"sunday,monday,tuesday,wednesday,thursday,friday,saturday"`
	ReminderTime    string `json:"reminder_time" pattern:"^[0-2][0-9]:[0-5][0-9]$"`
	Version         int32  `json:"version" minimum:"0"`
}
