package insights

import (
	"context"
	"fmt"
	"math/big"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
)

// PriceAlert is a My Price Book bought point at or above the usual-price
// threshold: at least ThresholdPct above the median per-unit price of the
// product's last 5 earlier bought points (3 needed), all stores, one
// currency. My Price Book supplies them (wired in internal/app).
type PriceAlert struct {
	ProductID    uuid.UUID
	ProductName  string
	Unit         string
	PointID      uuid.UUID
	ObservedOn   time.Time
	Currency     string
	Store        *string
	PerUnitMinor int64 // rounded half away from zero
	UsualMinor   int64 // the median, rounded
	ChangeBP     int64
	ThresholdPct int
	BasisIDs     []uuid.UUID
}

// PriceAlertSource lists a user's price alerts in the caller's transaction.
type PriceAlertSource func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today time.Time) ([]PriceAlert, error)

func bpPercent(bp int64) string { return new(big.Rat).SetFrac64(bp, 100).FloatString(2) }

// priceAboveUsual records price_above_usual for each recent bought point
// that triggered the usual-price hint (one insight per point; muting is
// per product). Off when the person turned hints in Insights off.
func (s *Service) priceAboveUsual(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today time.Time) ([]candidate, error) {
	if s.PriceAlerts == nil {
		return nil, nil
	}
	alerts, err := s.PriceAlerts(ctx, tx, uid, today)
	if err != nil {
		return nil, err
	}
	var out []candidate
	for _, a := range alerts {
		on := a.ObservedOn
		per, usual := moneyOf(a.PerUnitMinor, a.Currency), moneyOf(a.UsualMinor, a.Currency)
		basis := make([]string, len(a.BasisIDs))
		for i, id := range a.BasisIDs {
			basis[i] = id.String()
		}
		store := ""
		if a.Store != nil {
			store = *a.Store
		}
		out = append(out, candidate{kind: "anomaly", subtype: "price_above_usual", severity: "notice", confidence: 1, scope: a.ProductID.String(),
			title: "You paid more than usual for " + a.ProductName,
			body: fmt.Sprintf("You usually pay %s/%s for %s. On %s you paid %s/%s (+%s%%). Usual is the median per-unit price of your last %d purchases "+
				"before it, at any store.", fmtMoney(a.UsualMinor, a.Currency), a.Unit, a.ProductName, finance.LocalDateString(on),
				fmtMoney(a.PerUnitMinor, a.Currency), a.Unit, bpPercent(a.ChangeBP), len(a.BasisIDs)),
			evidence: map[string]any{"tracked_product_id": a.ProductID, "price_point_id": a.PointID, "price_point_ids": basis,
				"per_unit": fmtMoney(a.PerUnitMinor, a.Currency), "usual": fmtMoney(a.UsualMinor, a.Currency), "unit": a.Unit,
				"threshold_pct": a.ThresholdPct, "basis_count": len(a.BasisIDs),
				"rule": "per-unit price ≥ " + strconv.Itoa(a.ThresholdPct) + " % above the median of the last 5 earlier bought points (3 needed)"},
			params: map[string]any{"tracked_product_id": a.ProductID, "product_name": a.ProductName, "unit": a.Unit, "per_unit": per, "usual": usual,
				"percent": bpPercent(a.ChangeBP), "percent_bp": a.ChangeBP, "threshold_pct": a.ThresholdPct, "basis_count": len(a.BasisIDs),
				"local_date": finance.LocalDateString(on), "store": store},
			fingerprint: "price_above_usual:" + a.PointID.String(), start: &on, end: &on})
	}
	return out, nil
}
