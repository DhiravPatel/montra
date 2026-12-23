import { useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { hisaabKeys } from './keys';
import type {
  HisaabCandidate,
  HisaabDayInput,
  HisaabEntry,
  HisaabEntryInput,
  HisaabItem,
  HisaabItemInput,
  HisaabItemPatch,
  HisaabMonth,
  ListShow,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function path(id: string) {
  return { params: { path: { id } } };
}

/**
 * Household Help and Daily Hisaab (FEATURES §3.56). Creates and money
 * entries carry an Idempotency-Key so a retry never adds them twice; edits
 * carry the version the screen showed (409 VERSION_CONFLICT → reload).
 * Every amount and day comes from the server's month statement.
 */
export const hisaabApi = {
  list: (show: ListShow, signal?: AbortSignal): Promise<HisaabItem[]> =>
    apiData(api.GET('/hisaab', { params: { query: { show } }, ...signalOption(signal) })),
  get: (id: string, signal?: AbortSignal): Promise<HisaabItem> =>
    apiData(api.GET('/hisaab/{id}', { ...path(id), ...signalOption(signal) })),
  create: (body: HisaabItemInput, key: string): Promise<HisaabItem> =>
    apiData(api.POST('/hisaab', { body, params: { header: { 'Idempotency-Key': key } } })),
  update: (id: string, body: HisaabItemPatch): Promise<HisaabItem> =>
    apiData(api.PATCH('/hisaab/{id}', { ...path(id), body })),
  setRate: (
    id: string,
    body: { effective_from: string; amount: string; version: number },
  ): Promise<HisaabItem> => apiData(api.POST('/hisaab/{id}/rates', { ...path(id), body })),
  deleteRate: (id: string, rateId: string, version: number): Promise<HisaabItem> =>
    apiData(
      api.DELETE('/hisaab/{id}/rates/{rate_id}', {
        params: { path: { id, rate_id: rateId }, query: { version } },
      }),
    ),
  month: (id: string, month: string, signal?: AbortSignal): Promise<HisaabMonth> =>
    apiData(
      api.GET('/hisaab/{id}/months/{month}', {
        params: { path: { id, month } },
        ...signalOption(signal),
      }),
    ),
  setDay: (id: string, date: string, body: HisaabDayInput): Promise<HisaabMonth> =>
    apiData(api.PUT('/hisaab/{id}/days/{date}', { params: { path: { id, date } }, body })),
  addEntry: (id: string, body: HisaabEntryInput, key: string): Promise<HisaabEntry> =>
    apiData(
      api.POST('/hisaab/{id}/entries', {
        body,
        params: { path: { id }, header: { 'Idempotency-Key': key } },
      }),
    ),
  deleteEntry: (id: string, entryId: string) =>
    apiData(
      api.DELETE('/hisaab/{id}/entries/{entry_id}', {
        params: { path: { id, entry_id: entryId } },
      }),
    ),
  candidates: (
    id: string,
    on: string,
    amount: string,
    signal?: AbortSignal,
  ): Promise<HisaabCandidate[]> =>
    apiData(
      api.GET('/hisaab/{id}/payment-candidates', {
        params: { path: { id }, query: { on, ...(amount ? { amount } : {}) } },
        ...signalOption(signal),
      }),
    ),
  archive: (id: string, version: number): Promise<HisaabItem> =>
    apiData(api.POST('/hisaab/{id}/archive', { ...path(id), body: { version } })),
  restore: (id: string, version: number): Promise<HisaabItem> =>
    apiData(api.POST('/hisaab/{id}/restore', { ...path(id), body: { version } })),
  remove: (id: string, version: number) =>
    apiData(api.DELETE('/hisaab/{id}', { params: { path: { id }, query: { version } } })),
};

export function useHisaabList(show: ListShow) {
  return useQuery({
    queryKey: hisaabKeys.list(show),
    queryFn: ({ signal }) => hisaabApi.list(show, signal),
  });
}

export function useHisaabItem(id: string) {
  return useQuery({
    queryKey: hisaabKeys.item(id),
    queryFn: ({ signal }) => hisaabApi.get(id, signal),
  });
}

export function useHisaabMonth(id: string, month: string) {
  return useQuery({
    queryKey: hisaabKeys.month(id, month),
    queryFn: ({ signal }) => hisaabApi.month(id, month, signal),
    enabled: month !== '',
  });
}

export function usePaymentCandidates(id: string, on: string, amount: string, enabled: boolean) {
  return useQuery({
    queryKey: hisaabKeys.candidates(id, on, amount),
    queryFn: ({ signal }) => hisaabApi.candidates(id, on, amount, signal),
    enabled,
  });
}
