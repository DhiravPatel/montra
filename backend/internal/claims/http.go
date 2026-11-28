package claims

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/files"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// IDPath binds {id}.
type IDPath struct {
	ID uuid.UUID `path:"id"`
}

// VersionQuery binds ?version= for deletes.
type VersionQuery struct {
	Version int32 `query:"version" required:"true" minimum:"1" doc:"The claim's current version"`
}

func describe(op huma.Operation, d string) huma.Operation {
	op.Description = d
	return op
}

const notFound = " Your own claims only: anyone else's answer 404. A stale version answers 409 VERSION_CONFLICT."

// Routes mounts the Reimbursement Claims endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Reimbursement Claims"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	export := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Export.Name) }
	detail := func(ctx context.Context) func(*ClaimDTO, error) (*httpx.Response[ClaimDTO], error) {
		return func(d *ClaimDTO, err error) (*httpx.Response[ClaimDTO], error) {
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		}
	}

	// Settings and payers.
	httpx.Protected(api, httpx.Op("claims-settings-get", http.MethodGet, "/claims/settings", "Your Reimbursement Claims settings", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[ClaimSettingsDTO], error) {
			x, err := s.Settings(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-settings-update", http.MethodPatch, "/claims/settings", "Change your Reimbursement Claims settings", tag),
		"net_of_reimbursements is the default view of spending on Dashboard, Analytics and Reports (each can still ask for net or gross). "+
			"reminders_enabled sends \"A claim has been waiting for {n} days\" 30 days after submission. Versioned (0 the first time).")),
		func(ctx context.Context, in *struct{ Body ClaimSettingsPatch }) (*httpx.Response[ClaimSettingsDTO], error) {
			x, err := s.UpdateSettings(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Op("claims-payers-list", http.MethodGet, "/claims/payers", "Your payer labels", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]ClaimPayerDTO], error) {
			l, err := s.Payers(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("claims-payers-create", http.MethodPost, "/claims/payers", "Add a payer label (idempotent)", tag),
		"409 payer_exists when you already have one with this name (params.payer_id). 422 record_limit_reached at 200 labels."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body ClaimPayerInput
		}) (*httpx.ReplayOutput[ClaimPayerDTO], error) {
			x, replayed, err := s.CreatePayer(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-payers-update", http.MethodPatch, "/claims/payers/{id}", "Rename or archive a payer label", tag),
		"Versioned. Archived labels keep their marks and claims."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ClaimPayerPatch
		}) (*httpx.Response[ClaimPayerDTO], error) {
			x, err := s.UpdatePayer(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})

	// Reimbursable marks.
	httpx.Protected(api, httpx.Op("claims-reimbursables-list", http.MethodGet, "/claims/reimbursables",
		"Expenses you marked reimbursable (by default those not in a claim yet)", tag),
		func(ctx context.Context, in *ReimbursableListFilter) (*httpx.Response[[]ReimbursableExpenseDTO], error) {
			l, err := s.Reimbursables(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-reimbursables-mark", http.MethodPost, "/claims/reimbursables",
		"Mark expenses reimbursable for a payer (one or many, all or nothing)", tag),
		"Each must be your posted expense with something claimable (422 not_reimbursable). An expense already in a claim keeps its claim's "+
			"payer (422 expense_in_claim). A written-off expense is opened again. Up to 200 at a time. Someone else's transaction answers 404.")),
		func(ctx context.Context, in *struct{ Body ReimbursableMarkInput }) (*httpx.Response[ReimbursableMarkResult], error) {
			x, err := s.Mark(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-reimbursables-unmark", http.MethodPost, "/claims/reimbursables/remove",
		"Remove reimbursable marks (all or nothing)", tag),
		"Never while an expense is in a claim (422 expense_in_claim: remove it from the draft, or cancel the claim).")),
		func(ctx context.Context, in *struct{ Body ReimbursableUnmarkInput }) (*httpx.Response[ReimbursableMarkResult], error) {
			x, err := s.Unmark(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})

	// Claims.
	httpx.Protected(api, describe(httpx.Op("claims-summary", http.MethodGet, "/claims/summary", "Owed by employers, claim counts and the oldest wait", tag),
		"Per payer and currency: approved and not yet paid (approved − paid) plus submitted claims. Currencies are never added together. "+
			"Recorded, not guaranteed: the same figures appear in /analytics/accounts as a receivable in net worth."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[ClaimsSummaryDTO], error) {
			x, err := s.Summary(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Op("claims-list", http.MethodGet, "/claims", "Your claims, newest first", tag),
		func(ctx context.Context, in *ClaimListFilter) (*httpx.Response[[]ClaimSummaryDTO], error) {
			l, next, err := s.List(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("claims-create", http.MethodPost, "/claims", "Start a claim (idempotent)", tag),
		"A draft for one payer (payer_id, or payer_name found or created) in one currency. Add expenses by hand (items) and/or every unclaimed "+
			"reimbursable expense of the payer dated in range. An expense in another currency needs the rate the claim uses (its fx_rate, or "+
			"fx_rates for its currency; 422 fx_rate_required); the converted amount is rounded half away from zero and the rate is stored and shown. "+
			"422 expense_in_claim (an expense can be in only one open claim), payer_mismatch, not_reimbursable, record_limit_reached (200 open claims)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body ClaimInput
		}) (*httpx.ReplayOutput[ClaimDTO], error) {
			x, replayed, err := s.Create(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("claims-get", http.MethodGet, "/claims/{id}", "One claim with its items, payments, timeline and packs", tag),
		"Totals: outstanding = approved − paid, exactly; rejected items never count."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[ClaimDTO], error) {
			return detail(ctx)(s.Get(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-update", http.MethodPatch, "/claims/{id}", "Edit a claim's title, notes, reference or period", tag),
		"The payer and currency change only in a draft without expenses (422 claim_has_items)."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ClaimPatch
		}) (*httpx.Response[ClaimDTO], error) {
			return detail(ctx)(s.Update(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-items-add", http.MethodPost, "/claims/{id}/items", "Add expenses to a draft claim", tag),
		"By hand and/or by date range (unclaimed reimbursable expenses of the claim's payer). 422 claim_not_draft, expense_in_claim, "+
			"fx_rate_required, claim_too_many_items (500)."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ClaimItemsInput
		}) (*httpx.Response[ClaimDTO], error) {
			return detail(ctx)(s.AddItems(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-items-remove", http.MethodDelete, "/claims/{id}/items/{item_id}", "Take an expense out of a draft claim", tag),
		"It stays marked reimbursable, back among the payer's unclaimed expenses. 422 claim_not_draft."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			ItemID uuid.UUID `path:"item_id"`
			VersionQuery
		}) (*httpx.Response[ClaimDTO], error) {
			return detail(ctx)(s.RemoveItem(ctx, in.ID, in.ItemID, in.Version))
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-submit", http.MethodPost, "/claims/{id}/submit", "Submit a draft claim", tag),
		"Its expenses are frozen. 422 claim_empty, claim_status_invalid."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ClaimSubmitInput
		}) (*httpx.Response[ClaimDTO], error) {
			return detail(ctx)(s.Submit(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-approve", http.MethodPost, "/claims/{id}/approve", "Record the payer's approval, item by item", tag),
		"Items not listed are approved in full; an approved amount is at most the item's claim amount (422 approved_above_claimed). A rejected "+
			"item leaves the claim: back among the payer's unclaimed expenses (not_claimed) or written off. With nothing approved the claim "+
			"closes at once."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ClaimApproveInput
		}) (*httpx.Response[ClaimDTO], error) {
			return detail(ctx)(s.Approve(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, describe(httpx.Op("claims-payment-candidates", http.MethodGet, "/claims/{id}/payment-candidates",
		"Your incoming transactions that could pay this claim", tag),
		"Posted incomes (and claim payments with something not applied yet) in the claim currency within 60 days of its approval, closest "+
			"first, at most 20."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[[]ClaimPaymentCandidate], error) {
			l, err := s.PaymentCandidates(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("claims-payments-create", http.MethodPost, "/claims/{id}/payments",
		"Record money received for an approved claim (idempotent)", tag),
		"Link an incoming transaction (an income becomes a reimbursement) or record one into an account. Partial payments are fine; the claim is "+
			"paid when payments reach the approved total. A payment above what is still owed answers 422 claim_overpaid unless "+
			"extra_as_other_income (the extra stays income). The part that settles the claim is never income or spending: in the "+
			"net-of-reimbursements view it leaves the spending of the expenses it paid back. 422 claim_not_approved, payment_ineligible, "+
			"payment_currency_mismatch."+notFound))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body ClaimPaymentInput
		}) (*httpx.ReplayOutput[ClaimDTO], error) {
			x, replayed, err := s.RecordPayment(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-payments-remove", http.MethodDelete, "/claims/{id}/payments/{payment_id}",
		"Remove a payment from a claim", tag),
		"It stays in the timeline. Its transaction stops settling the claim: an income again (or voided with void_transaction when Montra "+
			"recorded it)."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			PaymentID uuid.UUID `path:"payment_id"`
			ClaimRemovePaymentInput
		}) (*httpx.Response[ClaimDTO], error) {
			return detail(ctx)(s.RemovePayment(ctx, in.ID, in.PaymentID, in.ClaimRemovePaymentInput))
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-close", http.MethodPost, "/claims/{id}/close", "Close a claim", tag),
		"A paid claim, or an approved one whose rest you write off (write_off_rest; 422 claim_not_fully_paid otherwise)."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ClaimCloseInput
		}) (*httpx.Response[ClaimDTO], error) {
			return detail(ctx)(s.Close(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("claims-cancel", http.MethodPost, "/claims/{id}/cancel", "Cancel a claim", tag),
		"Its expenses go back among the payer's unclaimed expenses. 422 claim_has_payments."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ClaimVersionInput
		}) (*httpx.Response[ClaimDTO], error) {
			return detail(ctx)(s.Cancel(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, httpx.Created(export(describe(httpx.Op("claims-packs-create", http.MethodPost, "/claims/{id}/packs", "Create a claim pack (PDF, and CSV when ticked)", tag),
		"The summary table (each expense's date and amounts, the rate of an expense in another currency, approved amounts once approved) and "+
			"the totals head every pack; everything else only when ticked: receipts (pictures become pages, PDFs are attached inside), "+
			"categories, descriptions, notes, csv. A ticked part with nothing in it answers 422 claim_part_empty. Private: there is no public "+
			"link; download with the access operation. Idempotent per key."+notFound))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body ClaimPackInput
		}) (*httpx.ReplayOutput[ClaimPackDTO], error) {
			p, replayed, err := s.CreatePack(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *p, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("claims-packs-access", http.MethodPost, "/claims/{id}/packs/{pack_id}/access", "Download link for a claim pack", tag),
		"A short-lived signed link for you only, for the PDF or the CSV (410 once expired; 404 for anyone else, and for a CSV not ticked)."),
		func(ctx context.Context, in *struct {
			IDPath
			PackID uuid.UUID `path:"pack_id"`
			Body   ClaimPackAccessInput
		}) (*httpx.Response[files.Access], error) {
			a, err := s.PackAccess(ctx, in.ID, in.PackID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *a), nil
		})
}
