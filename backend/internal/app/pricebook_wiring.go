package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/insights"
	"montra/backend/internal/ownership"
)

// wirePriceBook connects My Price Book to the features around it without
// them depending on each other: fuel fill-ups add odometer readings to the
// vehicle in Things I Own (idempotent by the fill-up's point ID, so its
// km-based service schedules move with them), and Insights records
// price_above_usual from the usual-price hint. Search and the data export
// read the price book tables directly.
func wirePriceBook(s *Services) {
	pb := s.PriceBook
	pb.Vehicles = vehicleReadings{own: s.Ownership}
	s.Insights.PriceAlerts = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today time.Time) ([]insights.PriceAlert, error) {
		as, err := pb.UsualPriceAlertsInTx(ctx, tx, uid, today)
		if err != nil {
			return nil, err
		}
		out := make([]insights.PriceAlert, 0, len(as))
		for _, a := range as {
			out = append(out, insights.PriceAlert{ProductID: a.ProductID, ProductName: a.ProductName, Unit: a.Unit, PointID: a.PointID,
				ObservedOn: a.ObservedOn, Currency: a.Currency, Store: a.Store, PerUnitMinor: a.PerUnitMinor, UsualMinor: a.UsualMinor,
				ChangeBP: a.ChangeBP, ThresholdPct: a.ThresholdPct, BasisIDs: a.BasisIDs})
		}
		return out, nil
	}
}

// vehicleReadings adapts Things I Own to pricebook.VehicleReadings.
type vehicleReadings struct{ own *ownership.Service }

func (v vehicleReadings) Add(ctx context.Context, tx pgx.Tx, uid, itemID uuid.UUID, reading int64, on time.Time, ref uuid.UUID) error {
	_, err := v.own.AddUsageReadingInTx(ctx, tx, uid, ownership.UsageReading{ItemID: itemID, Reading: reading, RecordedOn: on,
		Source: "price_book", SourceRef: ref})
	return err
}

func (v vehicleReadings) Remove(ctx context.Context, tx pgx.Tx, uid, itemID, ref uuid.UUID) error {
	return v.own.RemoveUsageReadingInTx(ctx, tx, uid, itemID, "price_book", ref)
}
