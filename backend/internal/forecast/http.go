package forecast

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

// Routes mounts the Cash-flow Forecast endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Forecast"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const notFound = " A planned item that is not yours answers 404."
	const versioned = " 409 VERSION_CONFLICT on a stale version."
	const rules = "Deterministic: only scheduled and planned items are counted (unpaid bills and recurring rules, subscription renewals, loan EMIs, " +
		"credit card dues as recorded, SIP installments, deposit maturities and your planned items); everyday spending is not predicted. " +
		"The balance on any day = today's balance + the counted items up to that day. An overdue unpaid item counts today. A varying amount " +
		"uses the last amount paid (amount_basis estimate_last_amount); with no history it is excluded as amount_unknown. Currencies and " +
		"accounts stay separate; a transfer moves the same amount between two lines on the same day. Every counted item appears once."

	httpx.Protected(api, describe(httpx.Op("forecast-get", http.MethodGet, "/forecast",
		"Projected balance of every account for each day of the next 30, 60 or 90 days, low days and safe to spend", tag), rules),
		func(ctx context.Context, in *CashForecastInput) (*httpx.Response[CashForecast], error) {
			return one[CashForecast](ctx)(s.Get(ctx, *in))
		})
	httpx.Protected(api, write(describe(httpx.Op("forecast-what-if", http.MethodPost, "/forecast/what-if",
		"The forecast with items switched off and hypothetical items added (nothing is saved)", tag),
		"off lists item keys to switch off (they are listed in excluded with reason switched_off); add lists hypothetical items "+
			"(source_kind what_if). Switching an item off changes exactly the days from its date on.")),
		func(ctx context.Context, in *struct{ Body CashForecastWhatIfInput }) (*httpx.Response[CashForecast], error) {
			return one[CashForecast](ctx)(s.WhatIf(ctx, in.Body))
		})
	httpx.Protected(api, describe(httpx.Op("forecast-safe-to-spend", http.MethodGet, "/forecast/safe-to-spend",
		"Safe to spend per currency, with the formula and every counted item (dashboard widget)", tag),
		"Safe to spend = Σ today's balances of your spending accounts − scheduled and planned outflows from them from today up to (not "+
			"including) the next scheduled or planned income into them − their buffers. With no income in the horizon the window is the "+
			"horizon (no_income_in_horizon). A negative result is short_by with amount 0. Money expected today or overdue is not counted."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[SafeToSpendSummary], error) {
			return one[SafeToSpendSummary](ctx)(s.SafeToSpendSummary(ctx))
		})

	httpx.Protected(api, describe(httpx.Op("forecast-planned-list", http.MethodGet, "/forecast/planned", "Your planned items", tag),
		"Open items by date (a past date is past_due: \"did this happen?\"), then done ones. Removed items are not listed."),
		func(ctx context.Context, in *PlannedItemListInput) (*httpx.Response[[]PlannedItem], error) {
			l, err := s.ListPlanned(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("forecast-planned-create", http.MethodPost, "/forecast/planned",
		"Add a planned item: a one-off expected income or expense (idempotent)", tag),
		"A planned item is not a transaction and never changes a balance. 422 contains_secret for card numbers or PINs in the label or "+
			"notes; date_out_of_range for a date before today or more than two years ahead. 422 DOMAIN_RULE_VIOLATION "+
			"record_limit_reached (200 open planned items)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body PlannedItemInput
		}) (*httpx.ReplayOutput[PlannedItem], error) {
			x, replayed, err := s.CreatePlanned(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("forecast-planned-get", http.MethodGet, "/forecast/planned/{id}", "One planned item", tag), notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[PlannedItem], error) {
			return one[PlannedItem](ctx)(s.GetPlanned(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("forecast-planned-update", http.MethodPatch, "/forecast/planned/{id}",
		"Edit an open planned item (versioned)", tag),
		"Only the fields sent change. 409 planned_item_done for a done item. 422 amount_required_for_currency when the new account uses "+
			"another currency and no amount is sent."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body PlannedItemPatch
		}) (*httpx.Response[PlannedItem], error) {
			return one[PlannedItem](ctx)(s.UpdatePlanned(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("forecast-planned-done", http.MethodPost, "/forecast/planned/{id}/done",
		"Mark a planned item done, optionally linking the transaction that happened (versioned)", tag),
		"It leaves the forecast. 422 planned_transaction_mismatch (params.reason currency, direction or status); 409 "+
			"planned_transaction_already_linked; 409 planned_item_done."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body PlannedItemDoneInput
		}) (*httpx.Response[PlannedItem], error) {
			return one[PlannedItem](ctx)(s.MarkDone(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("forecast-planned-reopen", http.MethodPost, "/forecast/planned/{id}/reopen",
		"Reopen a done planned item (versioned)", tag),
		"It returns to the forecast and its transaction link is removed. 409 planned_item_open."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body PlannedItemVersionInput
		}) (*httpx.Response[PlannedItem], error) {
			return one[PlannedItem](ctx)(s.Reopen(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("forecast-planned-remove", http.MethodDelete, "/forecast/planned/{id}",
		"Remove a planned item (versioned)", tag), "It leaves the forecast and the list; it stays in your data export."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Version int32 `query:"version" minimum:"1" required:"true"`
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.Remove(ctx, in.ID, in.Version); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, describe(httpx.Op("forecast-planned-link-candidates", http.MethodGet, "/forecast/planned/{id}/link-candidates",
		"Your transactions that could be the planned item that happened", tag),
		"Posted or pending, in the item's currency and direction, within 30 days of its date, not linked to another planned item; the same "+
			"amount first, then the same account, then the closest date (at most 20)."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[[]PlannedItemLinkCandidate], error) {
			l, err := s.LinkCandidates(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})

	httpx.Protected(api, httpx.Op("forecast-settings-get", http.MethodGet, "/forecast/settings", "Forecast settings with your active accounts", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[CashForecastSettings], error) {
			return one[CashForecastSettings](ctx)(s.GetSettings(ctx))
		})
	httpx.Protected(api, write(describe(httpx.Op("forecast-settings-update", http.MethodPut, "/forecast/settings",
		"Save the forecast settings (versioned)", tag),
		"Horizon (30, 60 or 90 days), spending accounts, buffers, the default account per currency for items that name none, include "+
			"pending, and the two alerts (both off by default). accounts replaces the whole list. 422 liability_account_no_buffer for a card "+
			"or loan marked as spending, default or given a buffer; one_default_account_per_currency."+versioned)),
		func(ctx context.Context, in *struct{ Body CashForecastSettingsInput }) (*httpx.Response[CashForecastSettings], error) {
			return one[CashForecastSettings](ctx)(s.SaveSettings(ctx, in.Body))
		})
}
