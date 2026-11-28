package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/analytics"
	"montra/backend/internal/finance"
	"montra/backend/internal/recurring"
)

// wireLendBorrow connects Lend & Borrow to the features that show its
// records without depending on it: net worth in Accounts analytics
// (recorded positions) and the planning calendar (promise and due-back
// dates). Search reads the ious table directly.
func wireLendBorrow(s *Services) {
	lb := s.LendBorrow
	s.Analytics.Recorded = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]analytics.RecordedPosition, error) {
		ps, err := lb.PositionsInTx(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		out := make([]analytics.RecordedPosition, 0, len(ps))
		for _, p := range ps {
			out = append(out, analytics.RecordedPosition{Currency: p.Currency, OwedToMeMinor: p.OwedToMeMinor, IOweMinor: p.IOweMinor})
		}
		return out, nil
	}
	s.Recurring.CalendarSources = append(s.Recurring.CalendarSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]recurring.CalendarItem, error) {
		es, err := lb.CalendarInTx(ctx, tx, uid, from, to)
		if err != nil {
			return nil, err
		}
		out := make([]recurring.CalendarItem, 0, len(es))
		for _, e := range es {
			item := recurring.CalendarItem{Date: finance.LocalDateString(e.Date), Kind: e.Kind, Title: e.Title, Amount: e.Amount,
				Status: e.Status, EntityType: e.EntityType, EntityID: e.EntityID}
			if e.PartyKind != "" {
				pk := e.PartyKind
				item.PartyKind = &pk
			}
			out = append(out, item)
		}
		return out, nil
	})
}
