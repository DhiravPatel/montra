package thinktwice

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/wishlist"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/ratelimit"
)

// EndWaitForTest is a development/test-only clock override for one item:
// the caller's waiting item reaches the end of its wait now (a minute ago),
// so an end-to-end test can decide it without waiting at least an hour or
// writing to the database. Your own items only (404 otherwise); an item
// that is not waiting answers 422 invalid_status_transition. Mounted only
// by TestHookRoutes.
func (s *Service) EndWaitForTest(ctx context.Context, id uuid.UUID) (*WishlistItemDetail, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *WishlistItemDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := s.load(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if x.Status != wishlist.StatusWaiting {
			return apperr.Rule("invalid_status_transition", "Only a waiting item has a wait to end.", map[string]string{"from": x.Status, "action": "end_wait"})
		}
		if _, err := tx.Exec(ctx, `update wishlist_items set wait_ends_at = $2 where id = $1`, id, s.now().Add(-time.Minute)); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// TestHookRoutes mounts the Think Twice test hooks. The app calls it only
// when TEST_HOOKS_ENABLED=true, which configuration refuses outside
// development and test; the route is hidden from the API contract.
func (s *Service) TestHookRoutes(api huma.API) {
	op := httpx.Rate(httpx.Op("test-hooks-think-twice-end-wait", http.MethodPost, "/test-hooks/think-twice/items/{id}/end-wait",
		"End a waiting item's wait now (development and test only)", "Test hooks"), ratelimit.Write.Name)
	op.Hidden = true
	httpx.Protected(api, op, func(ctx context.Context, in *struct{ IDPath }) (*httpx.Response[WishlistItemDetail], error) {
		d, err := s.EndWaitForTest(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *d), nil
	})
}
