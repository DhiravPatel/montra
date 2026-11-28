import { type QueryClient, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData, apiEnvelope } from '@/shared/api/request';
import { invalidateFinance } from '@/shared/finance/keys';
import { claimsKeys } from './keys';
import type {
  Claim,
  ClaimApproveInput,
  ClaimCloseInput,
  ClaimInput,
  ClaimItemsInput,
  ClaimPack,
  ClaimPackPart,
  ClaimPatch,
  ClaimPayer,
  ClaimPaymentCandidate,
  ClaimPaymentInput,
  ClaimSettings,
  ClaimSettingsPatch,
  ClaimSummary,
  ClaimView,
  ClaimsSummary,
  FileAccess,
  MarkResult,
  ReimbursableExpense,
  ReimbursableStatus,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function idempotent(key: string) {
  return { 'Idempotency-Key': key };
}

function path(id: string) {
  return { params: { path: { id } } };
}

export interface ReimbursableQuery {
  payerId?: string;
  status?: ReimbursableStatus | 'all';
  from?: string;
  to?: string;
}

/**
 * Reimbursement Claims (WAVE3 §4): marks, claims, payments and packs. Every
 * change carries the version the screen showed, so a change made elsewhere
 * answers 409 VERSION_CONFLICT instead of acting on a claim the person has
 * not seen; creates carry an Idempotency-Key so a retry never records
 * twice. Montra never moves money: every payment is one the person records.
 */
export const claimsApi = {
  summary: (signal?: AbortSignal): Promise<ClaimsSummary> =>
    apiData(api.GET('/claims/summary', signalOption(signal))),
  list: async (view: ClaimView, signal?: AbortSignal): Promise<ClaimSummary[]> => {
    const out: ClaimSummary[] = [];
    let cursor: string | undefined;
    // Open claims are capped at 200; history is read in pages of 100.
    for (let page = 0; page < 10; page += 1) {
      const envelope = await apiEnvelope(
        api.GET('/claims', {
          params: { query: { view, limit: 100, ...(cursor ? { cursor } : {}) } },
          ...signalOption(signal),
        }),
      );
      out.push(...envelope.data);
      cursor = envelope.meta.next_cursor ?? undefined;
      if (!cursor) break;
    }
    return out;
  },
  claim: (id: string, signal?: AbortSignal): Promise<Claim> =>
    apiData(api.GET('/claims/{id}', { ...path(id), ...signalOption(signal) })),
  create: (body: ClaimInput, key: string): Promise<Claim> =>
    apiData(api.POST('/claims', { params: { header: idempotent(key) }, body })),
  update: (id: string, body: ClaimPatch): Promise<Claim> =>
    apiData(api.PATCH('/claims/{id}', { ...path(id), body })),
  addItems: (id: string, body: ClaimItemsInput): Promise<Claim> =>
    apiData(api.POST('/claims/{id}/items', { ...path(id), body })),
  removeItem: (id: string, itemId: string, version: number): Promise<Claim> =>
    apiData(
      api.DELETE('/claims/{id}/items/{item_id}', {
        params: { path: { id, item_id: itemId }, query: { version } },
      }),
    ),
  submit: (id: string, version: number, submittedOn?: string): Promise<Claim> =>
    apiData(
      api.POST('/claims/{id}/submit', {
        ...path(id),
        body: { version, ...(submittedOn ? { submitted_on: submittedOn } : {}) },
      }),
    ),
  approve: (id: string, body: ClaimApproveInput): Promise<Claim> =>
    apiData(api.POST('/claims/{id}/approve', { ...path(id), body })),
  candidates: (id: string, signal?: AbortSignal): Promise<ClaimPaymentCandidate[]> =>
    apiData(api.GET('/claims/{id}/payment-candidates', { ...path(id), ...signalOption(signal) })),
  recordPayment: (id: string, body: ClaimPaymentInput, key: string): Promise<Claim> =>
    apiData(
      api.POST('/claims/{id}/payments', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  removePayment: (
    id: string,
    paymentId: string,
    version: number,
    voidTransaction: boolean,
  ): Promise<Claim> =>
    apiData(
      api.DELETE('/claims/{id}/payments/{payment_id}', {
        params: {
          path: { id, payment_id: paymentId },
          query: { version, ...(voidTransaction ? { void_transaction: true } : {}) },
        },
      }),
    ),
  close: (id: string, body: ClaimCloseInput): Promise<Claim> =>
    apiData(api.POST('/claims/{id}/close', { ...path(id), body })),
  cancel: (id: string, version: number): Promise<Claim> =>
    apiData(api.POST('/claims/{id}/cancel', { ...path(id), body: { version } })),
  createPack: (id: string, parts: ClaimPackPart[], key: string): Promise<ClaimPack> =>
    apiData(
      api.POST('/claims/{id}/packs', {
        params: { path: { id }, header: idempotent(key) },
        body: { parts },
      }),
    ),
  /** A short-lived signed link for you only (there is no public link). */
  packAccess: (id: string, packId: string, file: 'pdf' | 'csv'): Promise<FileAccess> =>
    apiData(
      api.POST('/claims/{id}/packs/{pack_id}/access', {
        params: { path: { id, pack_id: packId } },
        body: { file },
      }),
    ),
  reimbursables: (query: ReimbursableQuery, signal?: AbortSignal): Promise<ReimbursableExpense[]> =>
    apiData(
      api.GET('/claims/reimbursables', {
        params: {
          query: {
            ...(query.payerId ? { payer_id: query.payerId } : {}),
            ...(query.status ? { status: query.status } : {}),
            ...(query.from ? { from: query.from } : {}),
            ...(query.to ? { to: query.to } : {}),
          },
        },
        ...signalOption(signal),
      }),
    ),
  mark: (
    transactionIds: string[],
    payer: { payerId?: string; payerName?: string },
  ): Promise<MarkResult> =>
    apiData(
      api.POST('/claims/reimbursables', {
        body: {
          transaction_ids: transactionIds,
          ...(payer.payerId ? { payer_id: payer.payerId } : {}),
          ...(payer.payerName ? { payer_name: payer.payerName } : {}),
        },
      }),
    ),
  unmark: (transactionIds: string[]): Promise<MarkResult> =>
    apiData(
      api.POST('/claims/reimbursables/remove', { body: { transaction_ids: transactionIds } }),
    ),
  payers: (signal?: AbortSignal): Promise<ClaimPayer[]> =>
    apiData(api.GET('/claims/payers', signalOption(signal))),
  settings: (signal?: AbortSignal): Promise<ClaimSettings> =>
    apiData(api.GET('/claims/settings', signalOption(signal))),
  updateSettings: (body: ClaimSettingsPatch): Promise<ClaimSettings> =>
    apiData(api.PATCH('/claims/settings', { body })),
};

/** After a claims write: show the new claim at once and refresh everything finance. */
export function afterClaimWrite(queryClient: QueryClient, claim: Claim): void {
  queryClient.setQueryData(claimsKeys.claim(claim.id), claim);
  void invalidateFinance(queryClient);
}

export function useClaimsSummary() {
  return useQuery({
    queryKey: claimsKeys.summary(),
    queryFn: ({ signal }) => claimsApi.summary(signal),
  });
}

export function useClaims(view: ClaimView) {
  return useQuery({
    queryKey: claimsKeys.list(view),
    queryFn: ({ signal }) => claimsApi.list(view, signal),
  });
}

export function useClaim(id: string) {
  return useQuery({
    queryKey: claimsKeys.claim(id),
    queryFn: ({ signal }) => claimsApi.claim(id, signal),
    enabled: Boolean(id),
  });
}

export function usePaymentCandidates(id: string, enabled: boolean) {
  return useQuery({
    queryKey: claimsKeys.candidates(id),
    queryFn: ({ signal }) => claimsApi.candidates(id, signal),
    enabled: enabled && Boolean(id),
  });
}

export function useReimbursables(query: ReimbursableQuery, enabled = true) {
  return useQuery({
    queryKey: claimsKeys.reimbursables(query),
    queryFn: ({ signal }) => claimsApi.reimbursables(query, signal),
    enabled,
  });
}

export function usePayers() {
  return useQuery({
    queryKey: claimsKeys.payers(),
    queryFn: ({ signal }) => claimsApi.payers(signal),
  });
}

export function useClaimSettings() {
  return useQuery({
    queryKey: claimsKeys.settings(),
    queryFn: ({ signal }) => claimsApi.settings(signal),
  });
}
