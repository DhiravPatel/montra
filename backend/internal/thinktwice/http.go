package thinktwice

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/apperr"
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

const owner404 = " Your own items only: anyone else's answers 404. Stale versions answer 409 VERSION_CONFLICT; an action the item's status " +
	"does not allow answers 422 DOMAIN_RULE_VIOLATION invalid_status_transition (params from, action)."

// Routes mounts the Think Twice endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Think Twice"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	social := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Social.Name) }

	httpx.Protected(api, describe(httpx.Op("think-twice-list", http.MethodGet, "/think-twice/items", "List your wishlist items", tag),
		"Tabs: waiting (wait still running, soonest end first), decide (wait ended), bought (bought and reviewed, newest first), skipped "+
			"(newest first), removed, all (default: everything except removed, newest first). A page at a time (meta.next_cursor)."),
		func(ctx context.Context, in *struct {
			Tab    string `query:"tab" enum:"waiting,decide,bought,skipped,removed,all," doc:"Default all"`
			Cursor string `query:"cursor" maxLength:"512"`
			Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
		}) (*httpx.Response[[]WishlistItem], error) {
			l, next, err := s.List(ctx, in.Tab, in.Cursor, in.Limit)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("think-twice-create", http.MethodPost, "/think-twice/items", "Add a wishlist item", tag),
		"The wait comes from your rules (price tier in the rules currency, converted with a disclosed exchange rate when the item is in "+
			"another currency, raised to the category minimum). wait_hours lengthens it; a shorter wait needs confirm_shorter_wait. Without "+
			"a rate, wait_hours is required (422 wait_required_no_rate). At most 300 items waiting or ready to decide (422 "+
			"record_limit_reached). Links must be https and are never fetched."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body WishlistItemInput
		}) (*httpx.ReplayOutput[WishlistItemDetail], error) {
			d, replayed, err := s.Create(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("think-twice-get", http.MethodGet, "/think-twice/items/{id}", "Get a wishlist item with its price history", tag),
		"Your own items only (404 otherwise)."),
		func(ctx context.Context, in *IDPath) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Get(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-update", http.MethodPatch, "/think-twice/items/{id}",
		"Edit an item (price updates are kept in the price history)", tag),
		"Only the fields sent change; clear lists optional fields to remove. Waiting or ready to decide only."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistItemPatch
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Update(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-remove", http.MethodDelete, "/think-twice/items/{id}",
		"Remove an item (counts nowhere; history kept)", tag),
		"Waiting or ready to decide only (reopen a skipped item first). An open buddy request is withdrawn."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Remove(ctx, in.ID, in.Version)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, describe(httpx.Op("think-twice-decision", http.MethodGet, "/think-twice/items/{id}/decision", "The decision screen", tag),
		"The price now and when added, the buddy's answer, the related category budget (figures exactly as GET /budgets/{id}) and its pace "+
			"after this purchase, the bills, recurring expenses and renewals due before your next recurring income (exactly the GET /calendar "+
			"items), and your regret history in the category once it has 3 or more answers. Your own items only (404 otherwise)."),
		func(ctx context.Context, in *IDPath) (*httpx.Response[WishlistDecision], error) {
			d, err := s.Decision(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})

	httpx.Protected(api, write(describe(httpx.Op("think-twice-buy", http.MethodPost, "/think-twice/items/{id}/buy", "Decide to buy", tag),
		"From ready_to_decide; or from waiting with confirm_impulse (buy now anyway: marked impulse; 422 impulse_needs_confirmation without "+
			"it, params wait_hours and wait_ends_at). The price now is the decision price; the regret check is scheduled (7, 30 or 90 days, "+
			"your setting). Then link the purchase (purchase-matches, link) or record it."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistBuyInput
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Buy(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-skip", http.MethodPost, "/think-twice/items/{id}/skip", "Decide not to buy (Kept)", tag),
		"From ready_to_decide. The price now is added to Kept in the item's currency. With goal_id (a goal in the same currency, 422 "+
			"goal_currency_mismatch otherwise), a planned contribution of that amount is added to the goal: never a recorded one."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistSkipInput
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Skip(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-plan", http.MethodPost, "/think-twice/items/{id}/plan",
		"Plan a skipped item's kept amount into a goal", tag),
		"Skipped items without an open planned contribution (409 already_planned). Adds a planned contribution only."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistPlanInput
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Plan(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-reopen", http.MethodPost, "/think-twice/items/{id}/reopen",
		"Reopen a skipped item (its amount leaves Kept)", tag),
		"Skipped items go back to ready_to_decide; a planned goal contribution made from them that is still planned is voided."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistVersionInput
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Reopen(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-wait", http.MethodPost, "/think-twice/items/{id}/wait",
		"Change the wait, or wait longer", tag),
		"A new wait counted from now, while waiting or at the decision. Ending before your rule's end needs confirm_shorter_wait (422 "+
			"shorter_wait_needs_confirmation)."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistWaitInput
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Wait(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-review", http.MethodPost, "/think-twice/items/{id}/review",
		"Answer the regret check (Worth it, Meh or Regret)", tag), "Bought items; the item becomes reviewed."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistReviewInput
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Review(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, describe(httpx.Op("think-twice-purchase-matches", http.MethodGet, "/think-twice/items/{id}/purchase-matches",
		"Expenses that look like this purchase", tag),
		"Bought items without a linked purchase: your expenses in the same currency, within ±10 % of the decision price, with the same "+
			"category (or parent) or merchant (the shop you entered, or the link's site name), from the day you bought through 14 days later, "+
			"not linked to another item. At most 20, oldest first, with reason codes. The think_twice.match_purchases job applies the same "+
			"rule when your expenses change and stores the result for the list's possible_purchases badge. Your own items only (404 otherwise)."),
		func(ctx context.Context, in *IDPath) (*httpx.Response[[]WishlistPurchaseMatch], error) {
			l, err := s.PurchaseMatches(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-link", http.MethodPost, "/think-twice/items/{id}/link",
		"Link this purchase", tag),
		"Bought or reviewed items; one of your expenses (each can be linked to one item: 409 transaction_already_linked)."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistLinkInput
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Link(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-unlink", http.MethodPost, "/think-twice/items/{id}/unlink",
		"Unlink the purchase", tag), "409 not_linked when nothing is linked."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistVersionInput
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.Unlink(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("think-twice-purchase", http.MethodPost, "/think-twice/items/{id}/purchase",
		"Record the purchase as a new expense and link it", tag),
		"Bought items without a linked purchase (409 already_linked): an expense of the decision price in the item's category, named after "+
			"the item, in one of your accounts in the item currency."+owner404))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body WishlistPurchaseInput
		}) (*httpx.ReplayOutput[WishlistItemDetail], error) {
			d, replayed, err := s.RecordPurchase(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})
	httpx.Protected(api, social(describe(httpx.Op("think-twice-buddy-ask", http.MethodPost, "/think-twice/items/{id}/buddy",
		"Ask a friend for their opinion (one buddy per item)", tag),
		"Waiting or ready to decide. The friend gets \"{name} wants your opinion on a purchase.\" and sees only the name, price, link, "+
			"(when share_reason) your why and (when share_decision) your decision. 422 buddy_must_be_friend; 409 buddy_already_asked."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistBuddyAskInput
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.AskBuddy(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-buddy-withdraw", http.MethodDelete, "/think-twice/items/{id}/buddy",
		"Withdraw the buddy request", tag), "The buddy no longer sees the item (404)."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.WithdrawBuddy(ctx, in.ID, in.Version)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-buddy-share-decision", http.MethodPut, "/think-twice/items/{id}/buddy/share-decision",
		"Share your decision with the buddy, or stop sharing it", tag),
		"\"Share my decision with {buddy}\": the buddy then sees only waiting, bought or skipped on their request, nothing else; false "+
			"hides it again. Any status while the request is open; 404 when nobody was asked; 422 buddy_account_deleted once the buddy "+
			"deleted their account (share_decision then reads false)."+owner404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistShareDecisionInput
		}) (*httpx.Response[WishlistItemDetail], error) {
			d, err := s.ShareDecision(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, describe(httpx.Op("think-twice-buddy-requests", http.MethodGet, "/think-twice/buddy-requests",
		"Opinions friends asked you for", tag),
		"Open requests addressed to you, newest first (at most 200): each shows only the shared item fields, and the owner's decision "+
			"(waiting, bought or skipped) only while they share it."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]WishlistBuddyRequest], error) {
			l, err := s.BuddyRequests(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, describe(httpx.Op("think-twice-buddy-request", http.MethodGet, "/think-twice/buddy-requests/{id}",
		"One opinion request addressed to you", tag), "404 for any request not addressed to you, or withdrawn."),
		func(ctx context.Context, in *IDPath) (*httpx.Response[WishlistBuddyRequest], error) {
			b, err := s.BuddyRequest(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *b), nil
		})
	httpx.Protected(api, social(describe(httpx.Op("think-twice-buddy-answer", http.MethodPost, "/think-twice/buddy-requests/{id}/answer",
		"Answer 👍 or 👎 (only the owner sees it)", tag),
		"You can change your answer while the request is open. The owner is told the first time. 404 for any request not addressed to you.")),
		func(ctx context.Context, in *struct {
			IDPath
			Body WishlistBuddyAnswerInput
		}) (*httpx.Response[WishlistBuddyRequest], error) {
			b, err := s.AnswerBuddy(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *b), nil
		})
	httpx.Protected(api, httpx.Op("think-twice-settings-get", http.MethodGet, "/think-twice/settings",
		"Your cooling-off rules (defaults on first use)", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[WishlistSettings], error) {
			st, err := s.GetSettings(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *st), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-settings-update", http.MethodPut, "/think-twice/settings",
		"Replace the price tiers and the regret-check delay", tag),
		"Tiers start at 0, increase, wait 1 hour to 1 year, and a higher price never waits less (422 VALIDATION_ERROR with details[0].code). "+
			"Existing items keep their wait.")),
		func(ctx context.Context, in *struct{ Body WishlistSettingsInput }) (*httpx.Response[WishlistSettings], error) {
			st, err := s.UpdateSettings(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *st), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("think-twice-category-wait-set", http.MethodPut, "/think-twice/settings/category-waits/{categoryId}",
		"Set a category's minimum wait", tag),
		"Also how \"Make waits longer for {category}\" is applied (source regret_suggestion): only when you tap it.")),
		func(ctx context.Context, in *struct {
			CategoryID uuid.UUID `path:"categoryId"`
			Body       WishlistCategoryWaitInput
		}) (*httpx.Response[WishlistSettings], error) {
			st, err := s.SetCategoryWait(ctx, in.CategoryID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *st), nil
		})
	httpx.Protected(api, write(httpx.Op("think-twice-category-wait-delete", http.MethodDelete, "/think-twice/settings/category-waits/{categoryId}",
		"Remove a category's minimum wait", tag)),
		func(ctx context.Context, in *struct {
			CategoryID uuid.UUID `path:"categoryId"`
		}) (*httpx.Response[WishlistSettings], error) {
			st, err := s.DeleteCategoryWait(ctx, in.CategoryID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *st), nil
		})
	httpx.Protected(api, describe(httpx.Op("think-twice-wait-preview", http.MethodGet, "/think-twice/wait-preview",
		"The wait your rules give a price (before adding)", tag),
		"rule_hours is omitted when there is no exchange rate from the currency into your rules currency: choose the wait yourself."),
		func(ctx context.Context, in *struct {
			Price      string `query:"price" required:"true" maxLength:"32"`
			Currency   string `query:"currency" pattern:"^[A-Z]{3}$" doc:"Default your base currency"`
			CategoryID string `query:"category_id" format:"uuid" doc:"Apply this category's minimum wait"`
		}) (*httpx.Response[WishlistWaitPreview], error) {
			var cat *uuid.UUID
			if in.CategoryID != "" {
				id, err := uuid.Parse(in.CategoryID)
				if err != nil {
					return nil, apperr.FieldError("query.category_id", "Invalid category.")
				}
				cat = &id
			}
			p, err := s.PreviewWait(ctx, in.Price, in.Currency, cat)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *p), nil
		})
	httpx.Protected(api, describe(httpx.Op("think-twice-stats", http.MethodGet, "/think-twice/stats", "Kept, decisions and regret rate", tag),
		"Kept per currency (this month, this year, all time; skipped items only), buy/skip/impulse counts, average wait, the share of "+
			"decided items whose price dropped, and regret rate by category with the Make waits longer suggestion."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[WishlistStats], error) {
			st, err := s.Stats(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *st), nil
		})
	httpx.Protected(api, httpx.Op("think-twice-summary", http.MethodGet, "/think-twice/summary",
		"Dashboard widget: items ready to decide and money kept this month", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[WishlistSummary], error) {
			st, err := s.Summary(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *st), nil
		})
}
