package app

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/budgets"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/pricebook"
	"montra/backend/internal/privacy"
	"montra/backend/internal/shopping"
)

// wireShopping builds Shopping Lists (§3.52, ADR-072) and connects it to
// the features around it without them depending on each other:
//
//   - My Price Book gives a linked item's "estimate, last price" (the
//     product's latest bought price in the list's currency, per unit by the
//     Price Book's own rule), offers products while an item is typed, and
//     takes the prices paid at finish through its own create path (source
//     shopping_list). Every call runs as the caller, so a person only ever
//     reads and writes their own Price Book.
//   - Budgets gives "left in <budget> this period" beside the estimated
//     total, exactly as the Budgets screen computes it for a budget the
//     caller can see. Nothing is ever written to a budget.
//   - The data export gets the owner's lists, the lists shared with the
//     person ("shared with me") and their change notices; account deletion
//     removes the owner's lists for everyone and the person from other
//     people's lists.
//
// The purchase itself is recorded by the clients through the existing
// add-expense and group add-expense endpoints; Shopping Lists only links
// it. The hooks are nil-safe: without the Price Book or Budgets the lists
// still work, without estimates or the budget figure.
func wireShopping(s *Services, d Deps) {
	sh := &shopping.Service{DB: d.DB}
	if s.PriceBook != nil {
		sh.Prices = shoppingPrices{pb: s.PriceBook}
	}
	if s.Budgets != nil {
		bs := s.Budgets
		sh.Budget = func(ctx context.Context, budgetID uuid.UUID) (*shopping.BudgetLeft, error) {
			b, err := bs.Get(ctx, budgetID)
			if err != nil {
				if apperr.From(err).Status == 404 {
					return nil, nil // not a budget this person can see
				}
				return nil, err
			}
			return shoppingBudget(b), nil
		}
	}
	s.Shopping = sh
	s.Privacy.ExportExtra = append(s.Privacy.ExportExtra,
		privacy.ExportSection{Name: "shopping_lists", Rows: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]json.RawMessage, error) {
			return shopping.ExportOwnInTx(ctx, tx, uid)
		}},
		privacy.ExportSection{Name: "shopping_lists_shared_with_me", Rows: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]json.RawMessage, error) {
			return shopping.ExportSharedInTx(ctx, tx, uid)
		}},
		privacy.ExportSection{Name: "shopping_list_change_notices", Rows: func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]json.RawMessage, error) {
			return shopping.ExportNoticesInTx(ctx, tx, uid)
		}})
	s.Privacy.DeletionSteps = append(s.Privacy.DeletionSteps, privacy.DeletionStep{Name: "shopping_lists", Run: shopping.DeleteForAccountInTx})
}

func shoppingBudget(b *budgets.BudgetDTO) *shopping.BudgetLeft {
	out := &shopping.BudgetLeft{ID: b.ID, Name: b.Name, Currency: b.Currency, Status: b.Status}
	if p := b.Progress; p != nil {
		out.HasProgress, out.PeriodStart, out.PeriodEnd = true, p.PeriodStart, p.PeriodEnd
		out.Remaining, out.Overspent = p.Remaining.AmountMinor, p.Overspent.AmountMinor
	}
	return out
}

// shoppingPrices adapts My Price Book to shopping.PriceBook.
type shoppingPrices struct{ pb *pricebook.Service }

func (a shoppingPrices) LastPrices(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cur string, ids []uuid.UUID) (map[uuid.UUID]shopping.Price, error) {
	ps, err := a.pb.LastPricesInTx(ctx, tx, uid, cur, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]shopping.Price, len(ps))
	for id, p := range ps {
		out[id] = shopping.Price{Found: p.Found, Name: p.Name, Unit: p.Unit, Archived: p.Archived, Reason: p.Reason, PointID: p.PointID,
			Date: p.Date, PerUnit: p.PerUnit, Pack: p.Pack}
	}
	return out, nil
}

func (a shoppingPrices) SearchProducts(ctx context.Context, tx pgx.Tx, uid uuid.UUID, q string, limit int) ([]shopping.ProductRef, error) {
	ps, err := a.pb.SearchProductsInTx(ctx, tx, uid, q, limit)
	if err != nil {
		return nil, err
	}
	out := make([]shopping.ProductRef, 0, len(ps))
	for _, p := range ps {
		out = append(out, shopping.ProductRef{ID: p.ID, Name: p.Name, Group: p.Group, Unit: p.Unit})
	}
	return out, nil
}

func (a shoppingPrices) AddPoint(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p shopping.PricePaid) (uuid.UUID, error) {
	return a.pb.AddShoppingPointInTx(ctx, tx, uid, pricebook.ShoppingPurchase{ProductID: p.ProductID, PaidMinor: p.PaidMinor, Currency: p.Currency,
		On: p.On, Quantity: p.Quantity, Unit: p.Unit, Store: p.Store, Field: p.Field})
}
