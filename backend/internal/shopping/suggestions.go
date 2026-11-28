package shopping

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ShoppingSuggestionsInput asks for items to offer while typing a name.
type ShoppingSuggestionsInput struct {
	Q string `query:"q" maxLength:"100" doc:"What was typed so far; empty lists the most recent"`
}

// ShoppingProductSuggestion is one of your Price Book products.
type ShoppingProductSuggestion struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Group *string   `json:"group,omitempty"`
	Unit  string    `json:"unit" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month"`
}

// ShoppingItemSuggestion is an item from an earlier list you can open.
type ShoppingItemSuggestion struct {
	Name      string     `json:"name"`
	Quantity  string     `json:"quantity"`
	Unit      *string    `json:"unit,omitempty" enum:"kg,g,L,ml,piece,pack,km,hour,visit,month"`
	ProductID *uuid.UUID `json:"product_id,omitempty" doc:"Its Price Book product, when that product is yours"`
}

// ShoppingSuggestions are what typing a name offers.
type ShoppingSuggestions struct {
	Products []ShoppingProductSuggestion `json:"products" doc:"Your active Price Book products matching the name"`
	Items    []ShoppingItemSuggestion    `json:"items" doc:"Items from your earlier lists (and lists shared with you), most recent first, one per name"`
}

// likePattern escapes LIKE wildcards so input matches literally.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// Suggestions offers matching Price Book products and items from earlier
// lists while a name is typed.
func (s *Service) Suggestions(ctx context.Context, in ShoppingSuggestionsInput) (*ShoppingSuggestions, error) {
	out := &ShoppingSuggestions{Products: []ShoppingProductSuggestion{}, Items: []ShoppingItemSuggestion{}}
	q := strings.TrimSpace(in.Q)
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		if s.Prices != nil {
			ps, err := s.Prices.SearchProducts(ctx, tx, me, q, 10)
			if err != nil {
				return err
			}
			for _, p := range ps {
				out.Products = append(out.Products, ShoppingProductSuggestion{ID: p.ID, Name: p.Name, Group: p.Group, Unit: p.Unit})
			}
		}
		rows, err := tx.Query(ctx, `select name, quantity, unit, product_id from (
			  select distinct on (lower(i.name)) i.name, trim(trailing '.' from trim(trailing '0' from i.quantity::text)) as quantity, i.unit,
			    case when i.product_owner_user_id = $1 then i.product_id end as product_id, i.created_at
			  from shopping_list_items i join shopping_lists l on l.id = i.list_id
			  where (l.owner_user_id = $1 or l.id in (select montra.shopping_lists_shared_with($1)))
			    and ($2 = '' or i.name ilike $3 escape '\')
			  order by lower(i.name), i.created_at desc) x
			order by created_at desc limit 10`, me, q, likePattern(q))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it ShoppingItemSuggestion
			if err := rows.Scan(&it.Name, &it.Quantity, &it.Unit, &it.ProductID); err != nil {
				return err
			}
			out.Items = append(out.Items, it)
		}
		return rows.Err()
	})
	return out, err
}
