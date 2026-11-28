package giftregister

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/giftcalc"
	"montra/backend/internal/platform/apperr"
)

// FeatureGift is a gift another feature records on a person's register:
// Lend & Borrow's forgiven amounts (a gift given) and Things I Own's "given
// away" items. The app wires those features to RecordFromFeature; neither
// depends on this package.
type FeatureGift struct {
	// ID is optional: a caller that must point at the gift before it exists
	// (a deferred foreign key) chooses it.
	ID          uuid.UUID
	Direction   string // given | received
	Kind        string // cash | item
	FamilyID    *uuid.UUID
	FamilyName  string // used when FamilyID is nil: the one active card with this name, or a new one
	AmountMinor int64  // cash, or an item's estimated value
	Currency    string
	Date        time.Time
	ItemName    string // required for items
	Note        string
	Source      string // SourceLendBorr or SourceOwned
	// Link points back to the other feature's record.
	IOUForgivenessID *uuid.UUID
	OwnedItemID      *uuid.UUID
	// Field prefixes field errors (default "gift."), so the calling
	// feature's request names the field.
	Field string
}

// RecordFromFeature records a gift on uid's own register (created on first
// use) inside the caller's transaction, which must run as uid (RLS). The
// fair-use caps apply. It returns the gift's ID.
func (s *Service) RecordFromFeature(ctx context.Context, tx pgx.Tx, uid uuid.UUID, g FeatureGift) (uuid.UUID, error) {
	if g.Source != SourceLendBorr && g.Source != SourceOwned {
		return uuid.Nil, apperr.Internal(errors.New("gift register: unknown feature source " + g.Source))
	}
	field := g.Field
	if field == "" {
		field = "gift."
	}
	if g.AmountMinor <= 0 || !currency.Valid(g.Currency) {
		return uuid.Nil, apperr.FieldError(field+"amount", "The gift needs a positive amount in a supported currency.")
	}
	if g.Kind == "" {
		g.Kind = giftcalc.Cash
	}
	r, err := ensureOwn(ctx, tx, uid)
	if err != nil {
		return uuid.Nil, err
	}
	fid, _, err := findOrCreateFamily(ctx, tx, uid, r, g.FamilyID, g.FamilyName, field)
	if err != nil {
		return uuid.Nil, err
	}
	date := g.Date
	if date.IsZero() {
		if date, _, err = today(ctx, tx, uid, s.now()); err != nil {
			return uuid.Nil, err
		}
	}
	return s.createGift(ctx, tx, uid, r, giftSpec{ID: g.ID, FamilyID: fid, Direction: g.Direction, Kind: g.Kind, Amount: g.AmountMinor,
		Currency: g.Currency, ItemName: cleanText(g.ItemName, 120), Note: cleanText(g.Note, 500), Date: date, Source: g.Source,
		Forgiveness: g.IOUForgivenessID, OwnedItem: g.OwnedItemID, field: field})
}
