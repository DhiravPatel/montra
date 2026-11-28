package quickadd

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

func replay[T any](ctx context.Context) func(*T, bool, error) (*httpx.ReplayOutput[T], error) {
	return func(x *T, replayed bool, err error) (*httpx.ReplayOutput[T], error) {
		if err != nil {
			return nil, err
		}
		return httpx.Replay(ctx, *x, replayed), nil
	}
}

// Routes mounts the Quick Add endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Quick Add"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const notFound = " Templates that are not yours answer 404."
	const pinsVersioned = " 409 VERSION_CONFLICT when pins_version is stale: reload the list and try again."
	const refs = " Every reference must be one of your own and usable today: 422 account_inactive for an archived or closed account, " +
		"field errors for a category, merchant, payment method or tag that is archived, deleted or does not fit. " +
		"422 contains_secret for a card number, CVV, PIN or OTP in the name, description or notes."

	httpx.Protected(api, describe(httpx.Op("quick-add-favourites", http.MethodGet, "/quick-add/favourites",
		"The favourites row: pinned templates in order, and suggestions", tag),
		"A suggestion follows one rule: the same type, merchant, category and amount recorded at least 3 times dated today or up to 60 days "+
			"before, no template for it, and not dismissed."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[QuickAddFavourites], error) {
			return ok[QuickAddFavourites](ctx)(s.Favourites(ctx))
		})
	httpx.Protected(api, describe(httpx.Op("quick-add-templates-list", http.MethodGet, "/quick-add/templates", "Your templates", tag),
		"Each template says whether it is ready or needs fixing, with the references that can no longer be used."),
		func(ctx context.Context, in *QuickAddListInput) (*httpx.Response[QuickAddTemplateList], error) {
			return ok[QuickAddTemplateList](ctx)(s.List(ctx, *in))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("quick-add-templates-create", http.MethodPost, "/quick-add/templates",
		"Save a template (idempotent)", tag),
		"A template holds only what a transaction could: type, account(s), category, merchant, payment method, tags, description, notes and "+
			"an optional amount."+refs+" 422 DOMAIN_RULE_VIOLATION record_limit_reached (100 templates), pin_limit_reached (8 favourites)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body QuickAddTemplateInput
		}) (*httpx.ReplayOutput[QuickAddTemplate], error) {
			return replay[QuickAddTemplate](ctx)(s.Create(ctx, in.Key, in.Body))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("quick-add-templates-from-transaction", http.MethodPost,
		"/quick-add/templates/from-transaction", "Save one of your transactions as a template (idempotent)", tag),
		"An expense, an income, or either side of a transfer (the template then holds both accounts). 422 template_type_unsupported for "+
			"anything else (refunds, adjustments, group records). 404 when the transaction is not yours. "+
			"422 record_limit_reached (100 templates), pin_limit_reached (8 favourites)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body QuickAddFromTransactionInput
		}) (*httpx.ReplayOutput[QuickAddTemplate], error) {
			return replay[QuickAddTemplate](ctx)(s.CreateFromTransaction(ctx, in.Key, in.Body))
		})
	httpx.Protected(api, describe(httpx.Op("quick-add-templates-get", http.MethodGet, "/quick-add/templates/{id}", "One template", tag),
		"Use the references it returns to open the full form: only the usable ones are present."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[QuickAddTemplate], error) {
			return ok[QuickAddTemplate](ctx)(s.Get(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("quick-add-templates-update", http.MethodPatch, "/quick-add/templates/{id}",
		"Edit a template (versioned)", tag),
		"Only the fields sent change; the type cannot change. An edit must leave every reference usable, which is how a template that needs "+
			"fixing is fixed."+refs+" 422 amount_currency_changed when the account's currency changes and the amount is not sent again. "+
			"409 VERSION_CONFLICT on a stale version."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body QuickAddTemplatePatch
		}) (*httpx.Response[QuickAddTemplate], error) {
			return ok[QuickAddTemplate](ctx)(s.Update(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("quick-add-templates-delete", http.MethodDelete, "/quick-add/templates/{id}",
		"Delete a template", tag), "The favourites after it move up. Transactions it recorded are not touched."+notFound)),
		func(ctx context.Context, in *IDPath) (*httpx.Response[httpx.Empty], error) {
			if err := s.Delete(ctx, in.ID); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("quick-add-templates-use", http.MethodPost, "/quick-add/templates/{id}/use",
		"Record the template's transaction dated today (idempotent)", tag),
		"The transaction is created by the same function as POST /transactions (POST /transactions/transfers for a transfer): category rules, "+
			"Automation Rules, budgets, duplicate hints and history behave exactly as for one made by hand, and every error those endpoints "+
			"answer can be answered here. The same Idempotency-Key answers the first result, so a double tap records once. Undo is the "+
			"existing void (DELETE /transactions/{id} or DELETE /transactions/transfers/{id}). 422 template_needs_fixing (params.problems, "+
			"params.fields) when a reference is archived or deleted; 422 template_amount_required (params.field amount or to_amount) when "+
			"an amount must be entered."+notFound))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body QuickAddUseInput
		}) (*httpx.ReplayOutput[QuickAddUseResult], error) {
			return replay[QuickAddUseResult](ctx)(s.Use(ctx, in.Key, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("quick-add-pins-set", http.MethodPut, "/quick-add/pins",
		"Set the favourites and their order (versioned)", tag),
		"Pin, unpin and reorder in one edit: the listed templates become the favourites in that order and every other template is unpinned. "+
			"422 pin_limit_reached for more than 8."+pinsVersioned+notFound)),
		func(ctx context.Context, in *struct{ Body QuickAddPinsInput }) (*httpx.Response[QuickAddTemplateList], error) {
			return ok[QuickAddTemplateList](ctx)(s.SetPins(ctx, in.Body))
		})
	for _, a := range []struct{ path, summary, doc string }{
		{"pin", "Pin a template as a favourite (versioned)", "It goes to the end of the favourites. 422 pin_limit_reached when 8 are pinned."},
		{"unpin", "Unpin a favourite (versioned)", "The favourites after it move up."},
	} {
		a := a
		httpx.Protected(api, write(describe(httpx.Op("quick-add-templates-"+a.path, http.MethodPost, "/quick-add/templates/{id}/"+a.path, a.summary, tag),
			a.doc+pinsVersioned+notFound)),
			func(ctx context.Context, in *struct {
				IDPath
				Body QuickAddPinVersionInput
			}) (*httpx.Response[QuickAddTemplateList], error) {
				if a.path == "pin" {
					return ok[QuickAddTemplateList](ctx)(s.Pin(ctx, in.ID, in.Body))
				}
				return ok[QuickAddTemplateList](ctx)(s.Unpin(ctx, in.ID, in.Body))
			})
	}
	httpx.Protected(api, write(describe(httpx.Op("quick-add-suggestions-dismiss", http.MethodPost, "/quick-add/suggestions/dismissals",
		"Dismiss a suggestion for good", tag), "That type, merchant, category and amount is never suggested again. Repeating it changes nothing.")),
		func(ctx context.Context, in *struct{ Body QuickAddDismissInput }) (*httpx.Response[httpx.Empty], error) {
			if err := s.Dismiss(ctx, in.Body); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
}
