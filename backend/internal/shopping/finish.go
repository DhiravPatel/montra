package shopping

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// ShoppingPricePaid is the price paid for one linked item.
type ShoppingPricePaid struct {
	ItemID uuid.UUID `json:"item_id"`
	Paid   string    `json:"paid" doc:"Total paid for the line, in the list's currency"`
}

// ShoppingFinishInput marks a list done.
type ShoppingFinishInput struct {
	TransactionID  *uuid.UUID          `json:"transaction_id,omitempty" doc:"The expense you just recorded with the add-expense flow"`
	GroupExpenseID *uuid.UUID          `json:"group_expense_id,omitempty" doc:"Or the group expense, for a list shared with a group"`
	Prices         []ShoppingPricePaid `json:"prices,omitempty" maxItems:"200" doc:"Prices paid for items linked to your own Price Book products: each adds a price point (source shopping_list). Needs a recorded purchase"`
}

// purchase is a checked purchase link.
type purchase struct {
	on time.Time
}

func currencyMatches(listCur, cur string, original *string) bool {
	return cur == listCur || (original != nil && *original == listCur)
}

// checkTransaction makes sure the transaction is one of the caller's own
// posted expenses in the list's currency.
func checkTransaction(ctx context.Context, tx pgx.Tx, me uuid.UUID, l *list, id uuid.UUID) (*purchase, error) {
	var typ, status, cur string
	var original *string
	var on time.Time
	err := tx.QueryRow(ctx, `select type, status, currency, original_currency, local_date from transactions
		where id = $1 and user_id = $2 and deleted_at is null`, id, me).Scan(&typ, &status, &cur, &original, &on)
	if database.IsNoRows(err) {
		return nil, apperr.FieldError("body.transaction_id", "Choose one of your expenses.")
	}
	if err != nil {
		return nil, err
	}
	switch {
	case status == "voided":
		return nil, apperr.Rule("transaction_voided", "This transaction was voided.", nil)
	case typ != "expense" && typ != "group_expense":
		return nil, apperr.Rule("transaction_mismatch", "A shopping list is finished with an expense.", map[string]string{"reason": "type"})
	case !currencyMatches(l.Currency, cur, original):
		return nil, apperr.Rule("transaction_mismatch", "This expense is in another currency than the list ("+l.Currency+").",
			map[string]string{"reason": "currency", "currency": l.Currency})
	}
	return &purchase{on: on}, nil
}

// checkGroupExpense makes sure the expense belongs to the group the list
// is shared with (RLS: the caller is in that group).
func checkGroupExpense(ctx context.Context, tx pgx.Tx, l *list, id uuid.UUID) (*purchase, error) {
	if l.GroupID == nil {
		return nil, apperr.Rule("list_not_group_shared", "Only a list shared with a group is finished with a group expense.", nil)
	}
	var group uuid.UUID
	var status, cur string
	var original *string
	var on time.Time
	var deleted *time.Time
	err := tx.QueryRow(ctx, `select group_id, status, currency, original_currency, expense_date, deleted_at from group_expenses where id = $1`, id).
		Scan(&group, &status, &cur, &original, &on, &deleted)
	if database.IsNoRows(err) || (err == nil && (group != *l.GroupID || deleted != nil)) {
		return nil, apperr.FieldError("body.group_expense_id", "Choose an expense of the group this list is shared with.")
	}
	if err != nil {
		return nil, err
	}
	if status != "active" {
		return nil, apperr.Rule("transaction_voided", "This group expense is no longer active.", nil)
	}
	if !currencyMatches(l.Currency, cur, original) {
		return nil, apperr.Rule("transaction_mismatch", "This expense is in another currency than the list ("+l.Currency+").",
			map[string]string{"reason": "currency", "currency": l.Currency})
	}
	return &purchase{on: on}, nil
}

// Finish marks a list done and links the purchase the person recorded with
// the usual add-expense (or group add-expense) flow. It is idempotent by
// state: finishing a list that is already done with the same purchase
// answers the list as it is and adds nothing, so a retry never links twice
// and never adds a second price point; a different purchase answers 409
// purchase_already_recorded. One purchase belongs to at most one list.
// Without a purchase the list is simply marked done.
func (s *Service) Finish(ctx context.Context, listID uuid.UUID, in ShoppingFinishInput) (*ShoppingListDetail, error) {
	var out *ShoppingListDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := loadList(ctx, tx, listID, true)
		if err != nil {
			return err
		}
		if in.TransactionID != nil && in.GroupExpenseID != nil {
			return apperr.FieldError("body.group_expense_id", "Send the expense or the group expense, not both.")
		}
		same := func(a, b *uuid.UUID) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
		if l.Status == StatusDone {
			if same(l.GroupExpense, in.GroupExpenseID) && (same(l.TransactionID, in.TransactionID) && (in.TransactionID == nil || (l.DoneBy != nil && *l.DoneBy == me))) {
				out, err = s.detail(ctx, tx, me, l.ID)
				return err
			}
			return apperr.ConflictCode("purchase_already_recorded", "This list is already done.", nil)
		}
		if !l.active() {
			return errNotActive(l)
		}
		var p *purchase
		switch {
		case in.TransactionID != nil:
			p, err = checkTransaction(ctx, tx, me, l, *in.TransactionID)
		case in.GroupExpenseID != nil:
			p, err = checkGroupExpense(ctx, tx, l, *in.GroupExpenseID)
		case len(in.Prices) > 0:
			err = apperr.FieldError("body.prices", "Record the purchase to add the prices paid to your Price Book.")
		}
		if err != nil {
			return err
		}
		// Every item row in one order, so readers refreshing estimates and
		// this request never wait on each other in a circle.
		items, err := loadItemsLocked(ctx, tx, l.ID)
		if err != nil {
			return err
		}
		added := 0
		if len(in.Prices) > 0 {
			if added, err = s.addPrices(ctx, tx, me, l, p, items, in.Prices); err != nil {
				return err
			}
		}
		name, err := myName(ctx, tx, me)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update shopping_lists set status = 'done', done_at = $2, done_by = $3, done_by_name = $4,
			transaction_id = $5, group_expense_id = $6, version = version + 1 where id = $1`,
			l.ID, s.now().UTC(), me, name, in.TransactionID, in.GroupExpenseID); err != nil {
			if database.IsUniqueViolation(err, "shopping_lists_transaction_key") || database.IsUniqueViolation(err, "shopping_lists_group_expense_key") {
				return apperr.ConflictCode("purchase_already_linked", "This expense already finished another shopping list.", nil)
			}
			return err
		}
		if err := record(ctx, tx, l.Owner, me, l.ID, "finished", map[string]any{"purchase_recorded": p != nil,
			"group_expense": in.GroupExpenseID != nil, "price_points": added}); err != nil {
			return err
		}
		if err := s.changed(ctx, tx, me, l.ID); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, me, l.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.attachBudget(ctx, out)
	return out, nil
}

func loadItemsLocked(ctx context.Context, tx pgx.Tx, listID uuid.UUID) (map[uuid.UUID]*item, error) {
	rows, err := tx.Query(ctx, `select `+itemCols+` from shopping_list_items i where i.list_id = $1 order by i.created_at, i.id for update of i`, listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]*item{}
	for rows.Next() {
		x, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out[x.ID] = x
	}
	return out, rows.Err()
}

// addPrices adds a Price Book point for each price paid, through the Price
// Book's own create path, and keeps the price and the point on the item.
// The paid amount is stored exactly as entered.
func (s *Service) addPrices(ctx context.Context, tx pgx.Tx, me uuid.UUID, l *list, p *purchase, items map[uuid.UUID]*item,
	prices []ShoppingPricePaid) (int, error) {
	if s.Prices == nil {
		return 0, apperr.Rule("price_book_unavailable", "The Price Book is not available right now.", nil)
	}
	store := ""
	if l.Store != nil {
		store = *l.Store
	}
	seen := map[uuid.UUID]bool{}
	for i, in := range prices {
		field := "body.prices[" + strconv.Itoa(i) + "]."
		x := items[in.ItemID]
		switch {
		case x == nil || seen[in.ItemID]:
			return 0, apperr.FieldError(field+"item_id", "Choose an item of this list, once.")
		case x.ProductID == nil || x.ProductOwner == nil || *x.ProductOwner != me:
			return 0, apperr.FieldCode(field+"item_id", "not_your_product",
				"A price is added only for an item linked to a product in your own Price Book.", nil)
		case x.PricePointID != nil:
			return 0, apperr.FieldCode(field+"item_id", "price_already_added", "This item's price is already in your Price Book.", nil)
		}
		seen[in.ItemID] = true
		paid, err := finance.ParseAmount(field+"paid", in.Paid, l.Currency)
		if err != nil {
			return 0, err
		}
		if paid > maxAmountMinor {
			return 0, apperr.FieldError(field+"paid", "This amount is too large.")
		}
		unit := ""
		if x.Unit != nil {
			unit = *x.Unit
		}
		point, err := s.Prices.AddPoint(ctx, tx, me, PricePaid{ProductID: *x.ProductID, PaidMinor: paid, Currency: l.Currency, On: p.on,
			Quantity: x.Quantity, Unit: unit, Store: store, Field: field})
		if err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `update shopping_list_items set paid_minor = $2, price_point_id = $3 where id = $1`, x.ID, paid, point); err != nil {
			return 0, err
		}
	}
	return len(prices), nil
}
