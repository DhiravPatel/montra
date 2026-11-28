package cards

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// IDPath binds {id} (the card's account ID).
type IDPath struct {
	ID uuid.UUID `path:"id" doc:"The card's account ID"`
}

func describe(op huma.Operation, description string) huma.Operation {
	op.Description = description
	return op
}

const own404 = " Your own cards only: anyone else's answer 404. A stale version answers 409 VERSION_CONFLICT; an archived card answers 422 card_archived."

// Routes mounts the Credit Card Manager endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Credit Cards"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	ok := func(ctx context.Context, d *CardDetail, err error) (*httpx.Response[CardDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *d), nil
	}
	replay := func(ctx context.Context, d *CardDetail, replayed bool, err error) (*httpx.ReplayOutput[CardDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.Replay(ctx, *d, replayed), nil
	}

	httpx.Protected(api, describe(httpx.Op("cards-list", http.MethodGet, "/cards", "Your cards", tag),
		"Managed cards with utilization (outstanding ÷ credit limit, a note above 30 %), the next due date and interest-free days, in your "+
			"time zone; archived cards; your credit-card accounts not managed yet; and whether card EMIs are available here."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[CardsOverview], error) {
			x, err := s.Overview(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("cards-manage", http.MethodPost, "/cards", "Manage a card", tag),
		"Starts managing one of your credit-card accounts (422 card_account_not_credit_card, card_account_inactive). The statement day and "+
			"due day are required on the account or here (422 card_cycle_days_missing); the credit limit and last 4 digits are saved on the "+
			"account (422 masked_only for more than 4 digits: the full number is never stored). An archived card is restored; a managed one "+
			"is returned as it is. At most 30 cards that are not archived (422 record_limit_reached). Unknown accounts answer 404."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body CardManageInput
		}) (*httpx.ReplayOutput[CardDetail], error) {
			d, replayed, err := s.Manage(ctx, in.Key, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, describe(httpx.Op("cards-summary", http.MethodGet, "/cards/summary", "Cards dashboard widget", tag),
		"Managed cards: outstanding, limits and utilization per currency (never added across currencies), the soonest due date, and how many "+
			"are overdue, due within 7 days, waiting for a statement or missing their cycle days (dashboard widget cards)."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[CardsSummary], error) {
			x, err := s.Summary(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("cards-get", http.MethodGet, "/cards/{id}", "Get a card", tag),
		"The current (unbilled) cycle with its transactions; the last 12 closed cycles: a recorded statement with its status (payments "+
			"after the statement date through the due date: ≥ statement amount paid_in_full, ≥ minimum due minimum_paid, > 0 partially_paid, "+
			"0 unpaid; after the due date below the minimum overdue, or paid_late once later payments up to the next statement date reach the "+
			"minimum due) and its difference from Montra's cycle total, or Montra's estimate "+
			"(never a minimum due); fees per cycle; card EMIs. Cycle n runs from the day after the previous statement date through this "+
			"statement date (the statement day clamped to the month's last day)."+own404),
		func(ctx context.Context, in *IDPath) (*httpx.Response[CardDetail], error) {
			d, err := s.Get(ctx, in.ID)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("cards-update", http.MethodPatch, "/cards/{id}", "Change a card's settings", tag),
		"Credit limit, statement day, due day and last 4 digits (saved on the account), the APR and minimum-due rule (for the debt-free "+
			"planner: 422 card_min_due_rule_incomplete unless both or neither) and reminders. Send only what changes."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body CardSettingsInput
		}) (*httpx.Response[CardDetail], error) {
			d, err := s.UpdateSettings(ctx, in.ID, in.Body)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("cards-archive", http.MethodPost, "/cards/{id}/archive", "Stop managing a card", tag),
		"Out of the overview, reminders, the calendar and the debt-free planner. Statements, fee tags and EMIs are kept; the account is "+
			"untouched."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body CardVersion
		}) (*httpx.Response[CardDetail], error) {
			d, err := s.Archive(ctx, in.ID, in.Body.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("cards-unarchive", http.MethodPost, "/cards/{id}/unarchive", "Manage an archived card again", tag),
		"It counts toward the 30 again (422 record_limit_reached)."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body CardVersion
		}) (*httpx.Response[CardDetail], error) {
			d, err := s.Unarchive(ctx, in.ID, in.Body.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, describe(httpx.Op("cards-cycle", http.MethodGet, "/cards/{id}/cycles/{statement_date}", "Compare a cycle", tag),
		"A cycle's statement next to Montra's total, with the transactions on each side: every transaction counted in Montra's total "+
			"(they add up to it exactly), payments (never counted), and counted transactions within 5 days before the cycle start and after "+
			"the statement date that your bank may have billed differently (explains_difference when one alone equals the difference), and "+
			"what was left of the previous recorded statement. 422 card_not_statement_date for a date that is not a statement date."+own404),
		func(ctx context.Context, in *struct {
			IDPath
			StatementDate string `path:"statement_date" doc:"YYYY-MM-DD"`
		}) (*httpx.Response[CardCycleComparison], error) {
			x, err := s.Compare(ctx, in.ID, in.StatementDate)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("cards-statements-record", http.MethodPost, "/cards/{id}/statements",
		"Record a statement", tag),
		"From your bank's PDF or SMS: statement amount, minimum due, due date and optional reward points, for one of the card's statement "+
			"dates (422 card_not_statement_date, card_statement_in_future, card_minimum_above_amount, card_due_date_invalid). One statement "+
			"per date (409 card_statement_exists: edit it instead)."+own404))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CardStatementInput
		}) (*httpx.ReplayOutput[CardDetail], error) {
			d, replayed, err := s.RecordStatement(ctx, in.ID, in.Key, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("cards-statements-update", http.MethodPatch, "/cards/{id}/statements/{statement_id}",
		"Edit a statement", tag),
		"Saves a new revision; earlier ones are kept (see history). A voided statement answers 422 card_statement_voided."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			StatementID uuid.UUID `path:"statement_id"`
			Body        CardStatementEdit
		}) (*httpx.Response[CardDetail], error) {
			d, err := s.EditStatement(ctx, in.ID, in.StatementID, in.Body)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("cards-statements-void", http.MethodPost, "/cards/{id}/statements/{statement_id}/void",
		"Void a statement", tag),
		"Kept as history; the cycle shows Montra's estimate again until a statement is recorded."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			StatementID uuid.UUID `path:"statement_id"`
			Body        StatementVersion
		}) (*httpx.Response[CardDetail], error) {
			d, err := s.VoidStatement(ctx, in.ID, in.StatementID, in.Body.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, describe(httpx.Op("cards-statements-history", http.MethodGet, "/cards/{id}/statements/{statement_id}/history",
		"A statement's history", tag),
		"Every revision (recorded, edited, voided) with its values, newest first."+own404),
		func(ctx context.Context, in *struct {
			IDPath
			StatementID uuid.UUID `path:"statement_id"`
		}) (*httpx.Response[CardStatementHistory], error) {
			x, err := s.StatementHistory(ctx, in.ID, in.StatementID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("cards-fees-record", http.MethodPost, "/cards/{id}/fees", "Record a card fee", tag),
		"Tags a charge on this card as finance charges, a late fee, GST, an annual fee or another fee (422 card_fee_not_spend; 409 "+
			"card_fee_exists), or records a new fee as an expense on the card. Fees are shown per cycle."+own404))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CardFeeInput
		}) (*httpx.ReplayOutput[CardDetail], error) {
			d, replayed, err := s.RecordFee(ctx, in.ID, in.Key, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("cards-fees-remove", http.MethodDelete, "/cards/{id}/fees/{fee_id}", "Remove a fee tag", tag),
		"The tag is kept as history; the transaction stays."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			FeeID   uuid.UUID `path:"fee_id"`
			Version int32     `query:"version" required:"true" minimum:"1" doc:"The card's current version"`
		}) (*httpx.Response[CardDetail], error) {
			d, err := s.RemoveFee(ctx, in.ID, in.FeeID, in.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("cards-emis-create", http.MethodPost, "/cards/{id}/emis", "Turn a purchase into a card EMI", tag),
		"Creates exactly one loan in Loans & EMI Planner, linked to the purchase (a posted expense on this card: 422 card_emi_not_purchase; "+
			"409 card_emi_exists), on the card's account, starting on the purchase date with its first EMI on first_due_on: by default the "+
			"due date of the statement that includes the purchase (the recorded statement's due date when there is one), otherwise a date "+
			"after the purchase and within a year of it (422 card_emi_first_due_invalid). A no-cost EMI runs for at most 60 months, a "+
			"standard one for at most 120 (422 card_emi_tenure_too_long, params max). Loans' own refusals come through coded: 422 "+
			"card_emi_loan_limit (params limit: 50 active loans), card_emi_terms_invalid (params field), or a Loans rule code such as "+
			"balance_too_large. No balance changes. 503 FEATURE_NOT_CONFIGURED when card EMIs are not available here (GET /cards "+
			"emi_available false)."+own404))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body CardEMIInput
		}) (*httpx.ReplayOutput[CardDetail], error) {
			d, replayed, err := s.CreateEMI(ctx, in.ID, in.Key, in.Body)
			return replay(ctx, d, replayed, err)
		})
}
