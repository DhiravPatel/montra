package automation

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

func ok[T any](ctx context.Context) func(*T, error) (*httpx.Response[T], error) {
	return func(x *T, err error) (*httpx.Response[T], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}

// Routes mounts the Automation Rules endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Automation"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const private = " Rules, runs, history and proposals are private: another person's answer 404."

	httpx.Protected(api, describe(httpx.Op("automation-rules-list", http.MethodGet, "/automation/rules", "Your Automation Rules in order, with stats", tag),
		"Rules run on new transactions (and, when a rule asks, on edits) after the category rules, in this order. Stats: matches in the "+
			"last 30 days and the last match. unavailable_actions lists actions whose feature is not available here."+private),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[AutomationRulesDTO], error) {
			return ok[AutomationRulesDTO](ctx)(s.List(ctx))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("automation-rules-create", http.MethodPost, "/automation/rules",
		"Create a rule (idempotent)", tag),
		"Up to 10 conditions (ALL or ANY; text matching is literal and case-insensitive, never a pattern) and 10 actions, each kind once, "+
			"stop_processing last. The rule goes last in the order. References must be your own records (422 VALIDATION_ERROR with "+
			"details[].code not_found otherwise). 422 DOMAIN_RULE_VIOLATION record_limit_reached at 100 rules."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body AutomationRuleInput
		}) (*httpx.ReplayOutput[AutomationRuleDTO], error) {
			x, replayed, err := s.Create(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, httpx.Op("automation-rules-get", http.MethodGet, "/automation/rules/{id}", "One rule", tag),
		func(ctx context.Context, in *IDPath) (*httpx.Response[AutomationRuleDTO], error) {
			return ok[AutomationRuleDTO](ctx)(s.Get(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("automation-rules-update", http.MethodPatch, "/automation/rules/{id}",
		"Edit, enable or disable a rule (versioned)", tag),
		"Every saved change is a new rule version; history and undo name the version that acted. 409 VERSION_CONFLICT on a stale version."+private)),
		func(ctx context.Context, in *struct {
			IDPath
			Body AutomationRulePatch
		}) (*httpx.Response[AutomationRuleDTO], error) {
			return ok[AutomationRuleDTO](ctx)(s.Update(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("automation-rules-delete", http.MethodDelete, "/automation/rules/{id}", "Delete a rule", tag),
		"The rule stops running and leaves the list; what it changed stays (undo it from the transaction or the run first if you want). "+
			"409 run_in_progress while a run or undo of it is in progress."+private)),
		func(ctx context.Context, in *struct {
			IDPath
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.Delete(ctx, in.ID, in.Version); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("automation-rules-duplicate", http.MethodPost, "/automation/rules/{id}/duplicate",
		"Duplicate a rule (idempotent)", tag),
		"The copy goes right after the original and starts switched off, so it never acts twice by surprise."+private))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
		}) (*httpx.ReplayOutput[AutomationRuleDTO], error) {
			x, replayed, err := s.Duplicate(ctx, in.ID, in.Key)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("automation-rules-reorder", http.MethodPost, "/automation/rules/reorder", "Reorder your rules", tag),
		"Send every rule's ID in the new order. 409 rules_changed when the list no longer matches your rules (reload).")),
		func(ctx context.Context, in *struct{ Body AutomationReorderInput }) (*httpx.Response[AutomationRulesDTO], error) {
			return ok[AutomationRulesDTO](ctx)(s.Reorder(ctx, in.Body))
		})
	httpx.Protected(api, describe(httpx.Op("automation-preview", http.MethodPost, "/automation/preview",
		"Preview what a rule would change in past transactions", tag),
		"A saved rule (rule_id) or a draft (rule), over the last 90 days by default: which transactions match and exactly what applying "+
			"would change, with each skipped action and why. Nothing changes. An apply-to-past run of the same rule version over the same range "+
			"makes exactly these changes unless the transactions change first. Notifications are never sent for past transactions (not_for_past). "+
			"422 apply_range_too_large over 50,000 transactions."),
		func(ctx context.Context, in *struct{ Body AutomationPreviewInput }) (*httpx.Response[AutomationPreviewDTO], error) {
			return ok[AutomationPreviewDTO](ctx)(s.Preview(ctx, in.Body))
		})
	httpx.Protected(api, httpx.Accepted(write(describe(httpx.Op("automation-runs-create", http.MethodPost, "/automation/rules/{id}/runs",
		"Apply a rule to past transactions (idempotent, background job)", tag),
		"After confirming the preview. The run applies the rule version you previewed (409 VERSION_CONFLICT when it changed) to the range "+
			"(at most 50,000 transactions: 422 apply_range_too_large; narrow the range). One run or undo at a time (409 run_in_progress). "+
			"Poll GET /automation/runs/{id} for progress."+private))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body AutomationRunInput
		}) (*httpx.ReplayOutput[AutomationRunDTO], error) {
			x, replayed, err := s.StartRun(ctx, in.ID, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, httpx.Op("automation-runs-list", http.MethodGet, "/automation/runs", "Your latest apply-to-past runs (at most 50)", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]AutomationRunDTO], error) {
			l, err := s.Runs(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, describe(httpx.Op("automation-runs-get", http.MethodGet, "/automation/runs/{id}", "A run and its progress", tag), private),
		func(ctx context.Context, in *IDPath) (*httpx.Response[AutomationRunDTO], error) {
			return ok[AutomationRunDTO](ctx)(s.Run(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("automation-runs-cancel", http.MethodPost, "/automation/runs/{id}/cancel", "Cancel a run", tag),
		"A queued run never starts; a running one stops after its current batch. What it already changed stays and can be undone. "+
			"409 run_finished.")),
		func(ctx context.Context, in *struct {
			IDPath
			Body AutomationVersionInput
		}) (*httpx.Response[AutomationRunDTO], error) {
			return ok[AutomationRunDTO](ctx)(s.CancelRun(ctx, in.ID, in.Body.Version))
		})
	httpx.Protected(api, httpx.Accepted(write(describe(httpx.Op("automation-runs-undo", http.MethodPost, "/automation/runs/{id}/undo",
		"Undo a run (background job)", tag),
		"Every field the run changed goes back exactly, except fields you edited by hand afterwards or that changed since (counted in "+
			"undo_skipped); its pending group proposals are withdrawn. 409 run_not_finished, run_already_undone, run_in_progress."))),
		func(ctx context.Context, in *struct {
			IDPath
			Body AutomationVersionInput
		}) (*httpx.Response[AutomationRunDTO], error) {
			return ok[AutomationRunDTO](ctx)(s.UndoRun(ctx, in.ID, in.Body.Version))
		})
	httpx.Protected(api, describe(httpx.Op("automation-history", http.MethodGet, "/automation/transactions/{id}/history",
		"What rules did to one of your transactions", tag),
		"Newest first: \"Changed by rule {rule_name}: …\" with each field's old and new value, proposals, notifications and undo state. "+
			"Only your own transactions (404 otherwise, also for household-shared ones)."),
		func(ctx context.Context, in *IDPath) (*httpx.Response[[]AutomationHistoryEntryDTO], error) {
			l, err := s.History(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("automation-undo-transaction", http.MethodPost, "/automation/transactions/{id}/undo",
		"Undo rule changes on one transaction", tag),
		"One rule's changes (application_id) or every rule change still in effect, newest first. Fields you edited by hand after a change, "+
			"or that changed since, are left (skipped). Pending proposals of those rules are withdrawn.")),
		func(ctx context.Context, in *struct {
			IDPath
			Body AutomationUndoInput
		}) (*httpx.Response[AutomationUndoResultDTO], error) {
			return ok[AutomationUndoResultDTO](ctx)(s.UndoTransaction(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, describe(httpx.Op("automation-suggestions-list", http.MethodGet, "/automation/suggestions",
		"Group proposals from your rules", tag),
		"pending (default): the inbox of proposals waiting for you, for transactions that still exist; all: every proposal. Newest first, at most 200."),
		func(ctx context.Context, in *struct {
			Status string `query:"status" enum:"pending,all" default:"pending"`
		}) (*httpx.Response[[]AutomationSuggestionDTO], error) {
			l, err := s.Suggestions(ctx, in.Status)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("automation-suggestions-confirm", http.MethodPost, "/automation/suggestions/{id}/confirm",
		"Confirm a proposal: add the expense to the group", tag),
		"Records a group expense you paid, split equally between the group's active members, with the transaction's description (or "+
			"merchant), amount and date; a transaction in another currency is converted at Montra's rate for its date. Your transaction does not "+
			"change. Nothing is shared before this. 409 suggestion_not_pending; 422 group_unavailable, transaction_not_active, claim_linked (the expense is "+
			"in a reimbursement claim: the payer pays it back)."+private)),
		func(ctx context.Context, in *struct {
			IDPath
			Body AutomationVersionInput
		}) (*httpx.Response[AutomationSuggestionDTO], error) {
			return ok[AutomationSuggestionDTO](ctx)(s.ConfirmSuggestion(ctx, in.ID, in.Body.Version))
		})
	httpx.Protected(api, write(describe(httpx.Op("automation-suggestions-dismiss", http.MethodPost, "/automation/suggestions/{id}/dismiss",
		"Dismiss a proposal", tag),
		"Nothing is shared, and the transaction is not proposed to that group again. 409 suggestion_not_pending."+private)),
		func(ctx context.Context, in *struct {
			IDPath
			Body AutomationVersionInput
		}) (*httpx.Response[AutomationSuggestionDTO], error) {
			return ok[AutomationSuggestionDTO](ctx)(s.DismissSuggestion(ctx, in.ID, in.Body.Version))
		})
}
