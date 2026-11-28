package insurance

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

// ClaimPath binds {claimId}.
type ClaimPath struct {
	ClaimID uuid.UUID `path:"claimId"`
}

// VersionQuery carries the version of a record being deleted.
type VersionQuery struct {
	Version int32 `query:"version" required:"true" minimum:"1"`
}

func describe(op huma.Operation, d string) huma.Operation {
	op.Description = d
	return op
}

func wrap(ctx context.Context) func(*InsurancePolicyDetail, error) (*httpx.Response[InsurancePolicyDetail], error) {
	return func(x *InsurancePolicyDetail, err error) (*httpx.Response[InsurancePolicyDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}

func replay(ctx context.Context) func(*InsurancePolicyDetail, bool, error) (*httpx.ReplayOutput[InsurancePolicyDetail], error) {
	return func(x *InsurancePolicyDetail, replayed bool, err error) (*httpx.ReplayOutput[InsurancePolicyDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.Replay(ctx, *x, replayed), nil
	}
}

// Routes mounts the Insurance Tracker endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Insurance"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const notFound = " Policies that are not yours answer 404."
	const versioned = " 409 VERSION_CONFLICT on a stale version."
	const labelsOnly = " Labels only: 422 masked_only for a policy number in a label or a reference longer than 4 characters, contains_secret " +
		"for policy, card or account numbers, PINs or OTPs in other text, invalid_phone for the agent's phone."

	httpx.Protected(api, describe(httpx.Op("insurance-overview", http.MethodGet, "/insurance/overview",
		"Insurance home: cover on record against your own targets, premiums per year, premiums coming up and policies ending soon", tag),
		"Cover on record per currency: life = term + savings-linked life, health = health policies, each active or in grace with a cover amount "+
			"and a term that has not ended. Currencies are never added together. With your own target the figure says met or below by how "+
			"much; with none, no judgement is shown. Premiums per year = Σ premium × premiums per year, with every part listed. Montra never "+
			"recommends a product or an amount of cover."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[InsuranceOverview], error) {
			x, err := s.Overview(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("insurance-summary", http.MethodGet, "/insurance/summary",
		"Premiums coming up (the dashboard widget)", tag), "Each open policy's next premium when it is due within 30 days or already past due."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[InsuranceSummary], error) {
			x, err := s.Summary(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-cover-target-set", http.MethodPut, "/insurance/cover-targets",
		"Set or remove your own cover target", tag),
		"One target per kind (life or health) and currency; target \"\" removes it. Answers the overview.")),
		func(ctx context.Context, in *struct{ Body InsuranceCoverTargetInput }) (*httpx.Response[InsuranceOverview], error) {
			x, err := s.SetCoverTarget(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Op("insurance-policies-list", http.MethodGet, "/insurance/policies", "Your policies", tag),
		func(ctx context.Context, in *InsurancePolicyListFilter) (*httpx.Response[[]InsurancePolicy], error) {
			l, err := s.List(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("insurance-policies-create", http.MethodPost, "/insurance/policies",
		"Add a policy (idempotent)", tag),
		"A policy opens with its first term: dates, cover and, when you pay one, the premium with its frequency, first due date and grace "+
			"days. Due dates run from the first due date by the frequency and stop before the end date; no end date means the policy never "+
			"ends."+labelsOnly+" 422 DOMAIN_RULE_VIOLATION record_limit_reached (200 policies)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body InsurancePolicyInput
		}) (*httpx.ReplayOutput[InsurancePolicyDetail], error) {
			return replay(ctx)(s.Create(ctx, in.Key, in.Body))
		})
	httpx.Protected(api, describe(httpx.Op("insurance-policies-get", http.MethodGet, "/insurance/policies/{id}",
		"One policy: premium schedule, payments, terms, claims and documents", tag),
		"status is computed today in your time zone: unpaid past the due date is in_grace until the grace days pass, then lapsed (as "+
			"recorded here)."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.Get(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-policies-update", http.MethodPatch, "/insurance/policies/{id}",
		"Edit a policy (versioned)", tag),
		"Changing the frequency keeps paid history and rebuilds the dues from the next premium date (422 next_due_required when none is "+
			"waiting and next_due_on is not given). 409 policy_ended for the terms of an ended policy."+labelsOnly+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body InsurancePolicyPatch
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.Update(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-policies-delete", http.MethodDelete, "/insurance/policies/{id}",
		"Delete a policy for good", tag),
		"Its terms, payments, claims and document links go with it. Linked transactions and the attached files are not touched."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			VersionQuery
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.Delete(ctx, in.ID, in.Version); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-policies-reinstate", http.MethodPost, "/insurance/policies/{id}/reinstate",
		"Reinstate a lapsed policy (versioned)", tag),
		"Active again from today: premiums left unpaid until now stop lapsing it (they can still be paid) and the next one decides the "+
			"status. 422 invalid_status_transition unless it is lapsed."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body InsurancePolicyVersionInput
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.Reinstate(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-policies-end", http.MethodPost, "/insurance/policies/{id}/end",
		"Record that a policy matured, was surrendered, was claimed out or was closed (versioned)", tag),
		"Its history stays. 422 invalid_status_transition when it has already ended."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body InsurancePolicyEndInput
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.End(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-policies-reopen", http.MethodPost, "/insurance/policies/{id}/reopen",
		"Undo a recorded end (versioned)", tag), "422 invalid_status_transition when it has not ended."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body InsurancePolicyVersionInput
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.Reopen(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("insurance-policies-renew", http.MethodPost, "/insurance/policies/{id}/renew",
		"Renew for a new term (idempotent, versioned)", tag),
		"Health, motor, home and travel policies: new dates, premium and cover. Earlier terms and their payments stay as history. 422 "+
			"renewal_not_supported for other kinds; renewal_overlaps_term when the new term starts before the current one ends; 409 "+
			"policy_ended."+versioned+notFound))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body InsurancePolicyRenewInput
		}) (*httpx.ReplayOutput[InsurancePolicyDetail], error) {
			return replay(ctx)(s.Renew(ctx, in.Key, in.ID, in.Body))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("insurance-premiums-pay", http.MethodPost, "/insurance/policies/{id}/premiums",
		"Pay a premium by linking a transaction or recording the expense (idempotent)", tag),
		"Paying advances the next due date. A transaction pays at most one premium (409 transaction_already_linked); 409 premium_already_paid; "+
			"422 transaction_mismatch (params.reason status, currency or direction), not_a_due_date, no_premium_schedule, account_not_eligible. "+
			"A payment counts only while its transaction is posted and not deleted: voiding the transaction un-pays the premium."+notFound))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body InsurancePremiumPayInput
		}) (*httpx.ReplayOutput[InsurancePolicyDetail], error) {
			return replay(ctx)(s.PayPremium(ctx, in.Key, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-premiums-remove", http.MethodDelete, "/insurance/policies/{id}/premiums/{paymentId}",
		"Take a premium payment back (kept as history)", tag),
		"The premium is unpaid again; the transaction is not touched. 409 already_removed."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			PaymentID uuid.UUID `path:"paymentId"`
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.RemovePayment(ctx, in.ID, in.PaymentID))
		})
	httpx.Protected(api, describe(httpx.Op("insurance-premium-candidates", http.MethodGet, "/insurance/policies/{id}/premium-candidates",
		"Your transactions that could pay a premium", tag),
		"Posted expenses in the policy's currency within 45 days of the due date that pay no premium yet: exact amounts first, then the "+
			"closest dates (at most 20)."+notFound),
		func(ctx context.Context, in *InsurancePremiumCandidatesInput) (*httpx.Response[[]InsurancePremiumCandidate], error) {
			l, err := s.PremiumCandidates(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("insurance-documents-attach", http.MethodPost, "/insurance/policies/{id}/documents",
		"Attach a document to a policy", tag),
		"Upload it first (POST /files/upload-intents with purpose insurance_document: private, counted in your storage allowance). Only your "+
			"own ready file can be attached; 409 document_already_attached; at most 20 per policy."+notFound))),
		func(ctx context.Context, in *struct {
			IDPath
			Body InsuranceDocumentInput
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.AttachDocument(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-documents-detach", http.MethodDelete, "/insurance/policies/{id}/documents/{fileId}",
		"Detach a document from a policy", tag), "The file stays in your files."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			FileID uuid.UUID `path:"fileId"`
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.DetachDocument(ctx, in.ID, in.FileID))
		})
	const claimNotFound = " Claims that are not yours answer 404."
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("insurance-claims-create", http.MethodPost, "/insurance/policies/{id}/claims",
		"Log a claim (idempotent)", tag),
		"Date, what for, amount claimed, status and, once settled or partly settled, the amount settled and optionally your income "+
			"transaction that received it (422 claim_transaction_mismatch; 409 claim_transaction_linked). At most 200 per policy."+notFound))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body InsuranceClaimInput
		}) (*httpx.ReplayOutput[InsurancePolicyDetail], error) {
			return replay(ctx)(s.AddClaim(ctx, in.Key, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-claims-update", http.MethodPatch, "/insurance/claims/{claimId}",
		"Edit a claim (versioned)", tag), "Answers the claim's policy."+versioned+claimNotFound)),
		func(ctx context.Context, in *struct {
			ClaimPath
			Body InsuranceClaimPatch
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.UpdateClaim(ctx, in.ClaimID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-claims-delete", http.MethodDelete, "/insurance/claims/{claimId}",
		"Delete a claim from the log", tag),
		"Its files stay in your files and a linked transaction is not touched. Answers the claim's policy."+versioned+claimNotFound)),
		func(ctx context.Context, in *struct {
			ClaimPath
			VersionQuery
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.DeleteClaim(ctx, in.ClaimID, in.Version))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("insurance-claim-documents-attach", http.MethodPost,
		"/insurance/claims/{claimId}/documents", "Attach a document to a claim", tag),
		"Your own ready file of purpose insurance_document; at most 10 per claim."+claimNotFound))),
		func(ctx context.Context, in *struct {
			ClaimPath
			Body InsuranceDocumentInput
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.AttachClaimDocument(ctx, in.ClaimID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-claim-documents-detach", http.MethodDelete,
		"/insurance/claims/{claimId}/documents/{fileId}", "Detach a document from a claim", tag), "The file stays in your files."+claimNotFound)),
		func(ctx context.Context, in *struct {
			ClaimPath
			FileID uuid.UUID `path:"fileId"`
		}) (*httpx.Response[InsurancePolicyDetail], error) {
			return wrap(ctx)(s.DetachClaimDocument(ctx, in.ClaimID, in.FileID))
		})
	httpx.Protected(api, httpx.Op("insurance-settings-get", http.MethodGet, "/insurance/settings", "Insurance reminder settings", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[InsuranceSettings], error) {
			x, err := s.GetSettings(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("insurance-settings-update", http.MethodPut, "/insurance/settings",
		"Save the Insurance reminder settings (versioned)", tag),
		"Each reminder can be turned off: premium due (30, 7 and 1 days before), in grace, and policy ends in 30 days."+versioned)),
		func(ctx context.Context, in *struct{ Body InsuranceSettingsInput }) (*httpx.Response[InsuranceSettings], error) {
			x, err := s.SaveSettings(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
}
