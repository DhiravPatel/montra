package pricebook

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// PriceBookIDPath binds {id}.
type PriceBookIDPath struct {
	ID uuid.UUID `path:"id"`
}

// PriceBookVersionBody carries a record's version.
type PriceBookVersionBody struct {
	Version int32 `json:"version" minimum:"1"`
}

// PriceBookVersionQuery binds ?version= for deletes.
type PriceBookVersionQuery struct {
	Version int32 `query:"version" required:"true" minimum:"1" doc:"The record's current version"`
}

func describe(op huma.Operation, description string) huma.Operation {
	op.Description = description
	return op
}

const mine = " Your own records only: anyone else's answer 404."

const mineV = mine + " A stale version answers 409 VERSION_CONFLICT."

// Routes mounts the My Price Book endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Price Book"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	detail := func(ctx context.Context, d *TrackedProductDetail, err error) (*httpx.Response[TrackedProductDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *d), nil
	}

	httpx.Protected(api, describe(httpx.Op("price-book-products-list", http.MethodGet, "/price-book/products", "List your tracked products", tag),
		"By group, then name (at most 500, so not paged). Each has its latest per-unit price (exact, with the rounding shown), the 12-month change "+
			"chip (average per-unit price of bought points in the last 12 months ÷ the 12 months before − 1, in the latest point's currency) and "+
			"flags (shrinkflation in the last 12 months; the latest point above your usual price)."),
		func(ctx context.Context, in *TrackedProductFilter) (*httpx.Response[[]TrackedProduct], error) {
			l, err := s.ListProducts(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("price-book-products-create", http.MethodPost, "/price-book/products", "Track a product", tag),
		"Name, group (to compare brands), unit (kg, g, L, ml, piece, pack, km, hour, visit, month) and default pack size in a unit of the same "+
			"dimension (422 unit_dimension). Optional auto-capture rules match reviewed receipt line items (contains, starts_with, equals; "+
			"case-insensitive) at chosen merchants. Fuel mode (unit L, 422 fuel_unit) links a vehicle in Things I Own measured in km (422 "+
			"vehicle_needs_km). Names are unique (409 product_name_taken). At most 500 products (422 record_limit_reached)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body TrackedProductInput
		}) (*httpx.ReplayOutput[TrackedProductDetail], error) {
			d, replayed, err := s.CreateProduct(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("price-book-products-get", http.MethodGet, "/price-book/products/{id}", "A tracked product", tag),
		"The product page: every point (newest first) with what its per-unit price is computed from (paid ÷ quantity × pack size × unit factor, "+
			"exact and rounded), the usual-price hint of each point with the earlier points it used, the per-store chart (seen points hollow), the "+
			"12-month change per currency, the cheapest store in the last 90 days and pack-size changes (shrinkflation flagged)."+mine),
		func(ctx context.Context, in *PriceBookIDPath) (*httpx.Response[TrackedProductDetail], error) {
			d, err := s.GetProduct(ctx, in.ID)
			return detail(ctx, d, err)
		})
	httpx.Protected(api, describe(httpx.Op("price-book-points-list", http.MethodGet, "/price-book/products/{id}/points", "A product's prices", tag),
		"Every point, newest first, a page at a time (meta.next_cursor), each with its usual-price hint and pack change computed over all points."+mine),
		func(ctx context.Context, in *struct {
			PriceBookIDPath
			Cursor string `query:"cursor"`
			Limit  int    `query:"limit" minimum:"0" maximum:"200" doc:"Default 50"`
		}) (*httpx.Response[[]PricePoint], error) {
			l, next, err := s.ListPoints(ctx, in.ID, in.Cursor, in.Limit)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("price-book-products-update", http.MethodPut, "/price-book/products/{id}", "Change a tracked product", tag),
		"Replaces the fields and auto-capture rules. The unit cannot change once the product has price points (422 unit_locked); a fuel product "+
			"with fill-ups stays in fuel mode (422 fuel_has_fills)."+mineV)),
		func(ctx context.Context, in *struct {
			PriceBookIDPath
			Body TrackedProductUpdate
		}) (*httpx.Response[TrackedProductDetail], error) {
			d, err := s.UpdateProduct(ctx, in.ID, in.Body)
			return detail(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("price-book-products-archive", http.MethodPost, "/price-book/products/{id}/archive", "Archive a tracked product", tag),
		"Hidden from the list and from receipt suggestions; its points are kept (409 product_already_archived when already archived)."+mineV)),
		func(ctx context.Context, in *struct {
			PriceBookIDPath
			Body PriceBookVersionBody
		}) (*httpx.Response[TrackedProductDetail], error) {
			d, err := s.ArchiveProduct(ctx, in.ID, in.Body.Version)
			return detail(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("price-book-products-restore", http.MethodPost, "/price-book/products/{id}/restore", "Restore a tracked product", tag),
		"409 product_not_archived when it is not archived."+mineV)),
		func(ctx context.Context, in *struct {
			PriceBookIDPath
			Body PriceBookVersionBody
		}) (*httpx.Response[TrackedProductDetail], error) {
			d, err := s.RestoreProduct(ctx, in.ID, in.Body.Version)
			return detail(ctx, d, err)
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("price-book-points-create", http.MethodPost, "/price-book/products/{id}/points", "Add a price", tag),
		"By hand (paid, store, pack size, quantity, date; kind seen = a price check without buying, never in My inflation) or from one of your "+
			"expenses (transaction_id: \"Add to Price Book\"; the price is the transaction amount, with its date, currency and merchant; 409 "+
			"price_already_added when it is already there). The response's point.usual says whether you paid more than usual (at least the "+
			"threshold above the median of your last 5 bought points; 3 earlier points needed) and which points it used. A fuel product linked to "+
			"a vehicle takes bought prices only as fill-ups (POST .../fuel-fills, so mileage counts them): a bought point answers 422 "+
			"fuel_fill_required; a price check (seen) is fine. At most 20,000 points (422 record_limit_reached); an archived product answers "+
			"422 product_archived."+mine))),
		func(ctx context.Context, in *struct {
			PriceBookIDPath
			httpx.IdemHeader
			Body PricePointInput
		}) (*httpx.ReplayOutput[PricePointResult], error) {
			r, replayed, err := s.AddPoint(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *r, replayed), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("price-book-fuel-fills-create", http.MethodPost, "/price-book/products/{id}/fuel-fills",
		"Record a fuel fill-up", tag),
		"Fuel products only (422 not_fuel; a vehicle is needed: 422 fuel_vehicle_required). Litres, the price per litre or the total (or a "+
			"transaction), the odometer reading and whether the tank was filled to full. Readings must increase with the date (422 "+
			"odometer_out_of_order). The reading is also added to the vehicle's usage in Things I Own (once per fill-up), so km-based service "+
			"schedules move with it."+mine))),
		func(ctx context.Context, in *struct {
			PriceBookIDPath
			httpx.IdemHeader
			Body FuelFillInput
		}) (*httpx.ReplayOutput[FuelFillResult], error) {
			r, replayed, err := s.AddFill(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *r, replayed), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("price-book-points-update", http.MethodPatch, "/price-book/points/{id}", "Change a price", tag),
		"Fields left out keep their value. A price from a transaction keeps the transaction's amount and date (422 linked_to_transaction). A "+
			"fuel fill-up's corrected reading replaces its reading on the vehicle. A price check on a fuel product linked to a vehicle cannot "+
			"become bought (422 fuel_fill_required)."+mineV)),
		func(ctx context.Context, in *struct {
			PriceBookIDPath
			Body PricePointUpdate
		}) (*httpx.Response[PricePointResult], error) {
			r, err := s.UpdatePoint(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *r), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("price-book-points-delete", http.MethodDelete, "/price-book/points/{id}", "Remove a price", tag),
		"For a price entered by mistake; a fuel fill-up's reading leaves the vehicle too. Returns the product."+mineV)),
		func(ctx context.Context, in *struct {
			PriceBookIDPath
			PriceBookVersionQuery
		}) (*httpx.Response[TrackedProductDetail], error) {
			d, err := s.DeletePoint(ctx, in.ID, in.Version)
			return detail(ctx, d, err)
		})
	httpx.Protected(api, describe(httpx.Op("price-book-receipt-suggestions", http.MethodGet, "/price-book/receipts/{id}/suggestions",
		"Tracked products found on a receipt", tag),
		"Only the person's reviewed values are used (422 receipt_not_reviewed otherwise). Each line item lists the tracked products whose "+
			"auto-capture rules match its text at this store, with the suggested pack size and quantity to confirm or edit; lines already added "+
			"are marked; unmatched lines with a price carry a \"Track this product\" prefill."+mine),
		func(ctx context.Context, in *PriceBookIDPath) (*httpx.Response[PriceReceiptSuggestions], error) {
			r, err := s.ReceiptSuggestions(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *r), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("price-book-receipt-points-create", http.MethodPost, "/price-book/receipts/{id}/points",
		"Add a receipt's prices", tag),
		"Confirmed lines become bought points with the receipt's date, store and currency; paid is the line amount. 409 price_already_added "+
			"when a line is already in that product's history; 422 fuel_fill_required for a fuel product linked to a vehicle (record a fill-up)."+mine))),
		func(ctx context.Context, in *struct {
			PriceBookIDPath
			httpx.IdemHeader
			Body ReceiptPricePointsInput
		}) (*httpx.ReplayOutput[ReceiptPricePointsResult], error) {
			r, replayed, err := s.AddReceiptPoints(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *r, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("price-book-inflation", http.MethodGet, "/price-book/inflation", "My inflation", tag),
		"Per currency (never mixed): the basket is every tracked product with a bought point in both the last 12 months and the 12 months "+
			"before; weights are each product's share of what you spent on the basket in the earlier period; change = average per-unit price now "+
			"÷ before − 1; the rate is the weighted average. Every row carries its spend, weight, averages (exact and rounded), change and "+
			"contribution, so the rate can be reproduced from the table. Coverage is the basket's spend ÷ all your spending in the last 12 months "+
			"(low_coverage under 10 %). Price checks never count. Any official figure is the one you typed in."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[MyInflation], error) {
			x, err := s.GetInflation(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("price-book-benchmark-set", http.MethodPut, "/price-book/inflation/benchmarks/{currency}",
		"Enter an official figure", tag),
		"An official inflation figure you typed in, to compare with My inflation in that currency (version 0 to add). Montra never fetches one.")),
		func(ctx context.Context, in *struct {
			Currency string `path:"currency" pattern:"^[A-Z]{3}$"`
			Body     InflationBenchmarkInput
		}) (*httpx.Response[InflationBenchmark], error) {
			b, err := s.SetBenchmark(ctx, in.Currency, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *b), nil
		})
	httpx.Protected(api, write(httpx.Op("price-book-benchmark-delete", http.MethodDelete, "/price-book/inflation/benchmarks/{currency}",
		"Remove an official figure", tag)),
		func(ctx context.Context, in *struct {
			Currency string `path:"currency" pattern:"^[A-Z]{3}$"`
			PriceBookVersionQuery
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.DeleteBenchmark(ctx, in.Currency, in.Version); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, describe(httpx.Op("price-book-snapshots-list", http.MethodGet, "/price-book/inflation/snapshots", "Saved My inflation figures", tag),
		"Newest first (at most 100)."),
		func(ctx context.Context, in *struct {
			Currency string `query:"currency" pattern:"^([A-Z]{3})?$"`
		}) (*httpx.Response[[]InflationSnapshot], error) {
			l, err := s.ListSnapshots(ctx, in.Currency)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("price-book-snapshots-create", http.MethodPost, "/price-book/inflation/snapshots",
		"Save today's My inflation", tag),
		"Keeps the rate, coverage and full table as shown, to compare over time. One per currency per day (409 snapshot_exists); 422 "+
			"basket_empty without a figure."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body InflationSnapshotInput
		}) (*httpx.ReplayOutput[InflationSnapshot], error) {
			x, replayed, err := s.SaveSnapshot(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, httpx.Op("price-book-settings-get", http.MethodGet, "/price-book/settings", "Price Book settings", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[PriceBookSettings], error) {
			x, err := s.GetSettings(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("price-book-settings-update", http.MethodPut, "/price-book/settings", "Change Price Book settings", tag),
		"The usual-price threshold (5–50 %) and whether hints also show in Insights. version 0 before the first save; a stale version answers "+
			"409 VERSION_CONFLICT.")),
		func(ctx context.Context, in *struct{ Body PriceBookSettingsInput }) (*httpx.Response[PriceBookSettings], error) {
			x, err := s.SaveSettings(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("price-book-vehicles", http.MethodGet, "/price-book/vehicles", "Vehicles for fuel mode", tag),
		"Your Things I Own items measured by readings, and any item a fuel product links to; eligible ones are still yours and measured in km."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]FuelVehicle], error) {
			l, err := s.ListVehicles(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, describe(httpx.Op("price-book-vehicle-fuel", http.MethodGet, "/price-book/vehicles/{id}/fuel", "A vehicle's fuel page", tag),
		"Mileage is computed only between two full-tank fills (partial fills carried into the next one): each segment lists the fills it counted, "+
			"its distance, litres, km/L and cost per km (per currency; none when a segment mixes currencies). Also the totals, fills not yet "+
			"measured and monthly fuel spending."+mine),
		func(ctx context.Context, in *PriceBookIDPath) (*httpx.Response[VehicleFuel], error) {
			x, err := s.VehicleFuel(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
}
