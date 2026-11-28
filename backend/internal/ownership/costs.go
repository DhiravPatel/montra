package ownership

import (
	"context"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/owned"
	"montra/backend/internal/platform/database"
)

// OwnedCostPart is one itemized part of the cost of ownership.
type OwnedCostPart struct {
	Kind   string         `json:"kind" enum:"purchase,extended_warranty,insurance,service,accessory,sale" doc:"sale is negative (the sale price)"`
	RefID  *uuid.UUID     `json:"ref_id,omitempty" doc:"The coverage, service or accessory item"`
	Detail *string        `json:"detail,omitempty" doc:"Service kind, coverage provider or accessory name"`
	On     string         `json:"on"`
	Amount apitypes.Money `json:"amount"`
}

// OwnedCostTotal is the cost of ownership in one currency.
type OwnedCostTotal struct {
	Currency string          `json:"currency"`
	Parts    []OwnedCostPart `json:"parts"`
	Total    apitypes.Money  `json:"total" doc:"Exactly the sum of parts; net of the sale price when sold"`
}

type costPart struct {
	owned.Part
	ref    *uuid.UUID
	detail *string
}

// costParts lists every part of the cost of ownership, each in its own
// currency: purchase, extended warranty and insurance costs, services and
// repairs (voided ones excluded), accessories, minus the sale price.
func (s *Service) costParts(ctx context.Context, tx pgx.Tx, x *itemRow) ([]costPart, error) {
	parts := []costPart{{Part: owned.Part{Kind: owned.PartPurchase, Currency: x.cur, Amount: x.price, On: x.purchased}}}
	rows, err := tx.Query(ctx, `select id, kind, provider, cost_minor, cost_currency, coalesce(starts_on, created_at::date) from owned_item_coverages
		where item_id = $1 and removed_at is null and cost_minor is not null order by created_at`, x.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var kind, provider, cur string
		var amt int64
		var on time.Time
		if err := rows.Scan(&id, &kind, &provider, &amt, &cur, &on); err != nil {
			rows.Close()
			return nil, err
		}
		k := owned.PartExtended
		if kind == CoverInsurance {
			k = owned.PartInsurance
		}
		p := provider
		parts = append(parts, costPart{Part: owned.Part{Kind: k, Currency: cur, Amount: amt, On: owned.Day(on)}, ref: &id, detail: &p})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `select id, kind, cost_minor, cost_currency, serviced_on from owned_item_services
		where item_id = $1 and voided_at is null and cost_minor is not null order by serviced_on, created_at`, x.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var kind, cur string
		var amt int64
		var on time.Time
		if err := rows.Scan(&id, &kind, &amt, &cur, &on); err != nil {
			rows.Close()
			return nil, err
		}
		k := kind
		parts = append(parts, costPart{Part: owned.Part{Kind: owned.PartService, Currency: cur, Amount: amt, On: owned.Day(on)}, ref: &id, detail: &k})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `select id, name, purchase_price_minor, currency, purchased_on from owned_items where parent_item_id = $1 and user_id = $2
		order by purchased_on, created_at`, x.ID, x.owner)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var name, cur string
		var amt int64
		var on time.Time
		if err := rows.Scan(&id, &name, &amt, &cur, &on); err != nil {
			rows.Close()
			return nil, err
		}
		n := name
		parts = append(parts, costPart{Part: owned.Part{Kind: owned.PartAccessory, Currency: cur, Amount: amt, On: owned.Day(on)}, ref: &id, detail: &n})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var sale *int64
	var saleCur *string
	var saleOn time.Time
	err = tx.QueryRow(ctx, `select sale_price_minor, sale_currency, disposed_on from owned_item_disposals where item_id = $1 and kind = 'sold'`, x.ID).
		Scan(&sale, &saleCur, &saleOn)
	if err == nil && sale != nil && saleCur != nil {
		parts = append(parts, costPart{Part: owned.Part{Kind: owned.PartSale, Currency: *saleCur, Amount: -*sale, On: owned.Day(saleOn)}})
	} else if err != nil && !database.IsNoRows(err) {
		return nil, err
	}
	return parts, nil
}

func costTotals(first string, parts []costPart) []OwnedCostTotal {
	plain := make([]owned.Part, len(parts))
	for i, p := range parts {
		plain[i] = p.Part
		plain[i].Ref = strconv.Itoa(i)
	}
	out := []OwnedCostTotal{}
	for _, t := range owned.CostOfOwnership(first, plain) {
		ct := OwnedCostTotal{Currency: t.Currency, Total: apitypes.M(t.Total, t.Currency), Parts: []OwnedCostPart{}}
		for _, p := range t.Parts {
			idx, _ := strconv.Atoi(p.Ref)
			src := parts[idx]
			ct.Parts = append(ct.Parts, OwnedCostPart{Kind: p.Kind, RefID: src.ref, Detail: src.detail, On: dateStr(p.On), Amount: apitypes.M(p.Amount, p.Currency)})
		}
		out = append(out, ct)
	}
	return out
}

// OwnedCurvePoint is the cost per use at the end of a month.
type OwnedCurvePoint struct {
	Month  string         `json:"month" doc:"YYYY-MM"`
	Cost   apitypes.Money `json:"cost" doc:"Cost of ownership up to the month end"`
	Uses   int64          `json:"uses"`
	PerUse apitypes.Money `json:"per_use"`
}

// OwnedCostPerUse is the cost per use (or per km / hour).
type OwnedCostPerUse struct {
	Method             string            `json:"method" enum:"check_ins,estimated,readings"`
	Unit               string            `json:"unit" enum:"use,km,hours" doc:"Per use, or per km / hour from readings"`
	Estimated          bool              `json:"estimated" doc:"Uses are estimated from how often you said you use it: always show \"estimated\""`
	Uses               int64             `json:"uses" doc:"Check-ins, estimated uses, or distance (km / hours) since the first reading"`
	Cost               apitypes.Money    `json:"cost" doc:"Cost of ownership in the item's currency"`
	PerUse             *apitypes.Money   `json:"per_use,omitempty" doc:"Omitted until there is at least one use"`
	FirstMonth         *OwnedCurvePoint  `json:"first_month,omitempty" doc:"The first month with uses (\"down from … in month one\")"`
	Curve              []OwnedCurvePoint `json:"curve" doc:"Cost per use at each month end since purchase (falls as uses grow)"`
	ExcludedCurrencies []string          `json:"excluded_currencies" doc:"Costs in other currencies are not counted (never converted)"`
}

func (s *Service) costPerUse(ctx context.Context, tx pgx.Tx, x *itemRow, parts []costPart, today time.Time) (*OwnedCostPerUse, error) {
	if x.usageMethod == nil {
		return nil, nil
	}
	spec := owned.UseSpec{Method: *x.usageMethod, Purchased: x.purchased}
	if x.estCount != nil {
		spec.EstimateCount = int(*x.estCount)
	}
	if x.estPeriod != nil {
		spec.EstimatePer = *x.estPeriod
	}
	kind := "check_in"
	if spec.Method == owned.UsesReadings {
		kind = "reading"
	}
	if spec.Method != owned.UsesEstimated {
		rows, err := tx.Query(ctx, `select recorded_on, reading from owned_item_usage where item_id = $1 and kind = $2 order by recorded_on`, x.ID, kind)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var e owned.UseEvent
			if err := rows.Scan(&e.On, &e.Reading); err != nil {
				rows.Close()
				return nil, err
			}
			e.On = owned.Day(e.On)
			spec.Events = append(spec.Events, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	var costs []owned.Dated
	var total int64
	excluded := map[string]bool{}
	for _, p := range parts {
		if p.Currency != x.cur {
			excluded[p.Currency] = true
			continue
		}
		costs = append(costs, owned.Dated{On: p.On, Amount: p.Amount})
		total += p.Amount
	}
	out := &OwnedCostPerUse{Method: spec.Method, Unit: "use", Estimated: spec.Method == owned.UsesEstimated, Cost: apitypes.M(total, x.cur),
		Curve: []OwnedCurvePoint{}, ExcludedCurrencies: []string{}}
	if spec.Method == owned.UsesReadings && x.usageUnit != nil {
		out.Unit = *x.usageUnit
	}
	for c := range excluded {
		out.ExcludedCurrencies = append(out.ExcludedCurrencies, c)
	}
	sort.Strings(out.ExcludedCurrencies)
	out.Uses = owned.UsesAsOf(spec, today)
	if out.Uses > 0 {
		out.PerUse = ptr(apitypes.M(owned.DivRound(total, out.Uses), x.cur))
	}
	for _, p := range owned.Curve(costs, spec, today) {
		out.Curve = append(out.Curve, OwnedCurvePoint{Month: p.Month, Cost: apitypes.M(p.Cost, x.cur), Uses: p.Uses, PerUse: apitypes.M(p.CostPerUse, x.cur)})
	}
	if len(out.Curve) > 0 {
		f := out.Curve[0]
		out.FirstMonth = &f
	}
	return out, nil
}
