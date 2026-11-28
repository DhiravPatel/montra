package budgets

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// CategoryBudget returns the caller's active personal budget that limits
// categoryID through an allocation on that category (or on its parent),
// computed exactly as GET /budgets/{id} computes it, together with that
// allocation. An allocation on the category itself wins over one on its
// parent; then the oldest budget. Both are nil when no budget limits the
// category. Other features (Think Twice's decision screen) use it so their
// figures always equal the Budgets screen.
func (s *Service) CategoryBudget(ctx context.Context, categoryID uuid.UUID) (*BudgetDTO, *AllocationDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, nil, err
	}
	var out *BudgetDTO
	var alloc *AllocationDTO
	// Progress refreshes the owner's aggregate cache, so this is a write
	// transaction exactly like Get.
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var budgetID, allocID uuid.UUID
		err := tx.QueryRow(ctx, `select b.id, a.id from budgets b join budget_allocations a on a.budget_id = b.id
			where b.owner_user_id = $1 and b.group_id is null and b.status = 'active'
			  and (a.category_id = $2 or a.category_id = (select parent_id from categories where id = $2 and user_id = $1))
			order by (a.category_id = $2) desc, b.created_at, b.id limit 1`, uid, categoryID).Scan(&budgetID, &allocID)
		if database.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		b, _, err := s.load(ctx, tx, budgetID, true)
		if err != nil {
			return err
		}
		out = b
		for i := range b.Allocations {
			if b.Allocations[i].ID == allocID {
				a := b.Allocations[i]
				alloc = &a
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, database.MapError(err)
	}
	return out, alloc, nil
}
