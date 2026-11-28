import type { ProductListQuery } from './types';

/**
 * My Price Book query keys. They start with `finance`: prices come from
 * receipts and transactions and My inflation reads all your spending, so
 * any finance write refreshes them, and a Price Book write refreshes
 * search, insights and the Things I Own vehicle it reads km from.
 */
export const priceBookKeys = {
  all: ['finance', 'price-book'] as const,
  list: (query: ProductListQuery) => ['finance', 'price-book', 'list', query] as const,
  /** Every tracked product (pickers: receipts, transactions). */
  picker: () => ['finance', 'price-book', 'picker'] as const,
  product: (id: string) => ['finance', 'price-book', 'product', id] as const,
  /** Every point of a product, a page at a time (the product page carries the newest 200). */
  points: (id: string) => ['finance', 'price-book', 'points', id] as const,
  inflation: () => ['finance', 'price-book', 'inflation'] as const,
  snapshots: () => ['finance', 'price-book', 'snapshots'] as const,
  settings: () => ['finance', 'price-book', 'settings'] as const,
  vehicles: () => ['finance', 'price-book', 'vehicles'] as const,
  vehicleFuel: (id: string) => ['finance', 'price-book', 'vehicle', id] as const,
  receipt: (id: string) => ['finance', 'price-book', 'receipt', id] as const,
  /** The expense "Add to Price Book" reads its amount, date and merchant from. */
  transaction: (id: string) => ['finance', 'price-book', 'transaction', id] as const,
};
