package weeklyreview

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// IDPath binds {id}.
type IDPath struct {
	ID uuid.UUID `path:"id"`
}

// CodePath binds {code}.
type CodePath struct {
	Code string `path:"code" maxLength:"40" pattern:"^[a-z_]+$" doc:"A task code"`
}

func describe(op huma.Operation, d string) huma.Operation {
	op.Description = d
	return op
}

func one[T any](ctx context.Context) func(*T, error) (*httpx.Response[T], error) {
	return func(x *T, err error) (*httpx.Response[T], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}

// Routes mounts the Weekly Review endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Weekly Review"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const notFound = " A review that is not yours answers 404."
	const tasks = "Tasks are computed now from your own records; each count is exactly what its link (screen and filter) shows: " +
		"uncategorized_transactions /transactions?uncategorized=true&type=expense,income; old_pending_transactions /transactions?status=pending&to=" +
		"(today − 7 days); receipts_to_review /receipts?status=needs_review; possible_transfers /transactions/transfer-suggestions; possible_duplicates " +
		"/insights?subtype=possible_duplicate; bills_due /planning/bills?due_within_days=7; budgets_near_limit /budgets?near_limit=true; " +
		"subscriptions_renewing /subscriptions?renews_from=(week start)&renews_to=(week end); goals_behind /goals?pace=behind; ious_waiting " +
		"/lend-borrow (waiting for you); claim_drafts /claims (drafts); planned_past_due /forecast/planned (past their date); forecast_low_days " +
		"/forecast (low days). A feature you do not use adds no task. A task is listed while its count is above zero, and as done once it reaches " +
		"zero if it had something to do earlier this week."
	const week = " The week is your current week in your time zone and week start; a request for another week answers 409 review_week_changed."

	httpx.Protected(api, describe(httpx.Op("weekly-review-get", http.MethodGet, "/weekly-review",
		"This week's review: tasks with counts and links, the streak and the week in numbers", tag), tasks+
		" The week in numbers (spending and income against the week before per currency, the three largest categories and the largest "+
		"transaction) is shown in the app only, never in a notification. The streak counts weeks finished in a row; a missed week resets it."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[WeeklyReview], error) {
			return one[WeeklyReview](ctx)(s.Get(ctx))
		})
	httpx.Protected(api, describe(httpx.Op("weekly-review-summary", http.MethodGet, "/weekly-review/summary",
		"This week's open task count and the streak (dashboard widget weekly_review)", tag),
		"open_tasks counts tasks with something to do that are not marked \"not this week\"."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[WeeklyReviewSummary], error) {
			return one[WeeklyReviewSummary](ctx)(s.Summary(ctx))
		})
	httpx.Protected(api, write(describe(httpx.Op("weekly-review-task-skip", http.MethodPost, "/weekly-review/tasks/{code}/skip",
		"Mark a task \"not this week\"", tag),
		"Its count stays live; it is not counted in open_tasks this week. 409 task_nothing_to_do when its count is zero. An unknown code answers "+
			"404."+week)),
		func(ctx context.Context, in *struct {
			CodePath
			Body WeeklyReviewTaskInput
		}) (*httpx.Response[WeeklyReview], error) {
			return one[WeeklyReview](ctx)(s.SetSkip(ctx, in.Code, in.Body, true))
		})
	httpx.Protected(api, write(describe(httpx.Op("weekly-review-task-unskip", http.MethodPost, "/weekly-review/tasks/{code}/unskip",
		"Undo \"not this week\" for a task", tag), "Doing it again changes nothing. An unknown code answers 404."+week)),
		func(ctx context.Context, in *struct {
			CodePath
			Body WeeklyReviewTaskInput
		}) (*httpx.Response[WeeklyReview], error) {
			return one[WeeklyReview](ctx)(s.SetSkip(ctx, in.Code, in.Body, false))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("weekly-review-finish", http.MethodPost, "/weekly-review/finish",
		"Finish this week's review with a snapshot of the task counts and an optional private note (idempotent)", tag),
		"One review per week: 409 week_already_reviewed once this week is finished (also when a review from before a week-start change counts "+
			"for it). Open tasks do not stop you finishing. 422 contains_secret for card numbers or PINs in the note; too_long over 1000 "+
			"characters."+week))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body WeeklyReviewFinishInput
		}) (*httpx.ReplayOutput[WeeklyReviewRecord], error) {
			x, replayed, err := s.Finish(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("weekly-review-history", http.MethodGet, "/weekly-review/history", "Your finished reviews, newest week first", tag),
		"Pages with a cursor: pass meta.next_cursor as cursor while meta.has_more is true."),
		func(ctx context.Context, in *HistoryInput) (*httpx.Response[[]WeeklyReviewListItem], error) {
			l, next, err := s.History(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, describe(httpx.Op("weekly-review-history-get", http.MethodGet, "/weekly-review/history/{id}",
		"One finished review with its snapshot, note and the week in numbers", tag), "The snapshot never changes; the week in numbers is "+
		"computed now from your records for that week."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[WeeklyReviewRecord], error) {
			return one[WeeklyReviewRecord](ctx)(s.GetRecord(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("weekly-review-note-update", http.MethodPatch, "/weekly-review/history/{id}",
		"Edit a finished review's private note (versioned)", tag),
		"The note is the only part of a finished review that changes. \"\" removes it. 409 VERSION_CONFLICT on a stale version."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WeeklyReviewNoteInput
		}) (*httpx.Response[WeeklyReviewRecord], error) {
			return one[WeeklyReviewRecord](ctx)(s.UpdateNote(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, httpx.Op("weekly-review-settings-get", http.MethodGet, "/weekly-review/settings", "Weekly reminder settings", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[WeeklyReviewSettings], error) {
			return one[WeeklyReviewSettings](ctx)(s.GetSettings(ctx))
		})
	httpx.Protected(api, write(describe(httpx.Op("weekly-review-settings-update", http.MethodPut, "/weekly-review/settings",
		"Save the weekly reminder settings (versioned)", tag),
		"The reminder is off by default. When on, \"Your weekly review is ready\" is sent once a week on the chosen weekday at or after the chosen "+
			"local time (quarter hours), not for a week already finished, with no counts or names (notification category weekly_review). 409 "+
			"VERSION_CONFLICT on a stale version.")),
		func(ctx context.Context, in *struct{ Body WeeklyReviewSettingsInput }) (*httpx.Response[WeeklyReviewSettings], error) {
			return one[WeeklyReviewSettings](ctx)(s.SaveSettings(ctx, in.Body))
		})
}
