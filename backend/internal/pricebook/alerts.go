package pricebook

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/pricecalc"
)

// AlertWindowDays is how far back a bought point can raise the
// price_above_usual insight.
const AlertWindowDays = 30

// UsualPriceAlert is a recent bought point at or above the usual-price
// threshold (the price_above_usual insight).
type UsualPriceAlert struct {
	ProductID    uuid.UUID
	ProductName  string
	Unit         string
	PointID      uuid.UUID
	ObservedOn   time.Time
	Currency     string
	Store        *string
	PerUnitMinor int64 // rounded
	UsualMinor   int64 // rounded median
	ChangeBP     int64
	ThresholdPct int
	BasisIDs     []uuid.UUID
}

// UsualPriceAlertsInTx lists the caller's bought points from the last 30
// days that triggered the usual-price hint, when hints in Insights are on.
// It runs in the caller's transaction (the API as the user, or the worker)
// and filters by user explicitly.
func (s *Service) UsualPriceAlertsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today time.Time) ([]UsualPriceAlert, error) {
	st, err := loadSettings(ctx, tx, uid)
	if err != nil || !st.HintInsights {
		return nil, err
	}
	since := today.AddDate(0, 0, -AlertWindowDays)
	rows, err := tx.Query(ctx, `select id, name, unit from price_book_products p where p.user_id = $1 and p.archived_at is null
		and exists (select 1 from price_book_points x where x.product_id = p.id and x.kind = 'bought' and x.observed_on > $2)`, uid, since)
	if err != nil {
		return nil, err
	}
	type prod struct {
		id         uuid.UUID
		name, unit string
	}
	var prods []prod
	for rows.Next() {
		var p prod
		if err := rows.Scan(&p.id, &p.name, &p.unit); err != nil {
			rows.Close()
			return nil, err
		}
		prods = append(prods, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []UsualPriceAlert
	for _, p := range prods {
		pts, err := loadPoints(ctx, tx, `p.product_id = $1 and p.user_id = $2`, p.id, uid)
		if err != nil {
			return nil, err
		}
		byCur := map[string][]pricecalc.Point{}
		byID := map[uuid.UUID]*pointRow{}
		for _, x := range pts {
			x.compute(p.unit)
			byCur[x.cur] = append(byCur[x.cur], x.domain())
			byID[x.id] = x
		}
		for _, x := range pts {
			if x.kind != pricecalc.KindBought || !x.on.After(since) || x.on.After(today) {
				continue
			}
			h := pricecalc.UsualHint(x.domain(), byCur[x.cur], int(st.HintThresholdPct))
			if h == nil || !h.Triggered {
				continue
			}
			out = append(out, UsualPriceAlert{ProductID: p.id, ProductName: p.name, Unit: p.unit, PointID: x.id, ObservedOn: x.on, Currency: x.cur,
				Store: x.storeName, PerUnitMinor: pricecalc.Round(x.perUnit), UsualMinor: pricecalc.Round(h.Usual), ChangeBP: pricecalc.BasisPoints(h.Change),
				ThresholdPct: h.Threshold, BasisIDs: h.Basis})
		}
	}
	return out, nil
}
