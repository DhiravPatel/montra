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
import { thinkTwiceKeys } from './keys';
import type {
  FriendProfile,
  PlanGoal,
  WishlistBuddyAnswer,
  WishlistBuddyAskInput,
  WishlistBuddyRequest,
  WishlistCategoryWaitInput,
  WishlistDecision,
  WishlistItem,
  WishlistItemDetail,
  WishlistItemInput,
  WishlistItemPatch,
  WishlistPurchaseInput,
  WishlistPurchaseMatch,
  WishlistReviewAnswer,
  WishlistSettings,
  WishlistSettingsInput,
  WishlistStats,
  WishlistSummary,
  WishlistTab,
  WishlistWaitPreview,
} from './types';

export interface ItemPage {
  items: WishlistItem[];
  /** meta.next_cursor when more items follow; null on the last page. */
  nextCursor: string | null;
}

export interface WaitPreviewQuery {
  /** Canonical decimal price (already validated). */
  price: string;
  currency: string;
  categoryId: string;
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

/**
 * Think Twice (spec §4): the cooling-off wishlist. Every action carries the
 * version the screen showed, so a change made elsewhere answers 409
 * VERSION_CONFLICT instead of acting on an item the person has not seen.
 * Links are never fetched by the client or the server.
 */
export const thinkTwiceApi = {
  list: async (tab: WishlistTab, cursor: string, signal?: AbortSignal): Promise<ItemPage> => {
    const envelope = await apiEnvelope(
      api.GET('/think-twice/items', {
        params: { query: { tab, ...(cursor ? { cursor } : {}) } },
        ...signalOption(signal),
      }),
    );
    return { items: envelope.data, nextCursor: envelope.meta.next_cursor || null };
  },
  /** A retry with the same key replays the first result instead of adding the item twice. */
  create: (body: WishlistItemInput, key: string): Promise<WishlistItemDetail> =>
    apiData(api.POST('/think-twice/items', { params: { header: idempotent(key) }, body })),
  get: (id: string, signal?: AbortSignal): Promise<WishlistItemDetail> =>
    apiData(api.GET('/think-twice/items/{id}', { ...path(id), ...signalOption(signal) })),
  /** Only the fields sent change; a new price is kept in the price history. */
  update: (id: string, body: WishlistItemPatch): Promise<WishlistItemDetail> =>
    apiData(api.PATCH('/think-twice/items/{id}', { ...path(id), body })),
  /** Removed items count nowhere (their history is kept). */
  remove: (id: string, version: number): Promise<WishlistItemDetail> =>
    apiData(
      api.DELETE('/think-twice/items/{id}', { params: { path: { id }, query: { version } } }),
    ),
  decision: (id: string, signal?: AbortSignal): Promise<WishlistDecision> =>
    apiData(api.GET('/think-twice/items/{id}/decision', { ...path(id), ...signalOption(signal) })),
  /** While waiting this needs confirmImpulse (buy now anyway: marked impulse). */
  buy: (id: string, version: number, confirmImpulse: boolean): Promise<WishlistItemDetail> =>
    apiData(
      api.POST('/think-twice/items/{id}/buy', {
        ...path(id),
        body: { version, ...(confirmImpulse ? { confirm_impulse: true } : {}) },
      }),
    ),
  /** The price now goes to Kept; with a goal, a planned (never recorded) contribution. */
  skip: (id: string, version: number, goalId: string | null): Promise<WishlistItemDetail> =>
    apiData(
      api.POST('/think-twice/items/{id}/skip', {
        ...path(id),
        body: { version, ...(goalId ? { goal_id: goalId } : {}) },
      }),
    ),
  plan: (id: string, version: number, goalId: string): Promise<WishlistItemDetail> =>
    apiData(
      api.POST('/think-twice/items/{id}/plan', { ...path(id), body: { version, goal_id: goalId } }),
    ),
  /** Back to the decision; the amount leaves Kept and a still-planned contribution is voided. */
  reopen: (id: string, version: number): Promise<WishlistItemDetail> =>
    apiData(api.POST('/think-twice/items/{id}/reopen', { ...path(id), body: { version } })),
  /** A new wait counted from now; shorter than the rule needs confirmShorter. */
  wait: (
    id: string,
    version: number,
    waitHours: number,
    confirmShorter: boolean,
  ): Promise<WishlistItemDetail> =>
    apiData(
      api.POST('/think-twice/items/{id}/wait', {
        ...path(id),
        body: {
          version,
          wait_hours: waitHours,
          ...(confirmShorter ? { confirm_shorter_wait: true } : {}),
        },
      }),
    ),
  review: (
    id: string,
    version: number,
    answer: WishlistReviewAnswer,
    note: string,
  ): Promise<WishlistItemDetail> =>
    apiData(
      api.POST('/think-twice/items/{id}/review', {
        ...path(id),
        body: { version, answer, ...(note ? { note } : {}) },
      }),
    ),
  purchaseMatches: (id: string, signal?: AbortSignal): Promise<WishlistPurchaseMatch[]> =>
    apiData(
      api.GET('/think-twice/items/{id}/purchase-matches', { ...path(id), ...signalOption(signal) }),
    ),
  link: (id: string, version: number, transactionId: string): Promise<WishlistItemDetail> =>
    apiData(
      api.POST('/think-twice/items/{id}/link', {
        ...path(id),
        body: { version, transaction_id: transactionId },
      }),
    ),
  unlink: (id: string, version: number): Promise<WishlistItemDetail> =>
    apiData(api.POST('/think-twice/items/{id}/unlink', { ...path(id), body: { version } })),
  /** Creates the expense and links it; a retry with the same key replays the first result. */
  recordPurchase: (
    id: string,
    body: WishlistPurchaseInput,
    key: string,
  ): Promise<WishlistItemDetail> =>
    apiData(
      api.POST('/think-twice/items/{id}/purchase', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  askBuddy: (id: string, body: WishlistBuddyAskInput): Promise<WishlistItemDetail> =>
    apiData(api.POST('/think-twice/items/{id}/buddy', { ...path(id), body })),
  /**
   * "Share my decision with {buddy}": they then see only waiting, bought or
   * skipped on their request, nothing else; false hides it again (404 when
   * nobody was asked).
   */
  shareDecision: (id: string, version: number, share: boolean): Promise<WishlistItemDetail> =>
    apiData(
      api.PUT('/think-twice/items/{id}/buddy/share-decision', {
        ...path(id),
        body: { version, share_decision: share },
      }),
    ),
  withdrawBuddy: (id: string, version: number): Promise<WishlistItemDetail> =>
    apiData(
      api.DELETE('/think-twice/items/{id}/buddy', { params: { path: { id }, query: { version } } }),
    ),
  buddyRequests: (signal?: AbortSignal): Promise<WishlistBuddyRequest[]> =>
    apiData(api.GET('/think-twice/buddy-requests', signalOption(signal))),
  buddyRequest: (id: string, signal?: AbortSignal): Promise<WishlistBuddyRequest> =>
    apiData(api.GET('/think-twice/buddy-requests/{id}', { ...path(id), ...signalOption(signal) })),
  answerBuddy: (
    id: string,
    version: number,
    answer: WishlistBuddyAnswer,
    comment: string,
  ): Promise<WishlistBuddyRequest> =>
    apiData(
      api.POST('/think-twice/buddy-requests/{id}/answer', {
        ...path(id),
        body: { version, answer, ...(comment ? { comment } : {}) },
      }),
    ),
  settings: (signal?: AbortSignal): Promise<WishlistSettings> =>
    apiData(api.GET('/think-twice/settings', signalOption(signal))),
  updateSettings: (body: WishlistSettingsInput): Promise<WishlistSettings> =>
    apiData(api.PUT('/think-twice/settings', { body })),
  setCategoryWait: (
    categoryId: string,
    body: WishlistCategoryWaitInput,
  ): Promise<WishlistSettings> =>
    apiData(
      api.PUT('/think-twice/settings/category-waits/{categoryId}', {
        params: { path: { categoryId } },
        body,
      }),
    ),
  deleteCategoryWait: (categoryId: string): Promise<WishlistSettings> =>
    apiData(
      api.DELETE('/think-twice/settings/category-waits/{categoryId}', {
        params: { path: { categoryId } },
      }),
    ),
  waitPreview: (query: WaitPreviewQuery, signal?: AbortSignal): Promise<WishlistWaitPreview> =>
    apiData(
      api.GET('/think-twice/wait-preview', {
        params: {
          query: {
            price: query.price,
            currency: query.currency,
            ...(query.categoryId ? { category_id: query.categoryId } : {}),
          },
        },
        ...signalOption(signal),
      }),
    ),
  stats: (signal?: AbortSignal): Promise<WishlistStats> =>
    apiData(api.GET('/think-twice/stats', signalOption(signal))),
  summary: (signal?: AbortSignal): Promise<WishlistSummary> =>
    apiData(api.GET('/think-twice/summary', signalOption(signal))),
  /** Your friends: the people you can ask for an opinion. */
  friends: (signal?: AbortSignal): Promise<FriendProfile[]> =>
    apiData(api.GET('/connections', signalOption(signal))),
  /** Active goals (planning is limited to goals you can contribute to, in the item currency). */
  goals: (signal?: AbortSignal): Promise<PlanGoal[]> =>
    apiData(
      api.GET('/goals', { params: { query: { status: 'active' } }, ...signalOption(signal) }),
    ),
};

/** After a write: show the new item at once and refresh everything derived from it. */
export function afterItemWrite(queryClient: QueryClient, item: WishlistItemDetail): void {
  queryClient.setQueryData(thinkTwiceKeys.item(item.id), item);
  void invalidateFinance(queryClient);
}

export function useItems(tab: WishlistTab) {
  return useInfiniteQuery({
    queryKey: thinkTwiceKeys.list(tab),
    queryFn: ({ pageParam, signal }) => thinkTwiceApi.list(tab, pageParam, signal),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
}

export function useItem(id: string) {
  return useQuery({
    queryKey: thinkTwiceKeys.item(id),
    queryFn: ({ signal }) => thinkTwiceApi.get(id, signal),
    enabled: Boolean(id),
  });
}

export function useDecision(id: string) {
  return useQuery({
    queryKey: thinkTwiceKeys.decision(id),
    queryFn: ({ signal }) => thinkTwiceApi.decision(id, signal),
    enabled: Boolean(id),
  });
}

export function usePurchaseMatches(id: string, enabled: boolean) {
  return useQuery({
    queryKey: thinkTwiceKeys.matches(id),
    queryFn: ({ signal }) => thinkTwiceApi.purchaseMatches(id, signal),
    enabled: enabled && Boolean(id),
  });
}

/** The rule's wait for a price, live while the person types (null query: nothing to ask). */
export function useWaitPreview(query: WaitPreviewQuery | null) {
  return useQuery({
    queryKey: thinkTwiceKeys.preview(query ?? {}),
    queryFn: query ? ({ signal }) => thinkTwiceApi.waitPreview(query, signal) : skipToken,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });
}

export function useThinkTwiceSettings() {
  return useQuery({
    queryKey: thinkTwiceKeys.settings(),
    queryFn: ({ signal }) => thinkTwiceApi.settings(signal),
  });
}

export function useThinkTwiceStats() {
  return useQuery({
    queryKey: thinkTwiceKeys.stats(),
    queryFn: ({ signal }) => thinkTwiceApi.stats(signal),
  });
}

export function useBuddyRequests() {
  return useQuery({
    queryKey: thinkTwiceKeys.buddyRequests(),
    queryFn: ({ signal }) => thinkTwiceApi.buddyRequests(signal),
  });
}

export function useBuddyRequest(id: string) {
  return useQuery({
    queryKey: thinkTwiceKeys.buddyRequest(id),
    queryFn: ({ signal }) => thinkTwiceApi.buddyRequest(id, signal),
    enabled: Boolean(id),
  });
}

export function useFriends(enabled = true) {
  return useQuery({
    queryKey: thinkTwiceKeys.friends(),
    queryFn: ({ signal }) => thinkTwiceApi.friends(signal),
    enabled,
    staleTime: 60_000,
  });
}

export function usePlanGoals(enabled = true) {
  return useQuery({
    queryKey: thinkTwiceKeys.goals(),
    queryFn: ({ signal }) => thinkTwiceApi.goals(signal),
    enabled,
  });
}

/** The item's photo through a short-lived signed link (kept in memory as a data: URL). */
export function useItemPhoto(fileId: string | undefined, variant: 'thumb' | 'preview') {
  return useQuery({
    queryKey: [...thinkTwiceKeys.photo(fileId ?? ''), variant],
    queryFn: ({ signal }) => loadFilePreview(fileId ?? '', signal, variant),
    enabled: Boolean(fileId),
    staleTime: 5 * 60_000,
  });
}

/** Ready to decide, waiting and kept this month (shared with the dashboard widget). */
export function useThinkTwiceSummary() {
  return useQuery({
    queryKey: thinkTwiceKeys.summary(),
    queryFn: ({ signal }) => thinkTwiceApi.summary(signal),
  });
}
