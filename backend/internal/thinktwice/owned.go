package thinktwice

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/wishlist"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// Things I Own (feature 5) link: a bought item can become a tracked item
// ("Track this item"), and the regret check is the same review on both.
// These run inside the caller's transaction (wired by the app).

// TrackedPurchase is what "Track this item" carries to Things I Own.
type TrackedPurchase struct {
	Name          string
	PriceMinor    int64 // the decision price (else the current price)
	Currency      string
	MerchantName  *string
	CategoryID    *uuid.UUID
	BoughtOn      *time.Time // local date of the purchase
	TransactionID *uuid.UUID
}

// TrackablePurchaseInTx returns one of the caller's bought (or reviewed)
// items that no owned item tracks yet.
func (s *Service) TrackablePurchaseInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*TrackedPurchase, error) {
	x, err := s.load(ctx, tx, uid, id, true)
	if err != nil {
		if ae := apperr.From(err); ae.Status == 404 {
			return nil, apperr.FieldError("body.wishlist_item_id", "Choose one of your bought wishlist items.")
		}
		return nil, err
	}
	if wishlist.Check(x.Status, wishlist.ActionTrack) != nil {
		return nil, apperr.FieldError("body.wishlist_item_id", "Only bought wishlist items can be tracked.")
	}
	if x.OwnedItemID != nil {
		return nil, apperr.ConflictCode("already_tracked", "This purchase is already tracked in Things I Own.",
			map[string]string{"owned_item_id": x.OwnedItemID.String()})
	}
	price := x.price
	if x.decision != nil {
		price = *x.decision
	}
	out := &TrackedPurchase{Name: x.Name, PriceMinor: price, Currency: x.cur, MerchantName: x.MerchantName, CategoryID: x.CategoryID,
		TransactionID: x.LinkedTransactionID}
	if x.BoughtAt != nil {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		d := localDate(*x.BoughtAt, u.Loc)
		out.BoughtOn = &d
	}
	return out, nil
}

// AttachOwnedItemInTx records the owned item tracking a bought item.
func (s *Service) AttachOwnedItemInTx(ctx context.Context, tx pgx.Tx, uid, id, ownedItemID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `update wishlist_items set owned_item_id = $3, version = version + 1
		where id = $1 and user_id = $2 and owned_item_id is null and status in ('bought','reviewed')`, id, uid, ownedItemID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ConflictCode("already_tracked", "This purchase is already tracked in Things I Own.", nil)
	}
	return nil
}

// OwnedRegret is the regret check of the bought item an owned item tracks.
type OwnedRegret struct {
	WishlistItemID uuid.UUID
	Status         string // bought or reviewed
	RegretDueOn    *time.Time
	Answer         *string
	ReviewedAt     *time.Time
	Version        int32
}

// RegretForOwnedInTx returns the wishlist purchase an owned item tracks
// (nil when none).
func (s *Service) RegretForOwnedInTx(ctx context.Context, tx pgx.Tx, uid, ownedItemID uuid.UUID) (*OwnedRegret, error) {
	var r OwnedRegret
	err := tx.QueryRow(ctx, `select id, status, regret_due_on, review_answer, reviewed_at, version from wishlist_items
		where owned_item_id = $1 and user_id = $2`, ownedItemID, uid).Scan(&r.WishlistItemID, &r.Status, &r.RegretDueOn, &r.Answer, &r.ReviewedAt, &r.Version)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}
