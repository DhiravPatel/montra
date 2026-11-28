package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/giftregister"
	"montra/backend/internal/ownership"
	"montra/backend/internal/recurring"
	"montra/backend/internal/thinktwice"
)

// wireOwnership connects Things I Own to the features around it without
// them depending on each other: the planning calendar (return-window
// ends, warranty ends and service due dates), Lend & Borrow (lending an
// owned item puts it in lent; the loan closing moves it on) and Think
// Twice ("Track this item" and the regret check shown on both). Search
// reads the owned_items table directly. An item given away can be recorded
// as a gift given in the Gift Register, linked both ways
// (owned_item_disposals.gift_id and gifts.owned_item_id).
func wireOwnership(s *Services) {
	own := s.Ownership
	s.Recurring.CalendarSources = append(s.Recurring.CalendarSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]recurring.CalendarItem, error) {
		es, err := own.CalendarInTx(ctx, tx, uid, from, to)
		if err != nil {
			return nil, err
		}
		out := make([]recurring.CalendarItem, 0, len(es))
		for _, e := range es {
			out = append(out, recurring.CalendarItem{Date: finance.LocalDateString(e.Date), Kind: e.Kind, Title: e.Title, Status: e.Status,
				EntityType: e.EntityType, EntityID: e.EntityID})
		}
		return out, nil
	})
	s.LendBorrow.OwnedItems.Lend = func(ctx context.Context, tx pgx.Tx, me, ownedItemID, loanID uuid.UUID) error {
		_, err := own.LendInTx(ctx, tx, me, ownedItemID, loanID)
		return err
	}
	s.LendBorrow.OwnedItems.Ended = func(ctx context.Context, tx pgx.Tx, me, ownedItemID, loanID uuid.UUID, outcome, note string) error {
		return own.LoanEndedInTx(ctx, tx, me, ownedItemID, loanID, outcome, note)
	}
	own.Wishlist = wishlistLink{tt: s.ThinkTwice}
	if gr := s.GiftRegister; gr != nil {
		own.Gifts = func(ctx context.Context, tx pgx.Tx, me uuid.UUID, g ownership.GivenAwayGift) (uuid.UUID, error) {
			item := g.OwnedItemID
			return gr.RecordFromFeature(ctx, tx, me, giftregister.FeatureGift{Direction: "given", Kind: "item", FamilyID: g.FamilyID,
				FamilyName: g.FamilyName, AmountMinor: g.ValueMinor, Currency: g.Currency, Date: g.On, ItemName: g.ItemName, Note: g.Note,
				Source: giftregister.SourceOwned, OwnedItemID: &item, Field: g.Field})
		}
	}
}

// wishlistLink adapts Think Twice to ownership.WishlistLink.
type wishlistLink struct{ tt *thinktwice.Service }

func (w wishlistLink) Purchase(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*ownership.WishlistPurchase, error) {
	p, err := w.tt.TrackablePurchaseInTx(ctx, tx, uid, id)
	if err != nil {
		return nil, err
	}
	return &ownership.WishlistPurchase{Name: p.Name, PriceMinor: p.PriceMinor, Currency: p.Currency, MerchantName: p.MerchantName,
		CategoryID: p.CategoryID, BoughtOn: p.BoughtOn, TransactionID: p.TransactionID}, nil
}

func (w wishlistLink) Attach(ctx context.Context, tx pgx.Tx, uid, id, ownedItemID uuid.UUID) error {
	return w.tt.AttachOwnedItemInTx(ctx, tx, uid, id, ownedItemID)
}

func (w wishlistLink) ForOwnedItem(ctx context.Context, tx pgx.Tx, uid, ownedItemID uuid.UUID) (*ownership.OwnedWishlistLink, error) {
	r, err := w.tt.RegretForOwnedInTx(ctx, tx, uid, ownedItemID)
	if err != nil || r == nil {
		return nil, err
	}
	out := &ownership.OwnedWishlistLink{WishlistItemID: r.WishlistItemID, Status: r.Status, RegretAnswer: r.Answer, ReviewedAt: r.ReviewedAt,
		WishlistVer: r.Version}
	if r.RegretDueOn != nil {
		d := finance.LocalDateString(*r.RegretDueOn)
		out.RegretDueOn = &d
	}
	return out, nil
}
