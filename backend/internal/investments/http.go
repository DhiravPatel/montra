package investments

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

func wrap(ctx context.Context) func(*HoldingDetailDTO, error) (*httpx.Response[HoldingDetailDTO], error) {
	return func(x *HoldingDetailDTO, err error) (*httpx.Response[HoldingDetailDTO], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}

func replay(ctx context.Context) func(*HoldingDetailDTO, bool, error) (*httpx.ReplayOutput[HoldingDetailDTO], error) {
	return func(x *HoldingDetailDTO, replayed bool, err error) (*httpx.ReplayOutput[HoldingDetailDTO], error) {
		if err != nil {
			return nil, err
		}
		return httpx.Replay(ctx, *x, replayed), nil
	}
}

// Routes mounts the Investments & Net Worth endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Investments"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const notFound = " Holdings that are not yours answer 404."
	const versioned = " 409 VERSION_CONFLICT on a stale version."

	httpx.Protected(api, describe(httpx.Op("investments-portfolio", http.MethodGet, "/investments/portfolio",
		"Portfolio overview: value, gain, XIRR and allocation per currency, stale values and maturities", tag),
		"Values are entered by you (no price feeds); a holding without a value counts at cost. Currencies are never added together; "+
			"display_currency adds a converted total that discloses its rates. Not advice."),
		func(ctx context.Context, in *PortfolioInput) (*httpx.Response[Portfolio], error) {
			x, err := s.Portfolio(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Op("investments-holdings-list", http.MethodGet, "/investments/holdings", "Your holdings", tag),
		func(ctx context.Context, in *HoldingListFilter) (*httpx.Response[[]HoldingDTO], error) {
			l, err := s.List(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("investments-holdings-create", http.MethodPost, "/investments/holdings",
		"Add a holding (idempotent)", tag),
		"FD: principal, rate, compounding (quarterly by default) and tenure; it opens with an invest flow of the principal. RD: monthly "+
			"installment, rate and months (quarterly compounding). Labels only: 422 masked_only for an account or folio number, contains_secret "+
			"for card numbers or PINs. 422 account_not_eligible for a linked account that is a card or loan, closed or in another currency. "+
			"422 DOMAIN_RULE_VIOLATION record_limit_reached (500 holdings that are not archived)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body HoldingInput
		}) (*httpx.ReplayOutput[HoldingDetailDTO], error) {
			return replay(ctx)(s.Create(ctx, in.Key, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("investments-calculate", http.MethodPost, "/investments/calculate",
		"Preview an FD's or RD's maturity and schedule (nothing is saved)", tag),
		"Exact rational arithmetic, rounded once half away from zero; the exact value and the rounding are returned.")),
		func(ctx context.Context, in *struct{ Body InvestmentCalcInput }) (*httpx.Response[InvestmentCalcResult], error) {
			x, err := s.Calculate(in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("investments-holdings-get", http.MethodGet, "/investments/holdings/{id}",
		"One holding: maturity calculation, schedule, estimate, flows, values, XIRR and renewal chain", tag), "XIRR lists every flow it used."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[HoldingDetailDTO], error) {
			return wrap(ctx)(s.Get(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("investments-holdings-update", http.MethodPatch, "/investments/holdings/{id}",
		"Edit a holding (versioned)", tag), "409 holding_archived for an archived holding; holding_ended for terms of an ended deposit."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body HoldingPatch
		}) (*httpx.Response[HoldingDetailDTO], error) {
			return wrap(ctx)(s.Update(ctx, in.ID, in.Body))
		})
	for _, a := range []struct{ path, summary string }{
		{"archive", "Archive a holding (hidden from lists and totals; history is kept)"},
		{"restore", "Restore an archived holding"},
	} {
		a := a
		httpx.Protected(api, write(describe(httpx.Op("investments-holdings-"+a.path, http.MethodPost, "/investments/holdings/{id}/"+a.path, a.summary, tag),
			versioned+notFound)),
			func(ctx context.Context, in *struct {
				IDPath
				Body HoldingVersionInput
			}) (*httpx.Response[HoldingDetailDTO], error) {
				if a.path == "archive" {
					return wrap(ctx)(s.Archive(ctx, in.ID, in.Body))
				}
				return wrap(ctx)(s.Restore(ctx, in.ID, in.Body))
			})
	}
	httpx.Protected(api, write(describe(httpx.Op("investments-holdings-close", http.MethodPost, "/investments/holdings/{id}/close",
		"Close a holding that was redeemed or sold (versioned)", tag), "It counts 0 from that date."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body HoldingCloseInput
		}) (*httpx.Response[HoldingDetailDTO], error) {
			return wrap(ctx)(s.Close(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("investments-holdings-mature", http.MethodPost, "/investments/holdings/{id}/mature",
		"Record the payout or a renewal at maturity (versioned)", tag),
		"Both record a payout flow of the amount received. A renewal creates the next deposit linked to this one (renewed_to_id). "+
			"422 renewal_not_supported for types other than FD and RD; no_maturity_date."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body HoldingMatureInput
		}) (*httpx.Response[HoldingDetailDTO], error) {
			return wrap(ctx)(s.Mature(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("investments-flows-create", http.MethodPost, "/investments/holdings/{id}/flows",
		"Record a cash flow (idempotent)", tag),
		"422 transaction_mismatch (params.reason amount, currency, direction or status); 409 transaction_already_linked; 409 "+
			"sip_installment_recorded when that due date already has a live SIP flow."+notFound))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body InvestmentFlowInput
		}) (*httpx.ReplayOutput[HoldingDetailDTO], error) {
			return replay(ctx)(s.AddFlow(ctx, in.Key, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("investments-flows-void", http.MethodPost, "/investments/holdings/{id}/flows/{flowId}/void",
		"Void a cash flow (kept as history)", tag), "409 already_voided."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			FlowID uuid.UUID `path:"flowId"`
		}) (*httpx.Response[HoldingDetailDTO], error) {
			return wrap(ctx)(s.VoidFlow(ctx, in.ID, in.FlowID))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("investments-values-create", http.MethodPost, "/investments/holdings/{id}/values",
		"Record a value (idempotent)", tag),
		"amount, or quantity × unit_price (units × NAV/price; gold: grams × price per gram), rounded half away from zero with the exact "+
			"product returned."+notFound))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body InvestmentValueInput
		}) (*httpx.ReplayOutput[HoldingDetailDTO], error) {
			return replay(ctx)(s.AddValue(ctx, in.Key, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("investments-values-void", http.MethodPost, "/investments/holdings/{id}/values/{valueId}/void",
		"Void a value (kept as history)", tag), "409 already_voided."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			ValueID uuid.UUID `path:"valueId"`
		}) (*httpx.Response[HoldingDetailDTO], error) {
			return wrap(ctx)(s.VoidValue(ctx, in.ID, in.ValueID))
		})
	httpx.Protected(api, describe(httpx.Op("investments-link-candidates", http.MethodGet, "/investments/holdings/{id}/link-candidates",
		"Your transactions that could back a flow", tag),
		"Posted expenses, incomes or transfers of exactly the amount in the holding's currency and the flow's direction, within 30 days, not "+
			"backing another flow; the linked account's first, then the closest dates (at most 20)."+notFound),
		func(ctx context.Context, in *InvestmentLinkCandidatesInput) (*httpx.Response[[]InvestmentLinkCandidate], error) {
			l, err := s.LinkCandidates(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, describe(httpx.Op("investments-sip-suggestions", http.MethodGet, "/investments/holdings/{id}/sip-suggestions",
		"A SIP's or RD's due installments with matching transactions", tag),
		"Accept one by recording a sip flow with its transaction_id and sip_due_on."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[InvestmentSIPSuggestions], error) {
			x, err := s.SIPSuggestions(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Op("investments-settings-get", http.MethodGet, "/investments/settings", "Investments settings", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[InvestmentSettings], error) {
			x, err := s.GetSettings(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("investments-settings-update", http.MethodPut, "/investments/settings",
		"Save Investments settings (versioned)", tag), "The monthly value reminder is opt-in."+versioned)),
		func(ctx context.Context, in *struct{ Body InvestmentSettingsInput }) (*httpx.Response[InvestmentSettings], error) {
			x, err := s.SaveSettings(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	const nw = "Net worth"
	httpx.Protected(api, describe(httpx.Op("net-worth-timeline", http.MethodGet, "/net-worth", "Net-worth timeline per currency", nw),
		"Daily snapshots plus today computed now. Each date's total equals its parts: accounts (assets − liabilities) + holdings not already "+
			"counted in an account + Lend & Borrow recorded (owed to me − I owe) + outstanding reimbursement claims (recorded). ADR-062."),
		func(ctx context.Context, in *NetWorthInput) (*httpx.Response[NetWorthTimeline], error) {
			x, err := s.NetWorth(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("net-worth-breakdown", http.MethodGet, "/net-worth/breakdown", "One date's net worth with its holdings", nw),
		"A stored snapshot, or today computed now; 404 when no snapshot was taken that day."),
		func(ctx context.Context, in *NetWorthBreakdownInput) (*httpx.Response[NetWorthBreakdown], error) {
			x, err := s.Breakdown(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
}
