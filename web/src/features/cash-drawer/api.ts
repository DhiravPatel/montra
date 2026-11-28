import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData, apiEnvelope } from '@/shared/api/request';
import { cashDrawerKeys } from './keys';
import type {
  CashCount,
  CashCountInput,
  CashExpenseInput,
  DenominationSet,
  DenominationsInput,
  DepositInput,
  Drawer,
  DrawerSettingsPatch,
  Envelope,
  EnvelopeBoard,
  EnvelopeInput,
  EnvelopePatch,
  EnvelopeSpend,
  EnvelopeTransaction,
  LeakReport,
  MoveInput,
  ResolveInput,
  SplitInput,
  Transfer,
  WithdrawalInput,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

const idem = (key: string) => ({ header: { 'Idempotency-Key': key } });

/** Counts per page of the history. */
export const COUNT_PAGE_SIZE = 20;

export interface CountPage {
  items: CashCount[];
  nextCursor: string | null;
}

/** Where a cash transaction is moved, and what to do if that envelope cannot pay it. */
export interface EnvelopeAssignChoice {
  /** The envelope to pay from; null is Unassigned. */
  envelopeId: string | null;
  /** Take the shortfall from this envelope first (null: from Unassigned). */
  cover?: string | null;
  /** Let the envelope go below zero instead. */
  allowNegative?: boolean;
}

/**
 * Cash Drawer endpoints (docs/PENDING_FEATURE.md §7). The server computes
 * every total, difference and envelope balance; the client only previews
 * them with the same exact arithmetic.
 */
export const cashDrawerApi = {
  drawer: (id: string, signal?: AbortSignal): Promise<Drawer> =>
    apiData(
      api.GET('/cash-drawer/accounts/{id}', { params: { path: { id } }, ...signalOption(signal) }),
    ),
  updateSettings: (id: string, body: DrawerSettingsPatch): Promise<Drawer> =>
    apiData(api.PATCH('/cash-drawer/accounts/{id}/settings', { params: { path: { id } }, body })),
  denominations: (currency: string, signal?: AbortSignal): Promise<DenominationSet> =>
    apiData(
      api.GET('/cash-denominations', { params: { query: { currency } }, ...signalOption(signal) }),
    ),
  saveDenominations: (currency: string, body: DenominationsInput): Promise<DenominationSet> =>
    apiData(api.PUT('/cash-denominations/{currency}', { params: { path: { currency } }, body })),
  count: (id: string, body: CashCountInput, key: string): Promise<CashCount> =>
    apiData(
      api.POST('/cash-drawer/accounts/{id}/counts', {
        params: { path: { id }, ...idem(key) },
        body,
      }),
    ),
  counts: async (id: string, cursor: string | null, signal?: AbortSignal): Promise<CountPage> => {
    const envelope = await apiEnvelope(
      api.GET('/cash-drawer/accounts/{id}/counts', {
        params: {
          path: { id },
          query: { ...(cursor ? { cursor } : {}), limit: COUNT_PAGE_SIZE },
        },
        ...signalOption(signal),
      }),
    );
    return { items: envelope.data, nextCursor: envelope.meta.next_cursor ?? null };
  },
  getCount: (id: string, signal?: AbortSignal): Promise<CashCount> =>
    apiData(
      api.GET('/cash-drawer/counts/{id}', { params: { path: { id } }, ...signalOption(signal) }),
    ),
  resolve: (id: string, body: ResolveInput, key: string): Promise<CashCount> =>
    apiData(
      api.POST('/cash-drawer/counts/{id}/resolve', {
        params: { path: { id }, ...idem(key) },
        body,
      }),
    ),
  envelopes: (id: string, signal?: AbortSignal): Promise<EnvelopeBoard> =>
    apiData(
      api.GET('/cash-drawer/accounts/{id}/envelopes', {
        params: { path: { id } },
        ...signalOption(signal),
      }),
    ),
  createEnvelope: (id: string, body: EnvelopeInput, key: string): Promise<Envelope> =>
    apiData(
      api.POST('/cash-drawer/accounts/{id}/envelopes', {
        params: { path: { id }, ...idem(key) },
        body,
      }),
    ),
  updateEnvelope: (id: string, body: EnvelopePatch): Promise<Envelope> =>
    apiData(api.PATCH('/cash-drawer/envelopes/{id}', { params: { path: { id } }, body })),
  archiveEnvelope: (id: string, version: number): Promise<EnvelopeBoard> =>
    apiData(
      api.POST('/cash-drawer/envelopes/{id}/archive', {
        params: { path: { id }, query: { version } },
      }),
    ),
  split: (id: string, body: SplitInput, key: string): Promise<EnvelopeBoard> =>
    apiData(
      api.POST('/cash-drawer/accounts/{id}/envelopes/split', {
        params: { path: { id }, ...idem(key) },
        body,
      }),
    ),
  move: (id: string, body: MoveInput, key: string): Promise<EnvelopeBoard> =>
    apiData(
      api.POST('/cash-drawer/accounts/{id}/envelope-moves', {
        params: { path: { id }, ...idem(key) },
        body,
      }),
    ),
  expense: (id: string, body: CashExpenseInput, key: string): Promise<EnvelopeSpend> =>
    apiData(
      api.POST('/cash-drawer/accounts/{id}/expenses', {
        params: { path: { id }, ...idem(key) },
        body,
      }),
    ),
  envelopeTransactions: (id: string, signal?: AbortSignal): Promise<EnvelopeTransaction[]> =>
    apiData(
      api.GET('/cash-drawer/accounts/{id}/envelope-transactions', {
        params: { path: { id }, query: { limit: 30 } },
        ...signalOption(signal),
      }),
    ),
  /**
   * Moves a cash transaction to another envelope. Without cover or
   * allowNegative the API refuses an expense the envelope cannot pay
   * (envelope_would_go_negative) so the person can choose.
   */
  assignEnvelope: (transactionId: string, choice: EnvelopeAssignChoice): Promise<EnvelopeSpend> =>
    apiData(
      api.PUT('/cash-drawer/transactions/{id}/envelope', {
        params: { path: { id: transactionId } },
        body: {
          envelope: choice.envelopeId
            ? { mode: 'envelope', envelope_id: choice.envelopeId }
            : { mode: 'unassigned' },
          ...(choice.cover !== undefined
            ? {
                cover: choice.cover
                  ? { mode: 'envelope', envelope_id: choice.cover }
                  : { mode: 'unassigned' },
              }
            : {}),
          ...(choice.allowNegative ? { allow_negative: true } : {}),
        },
      }),
    ),
  withdraw: (id: string, body: WithdrawalInput, key: string): Promise<Transfer> =>
    apiData(
      api.POST('/cash-drawer/accounts/{id}/atm-withdrawals', {
        params: { path: { id }, ...idem(key) },
        body,
      }),
    ),
  deposit: (id: string, body: DepositInput, key: string): Promise<Transfer> =>
    apiData(
      api.POST('/cash-drawer/accounts/{id}/deposits', {
        params: { path: { id }, ...idem(key) },
        body,
      }),
    ),
  leak: (accountId: string, signal?: AbortSignal): Promise<LeakReport> =>
    apiData(
      api.GET('/cash-drawer/leak', {
        params: { query: { months: 6, account_id: accountId } },
        ...signalOption(signal),
      }),
    ),
};

export function useDrawer(accountId: string) {
  return useQuery({
    queryKey: cashDrawerKeys.drawer(accountId),
    queryFn: ({ signal }) => cashDrawerApi.drawer(accountId, signal),
  });
}

export function useDenominations(currency: string, enabled = true) {
  return useQuery({
    queryKey: cashDrawerKeys.denominations(currency),
    queryFn: ({ signal }) => cashDrawerApi.denominations(currency, signal),
    enabled: enabled && currency !== '',
  });
}

export function useCountHistory(accountId: string, enabled = true) {
  return useInfiniteQuery({
    queryKey: cashDrawerKeys.counts(accountId),
    queryFn: ({ pageParam, signal }) => cashDrawerApi.counts(accountId, pageParam, signal),
    initialPageParam: null as string | null,
    getNextPageParam: (page: CountPage) => page.nextCursor,
    enabled,
  });
}

/** One count (GET /cash-drawer/counts/{id}); refreshed by any finance write. */
export function useCount(accountId: string, countId: string) {
  return useQuery({
    queryKey: cashDrawerKeys.count(accountId, countId),
    queryFn: ({ signal }) => cashDrawerApi.getCount(countId, signal),
    enabled: countId !== '',
  });
}

export function useEnvelopeBoard(accountId: string, enabled = true) {
  return useQuery({
    queryKey: cashDrawerKeys.envelopes(accountId),
    queryFn: ({ signal }) => cashDrawerApi.envelopes(accountId, signal),
    enabled,
  });
}

export function useEnvelopeTransactions(accountId: string, enabled = true) {
  return useQuery({
    queryKey: cashDrawerKeys.envelopeTransactions(accountId),
    queryFn: ({ signal }) => cashDrawerApi.envelopeTransactions(accountId, signal),
    enabled,
  });
}

export function useCashLeak(accountId: string, enabled = true) {
  return useQuery({
    queryKey: cashDrawerKeys.leak(accountId),
    queryFn: ({ signal }) => cashDrawerApi.leak(accountId, signal),
    enabled,
  });
}
