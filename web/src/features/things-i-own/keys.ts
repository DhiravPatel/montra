import type { InventoryGroupBy, InventoryValuation, OwnedListQuery, OwnedSourceRef } from './types';

/**
 * Things I Own query keys. They start with `finance` (the dashboard widget
 * reads the same summary key, and items link to transactions), so any
 * finance write refreshes them and an item write that records an expense or
 * income refreshes accounts and analytics too.
 */
export const ownedKeys = {
  all: ['finance', 'things-i-own'] as const,
  list: (query: OwnedListQuery) => ['finance', 'things-i-own', 'list', query] as const,
  item: (id: string) => ['finance', 'things-i-own', 'item', id] as const,
  prefill: (source: OwnedSourceRef | null) =>
    ['finance', 'things-i-own', 'prefill', source ?? {}] as const,
  rooms: () => ['finance', 'things-i-own', 'rooms'] as const,
  /** Your active items, for the accessory pickers (versions change with every write). */
  accessoryChoices: () => ['finance', 'things-i-own', 'accessory-choices'] as const,
  inventory: (groupBy: InventoryGroupBy, valuation: InventoryValuation) =>
    ['finance', 'things-i-own', 'inventory', groupBy, valuation] as const,
  /** Same key as the dashboard widget's (features/dashboard/widgets/OwnershipWidget). */
  summary: () => ['finance', 'things-i-own', 'summary'] as const,
  settings: () => ['finance', 'things-i-own', 'settings'] as const,
  /** The Gift Register gift an item given away was recorded as. */
  gift: (id: string) => ['finance', 'things-i-own', 'gift', id] as const,
  /** Photos do not change with finance writes (kept outside `finance`). */
  photo: (fileId: string, variant: string) => ['things-i-own', 'photo', fileId, variant] as const,
};
