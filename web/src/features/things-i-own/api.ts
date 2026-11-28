import {
  keepPreviousData,
  type QueryClient,
  skipToken,
  useInfiniteQuery,
  useQuery,
} from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData, apiEnvelope } from '@/shared/api/request';
import { loadFilePreview } from '@/shared/files/preview';
import { invalidateFinance } from '@/shared/finance/keys';
import { ownedKeys } from './keys';
import type {
  FileAccess,
  Inventory,
  InventoryExport,
  InventoryExportInput,
  InventoryGroupBy,
  InventoryValuation,
  OwnedCheckInInput,
  OwnedClaimInput,
  OwnedClaimPack,
  OwnedClaimPackInput,
  OwnedClaimPatch,
  OwnedCoverageWrite,
  OwnedDocumentInput,
  OwnedEndInput,
  OwnedGift,
  OwnedItem,
  OwnedItemDetail,
  OwnedItemInput,
  OwnedItemPatch,
  OwnedItemPrefill,
  OwnedListQuery,
  OwnedReadingInput,
  OwnedReplacementInput,
  OwnedScheduleWrite,
  OwnedServiceInput,
  OwnedSourceRef,
  OwnershipSettings,
  OwnershipSettingsInput,
  OwnershipSummary,
  RegretAnswer,
} from './types';

export interface ItemPage {
  items: OwnedItem[];
  /** meta.next_cursor when more items follow; null on the last page. */
  nextCursor: string | null;
}

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function path(id: string) {
  return { params: { path: { id } } };
}

function idempotent(key: string) {
  return { 'Idempotency-Key': key };
}

function sourceQuery(source: OwnedSourceRef) {
  switch (source.kind) {
    case 'transaction':
      return { transaction_id: source.id };
    case 'receipt':
      return { receipt_id: source.id };
    case 'wishlist':
      return { wishlist_item_id: source.id };
  }
}

/**
 * Things I Own (spec §5). Every change to an item carries the version the
 * screen showed, so a change made elsewhere answers 409 VERSION_CONFLICT
 * instead of acting on an item the person has not seen. Files are read
 * through short-lived signed links only (no public links).
 */
export const ownedApi = {
  list: async (query: OwnedListQuery, cursor: string, signal?: AbortSignal): Promise<ItemPage> => {
    const envelope = await apiEnvelope(
      api.GET('/owned-items', {
        params: {
          query: {
            filter: query.filter,
            ...(query.room ? { room: query.room } : {}),
            ...(query.categoryId ? { category_id: query.categoryId } : {}),
            ...(query.q ? { q: query.q } : {}),
            ...(cursor ? { cursor } : {}),
          },
        },
        ...signalOption(signal),
      }),
    );
    return { items: envelope.data, nextCursor: envelope.meta.next_cursor || null };
  },
  /** Items that are owned right now (the Lend & Borrow picker uses the same request). */
  owned: (signal?: AbortSignal): Promise<OwnedItem[]> =>
    apiData(
      api.GET('/owned-items', {
        params: { query: { status: 'owned', limit: 100 } },
        ...signalOption(signal),
      }),
    ),
  /**
   * Every item that is owned, lent or in repair (the accessory pickers),
   * page by page: fair use is 1,000 items, so at most five pages of 200.
   */
  activeItems: async (signal?: AbortSignal): Promise<OwnedItem[]> => {
    const items: OwnedItem[] = [];
    let cursor = '';
    for (let page = 0; page < 5; page += 1) {
      const envelope = await apiEnvelope(
        api.GET('/owned-items', {
          params: { query: { filter: 'active', limit: 200, ...(cursor ? { cursor } : {}) } },
          ...signalOption(signal),
        }),
      );
      items.push(...envelope.data);
      cursor = envelope.meta.next_cursor || '';
      if (!cursor) break;
    }
    return items;
  },
  prefill: (source: OwnedSourceRef, signal?: AbortSignal): Promise<OwnedItemPrefill> =>
    apiData(
      api.GET('/owned-items/prefill', {
        params: { query: sourceQuery(source) },
        ...signalOption(signal),
      }),
    ),
  /** A retry with the same key replays the first result instead of adding the item twice. */
  create: (body: OwnedItemInput, key: string): Promise<OwnedItemDetail> =>
    apiData(api.POST('/owned-items', { params: { header: idempotent(key) }, body })),
  get: (id: string, signal?: AbortSignal): Promise<OwnedItemDetail> =>
    apiData(api.GET('/owned-items/{id}', { ...path(id), ...signalOption(signal) })),
  /** Only the fields sent change; `clear` removes optional fields. */
  update: (id: string, body: OwnedItemPatch): Promise<OwnedItemDetail> =>
    apiData(api.PATCH('/owned-items/{id}', { ...path(id), body })),
  rooms: (signal?: AbortSignal): Promise<string[]> =>
    apiData(api.GET('/owned-items/rooms', signalOption(signal))),
  repair: (id: string, version: number): Promise<OwnedItemDetail> =>
    apiData(api.POST('/owned-items/{id}/repair', { ...path(id), body: { version } })),
  back: (id: string, version: number): Promise<OwnedItemDetail> =>
    apiData(api.POST('/owned-items/{id}/back', { ...path(id), body: { version } })),
  end: (id: string, body: OwnedEndInput, key: string): Promise<OwnedItemDetail> =>
    apiData(
      api.POST('/owned-items/{id}/end', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  /** The gift an item given away was recorded as (your own Gift Register). */
  gift: (id: string, signal?: AbortSignal): Promise<OwnedGift> =>
    apiData(api.GET('/gift-register/gifts/{id}', { ...path(id), ...signalOption(signal) })),
  addCoverage: (id: string, body: OwnedCoverageWrite): Promise<OwnedItemDetail> =>
    apiData(api.POST('/owned-items/{id}/coverages', { ...path(id), body })),
  updateCoverage: (
    id: string,
    coverageId: string,
    body: OwnedCoverageWrite,
  ): Promise<OwnedItemDetail> =>
    apiData(
      api.PUT('/owned-items/{id}/coverages/{coverage_id}', {
        params: { path: { id, coverage_id: coverageId } },
        body,
      }),
    ),
  removeCoverage: (id: string, coverageId: string, version: number): Promise<OwnedItemDetail> =>
    apiData(
      api.DELETE('/owned-items/{id}/coverages/{coverage_id}', {
        params: { path: { id, coverage_id: coverageId }, query: { version } },
      }),
    ),
  addDocument: (
    id: string,
    version: number,
    document: OwnedDocumentInput,
  ): Promise<OwnedItemDetail> =>
    apiData(
      api.POST('/owned-items/{id}/documents', { ...path(id), body: { version, ...document } }),
    ),
  removeDocument: (id: string, fileId: string, version: number): Promise<OwnedItemDetail> =>
    apiData(
      api.DELETE('/owned-items/{id}/documents/{file_id}', {
        params: { path: { id, file_id: fileId }, query: { version } },
      }),
    ),
  addSchedule: (id: string, body: OwnedScheduleWrite): Promise<OwnedItemDetail> =>
    apiData(api.POST('/owned-items/{id}/schedules', { ...path(id), body })),
  updateSchedule: (
    id: string,
    scheduleId: string,
    body: OwnedScheduleWrite,
  ): Promise<OwnedItemDetail> =>
    apiData(
      api.PUT('/owned-items/{id}/schedules/{schedule_id}', {
        params: { path: { id, schedule_id: scheduleId } },
        body,
      }),
    ),
  removeSchedule: (id: string, scheduleId: string, version: number): Promise<OwnedItemDetail> =>
    apiData(
      api.DELETE('/owned-items/{id}/schedules/{schedule_id}', {
        params: { path: { id, schedule_id: scheduleId }, query: { version } },
      }),
    ),
  addService: (id: string, body: OwnedServiceInput, key: string): Promise<OwnedItemDetail> =>
    apiData(
      api.POST('/owned-items/{id}/services', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  voidService: (id: string, serviceId: string, version: number): Promise<OwnedItemDetail> =>
    apiData(
      api.POST('/owned-items/{id}/services/{service_id}/void', {
        params: { path: { id, service_id: serviceId } },
        body: { version },
      }),
    ),
  addReading: (id: string, body: OwnedReadingInput, key: string): Promise<OwnedItemDetail> =>
    apiData(
      api.POST('/owned-items/{id}/readings', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  /** "Used it": a check-in for cost per use (no version: check-ins never conflict). */
  checkIn: (id: string, body: OwnedCheckInInput, key: string): Promise<OwnedItemDetail> =>
    apiData(
      api.POST('/owned-items/{id}/check-ins', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  removeUsage: (id: string, usageId: string, version: number): Promise<OwnedItemDetail> =>
    apiData(
      api.DELETE('/owned-items/{id}/usage/{usage_id}', {
        params: { path: { id, usage_id: usageId }, query: { version } },
      }),
    ),
  openClaim: (id: string, body: OwnedClaimInput): Promise<OwnedItemDetail> =>
    apiData(api.POST('/owned-items/{id}/claims', { ...path(id), body })),
  updateClaim: (id: string, claimId: string, body: OwnedClaimPatch): Promise<OwnedItemDetail> =>
    apiData(
      api.PATCH('/owned-items/{id}/claims/{claim_id}', {
        params: { path: { id, claim_id: claimId } },
        body,
      }),
    ),
  /** Answers the NEW item (the replaced one ends as discarded). */
  replace: (
    id: string,
    claimId: string,
    body: OwnedReplacementInput,
    key: string,
  ): Promise<OwnedItemDetail> =>
    apiData(
      api.POST('/owned-items/{id}/claims/{claim_id}/replacement', {
        params: { path: { id, claim_id: claimId }, header: idempotent(key) },
        body,
      }),
    ),
  /** The pack has no link: download it through packAccess. */
  createPack: (id: string, body: OwnedClaimPackInput, key: string): Promise<OwnedClaimPack> =>
    apiData(
      api.POST('/owned-items/{id}/claim-packs', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  /** A short-lived signed link for you only (410 once the pack expired). */
  packAccess: (id: string, packId: string): Promise<FileAccess> =>
    apiData(
      api.POST('/owned-items/{id}/claim-packs/{pack_id}/access', {
        params: { path: { id, pack_id: packId } },
      }),
    ),
  inventory: (
    groupBy: InventoryGroupBy,
    valuation: InventoryValuation,
    signal?: AbortSignal,
  ): Promise<Inventory> =>
    apiData(
      api.GET('/owned-items/inventory', {
        params: { query: { group_by: groupBy, valuation } },
        ...signalOption(signal),
      }),
    ),
  exportInventory: (body: InventoryExportInput, key: string): Promise<InventoryExport> =>
    apiData(
      api.POST('/owned-items/inventory/exports', { params: { header: idempotent(key) }, body }),
    ),
  exportAccess: (fileId: string): Promise<FileAccess> =>
    apiData(
      api.POST('/owned-items/inventory/exports/{file_id}/access', {
        params: { path: { file_id: fileId } },
      }),
    ),
  /** A document's short-lived signed link (GET /files/{id}/access). */
  fileAccess: (fileId: string): Promise<FileAccess> =>
    apiData(api.GET('/files/{fileId}/access', { params: { path: { fileId } } })),
  /**
   * The Think Twice regret check, answered here for an item that came from
   * the wishlist (the same answer shows on both screens).
   */
  answerRegret: (
    wishlistItemId: string,
    version: number,
    answer: RegretAnswer,
    note: string,
  ): Promise<unknown> =>
    apiData(
      api.POST('/think-twice/items/{id}/review', {
        params: { path: { id: wishlistItemId } },
        body: { version, answer, ...(note ? { note } : {}) },
      }),
    ),
  summary: (signal?: AbortSignal): Promise<OwnershipSummary> =>
    apiData(api.GET('/owned-items/summary', signalOption(signal))),
  settings: (signal?: AbortSignal): Promise<OwnershipSettings> =>
    apiData(api.GET('/owned-items/settings', signalOption(signal))),
  updateSettings: (body: OwnershipSettingsInput): Promise<OwnershipSettings> =>
    apiData(api.PUT('/owned-items/settings', { body })),
};

/** After a write: show the new item at once and refresh everything derived from it. */
export function afterItemWrite(queryClient: QueryClient, item: OwnedItemDetail): void {
  queryClient.setQueryData(ownedKeys.item(item.id), item);
  void invalidateFinance(queryClient);
}

export function useOwnedItems(query: OwnedListQuery) {
  return useInfiniteQuery({
    queryKey: ownedKeys.list(query),
    queryFn: ({ pageParam, signal }) => ownedApi.list(query, pageParam, signal),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    placeholderData: keepPreviousData,
  });
}

/** The Gift Register gift recording an item given away (nothing to load without one). */
export function useOwnedGift(giftId: string | undefined) {
  return useQuery({
    queryKey: ownedKeys.gift(giftId ?? ''),
    queryFn: giftId ? ({ signal }) => ownedApi.gift(giftId, signal) : skipToken,
    retry: false,
  });
}

export function useOwnedItem(id: string) {
  return useQuery({
    queryKey: ownedKeys.item(id),
    queryFn: ({ signal }) => ownedApi.get(id, signal),
    enabled: Boolean(id),
  });
}

/** What a transaction, receipt or Think Twice item fills in (null: a new item by hand). */
export function usePrefill(source: OwnedSourceRef | null) {
  return useQuery({
    queryKey: ownedKeys.prefill(source),
    queryFn: source ? ({ signal }) => ownedApi.prefill(source, signal) : skipToken,
    staleTime: 0,
  });
}

/** Candidates for accessory links (loaded only where a picker is shown). */
export function useAccessoryChoices(enabled = true) {
  return useQuery({
    queryKey: ownedKeys.accessoryChoices(),
    queryFn: ({ signal }) => ownedApi.activeItems(signal),
    enabled,
  });
}

export function useRooms() {
  return useQuery({
    queryKey: ownedKeys.rooms(),
    queryFn: ({ signal }) => ownedApi.rooms(signal),
    staleTime: 60_000,
  });
}

export function useInventory(groupBy: InventoryGroupBy, valuation: InventoryValuation) {
  return useQuery({
    queryKey: ownedKeys.inventory(groupBy, valuation),
    queryFn: ({ signal }) => ownedApi.inventory(groupBy, valuation, signal),
    placeholderData: keepPreviousData,
  });
}

export function useOwnershipSettings() {
  return useQuery({
    queryKey: ownedKeys.settings(),
    queryFn: ({ signal }) => ownedApi.settings(signal),
  });
}

/** A photo or document image through a short-lived signed link (kept in memory as a data: URL). */
export function useOwnedPhoto(fileId: string | undefined, variant: 'thumb' | 'preview') {
  return useQuery({
    queryKey: ownedKeys.photo(fileId ?? '', variant),
    queryFn: ({ signal }) => loadFilePreview(fileId ?? '', signal, variant),
    enabled: Boolean(fileId),
    staleTime: 5 * 60_000,
  });
}
