package shopping

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// ShoppingItemInput adds an item.
type ShoppingItemInput struct {
	Name      string     `json:"name" minLength:"1" maxLength:"120"`
	Quantity  string     `json:"quantity,omitempty" pattern:"^[0-9]{1,10}(\\.[0-9]{1,3})?$" doc:"Default 1"`
	Unit      string     `json:"unit,omitempty" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month," doc:"For a linked item: the product's unit (default), another unit of the same kind (g for kg), or pack (packs of the size last bought)"`
	Note      string     `json:"note,omitempty" maxLength:"300"`
	ProductID *uuid.UUID `json:"product_id,omitempty" doc:"One of your own Price Book products: the estimate is its last price paid, per unit × quantity"`
	Estimate  string     `json:"estimate,omitempty" doc:"Your own estimate for the line in the list's currency; it overrides the last price"`
}

// ShoppingItemPatch changes an item (versioned). Fields left out keep their
// value.
type ShoppingItemPatch struct {
	Version   int32      `json:"version" minimum:"1"`
	Name      *string    `json:"name,omitempty" maxLength:"120"`
	Quantity  *string    `json:"quantity,omitempty" pattern:"^[0-9]{1,10}(\\.[0-9]{1,3})?$"`
	Unit      *string    `json:"unit,omitempty" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month," doc:"Empty clears the unit"`
	Note      *string    `json:"note,omitempty" maxLength:"300" doc:"Empty clears the note"`
	ProductID *uuid.UUID `json:"product_id,omitempty" doc:"One of your own Price Book products"`
	Estimate  *string    `json:"estimate,omitempty"`
	Clear     []string   `json:"clear,omitempty" enum:"product_id,estimate" doc:"Unlink the product, or go back to the last-price estimate"`
}

// ShoppingTickInput ticks or unticks an item.
type ShoppingTickInput struct {
	Ticked bool `json:"ticked"`
}

// ShoppingTickResult is the item after a tick with the list's totals: a
// small answer, so several people ticking at once each merge their own
// item without overwriting anyone else's.
type ShoppingTickResult struct {
	Item        ShoppingItem   `json:"item"`
	Totals      ShoppingTotals `json:"totals"`
	ListStatus  string         `json:"list_status" enum:"open,shopping,done,archived" doc:"The first tick moves an open list to shopping"`
	ListVersion int32          `json:"list_version"`
}

// estimateField parses a typed estimate in the list's currency.
func estimateField(field, s, cur string) (int64, error) {
	v, err := finance.ParseAmount(field, s, cur)
	if err != nil {
		return 0, err
	}
	if v > maxAmountMinor {
		return 0, apperr.FieldError(field, "This amount is too large.")
	}
	return v, nil
}

// linkProduct checks that the product is the caller's own and still
// tracked, and returns its last-price estimate for the item.
func (s *Service) linkProduct(ctx context.Context, tx pgx.Tx, me uuid.UUID, cur string, x *item) (snapshot, error) {
	if s.Prices == nil {
		return snapshot{}, apperr.Rule("price_book_unavailable", "The Price Book is not available right now.", nil)
	}
	prices, err := s.lastPrices(ctx, tx, me, cur, []*item{x})
	if err != nil {
		return snapshot{}, err
	}
	p := prices[*x.ProductID]
	if !p.Found || p.Archived {
		return snapshot{}, apperr.FieldError("body.product_id", "Choose one of your tracked products.")
	}
	return snapshotOf(x, p, cur), nil
}

// AddItem adds an item to an active list (idempotent per key).
func (s *Service) AddItem(ctx context.Context, key string, listID uuid.UUID, in ShoppingItemInput) (*ShoppingListDetail, bool, error) {
	var out ShoppingListDetail
	var replayed bool
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		// Access first: a replay never answers someone who lost access.
		l, err := loadList(ctx, tx, listID, true)
		if err != nil {
			return err
		}
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "shopping.items.create", struct {
			ID uuid.UUID
			In ShoppingItemInput
		}{listID, in}, func() (ShoppingListDetail, error) {
			d, err := s.addItem(ctx, tx, me, l, in)
			if err != nil {
				return ShoppingListDetail{}, err
			}
			return *d, nil
		})
		out.budgetID = l.BudgetID
		return err
	})
	if err != nil {
		return nil, false, err
	}
	s.attachBudget(ctx, &out)
	return &out, replayed, nil
}

func (s *Service) addItem(ctx context.Context, tx pgx.Tx, me uuid.UUID, l *list, in ShoppingItemInput) (*ShoppingListDetail, error) {
	if !l.active() {
		return nil, errNotActive(l)
	}
	x := item{ID: uuid.New(), ListID: l.ID}
	var err error
	if x.Name, err = requiredText("body.name", in.Name, 120, "Name the item."); err != nil {
		return nil, err
	}
	if x.Quantity, err = quantity("body.quantity", in.Quantity); err != nil {
		return nil, err
	}
	if x.Unit, err = unitField("body.unit", in.Unit); err != nil {
		return nil, err
	}
	if x.Note, err = cleanText("body.note", in.Note, 300); err != nil {
		return nil, err
	}
	if in.Estimate != "" {
		v, err := estimateField("body.estimate", in.Estimate, l.Currency)
		if err != nil {
			return nil, err
		}
		x.Estimate = &v
	}
	var snap snapshot
	if in.ProductID != nil {
		x.ProductID, x.ProductOwner = in.ProductID, &me
		if snap, err = s.linkProduct(ctx, tx, me, l.Currency, &x); err != nil {
			return nil, err
		}
	}
	if err := checkItemCap(ctx, tx, l.ID, 1); err != nil {
		return nil, err
	}
	name, err := myName(ctx, tx, me)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into shopping_list_items (id, list_id, name, quantity, unit, note, product_id, product_owner_user_id,
		estimate_minor, added_by, added_by_name) values ($1,$2,$3,$4::numeric,$5,$6,$7,$8,$9,$10,$11)`,
		x.ID, l.ID, x.Name, x.Quantity.FloatString(3), x.Unit, x.Note, x.ProductID, x.ProductOwner, x.Estimate, me, name); err != nil {
		return nil, err
	}
	if x.ProductID != nil {
		if err := storeSnapshot(ctx, tx, x.ID, snap); err != nil {
			return nil, err
		}
	}
	if err := s.changed(ctx, tx, me, l.ID); err != nil {
		return nil, err
	}
	return s.detail(ctx, tx, me, l.ID)
}

// UpdateItem changes an item (versioned): a stale version answers 409
// VERSION_CONFLICT, and the editor reloads and re-applies.
func (s *Service) UpdateItem(ctx context.Context, listID, itemID uuid.UUID, p ShoppingItemPatch) (*ShoppingListDetail, error) {
	var out *ShoppingListDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := loadList(ctx, tx, listID, false)
		if err != nil {
			return err
		}
		if !l.active() {
			return errNotActive(l)
		}
		x, err := loadItem(ctx, tx, l.ID, itemID, true)
		if err != nil {
			return err
		}
		if x.Version != p.Version {
			return apperr.VersionConflict()
		}
		clear := map[string]bool{}
		for _, c := range p.Clear {
			clear[c] = true
		}
		if (clear["product_id"] && p.ProductID != nil) || (clear["estimate"] && p.Estimate != nil) {
			return apperr.FieldError("body.clear", "Send a value or clear the field, not both.")
		}
		if p.Name != nil {
			if x.Name, err = requiredText("body.name", *p.Name, 120, "Name the item."); err != nil {
				return err
			}
		}
		if p.Quantity != nil {
			if x.Quantity, err = quantity("body.quantity", *p.Quantity); err != nil {
				return err
			}
		}
		if p.Unit != nil {
			if x.Unit, err = unitField("body.unit", *p.Unit); err != nil {
				return err
			}
		}
		if p.Note != nil {
			if x.Note, err = cleanText("body.note", *p.Note, 300); err != nil {
				return err
			}
		}
		if p.Estimate != nil {
			v, err := estimateField("body.estimate", *p.Estimate, l.Currency)
			if err != nil {
				return err
			}
			x.Estimate = &v
		}
		if clear["estimate"] {
			x.Estimate = nil
		}
		snap := x.stored()
		switch {
		case clear["product_id"]:
			x.ProductID, x.ProductOwner, snap = nil, nil, snapshot{}
		case p.ProductID != nil:
			x.ProductID, x.ProductOwner = p.ProductID, &me
			if snap, err = s.linkProduct(ctx, tx, me, l.Currency, x); err != nil {
				return err
			}
		case x.ProductID != nil && x.AutoDetail != nil && (p.Quantity != nil || p.Unit != nil):
			// The estimate follows the new quantity or unit at once, from the
			// stored per-unit price (whoever's Price Book it came from).
			snap = compute(x, *x.AutoDetail, x.AutoOn, l.Currency)
		}
		if _, err := tx.Exec(ctx, `update shopping_list_items set name = $2, quantity = $3::numeric, unit = $4, note = $5, product_id = $6,
			product_owner_user_id = $7, estimate_minor = $8, version = version + 1 where id = $1`,
			x.ID, x.Name, x.Quantity.FloatString(3), x.Unit, x.Note, x.ProductID, x.ProductOwner, x.Estimate); err != nil {
			return err
		}
		if err := storeSnapshot(ctx, tx, x.ID, snap); err != nil {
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

// DeleteItem removes an item from an active list (versioned).
func (s *Service) DeleteItem(ctx context.Context, listID, itemID uuid.UUID, version int32) (*ShoppingListDetail, error) {
	var out *ShoppingListDetail
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := loadList(ctx, tx, listID, false)
		if err != nil {
			return err
		}
		if !l.active() {
			return errNotActive(l)
		}
		x, err := loadItem(ctx, tx, l.ID, itemID, true)
		if err != nil {
			return err
		}
		if x.Version != version {
			return apperr.VersionConflict()
		}
		if _, err := tx.Exec(ctx, `delete from shopping_list_items where id = $1`, x.ID); err != nil {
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

// Tick ticks or unticks one item. It is idempotent and touches only that
// item's row: ticking an item that is already ticked changes nothing (the
// first tick keeps its name and time), so two people ticking the same item
// converge, and two people ticking different items never overwrite each
// other. The first tick moves an open list to shopping.
func (s *Service) Tick(ctx context.Context, listID, itemID uuid.UUID, in ShoppingTickInput) (*ShoppingTickResult, error) {
	var out *ShoppingTickResult
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		l, err := loadList(ctx, tx, listID, false)
		if err != nil {
			return err
		}
		if !l.active() {
			return errNotActive(l)
		}
		if in.Ticked && l.Status == StatusOpen {
			// The list row before the item row, like every other write.
			if _, err := tx.Exec(ctx, `update shopping_lists set status = 'shopping', version = version + 1 where id = $1 and status = 'open'`,
				l.ID); err != nil {
				return err
			}
		}
		var tag interface{ RowsAffected() int64 }
		if in.Ticked {
			name, err := myName(ctx, tx, me)
			if err != nil {
				return err
			}
			tag, err = tx.Exec(ctx, `update shopping_list_items set ticked_at = $4, ticked_by = $3, ticked_by_name = $5
				where id = $1 and list_id = $2 and ticked_at is null`, itemID, l.ID, me, s.now().UTC(), name)
			if err != nil {
				return err
			}
		} else {
			tag, err = tx.Exec(ctx, `update shopping_list_items set ticked_at = null, ticked_by = null, ticked_by_name = null
				where id = $1 and list_id = $2 and ticked_at is not null`, itemID, l.ID)
			if err != nil {
				return err
			}
		}
		x, err := loadItem(ctx, tx, l.ID, itemID, false)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			if err := s.changed(ctx, tx, me, l.ID); err != nil {
				return err
			}
		}
		ps, err := people(ctx, tx, me, l.ID)
		if err != nil {
			return err
		}
		names, err := s.myProducts(ctx, tx, me, l.Currency, []*item{x})
		if err != nil {
			return err
		}
		totals, err := loadTotals(ctx, tx, l.ID, l.Currency)
		if err != nil {
			return err
		}
		res := ShoppingTickResult{Item: itemDTO(x, l.Currency, newLabeller(me, ps), names), Totals: totals}
		if err := tx.QueryRow(ctx, `select status, version from shopping_lists where id = $1`, l.ID).Scan(&res.ListStatus, &res.ListVersion); err != nil {
			if database.IsNoRows(err) {
				return apperr.NotFound("shopping list")
			}
			return err
		}
		out = &res
		return nil
	})
	return out, err
}
