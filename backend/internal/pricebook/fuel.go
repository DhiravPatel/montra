package pricebook

import (
	"context"
	"errors"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/pricecalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// FuelFillInput records a fill-up of a fuel product.
type FuelFillInput struct {
	ObservedOn    string     `json:"observed_on,omitempty" doc:"YYYY-MM-DD; default today (a transaction's date when linked)"`
	Store         string     `json:"store,omitempty" maxLength:"120"`
	MerchantID    *uuid.UUID `json:"merchant_id,omitempty"`
	Litres        string     `json:"litres" pattern:"^[0-9]{1,10}(\\.[0-9]{1,3})?$"`
	PricePerLitre string     `json:"price_per_litre,omitempty" doc:"In the currency's precision (e.g. 102.34 INR). Send this or total: the total is litres × price per litre, rounded half away from zero (the rounding is shown in total_exact)"`
	Total         string     `json:"total,omitempty" doc:"What you paid"`
	Currency      string     `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"Default your base currency"`
	OdometerKm    int64      `json:"odometer_km" minimum:"0" maximum:"100000000" doc:"Odometer reading; readings must increase with the date"`
	FullTank      bool       `json:"full_tank" doc:"Filled to full: mileage is measured only between two full fills"`
	TransactionID *uuid.UUID `json:"transaction_id,omitempty" doc:"The fill-up's expense: the total is its amount"`
	Note          string     `json:"note,omitempty" maxLength:"300"`
}

// FuelFillResult is a recorded fill-up.
type FuelFillResult struct {
	PricePointResult
	TotalExact *PriceExactAmount `json:"total_exact,omitempty" doc:"litres × price per litre before rounding, when the price per litre was entered"`
}

func odometerOrder() error {
	return apperr.Rule("odometer_out_of_order", "Odometer readings must increase with the date: check this reading against your other fill-ups.", nil)
}

// vehicleFills reads the fill-ups of a vehicle.
func vehicleFills(ctx context.Context, tx pgx.Tx, uid, vehicle uuid.UUID) ([]pricecalc.Fill, error) {
	rows, err := tx.Query(ctx, `select p.id, p.observed_on, p.created_at, f.odometer_km, p.quantity::text, p.pack_size::text, p.pack_unit, p.paid_minor,
		p.currency, f.full_tank from price_book_fuel_fills f join price_book_points p on p.id = f.point_id
		where f.user_id = $1 and f.vehicle_item_id = $2 order by f.odometer_km, p.observed_on, p.created_at`, uid, vehicle)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []pricecalc.Fill
	for rows.Next() {
		var f pricecalc.Fill
		var created time.Time
		var qty, pack, unit string
		if err := rows.Scan(&f.ID, &f.Date, &created, &f.Odometer, &qty, &pack, &unit, &f.Paid, &f.Currency, &f.Full); err != nil {
			return nil, err
		}
		f.Date, f.Seq = day(f.Date), created.UnixNano()
		// Litres are quantity × pack size in L, exactly as the point's
		// per-unit price and the monthly litres count them (a fill-up is
		// recorded as 1 × litres, but its quantity can be corrected).
		q, _ := new(big.Rat).SetString(qty)
		r, _ := new(big.Rat).SetString(pack)
		if f.Litres, err = pricecalc.TotalUnits(q, r, unit, pricecalc.UnitL); err != nil {
			f.Litres = r.Mul(r, q)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Service) checkOdometer(ctx context.Context, tx pgx.Tx, uid, vehicle, pointID uuid.UUID, on time.Time, odo int64) error {
	fills, err := vehicleFills(ctx, tx, uid, vehicle)
	if err != nil {
		return err
	}
	if err := pricecalc.CheckOdometer(fills, pricecalc.Fill{ID: pointID, Date: on, Odometer: odo}); errors.Is(err, pricecalc.ErrOdometer) {
		return odometerOrder()
	}
	return nil
}

// AddFill records a fuel fill-up (idempotent per key): a bought price
// point (litres as the pack size) plus the odometer reading and full-tank
// flag. The reading is added to the vehicle's usage in Things I Own, so
// km-based service schedules move with it.
func (s *Service) AddFill(ctx context.Context, key string, productID uuid.UUID, in FuelFillInput) (*FuelFillResult, bool, error) {
	return idem(ctx, s, key, "price_book.fuel_fills.create", struct {
		ID uuid.UUID
		In FuelFillInput
	}{productID, in}, func(tx pgx.Tx, uid uuid.UUID) (FuelFillResult, error) {
		x, err := loadProduct(ctx, tx, uid, productID, true)
		if err != nil {
			return FuelFillResult{}, err
		}
		if x.Archived {
			return FuelFillResult{}, errArchived()
		}
		if !x.IsFuel {
			return FuelFillResult{}, apperr.Rule("not_fuel", "Turn on fuel mode for this product first.", nil)
		}
		if x.VehicleItemID == nil {
			return FuelFillResult{}, apperr.Rule("fuel_vehicle_required", "Link this fuel to a vehicle in Things I Own first.", nil)
		}
		if err := checkVehicle(ctx, tx, uid, *x.VehicleItemID); err != nil {
			return FuelFillResult{}, err
		}
		if err := checkPointCap(ctx, tx, uid, 1); err != nil {
			return FuelFillResult{}, err
		}
		litres, err := quantity("body.litres", in.Litres, "")
		if err != nil {
			return FuelFillResult{}, err
		}
		pin := PricePointInput{ObservedOn: in.ObservedOn, Store: in.Store, MerchantID: in.MerchantID, Currency: in.Currency, Quantity: "1",
			PackSize: pricecalc.FormatQuantity(litres), PackUnit: pricecalc.UnitL, TransactionID: in.TransactionID, Note: in.Note}
		var perLitre *int64
		var exact *PriceExactAmount
		hasPL, hasTotal := strings.TrimSpace(in.PricePerLitre) != "", strings.TrimSpace(in.Total) != ""
		switch {
		case in.TransactionID != nil:
			if hasPL || hasTotal || in.Currency != "" {
				return FuelFillResult{}, apperr.FieldError("body.total", "The total is the transaction amount; leave price and total out.")
			}
		case hasPL == hasTotal:
			return FuelFillResult{}, apperr.FieldError("body.total", "Enter either the price per litre or the total.")
		case hasTotal:
			pin.Paid = in.Total
		default:
			cur := in.Currency
			if cur == "" {
				u, err := finance.LoadUser(ctx, tx, uid)
				if err != nil {
					return FuelFillResult{}, err
				}
				cur = u.BaseCurrency
			}
			if !currency.Valid(cur) {
				return FuelFillResult{}, apperr.FieldError("body.currency", "Unsupported currency.")
			}
			pl, err := parseMoney("body.price_per_litre", in.PricePerLitre, cur)
			if err != nil {
				return FuelFillResult{}, err
			}
			paid, ex := pricecalc.FillPaid(litres, pl)
			if paid <= 0 {
				return FuelFillResult{}, apperr.FieldError("body.price_per_litre", "The total would round to nothing.")
			}
			perLitre = &pl
			e := exactAmount(ex, cur)
			exact = &e
			pin.Paid, pin.Currency = apitypes.M(paid, cur).Amount, cur
		}
		v, err := s.pointValues(ctx, tx, uid, x, pin)
		if err != nil {
			return FuelFillResult{}, err
		}
		v.source = "fuel"
		if err := s.checkOdometer(ctx, tx, uid, *x.VehicleItemID, uuid.Nil, v.on, in.OdometerKm); err != nil {
			return FuelFillResult{}, err
		}
		id, err := insertPoint(ctx, tx, uid, x, v)
		if err != nil {
			return FuelFillResult{}, err
		}
		if _, err := tx.Exec(ctx, `insert into price_book_fuel_fills (point_id, user_id, vehicle_item_id, odometer_km, full_tank, price_per_litre_minor)
			values ($1,$2,$3,$4,$5,$6)`, id, uid, *x.VehicleItemID, in.OdometerKm, in.FullTank, perLitre); err != nil {
			return FuelFillResult{}, err
		}
		if s.Vehicles != nil {
			if err := s.Vehicles.Add(ctx, tx, uid, *x.VehicleItemID, in.OdometerKm, v.on, id); err != nil {
				return FuelFillResult{}, err
			}
		}
		if err := bumpProduct(ctx, tx, x.ID); err != nil {
			return FuelFillResult{}, err
		}
		if err := s.auditPoint(ctx, tx, uid, id, "fuel_fill_created", map[string]any{"product_id": x.ID, "vehicle_item_id": *x.VehicleItemID,
			"full_tank": in.FullTank}); err != nil {
			return FuelFillResult{}, err
		}
		r, err := s.pointResult(ctx, tx, uid, x.ID, id)
		return FuelFillResult{PricePointResult: r, TotalExact: exact}, err
	})
}

// updateFill changes a fill-up's reading or full flag and moves its
// vehicle reading with it.
func (s *Service) updateFill(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *pointRow, on time.Time, odo int64, full bool) error {
	if x.vehicle != nil {
		if err := s.checkOdometer(ctx, tx, uid, *x.vehicle, x.id, on, odo); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update price_book_fuel_fills set odometer_km = $2, full_tank = $3 where point_id = $1`, x.id, odo, full); err != nil {
		return err
	}
	if x.vehicle != nil && s.Vehicles != nil && (odo != *x.odometer || !on.Equal(x.on)) {
		if err := s.Vehicles.Remove(ctx, tx, uid, *x.vehicle, x.id); err != nil {
			return err
		}
		return s.Vehicles.Add(ctx, tx, uid, *x.vehicle, odo, on, x.id)
	}
	return nil
}

// FuelVehicle is a Things I Own item that can take fuel fill-ups.
type FuelVehicle struct {
	ItemID       uuid.UUID   `json:"item_id"`
	Name         string      `json:"name"`
	Status       string      `json:"status" enum:"owned,lent,in_repair,sold,given_away,discarded,lost,stolen"`
	UsageUnit    *string     `json:"usage_unit,omitempty" enum:"km,hours" doc:"Fuel needs km readings"`
	Eligible     bool        `json:"eligible" doc:"Still yours and measured in km"`
	FuelProducts []uuid.UUID `json:"fuel_products" doc:"IDs of your tracked fuel products linked to it (names: GET /price-book/products?fuel=true)"`
	Fills        int         `json:"fills"`
}

// ListVehicles lists your Things I Own items measured by readings, and any
// item a fuel product links to.
func (s *Service) ListVehicles(ctx context.Context) ([]FuelVehicle, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []FuelVehicle{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select o.id, o.name, o.status, o.usage_unit,
			coalesce((select array_agg(p.id order by p.name) from price_book_products p where p.vehicle_item_id = o.id and p.user_id = $1), '{}'),
			(select count(*) from price_book_fuel_fills f where f.vehicle_item_id = o.id and f.user_id = $1)
			from owned_items o where o.user_id = $1 and (o.usage_method = 'readings' or o.usage_unit is not null
			  or exists (select 1 from price_book_products p where p.vehicle_item_id = o.id))
			order by lower(o.name)`, uid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v FuelVehicle
			if err := rows.Scan(&v.ItemID, &v.Name, &v.Status, &v.UsageUnit, &v.FuelProducts, &v.Fills); err != nil {
				return err
			}
			ended := v.Status == "sold" || v.Status == "given_away" || v.Status == "discarded" || v.Status == "lost" || v.Status == "stolen"
			v.Eligible = !ended && v.UsageUnit != nil && *v.UsageUnit == "km"
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}

// FuelMileageSegment is one full-to-full calculation.
type FuelMileageSegment struct {
	FromPointID   uuid.UUID         `json:"from_point_id" doc:"The full fill it starts from"`
	ToPointID     uuid.UUID         `json:"to_point_id" doc:"The next full fill"`
	FromOn        string            `json:"from_on"`
	ToOn          string            `json:"to_on"`
	FromKm        int64             `json:"from_km"`
	ToKm          int64             `json:"to_km"`
	DistanceKm    int64             `json:"distance_km"`
	PointIDs      []uuid.UUID       `json:"point_ids" doc:"Fills counted: every fill after the first full one up to and including the next full one (partial fills carried in)"`
	Litres        string            `json:"litres" doc:"Sum of the counted fills' litres (exact)"`
	KmPerLitre    PriceDecimalRatio `json:"km_per_litre" doc:"distance_km ÷ litres"`
	Cost          *PriceExactAmount `json:"cost,omitempty" doc:"Sum of the counted fills; absent when they mix currencies"`
	CostPerKm     *PriceExactAmount `json:"cost_per_km,omitempty" doc:"cost ÷ distance_km"`
	MixedCurrency bool              `json:"mixed_currency"`
}

// PriceDecimalRatio is an exact non-money ratio with 2-decimal rounding.
type PriceDecimalRatio struct {
	Value       string `json:"value" doc:"Rounded half away from zero to 2 decimals"`
	Numerator   string `json:"numerator"`
	Denominator string `json:"denominator"`
}

func ratio2(r *big.Rat) PriceDecimalRatio {
	c := pricecalc.Round(new(big.Rat).Mul(r, big.NewRat(100, 1)))
	return PriceDecimalRatio{Value: new(big.Rat).SetFrac64(c, 100).FloatString(2), Numerator: r.Num().String(), Denominator: r.Denom().String()}
}

// FuelMonth is a month's fuel spending in one currency.
type FuelMonth struct {
	Month  string         `json:"month" doc:"YYYY-MM"`
	Spent  apitypes.Money `json:"spent"`
	Litres string         `json:"litres"`
	Fills  int            `json:"fills"`
}

// FuelCostTotal is cost per km over every costed segment in one currency.
type FuelCostTotal struct {
	Currency   string           `json:"currency"`
	Cost       PriceExactAmount `json:"cost"`
	DistanceKm int64            `json:"distance_km"`
	CostPerKm  PriceExactAmount `json:"cost_per_km"`
}

// VehicleFuel is the vehicle fuel page.
type VehicleFuel struct {
	Vehicle    FuelVehicle          `json:"vehicle"`
	Fills      []PricePoint         `json:"fills" doc:"Newest first"`
	Segments   []FuelMileageSegment `json:"segments" doc:"Full-to-full mileage, oldest first (the mileage trend)"`
	PendingIDs []uuid.UUID          `json:"pending_point_ids" doc:"Fills after the last full fill: counted once the next full fill is recorded"`
	DistanceKm int64                `json:"distance_km" doc:"Sum of the segments' distances"`
	Litres     string               `json:"litres" doc:"Sum of the segments' litres"`
	KmPerLitre *PriceDecimalRatio   `json:"km_per_litre,omitempty" doc:"distance_km ÷ litres over every segment; absent before two full fills"`
	CostPerKm  []FuelCostTotal      `json:"cost_per_km" doc:"Per currency, over the segments in that currency"`
	Monthly    []FuelMonth          `json:"monthly" doc:"Fuel spending by month and currency (every fill)"`
}

// VehicleFuel returns the fuel page of one of your vehicles.
func (s *Service) VehicleFuel(ctx context.Context, itemID uuid.UUID) (*VehicleFuel, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *VehicleFuel
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var v FuelVehicle
		err := tx.QueryRow(ctx, `select o.id, o.name, o.status, o.usage_unit,
			coalesce((select array_agg(p.id order by p.name) from price_book_products p where p.vehicle_item_id = o.id and p.user_id = $1), '{}'),
			(select count(*) from price_book_fuel_fills f where f.vehicle_item_id = o.id and f.user_id = $1)
			from owned_items o where o.id = $2 and o.user_id = $1`, uid, itemID).Scan(&v.ItemID, &v.Name, &v.Status, &v.UsageUnit, &v.FuelProducts, &v.Fills)
		if database.IsNoRows(err) {
			return apperr.NotFound("vehicle")
		}
		if err != nil {
			return err
		}
		ended := v.Status == "sold" || v.Status == "given_away" || v.Status == "discarded" || v.Status == "lost" || v.Status == "stolen"
		v.Eligible = !ended && v.UsageUnit != nil && *v.UsageUnit == "km"
		fills, err := vehicleFills(ctx, tx, uid, itemID)
		if err != nil {
			return err
		}
		pts, err := loadPoints(ctx, tx, `f.vehicle_item_id = $1 and p.user_id = $2`, itemID, uid)
		if err != nil {
			return err
		}
		out = &VehicleFuel{Vehicle: v, Fills: []PricePoint{}, Segments: []FuelMileageSegment{}, PendingIDs: []uuid.UUID{}, CostPerKm: []FuelCostTotal{},
			Monthly: []FuelMonth{}}
		months := map[string]*FuelMonth{}
		for i := len(pts) - 1; i >= 0; i-- {
			x := pts[i]
			x.compute(pricecalc.UnitL)
			out.Fills = append(out.Fills, pointDTO(x, pricecalc.UnitL))
			k := x.on.Format("2006-01") + "|" + x.cur
			m := months[k]
			if m == nil {
				m = &FuelMonth{Month: x.on.Format("2006-01"), Spent: apitypes.M(0, x.cur), Litres: "0"}
				months[k] = m
			}
			m.Fills++
			m.Spent = apitypes.M(m.Spent.AmountMinor+x.paid, x.cur)
			l, _ := new(big.Rat).SetString(m.Litres)
			m.Litres = pricecalc.FormatQuantity9(l.Add(l, new(big.Rat).Mul(x.qty, x.packInProductUnit)))
		}
		keys := make([]string, 0, len(months))
		for k := range months {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out.Monthly = append(out.Monthly, *months[k])
		}
		segs, pending := pricecalc.Mileage(fills)
		if pending != nil {
			out.PendingIDs = pending
		}
		for _, sg := range segs {
			ms := FuelMileageSegment{FromPointID: sg.From.ID, ToPointID: sg.To.ID, FromOn: dateStr(sg.From.Date), ToOn: dateStr(sg.To.Date),
				FromKm: sg.From.Odometer, ToKm: sg.To.Odometer, DistanceKm: sg.DistanceKm, PointIDs: sg.Fills, Litres: pricecalc.FormatQuantity9(sg.Litres),
				KmPerLitre: ratio2(sg.KmPerLitre), MixedCurrency: sg.Currency == ""}
			if sg.Currency != "" {
				ms.Cost = exactAmountP(new(big.Rat).SetInt64(sg.Cost), sg.Currency)
				ms.CostPerKm = exactAmountP(sg.CostPerKm, sg.Currency)
			}
			out.Segments = append(out.Segments, ms)
		}
		t := pricecalc.Totals(segs)
		out.DistanceKm, out.Litres = t.DistanceKm, pricecalc.FormatQuantity9(t.Litres)
		if t.KmPerLitre != nil {
			r := ratio2(t.KmPerLitre)
			out.KmPerLitre = &r
		}
		curs := make([]string, 0, len(t.CostPerKm))
		for c := range t.CostPerKm {
			curs = append(curs, c)
		}
		sort.Strings(curs)
		for _, c := range curs {
			out.CostPerKm = append(out.CostPerKm, FuelCostTotal{Currency: c, Cost: exactAmount(new(big.Rat).SetInt64(t.Cost[c]), c),
				DistanceKm: t.Distance[c], CostPerKm: exactAmount(t.CostPerKm[c], c)})
		}
		return nil
	})
	return out, database.MapError(err)
}
