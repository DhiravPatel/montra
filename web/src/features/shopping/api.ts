import {
  keepPreviousData,
  type QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { shoppingKeys } from './keys';
import type {
  ListFilter,
  ShoppingBudget,
  ShoppingFinishInput,
  ShoppingItemInput,
  ShoppingItemPatch,
  ShoppingList,
  ShoppingListDetail,
  ShoppingListInput,
  ShoppingListPatch,
  ShoppingSuggestions,
  ShoppingTickResult,
  StatusAction,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function listPath(id: string) {
  return { path: { id } };
}

function itemPath(id: string, itemId: string) {
  return { path: { id, itemId } };
}

/** How often an open list asks for other people's changes (no websockets). */
export const POLL_MS = 10_000;

/**
 * Shopping Lists (WAVE4 §4). Every edit carries the version the screen
 * showed (409 VERSION_CONFLICT: reload and re-apply); creates carry an
 * Idempotency-Key; ticks are small idempotent calls that touch one item, so
 * two people ticking at once never lose each other's ticks. The client
 * never adds money: every total comes from the server.
 */
export const shoppingApi = {
  lists: (filter: ListFilter, signal?: AbortSignal): Promise<ShoppingList[]> =>
    apiData(
      api.GET('/shopping/lists', {
        params: { query: { status: filter } },
        ...signalOption(signal),
      }),
    ),
  usuals: (signal?: AbortSignal): Promise<ShoppingList[]> =>
    apiData(
      api.GET('/shopping/lists', {
        params: { query: { status: 'all', usuals: 'true' } },
        ...signalOption(signal),
      }),
    ),
  get: (id: string, signal?: AbortSignal): Promise<ShoppingListDetail> =>
    apiData(api.GET('/shopping/lists/{id}', { params: listPath(id), ...signalOption(signal) })),
  create: (body: ShoppingListInput, key: string): Promise<ShoppingListDetail> =>
    apiData(api.POST('/shopping/lists', { params: { header: { 'Idempotency-Key': key } }, body })),
  update: (id: string, body: ShoppingListPatch): Promise<ShoppingListDetail> =>
    apiData(api.PATCH('/shopping/lists/{id}', { params: listPath(id), body })),
  remove: (id: string) => apiData(api.DELETE('/shopping/lists/{id}', { params: listPath(id) })),
  status: (id: string, action: StatusAction, version: number): Promise<ShoppingListDetail> => {
    const body = { version };
    const params = listPath(id);
    switch (action) {
      case 'start':
        return apiData(api.POST('/shopping/lists/{id}/start', { params, body }));
      case 'reopen':
        return apiData(api.POST('/shopping/lists/{id}/reopen', { params, body }));
      case 'archive':
        return apiData(api.POST('/shopping/lists/{id}/archive', { params, body }));
      case 'restore':
        return apiData(api.POST('/shopping/lists/{id}/restore', { params, body }));
    }
  },
  finish: (id: string, body: ShoppingFinishInput): Promise<ShoppingListDetail> =>
    apiData(api.POST('/shopping/lists/{id}/finish', { params: listPath(id), body })),
  addItem: (id: string, body: ShoppingItemInput, key: string): Promise<ShoppingListDetail> =>
    apiData(
      api.POST('/shopping/lists/{id}/items', {
        params: { ...listPath(id), header: { 'Idempotency-Key': key } },
        body,
      }),
    ),
  updateItem: (id: string, itemId: string, body: ShoppingItemPatch): Promise<ShoppingListDetail> =>
    apiData(
      api.PATCH('/shopping/lists/{id}/items/{itemId}', { params: itemPath(id, itemId), body }),
    ),
  removeItem: (id: string, itemId: string, version: number): Promise<ShoppingListDetail> =>
    apiData(
      api.DELETE('/shopping/lists/{id}/items/{itemId}', {
        params: { ...itemPath(id, itemId), query: { version } },
      }),
    ),
  tick: (id: string, itemId: string, ticked: boolean): Promise<ShoppingTickResult> =>
    apiData(
      api.POST('/shopping/lists/{id}/items/{itemId}/tick', {
        params: itemPath(id, itemId),
        body: { ticked },
      }),
    ),
  addMember: (id: string, userId: string): Promise<ShoppingListDetail> =>
    apiData(api.PUT('/shopping/lists/{id}/members/{userId}', { params: { path: { id, userId } } })),
  removeMember: (id: string, userId: string) =>
    apiData(
      api.DELETE('/shopping/lists/{id}/members/{userId}', { params: { path: { id, userId } } }),
    ),
  shareGroup: (id: string, groupId: string): Promise<ShoppingListDetail> =>
    apiData(
      api.PUT('/shopping/lists/{id}/group', { params: listPath(id), body: { group_id: groupId } }),
    ),
  unshareGroup: (id: string): Promise<ShoppingListDetail> =>
    apiData(api.DELETE('/shopping/lists/{id}/group', { params: listPath(id) })),
  suggestions: (q: string, signal?: AbortSignal): Promise<ShoppingSuggestions> =>
    apiData(
      api.GET('/shopping/suggestions', { params: { query: { q } }, ...signalOption(signal) }),
    ),
  budgets: (signal?: AbortSignal): Promise<ShoppingBudget[]> =>
    apiData(api.GET('/budgets', signalOption(signal))),
};

export function useShoppingLists(filter: ListFilter) {
  return useQuery({
    queryKey: shoppingKeys.lists(filter),
    queryFn: ({ signal }) => shoppingApi.lists(filter, signal),
    placeholderData: keepPreviousData,
  });
}

export function useUsuals(enabled = true) {
  return useQuery({
    queryKey: shoppingKeys.usuals(),
    queryFn: ({ signal }) => shoppingApi.usuals(signal),
    enabled,
  });
}

/**
 * One list, refetched every few seconds while it is open so other people's
 * changes arrive. TanStack Query pauses the interval while the tab is
 * hidden (refetchIntervalInBackground false) and refetches on focus.
 */
export function useShoppingList(id: string, { poll = true }: { poll?: boolean } = {}) {
  return useQuery({
    queryKey: shoppingKeys.list(id),
    queryFn: ({ signal }) => shoppingApi.get(id, signal),
    refetchInterval: poll ? POLL_MS : false,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
    retry: (count, error) =>
      !(error instanceof Error && 'status' in error && error.status === 404) && count < 2,
  });
}

export function useSuggestions(q: string) {
  return useQuery({
    queryKey: shoppingKeys.suggestions(q),
    queryFn: ({ signal }) => shoppingApi.suggestions(q, signal),
    enabled: q.length >= 1,
    staleTime: 60_000,
    placeholderData: keepPreviousData,
  });
}

/** Budgets the person can see that are not archived (to link one). */
export function useBudgetChoices(enabled = true) {
  return useQuery({
    queryKey: shoppingKeys.budgets(),
    queryFn: ({ signal }) => shoppingApi.budgets(signal),
    select: (budgets) => budgets.filter((budget) => budget.status !== 'archived'),
    staleTime: 5 * 60_000,
    enabled,
  });
}

/** After a write: the list itself is set from the answer; overviews refresh. */
export function settleList(queryClient: QueryClient, detail: ShoppingListDetail) {
  queryClient.setQueryData(shoppingKeys.list(detail.list.id), detail);
  void queryClient.invalidateQueries({ queryKey: ['finance', 'shopping', 'lists'] });
  void queryClient.invalidateQueries({ queryKey: shoppingKeys.usuals() });
}

/** A mutation that answers the whole list. */
export function useListMutation<V>(fn: (vars: V) => Promise<ShoppingListDetail>) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (detail) => {
      settleList(queryClient, detail);
    },
  });
}
