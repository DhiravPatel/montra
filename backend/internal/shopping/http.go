package shopping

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

// ItemPath binds {id} and {itemId}.
type ItemPath struct {
	ID     uuid.UUID `path:"id"`
	ItemID uuid.UUID `path:"itemId"`
}

// MemberPath binds {id} and {userId}.
type MemberPath struct {
	ID     uuid.UUID `path:"id"`
	UserID uuid.UUID `path:"userId"`
}

func describe(op huma.Operation, d string) huma.Operation {
	op.Description = d
	return op
}

func wrap(ctx context.Context) func(*ShoppingListDetail, error) (*httpx.Response[ShoppingListDetail], error) {
	return func(x *ShoppingListDetail, err error) (*httpx.Response[ShoppingListDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}

func replay(ctx context.Context) func(*ShoppingListDetail, bool, error) (*httpx.ReplayOutput[ShoppingListDetail], error) {
	return func(x *ShoppingListDetail, replayed bool, err error) (*httpx.ReplayOutput[ShoppingListDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.Replay(ctx, *x, replayed), nil
	}
}

// Routes mounts the Shopping Lists endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Shopping lists"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const notFound = " A list you cannot open answers 404."
	const versioned = " 409 VERSION_CONFLICT on a stale version."
	const ownerOnly = " 422 list_owner_only for a member."
	const notOpen = " 409 list_not_open once the list is done or archived."

	httpx.Protected(api, describe(httpx.Op("shopping-lists-list", http.MethodGet, "/shopping/lists",
		"Your shopping lists and the ones shared with you, with their totals", tag),
		"Totals are exact integer sums in the list's one currency; items_without_estimate says how many items the estimated total leaves out. "+
			"A list never changes a balance."),
		func(ctx context.Context, in *ShoppingListFilter) (*httpx.Response[[]ShoppingList], error) {
			l, err := s.List(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("shopping-lists-create", http.MethodPost, "/shopping/lists",
		"Create a shopping list, empty or from another list (idempotent)", tag),
		"from_list_id copies a list you can open: duplicate (every item), usuals (422 not_a_usuals_list otherwise) or carry_over (the unticked "+
			"items of a done list, once: 422 list_not_done, 409 already_carried_over). Copied items are unticked; a link to someone else's Price "+
			"Book product is not copied (its last price stays as a plain estimate). 422 DOMAIN_RULE_VIOLATION record_limit_reached (50 lists that "+
			"are open or being shopped)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body ShoppingListInput
		}) (*httpx.ReplayOutput[ShoppingListDetail], error) {
			return replay(ctx)(s.Create(ctx, in.Key, in.Body))
		})
	httpx.Protected(api, describe(httpx.Op("shopping-suggestions", http.MethodGet, "/shopping/suggestions",
		"Items to offer while typing a name: your Price Book products and items from earlier lists", tag),
		"Only your own Price Book products are offered; items come from lists you can open."),
		func(ctx context.Context, in *ShoppingSuggestionsInput) (*httpx.Response[ShoppingSuggestions], error) {
			x, err := s.Suggestions(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("shopping-lists-get", http.MethodGet, "/shopping/lists/{id}",
		"One list: items with their estimates, totals, people and what is left in the linked budget", tag),
		"A linked item's estimate is \"estimate, last price\": the product's latest bought price in the list's currency, per unit × quantity by "+
			"the Price Book's unit and pack rules, with its date and the figures used; a typed estimate overrides it. A product bought only in "+
			"another currency gives no estimate (other_currency): currencies are never converted. Clients refetch this while the list is open to "+
			"see other people's changes."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[ShoppingListDetail], error) {
			return wrap(ctx)(s.Get(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("shopping-lists-update", http.MethodPatch, "/shopping/lists/{id}",
		"Change a list's settings (the owner; versioned)", tag),
		"422 currency_locked when the currency changes while the list has items."+ownerOnly+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ShoppingListPatch
		}) (*httpx.Response[ShoppingListDetail], error) {
			return wrap(ctx)(s.Update(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("shopping-lists-delete", http.MethodDelete, "/shopping/lists/{id}",
		"Delete a list for everyone (the owner)", tag),
		"A recorded purchase is a transaction of its own and stays."+ownerOnly+notFound)),
		func(ctx context.Context, in *IDPath) (*httpx.Response[httpx.Empty], error) {
			if err := s.Delete(ctx, in.ID); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	for _, a := range []struct{ path, summary, doc string }{
		{"start", "Start shopping (open → shopping)", "Anyone on the list. The first tick does this too."},
		{"reopen", "Reopen a list (shopping → open, or done → open when no purchase was recorded)", "409 purchase_recorded for a list finished with a purchase: duplicate it instead."},
		{"archive", "Archive a list (the owner)", "Hidden from the active lists; restore brings it back as it was." + ownerOnly},
		{"restore", "Restore an archived list (the owner)", "422 record_limit_reached when it would be the 51st open list." + ownerOnly},
	} {
		a := a
		httpx.Protected(api, write(describe(httpx.Op("shopping-lists-"+a.path, http.MethodPost, "/shopping/lists/{id}/"+a.path, a.summary, tag),
			a.doc+" 422 invalid_status_transition when it does not apply."+versioned+notFound)),
			func(ctx context.Context, in *struct {
				IDPath
				Body ShoppingVersionInput
			}) (*httpx.Response[ShoppingListDetail], error) {
				return wrap(ctx)(s.SetStatus(ctx, in.ID, a.path, in.Body))
			})
	}
	httpx.Protected(api, write(describe(httpx.Op("shopping-lists-finish", http.MethodPost, "/shopping/lists/{id}/finish",
		"Mark a list done and link the recorded purchase (idempotent)", tag),
		"Record the expense (or group expense) with the usual add-expense flow first, then send its ID here. Finishing again with the same "+
			"purchase answers the list as it is, so a retry never links twice and never adds a price point twice; another purchase answers 409 "+
			"purchase_already_recorded; a purchase that finished another list answers 409 purchase_already_linked. 422 transaction_mismatch "+
			"(params.reason type or currency), transaction_voided, list_not_group_shared. prices adds a Price Book point (source shopping_list) "+
			"per item linked to your own product, at exactly the price entered (field code not_your_product otherwise; 422 fuel_fill_required and "+
			"product_archived come from the Price Book). Without a purchase the list is simply marked done."+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ShoppingFinishInput
		}) (*httpx.Response[ShoppingListDetail], error) {
			return wrap(ctx)(s.Finish(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("shopping-items-create", http.MethodPost, "/shopping/lists/{id}/items",
		"Add an item (idempotent)", tag),
		"product_id links one of your own Price Book products. 422 record_limit_reached (200 items on a list)."+notOpen+notFound))),
		func(ctx context.Context, in *struct {
			IDPath
			httpx.IdemHeader
			Body ShoppingItemInput
		}) (*httpx.ReplayOutput[ShoppingListDetail], error) {
			return replay(ctx)(s.AddItem(ctx, in.Key, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("shopping-items-update", http.MethodPatch, "/shopping/lists/{id}/items/{itemId}",
		"Change an item (versioned)", tag),
		"The later editor of a changed item gets 409 VERSION_CONFLICT, reloads and re-applies. Ticks do not change an item's version."+
			notOpen+notFound)),
		func(ctx context.Context, in *struct {
			ItemPath
			Body ShoppingItemPatch
		}) (*httpx.Response[ShoppingListDetail], error) {
			return wrap(ctx)(s.UpdateItem(ctx, in.ID, in.ItemID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("shopping-items-delete", http.MethodDelete, "/shopping/lists/{id}/items/{itemId}",
		"Remove an item (versioned)", tag), versioned+notOpen+notFound)),
		func(ctx context.Context, in *struct {
			ItemPath
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[ShoppingListDetail], error) {
			return wrap(ctx)(s.DeleteItem(ctx, in.ID, in.ItemID, in.Version))
		})
	httpx.Protected(api, write(describe(httpx.Op("shopping-items-tick", http.MethodPost, "/shopping/lists/{id}/items/{itemId}/tick",
		"Tick or untick an item (idempotent)", tag),
		"A small update of one item with the ticker's ID and the time: two people ticking different items lose nothing, two people ticking the "+
			"same item converge (the first tick keeps its name). No version is needed. The first tick moves an open list to shopping."+
			notOpen+notFound)),
		func(ctx context.Context, in *struct {
			ItemPath
			Body ShoppingTickInput
		}) (*httpx.Response[ShoppingTickResult], error) {
			x, err := s.Tick(ctx, in.ID, in.ItemID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("shopping-members-add", http.MethodPut, "/shopping/lists/{id}/members/{userId}",
		"Share the list with a friend (the owner)", tag),
		"They are told \"A shopping list was shared with you.\" and can add, change and tick items. 422 member_must_be_friend; "+
			"record_limit_reached (50 friends)."+ownerOnly+notFound)),
		func(ctx context.Context, in *MemberPath) (*httpx.Response[ShoppingListDetail], error) {
			return wrap(ctx)(s.AddMember(ctx, in.ID, in.UserID))
		})
	httpx.Protected(api, write(describe(httpx.Op("shopping-members-remove", http.MethodDelete, "/shopping/lists/{id}/members/{userId}",
		"Remove a friend from the list (the owner) or leave it (yourself)", tag),
		"Access ends in this request; their past ticks keep the name label. 422 owner_cannot_leave."+ownerOnly+notFound)),
		func(ctx context.Context, in *MemberPath) (*httpx.Response[httpx.Empty], error) {
			if err := s.RemoveMember(ctx, in.ID, in.UserID); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("shopping-group-share", http.MethodPut, "/shopping/lists/{id}/group",
		"Share the list with a group you are in (the owner)", tag),
		"The group's current members can open it for as long as they are members (and you are)."+ownerOnly+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body ShoppingGroupInput
		}) (*httpx.Response[ShoppingListDetail], error) {
			return wrap(ctx)(s.ShareWithGroup(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("shopping-group-unshare", http.MethodDelete, "/shopping/lists/{id}/group",
		"Stop sharing the list with its group (the owner)", tag), ownerOnly+notFound)),
		func(ctx context.Context, in *IDPath) (*httpx.Response[ShoppingListDetail], error) {
			return wrap(ctx)(s.UnshareGroup(ctx, in.ID))
		})
}
