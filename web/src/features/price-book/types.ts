import type { components, operations } from '@/shared/api/schema';

/** My Price Book types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type TrackedProduct = Schemas['TrackedProduct'];
export type TrackedProductDetail = Schemas['TrackedProductDetail'];
export type TrackedProductInput = Schemas['TrackedProductInput'];
export type TrackedProductUpdate = Schemas['TrackedProductUpdate'];
export type PriceUnit = TrackedProduct['unit'];
export type ProductFlag = TrackedProduct['flags'][number];
export type PriceCaptureRule = Schemas['PriceCaptureRule'];
export type PriceCaptureRuleInput = Schemas['PriceCaptureRuleInput'];
export type MatchType = PriceCaptureRule['match_type'];
export type PricePackSize = Schemas['PricePackSize'];
export type PricePoint = Schemas['PricePoint'];
export type PointKind = PricePoint['kind'];
export type PointSource = PricePoint['source'];
export type PricePointInput = Schemas['PricePointInput'];
export type PricePointUpdate = Schemas['PricePointUpdate'];
export type PricePointResult = Schemas['PricePointResult'];
export type PriceExactAmount = Schemas['PriceExactAmount'];
export type PriceRatio = Schemas['PriceRatio'];
export type UsualPrice = Schemas['UsualPrice'];
export type PricePackChange = Schemas['PricePackChange'];
export type CheapestStore = Schemas['CheapestStore'];
export type PriceChange = Schemas['PriceChange'];
export type PriceStoreSeries = Schemas['PriceStoreSeries'];
export type PriceStore = Schemas['PriceStore'];
export type LatestPrice = Schemas['LatestPrice'];
export type MyInflation = Schemas['MyInflation'];
export type InflationCurrency = Schemas['InflationCurrency'];
export type InflationRow = Schemas['InflationRow'];
export type InflationBenchmark = Schemas['InflationBenchmark'];
export type InflationBenchmarkInput = Schemas['InflationBenchmarkInput'];
export type InflationSnapshot = Schemas['InflationSnapshot'];
export type NotInBasketReason = Schemas['InflationNotInBasket']['reason'];
export type PriceReceiptSuggestions = Schemas['PriceReceiptSuggestions'];
export type ReceiptSuggestionLine = Schemas['ReceiptSuggestionLine'];
export type ReceiptSuggestedProduct = Schemas['ReceiptSuggestedProduct'];
export type ReceiptPricePointInput = Schemas['ReceiptPricePointInput'];
export type ReceiptPricePointsResult = Schemas['ReceiptPricePointsResult'];
export type ReceiptTrackPrefill = Schemas['ReceiptTrackPrefill'];
export type FuelVehicle = Schemas['FuelVehicle'];
export type VehicleFuel = Schemas['VehicleFuel'];
export type FuelMileageSegment = Schemas['FuelMileageSegment'];
export type FuelFillInput = Schemas['FuelFillInput'];
export type FuelFillResult = Schemas['FuelFillResult'];
export type PriceBookSettings = Schemas['PriceBookSettings'];
export type PriceBookSettingsInput = Schemas['PriceBookSettingsInput'];
/** An expense to add to a product's history ("Add to Price Book"). */
export type PriceBookTransaction = Schemas['TransactionDTO'];

type ListQuery = NonNullable<operations['price-book-products-list']['parameters']['query']>;
export type ProductStatusFilter = Exclude<NonNullable<ListQuery['status']>, ''>;

/** The list screen's filters (the search text stays on the screen, never in the URL). */
export interface ProductListQuery {
  status: ProductStatusFilter;
  /** Only fuel products, none, or both. */
  fuel: 'true' | 'false' | '';
  q: string;
}
