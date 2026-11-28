package ownership

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// WishlistPurchase is what a bought Think Twice item fills in.
type WishlistPurchase struct {
	Name          string
	PriceMinor    int64 // the decision price
	Currency      string
	MerchantName  *string
	CategoryID    *uuid.UUID
	BoughtOn      *time.Time
	TransactionID *uuid.UUID // the linked purchase, if any
}

// WishlistLink connects Think Twice without this package depending on it
// (wired in internal/app). Every call runs inside the caller's
// transaction as the caller.
type WishlistLink interface {
	// Purchase returns a bought (or reviewed) wishlist item of the caller
	// that is not tracked yet (422 field error otherwise).
	Purchase(ctx context.Context, tx pgx.Tx, uid, wishlistItemID uuid.UUID) (*WishlistPurchase, error)
	// Attach records the owned item tracking the wishlist item.
	Attach(ctx context.Context, tx pgx.Tx, uid, wishlistItemID, ownedItemID uuid.UUID) error
	// ForOwnedItem returns the wishlist purchase an owned item tracks, with
	// its regret check (nil when none).
	ForOwnedItem(ctx context.Context, tx pgx.Tx, uid, ownedItemID uuid.UUID) (*OwnedWishlistLink, error)
}

// GivenAwayGift is a given-away item recorded as a gift given in the Gift
// Register.
type GivenAwayGift struct {
	OwnedItemID uuid.UUID
	FamilyID    *uuid.UUID // a family card of the person's own register
	FamilyName  string     // used when FamilyID is nil: the one active card with this name, or a new one
	ValueMinor  int64      // the item's estimated value
	Currency    string
	On          time.Time
	ItemName    string
	Note        string
	Field       string // prefix for field errors (body.record_gift.)
}

// GiftRecorder records a given-away item in the Gift Register without this
// package depending on it (wired in internal/app). It runs inside the
// caller's transaction as the caller and returns the gift's ID.
type GiftRecorder func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, g GivenAwayGift) (uuid.UUID, error)
