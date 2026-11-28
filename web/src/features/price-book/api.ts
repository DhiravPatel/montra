import {
  keepPreviousData,
  type QueryClient,
  useInfiniteQuery,
  useQuery,
} from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData, apiEnvelope } from '@/shared/api/request';
import { invalidateFinance } from '@/shared/finance/keys';
import { priceBookKeys } from './keys';
import type {
  FuelFillInput,
  FuelFillResult,
  FuelVehicle,
  InflationBenchmark,
  InflationBenchmarkInput,
  InflationSnapshot,
  MyInflation,
  PriceBookSettings,
  PriceBookSettingsInput,
  PriceBookTransaction,
  PricePoint,
  PricePointInput,
  PricePointResult,
  PricePointUpdate,
  PriceReceiptSuggestions,
  ProductListQuery,
  ReceiptPricePointInput,
  ReceiptPricePointsResult,
  TrackedProduct,
  TrackedProductDetail,
  TrackedProductInput,
  TrackedProductUpdate,
  VehicleFuel,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function path(id: string) {
  return { params: { path: { id } } };
}

function idempotent(key: string) {
  return { 'Idempotency-Key': key };
}

/**
 * My Price Book (spec §6). Every change carries the version the screen
 * showed, so a change made elsewhere answers 409 VERSION_CONFLICT instead
 * of acting on a record the person has not seen. Creates carry an
 * Idempotency-Key so a retry never adds a price twice. Every number comes
 * from the server exactly (per-unit prices with their numerator and
 * denominator); the client never does money arithmetic.
 */
export const priceBookApi = {
  list: (query: ProductListQuery, signal?: AbortSignal): Promise<TrackedProduct[]> =>
    apiData(
      api.GET('/price-book/products', {
        params: {
          query: {
            status: query.status,
            ...(query.fuel ? { fuel: query.fuel } : {}),
            ...(query.q ? { q: query.q } : {}),
          },
        },
        ...signalOption(signal),
      }),
    ),
  create: (body: TrackedProductInput, key: string): Promise<TrackedProductDetail> =>
    apiData(api.POST('/price-book/products', { params: { header: idempotent(key) }, body })),
  /** Every point of a product, newest first, a page of 200 at a time (`meta.next_cursor`). */
  points: async (
    id: string,
    cursor: string | null,
    signal?: AbortSignal,
  ): Promise<{ items: PricePoint[]; nextCursor: string | null }> => {
    const envelope = await apiEnvelope(
      api.GET('/price-book/products/{id}/points', {
        params: { path: { id }, query: { limit: 200, ...(cursor ? { cursor } : {}) } },
        ...signalOption(signal),
      }),
    );
    return { items: envelope.data, nextCursor: envelope.meta.next_cursor ?? null };
  },
  get: (id: string, signal?: AbortSignal): Promise<TrackedProductDetail> =>
    apiData(api.GET('/price-book/products/{id}', { ...path(id), ...signalOption(signal) })),
  /** Replaces the fields and the auto-capture rules. */
  update: (id: string, body: TrackedProductUpdate): Promise<TrackedProductDetail> =>
    apiData(api.PUT('/price-book/products/{id}', { ...path(id), body })),
  archive: (id: string, version: number): Promise<TrackedProductDetail> =>
    apiData(api.POST('/price-book/products/{id}/archive', { ...path(id), body: { version } })),
  restore: (id: string, version: number): Promise<TrackedProductDetail> =>
    apiData(api.POST('/price-book/products/{id}/restore', { ...path(id), body: { version } })),
  addPoint: (id: string, body: PricePointInput, key: string): Promise<PricePointResult> =>
    apiData(
      api.POST('/price-book/products/{id}/points', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  addFuelFill: (id: string, body: FuelFillInput, key: string): Promise<FuelFillResult> =>
    apiData(
      api.POST('/price-book/products/{id}/fuel-fills', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  updatePoint: (id: string, body: PricePointUpdate): Promise<PricePointResult> =>
    apiData(api.PATCH('/price-book/points/{id}', { ...path(id), body })),
  /** Removes a price entered by mistake; answers the product. */
  deletePoint: (id: string, version: number): Promise<TrackedProductDetail> =>
    apiData(
      api.DELETE('/price-book/points/{id}', {
        params: { path: { id }, query: { version } },
      }),
    ),
  receiptSuggestions: (receiptId: string, signal?: AbortSignal): Promise<PriceReceiptSuggestions> =>
    apiData(
      api.GET('/price-book/receipts/{id}/suggestions', {
        ...path(receiptId),
        ...signalOption(signal),
      }),
    ),
  addReceiptPoints: (
    receiptId: string,
    items: ReceiptPricePointInput[],
    key: string,
  ): Promise<ReceiptPricePointsResult> =>
    apiData(
      api.POST('/price-book/receipts/{id}/points', {
        params: { path: { id: receiptId }, header: idempotent(key) },
        body: { items },
      }),
    ),
  inflation: (signal?: AbortSignal): Promise<MyInflation> =>
    apiData(api.GET('/price-book/inflation', signalOption(signal))),
  setBenchmark: (currency: string, body: InflationBenchmarkInput): Promise<InflationBenchmark> =>
    apiData(
      api.PUT('/price-book/inflation/benchmarks/{currency}', {
        params: { path: { currency } },
        body,
      }),
    ),
  deleteBenchmark: (currency: string, version: number): Promise<unknown> =>
    apiData(
      api.DELETE('/price-book/inflation/benchmarks/{currency}', {
        params: { path: { currency }, query: { version } },
      }),
    ),
  snapshots: (signal?: AbortSignal): Promise<InflationSnapshot[]> =>
    apiData(api.GET('/price-book/inflation/snapshots', signalOption(signal))),
  saveSnapshot: (currency: string, key: string): Promise<InflationSnapshot> =>
    apiData(
      api.POST('/price-book/inflation/snapshots', {
        params: { header: idempotent(key) },
        body: { currency },
      }),
    ),
  settings: (signal?: AbortSignal): Promise<PriceBookSettings> =>
    apiData(api.GET('/price-book/settings', signalOption(signal))),
  updateSettings: (body: PriceBookSettingsInput): Promise<PriceBookSettings> =>
    apiData(api.PUT('/price-book/settings', { body })),
  vehicles: (signal?: AbortSignal): Promise<FuelVehicle[]> =>
    apiData(api.GET('/price-book/vehicles', signalOption(signal))),
  vehicleFuel: (id: string, signal?: AbortSignal): Promise<VehicleFuel> =>
    apiData(api.GET('/price-book/vehicles/{id}/fuel', { ...path(id), ...signalOption(signal) })),
  /** The expense "Add to Price Book" takes its amount, date and merchant from. */
  transaction: (id: string, signal?: AbortSignal): Promise<PriceBookTransaction> =>
    apiData(api.GET('/transactions/{id}', { ...path(id), ...signalOption(signal) })),
};

/** After a write: show the new product at once and refresh everything derived from it. */
export function afterProductWrite(queryClient: QueryClient, product: TrackedProductDetail): void {
  queryClient.setQueryData(priceBookKeys.product(product.id), product);
  void invalidateFinance(queryClient);
}

export function useProducts(query: ProductListQuery) {
  return useQuery({
    queryKey: priceBookKeys.list(query),
    queryFn: ({ signal }) => priceBookApi.list(query, signal),
    placeholderData: keepPreviousData,
  });
}

/** Active products to pick from (receipts and transactions). */
export function usePickerProducts() {
  return useQuery({
    queryKey: priceBookKeys.picker(),
    queryFn: ({ signal }) => priceBookApi.list({ status: 'active', fuel: '', q: '' }, signal),
  });
}

export function useProduct(id: string) {
  return useQuery({
    queryKey: priceBookKeys.product(id),
    queryFn: ({ signal }) => priceBookApi.get(id, signal),
    enabled: Boolean(id),
  });
}

export function useInflation() {
  return useQuery({
    queryKey: priceBookKeys.inflation(),
    queryFn: ({ signal }) => priceBookApi.inflation(signal),
  });
}

export function useSnapshots() {
  return useQuery({
    queryKey: priceBookKeys.snapshots(),
    queryFn: ({ signal }) => priceBookApi.snapshots(signal),
  });
}

export function usePriceBookSettings() {
  return useQuery({
    queryKey: priceBookKeys.settings(),
    queryFn: ({ signal }) => priceBookApi.settings(signal),
  });
}

export function useVehicles(enabled = true) {
  return useQuery({
    queryKey: priceBookKeys.vehicles(),
    queryFn: ({ signal }) => priceBookApi.vehicles(signal),
    enabled,
  });
}

export function useVehicleFuel(id: string) {
  return useQuery({
    queryKey: priceBookKeys.vehicleFuel(id),
    queryFn: ({ signal }) => priceBookApi.vehicleFuel(id, signal),
    enabled: Boolean(id),
  });
}

export function useReceiptSuggestions(receiptId: string) {
  return useQuery({
    queryKey: priceBookKeys.receipt(receiptId),
    queryFn: ({ signal }) => priceBookApi.receiptSuggestions(receiptId, signal),
    enabled: Boolean(receiptId),
  });
}

export function usePriceBookTransaction(id: string) {
  return useQuery({
    queryKey: priceBookKeys.transaction(id),
    queryFn: ({ signal }) => priceBookApi.transaction(id, signal),
    enabled: Boolean(id),
  });
}

/**
 * Every point of a product, loaded only when the person asks for more than
 * the newest 200 the product page carries.
 */
export function useAllProductPoints(id: string, enabled: boolean) {
  return useInfiniteQuery({
    queryKey: priceBookKeys.points(id),
    queryFn: ({ pageParam, signal }) => priceBookApi.points(id, pageParam, signal),
    initialPageParam: null as string | null,
    getNextPageParam: (page) => page.nextCursor,
    enabled,
  });
}
