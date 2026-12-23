package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/recurring"
	"montra/backend/internal/renewals"
)

// wireRenewals builds Renewals and Documents (§3.55) and connects it to
// the planning calendar without either depending on the other: each
// document that is not archived shows its expiry date (kind
// document_expires, entity renewal_document; status expected, or overdue
// once the date has passed). Search, the data export and account deletion
// read the renewal tables directly.
func wireRenewals(s *Services, d Deps) {
	r := &renewals.Service{DB: d.DB}
	s.Renewals = r
	if s.Recurring != nil {
		s.Recurring.CalendarSources = append(s.Recurring.CalendarSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]recurring.CalendarItem, error) {
			es, err := r.CalendarInTx(ctx, tx, uid, from, to)
			if err != nil {
				return nil, err
			}
			out := make([]recurring.CalendarItem, 0, len(es))
			for _, e := range es {
				out = append(out, recurring.CalendarItem{Date: finance.LocalDateString(e.Date), Kind: "document_expires", Title: e.Title,
					Status: e.Status, EntityType: "renewal_document", EntityID: e.EntityID})
			}
			return out, nil
		})
	}
}
