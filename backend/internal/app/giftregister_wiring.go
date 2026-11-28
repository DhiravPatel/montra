package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/giftregister"
	"montra/backend/internal/lendborrow"
	"montra/backend/internal/recurring"
)

// wireGiftRegister connects the Gift Register to the features that show or
// create its records without depending on it: the planning calendar (and
// so Upcoming on the dashboard) lists gift events, and Lend & Borrow's
// forgive flow records the forgiven amount as a gift given, linked both
// ways (iou_forgivenesses.gift_record_id and gifts.iou_forgiveness_id).
// Things I Own's "given away" is connected in wireOwnership (the item
// recorded as a gift given, linked both ways). Search reads the gift
// tables directly.
func wireGiftRegister(s *Services) {
	gr := s.GiftRegister
	s.Recurring.CalendarSources = append(s.Recurring.CalendarSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]recurring.CalendarItem, error) {
		es, err := gr.CalendarInTx(ctx, tx, uid, from, to)
		if err != nil {
			return nil, err
		}
		out := make([]recurring.CalendarItem, 0, len(es))
		for _, e := range es {
			status := "scheduled"
			if e.Finished {
				status = "paid"
			}
			out = append(out, recurring.CalendarItem{Date: finance.LocalDateString(e.Date), Kind: "gift_event", Title: e.Title, Amount: e.Planned,
				Status: status, EntityType: "gift_event", EntityID: e.EventID})
		}
		return out, nil
	})
	if s.LendBorrow != nil {
		s.LendBorrow.GiftRecorder = func(ctx context.Context, tx pgx.Tx, me uuid.UUID, g lendborrow.ForgivenGift) error {
			fid := g.ForgivenessID
			_, err := gr.RecordFromFeature(ctx, tx, me, giftregister.FeatureGift{ID: g.GiftID, Direction: "given", Kind: "cash",
				FamilyID: g.FamilyID, FamilyName: g.PersonName, AmountMinor: g.AmountMinor, Currency: g.Currency, Date: g.On,
				Note: "Forgiven loan (Lend & Borrow)", Source: giftregister.SourceLendBorr, IOUForgivenessID: &fid})
			return err
		}
	}
}
