package loans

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

func describe(op huma.Operation, description string) huma.Operation {
	op.Description = description
	return op
}

const own404 = " Your own loans only: anyone else's answer 404. A stale version answers 409 VERSION_CONFLICT; an archived loan answers 422 loan_archived."

// read404 is for reads: archived and closed loans stay readable.
const read404 = " Your own loans only: anyone else's answer 404. Archived and closed loans stay readable."

// Routes mounts the Loans & EMI Planner endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Loans"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	ok := func(ctx context.Context, d *LoanDetail, err error) (*httpx.Response[LoanDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *d), nil
	}
	replay := func(ctx context.Context, d *LoanDetail, replayed bool, err error) (*httpx.ReplayOutput[LoanDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.Replay(ctx, *d, replayed), nil
	}

	httpx.Protected(api, describe(httpx.Op("loans-list", http.MethodGet, "/loans", "List your loans", tag),
		"Newest first (at most 500). status: active (default: active and paused), closed, archived or all. Figures come from each loan's "+
			"stored schedule as of today in your time zone; currencies are never added together."),
		func(ctx context.Context, in *ListFilter) (*httpx.Response[[]Loan], error) {
			l, err := s.List(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("loans-create", http.MethodPost, "/loans", "Add a loan", tag),
		"Terms with tenure_months or emi (tenure from EMI), on one of your liability accounts (422 account_not_liability) whose currency the "+
			"loan takes. The schedule is computed exactly (monthly reducing balance; EMI rounded up; interest rounded half away from zero; the "+
			"last installment ends it at zero) and stored. The account's balance never changes: the loan is a plan beside the ledger. Lender "+
			"references keep at most 4 letters or digits (422 masked_only); card, account and loan numbers in text are refused (422 "+
			"contains_secret). At most 50 active loans (422 record_limit_reached). Reminders follow from the schedule."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body LoanInput
		}) (*httpx.ReplayOutput[LoanDetail], error) {
			d, replayed, err := s.Create(ctx, in.Key, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, describe(httpx.Op("loans-preview", http.MethodPost, "/loans/preview", "Preview a loan's schedule", tag),
		"The live preview of the add-loan form: EMI, totals, end date and every row with its formula, before anything is saved. account_id "+
			"is optional here (send currency instead)."),
		func(ctx context.Context, in *struct{ Body LoanInput }) (*httpx.Response[LoanPreview], error) {
			p, err := s.Preview(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *p), nil
		})
	httpx.Protected(api, describe(httpx.Op("loans-summary", http.MethodGet, "/loans/summary", "Loans dashboard widget", tag),
		"Open loans: outstanding and monthly EMI per currency, the next EMI, overdue and due-soon counts and the debt-free date by schedule "+
			"(dashboard widget loans)."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[LoansSummary], error) {
			x, err := s.Summary(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("loans-lender-schedule-parse", http.MethodPost, "/loans/lender-schedule/parse",
		"Read a pasted lender table", tag),
		"CSV pasted from the lender (comma, semicolon or tab separated). With a header row the columns are found by name (no/#, date/due, "+
			"emi/installment/amount, interest, principal; a balance column is ignored); without one they are number, date, installment, "+
			"interest, principal. Two of installment, interest and principal are enough. Nothing is saved: review the rows, then save them "+
			"with PUT /loans/{id}/lender-schedule."),
		func(ctx context.Context, in *struct{ Body LoanLenderCSVInput }) (*httpx.Response[LoanLenderCSVResult], error) {
			x, err := s.ParseLenderCSV(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("loans-planner", http.MethodGet, "/loans/planner", "Debt-free planner setup", tag),
		"Your saved planner settings and every debt it can include: open loans (balance by schedule, current rate and EMI) and credit-card "+
			"accounts with money owed (their APR and minimum due are entered in the planner)."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[LoanPlannerSetup], error) {
			x, err := s.PlannerSetup(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("loans-planner-simulate", http.MethodPost, "/loans/planner/simulate", "Run the debt-free planner", tag),
		"Month by month in one currency (at most 600 months): interest on every balance, minimum payments on everything, the rest of the "+
			"budget (first-month minimums + extra) to the first debt in the strategy's order, rolling over once it is cleared. Returns every "+
			"strategy side by side (with the minimum-only baseline) and the chosen one in full; total interest is exactly the sum of the "+
			"monthly interest rows. Nothing is saved. An estimate: the assumptions are listed."),
		func(ctx context.Context, in *struct{ Body LoanPlannerInput }) (*httpx.Response[LoanPlannerResult], error) {
			x, err := s.Simulate(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("loans-planner-preset-save", http.MethodPut, "/loans/planner/preset", "Save the planner's settings", tag),
		"Strategy, extra amount, custom order, debts left out, and each card's APR and minimum-due rule. Last write wins.")),
		func(ctx context.Context, in *struct{ Body LoanPlannerInput }) (*httpx.Response[LoanPlannerSetup], error) {
			x, err := s.SavePreset(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("loans-get", http.MethodGet, "/loans/{id}", "Get a loan", tag),
		"Terms, totals, events, the schedule-versus-account check (with the target balance for the existing adjustment flow), the no-cost "+
			"EMI's real cost and how every figure is calculated."+read404),
		func(ctx context.Context, in *IDPath) (*httpx.Response[LoanDetail], error) {
			d, err := s.Get(ctx, in.ID)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("loans-update", http.MethodPatch, "/loans/{id}", "Change a loan's terms", tag),
		"Replaces the terms (send them all with the version). The schedule is recomputed with the loan's events; a change that drops "+
			"installments with linked payments answers 422 linked_installments_removed. The currency cannot change."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body LoanUpdate
		}) (*httpx.Response[LoanDetail], error) {
			d, err := s.Update(ctx, in.ID, in.Body)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("loans-archive", http.MethodPost, "/loans/{id}/archive", "Archive a loan", tag),
		"Kept as a record: out of the lists, the planner and reminders. Restore it with unarchive."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body LoanVersion
		}) (*httpx.Response[LoanDetail], error) {
			d, err := s.Archive(ctx, in.ID, in.Body.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("loans-unarchive", http.MethodPost, "/loans/{id}/unarchive", "Restore an archived loan", tag),
		"An active loan counts toward the 50 again (422 record_limit_reached)."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body LoanVersion
		}) (*httpx.Response[LoanDetail], error) {
			d, err := s.Unarchive(ctx, in.ID, in.Body.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, describe(httpx.Op("loans-schedule", http.MethodGet, "/loans/{id}/schedule", "A loan's schedule", tag),
		"Every row (opening, EMI, interest with its unrounded value, principal, prepayment, closing) with its status today (upcoming, due "+
			"within 5 days, paid, partially_paid, overdue from the day after the due date, skipped in a moratorium) and linked payments; a "+
			"lender schedule shows Montra's formula row next to each."+read404),
		func(ctx context.Context, in *IDPath) (*httpx.Response[LoanSchedule], error) {
			x, err := s.Schedule(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("loans-what-if", http.MethodPost, "/loans/{id}/what-if", "What if (never saved)", tag),
		"Old and new schedules side by side for up to 5 hypothetical events (\"pay 50,000 extra in March\", \"pay 5,000 more every month\", a "+
			"rate change, a moratorium): interest saved (exactly the difference of the two schedules), months saved, the new EMI and end date. "+
			"Recording the same event gives exactly the after schedule. Nothing is saved; Apply records it with POST /loans/{id}/events. On a "+
			"lender schedule the figures are an estimate (estimate: formula_from_lender_balance)."+" Your own loans only: anyone else's answer 404; a closed loan answers 422 loan_closed."),
		func(ctx context.Context, in *struct {
			IDPath
			Body LoanWhatIfInput
		}) (*httpx.Response[LoanComparison], error) {
			x, err := s.WhatIf(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("loans-events-create", http.MethodPost, "/loans/{id}/events",
		"Record a prepayment, rate change, moratorium or foreclosure", tag),
		"Preview it first with what-if. The schedule is recomputed and the timeline records it. Rules: emi_below_interest (keeping the EMI "+
			"never repays: change the EMI instead), tenure_limit_exceeded, prepayment_exceeds_balance (record a foreclosure), "+
			"before_first_installment, event_after_loan_end, moratorium_past_end, events_overlap, event_not_supported (a lender schedule takes "+
			"recorded prepayments and foreclosures only; a no-cost EMI only foreclosures), loan_closed. planned: a prepayment you plan (what-if "+
			"Apply); a monthly prepayment is always planned. A foreclosure closes the loan."+own404))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body LoanEventCreate
		}) (*httpx.ReplayOutput[LoanDetail], error) {
			d, replayed, err := s.RecordEvent(ctx, in.ID, in.Key, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("loans-events-confirm", http.MethodPost, "/loans/{id}/events/{event_id}/confirm",
		"Confirm a planned prepayment was made", tag),
		"A planned one-off prepayment whose date has come becomes recorded (it then counts as principal paid). 422 event_not_planned "+
			"otherwise."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			EventID uuid.UUID `path:"event_id"`
			Body    LoanVersion
		}) (*httpx.Response[LoanDetail], error) {
			d, err := s.ConfirmEvent(ctx, in.ID, in.EventID, in.Body.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("loans-events-void", http.MethodPost, "/loans/{id}/events/{event_id}/void", "Void an event", tag),
		"It stays as history; the schedule is recomputed. Voiding a foreclosure reopens the loan."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			EventID uuid.UUID `path:"event_id"`
			Body    LoanEventVoid
		}) (*httpx.Response[LoanDetail], error) {
			d, err := s.VoidEvent(ctx, in.ID, in.EventID, in.Body)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, describe(httpx.Op("loans-timeline", http.MethodGet, "/loans/{id}/timeline", "A loan's timeline", tag),
		"Newest first: created, terms changed, events recorded, planned, confirmed and voided, payments linked and unlinked, lender tables, "+
			"archived, closed and reopened."+read404),
		func(ctx context.Context, in *IDPath) (*httpx.Response[[]LoanTimelineEntry], error) {
			x, err := s.Timeline(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, x), nil
		})
	httpx.Protected(api, describe(httpx.Op("loans-suggestions", http.MethodGet, "/loans/{id}/suggestions", "Suggested EMI payments", tag),
		"For past and current installments not paid yet: your transactions paid into the loan's account (or naming the lender as payee or "+
			"in the description), within ±1 % of the amount and ±5 days of the due date, closest first. Each comes with why it is suggested."+read404),
		func(ctx context.Context, in *IDPath) (*httpx.Response[LoanSuggestions], error) {
			x, err := s.Suggestions(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("loans-links-create", http.MethodPost, "/loans/{id}/links",
		"Link payments to installments", tag),
		"\"This is EMI #14\": links your own posted transactions in the loan's currency (partial payments allowed; a transaction can be split "+
			"across installments up to its amount: 422 link_exceeds_transaction). A link is a record only: no account balance changes. An "+
			"installment covered in full is paid; when every installment is paid the loan closes as repaid."+own404))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body LoanLinksCreate
		}) (*httpx.ReplayOutput[LoanDetail], error) {
			d, replayed, err := s.Link(ctx, in.ID, in.Key, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("loans-links-remove", http.MethodDelete, "/loans/{id}/links/{link_id}", "Unlink a payment", tag),
		"The link is kept as history; nothing else changes (balances never did)."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			LinkID  uuid.UUID `path:"link_id"`
			Version int32     `query:"version" required:"true" minimum:"1" doc:"The loan's current version"`
		}) (*httpx.Response[LoanDetail], error) {
			d, err := s.Unlink(ctx, in.ID, in.LinkID, in.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("loans-lender-schedule-replace", http.MethodPut, "/loans/{id}/lender-schedule",
		"Use the lender's schedule", tag),
		"\"As per lender schedule\": the rows become the schedule (a new revision; earlier ones are kept) and Montra shows its own formula "+
			"next to each row. Rows must add up (422 lender_row_invalid); the table opens with the principal its rows repay."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body LoanLenderSchedule
		}) (*httpx.Response[LoanDetail], error) {
			d, err := s.ReplaceLenderSchedule(ctx, in.ID, in.Body)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("loans-use-formula", http.MethodPost, "/loans/{id}/use-formula", "Go back to Montra's formula", tag),
		"The lender's tables are kept; the schedule is recomputed from the terms and events."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body LoanVersion
		}) (*httpx.Response[LoanDetail], error) {
			d, err := s.UseFormula(ctx, in.ID, in.Body.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, describe(httpx.Op("loans-financial-years", http.MethodGet, "/loans/{id}/financial-years",
		"Interest and principal per financial year", tag),
		"Per Indian financial year (April–March): interest and principal scheduled and paid (linked payments, interest first; paid before "+
			"tracking; recorded prepayments and a foreclosure). The Tax Saver reads the same figures."+read404),
		func(ctx context.Context, in *IDPath) (*httpx.Response[LoanFinancialYears], error) {
			x, err := s.FinancialYears(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
}
