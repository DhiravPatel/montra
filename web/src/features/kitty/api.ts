import { type QueryClient, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { hasErrorCode } from '@/shared/api/errors';
import { apiData } from '@/shared/api/request';
import { fxApi } from '@/features/fx/api';
import { invalidateFinance } from '@/shared/finance/keys';
import { kittyKeys } from './keys';
import type {
  AddMemberInput,
  CashCountInput,
  ClosePlan,
  CloseInput,
  CloseRule,
  ContributionAction,
  ContributionInput,
  ContributionVerb,
  GroupDetail,
  HandoverAction,
  HandoverVerb,
  Kitty,
  KittyDetail,
  KittyHeld,
  KittyInput,
  KittyListState,
  KittyPatch,
  SettlementActionInput,
  SettlementVerb,
  TopUpInput,
  TopUpPreview,
  VersionAction,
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

/**
 * Kitty — Group Pool (spec §1). Montra never holds or moves money: the
 * holder keeps it and everything here is recorded by the people involved.
 * Every change carries the version the screen showed, so a change made
 * elsewhere answers 409 VERSION_CONFLICT instead of acting on a kitty the
 * person has not seen. The server works out every number (cash on hand,
 * positions, the close plan) and re-checks every permission.
 */
export const kittyApi = {
  mine: (signal?: AbortSignal): Promise<Kitty[]> =>
    apiData(api.GET('/kitties', signalOption(signal))),
  held: (signal?: AbortSignal): Promise<KittyHeld[]> =>
    apiData(api.GET('/kitties/held', signalOption(signal))),
  /** The group itself (members, role, currency, status). */
  group: (groupId: string, signal?: AbortSignal): Promise<GroupDetail> =>
    apiData(api.GET('/groups/{id}', { ...path(groupId), ...signalOption(signal) })),
  list: (groupId: string, state: KittyListState, signal?: AbortSignal): Promise<Kitty[]> =>
    apiData(
      api.GET('/groups/{id}/kitties', {
        params: { path: { id: groupId }, query: { state } },
        ...signalOption(signal),
      }),
    ),
  /** A retry with the same key replays the first result instead of starting it twice. */
  create: (groupId: string, body: KittyInput, key: string): Promise<KittyDetail> =>
    apiData(
      api.POST('/groups/{id}/kitties', {
        params: { path: { id: groupId }, header: idempotent(key) },
        body,
      }),
    ),
  get: (id: string, signal?: AbortSignal): Promise<KittyDetail> =>
    apiData(api.GET('/kitties/{id}', { ...path(id), ...signalOption(signal) })),
  update: (id: string, body: KittyPatch): Promise<KittyDetail> =>
    apiData(api.PATCH('/kitties/{id}', { ...path(id), body })),
  /** `fxRate`: move-position from a kitty in another currency (a rate the member confirms). */
  act: (
    id: string,
    action: VersionAction,
    version: number,
    fxRate?: string,
  ): Promise<KittyDetail> => {
    const options = { ...path(id), body: { version } };
    switch (action) {
      case 'start':
        return apiData(api.POST('/kitties/{id}/start', options));
      case 'accept-holding':
        return apiData(api.POST('/kitties/{id}/accept-holding', options));
      case 'decline-holding':
        return apiData(api.POST('/kitties/{id}/decline-holding', options));
      case 'start-spending':
        return apiData(api.POST('/kitties/{id}/start-spending', options));
      case 'cancel':
        return apiData(api.POST('/kitties/{id}/cancel', options));
      case 'approve-treat':
        return apiData(api.POST('/kitties/{id}/approve-treat', options));
      case 'decline-treat':
        return apiData(api.POST('/kitties/{id}/decline-treat', options));
      case 'move-position':
        return apiData(
          api.POST('/kitties/{id}/move-position', {
            ...path(id),
            body: fxRate ? { version, fx_rate: fxRate } : { version },
          }),
        );
    }
  },
  addMember: (id: string, body: AddMemberInput): Promise<KittyDetail> =>
    apiData(api.POST('/kitties/{id}/members', { ...path(id), body })),
  /** null clears the account. */
  setHolderAccount: (id: string, accountId: string | null): Promise<KittyDetail> =>
    apiData(
      api.PUT('/kitties/{id}/holder-account', {
        ...path(id),
        body: accountId ? { account_id: accountId } : {},
      }),
    ),
  /** A retry with the same key replays the first result instead of recording it twice. */
  contribute: (id: string, body: ContributionInput, key: string): Promise<KittyDetail> =>
    apiData(
      api.POST('/kitties/{id}/contributions', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  actOnContribution: (
    id: string,
    contributionId: string,
    verb: ContributionVerb,
    body: ContributionAction,
  ): Promise<KittyDetail> => {
    const options = { params: { path: { id, contributionId } }, body };
    switch (verb) {
      case 'confirm':
        return apiData(api.POST('/kitties/{id}/contributions/{contributionId}/confirm', options));
      case 'dispute':
        return apiData(api.POST('/kitties/{id}/contributions/{contributionId}/dispute', options));
      case 'void':
        return apiData(api.POST('/kitties/{id}/contributions/{contributionId}/void', options));
    }
  },
  previewTopUp: (id: string, body: TopUpInput): Promise<TopUpPreview> =>
    apiData(api.POST('/kitties/{id}/top-ups/preview', { ...path(id), body })),
  requestTopUp: (id: string, body: TopUpInput, key: string): Promise<KittyDetail> =>
    apiData(
      api.POST('/kitties/{id}/top-ups', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  countCash: (id: string, body: CashCountInput, key: string): Promise<KittyDetail> =>
    apiData(
      api.POST('/kitties/{id}/cash-counts', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  handOver: (id: string, toUserId: string, key: string): Promise<KittyDetail> =>
    apiData(
      api.POST('/kitties/{id}/handovers', {
        params: { path: { id }, header: idempotent(key) },
        body: { to_user_id: toUserId },
      }),
    ),
  actOnHandover: (
    id: string,
    handoverId: string,
    verb: HandoverVerb,
    body: HandoverAction,
  ): Promise<KittyDetail> => {
    const options = { params: { path: { id, handoverId } }, body };
    switch (verb) {
      case 'accept':
        return apiData(api.POST('/kitties/{id}/handovers/{handoverId}/accept', options));
      case 'decline':
        return apiData(api.POST('/kitties/{id}/handovers/{handoverId}/decline', options));
      case 'cancel':
        return apiData(api.POST('/kitties/{id}/handovers/{handoverId}/cancel', options));
    }
  },
  /** Before closing: what the rule would give now (default the kitty's); after: the frozen plan. */
  closePlan: (id: string, rule: CloseRule | '', signal?: AbortSignal): Promise<ClosePlan> =>
    apiData(
      api.GET('/kitties/{id}/close-plan', {
        params: { path: { id }, query: rule ? { rule } : {} },
        ...signalOption(signal),
      }),
    ),
  close: (id: string, body: CloseInput): Promise<KittyDetail> =>
    apiData(api.POST('/kitties/{id}/close', { ...path(id), body })),
  actOnSettlement: (
    id: string,
    settlementId: string,
    verb: SettlementVerb,
    body: SettlementActionInput,
  ): Promise<KittyDetail> => {
    const options = { params: { path: { id, settlementId } }, body };
    switch (verb) {
      case 'report':
        return apiData(api.POST('/kitties/{id}/settlements/{settlementId}/report', options));
      case 'confirm':
        return apiData(api.POST('/kitties/{id}/settlements/{settlementId}/confirm', options));
      case 'dispute':
        return apiData(api.POST('/kitties/{id}/settlements/{settlementId}/dispute', options));
      case 'waive':
        return apiData(api.POST('/kitties/{id}/settlements/{settlementId}/waive', options));
      case 'move':
        return apiData(api.POST('/kitties/{id}/settlements/{settlementId}/move', options));
    }
  },
  denominations: (currency: string, signal?: AbortSignal) =>
    apiData(
      api.GET('/cash-denominations', { params: { query: { currency } }, ...signalOption(signal) }),
    ),
};

/**
 * After a kitty write: show the new kitty at once and refresh everything
 * derived from it (group balances, accounts, the widget, other kitties).
 */
export function afterKittyWrite(queryClient: QueryClient, kitty: KittyDetail): void {
  queryClient.setQueryData(kittyKeys.kitty(kitty.id), kitty);
  void invalidateFinance(queryClient);
}

export function useKittyGroup(groupId: string) {
  return useQuery({
    queryKey: kittyKeys.groupDetail(groupId),
    queryFn: ({ signal }) => kittyApi.group(groupId, signal),
    enabled: Boolean(groupId),
  });
}

export function useGroupKitties(groupId: string, state: KittyListState) {
  return useQuery({
    queryKey: kittyKeys.group(groupId, state),
    queryFn: ({ signal }) => kittyApi.list(groupId, state, signal),
    enabled: Boolean(groupId),
  });
}

export function useKitty(id: string) {
  return useQuery({
    queryKey: kittyKeys.kitty(id),
    queryFn: ({ signal }) => kittyApi.get(id, signal),
    enabled: Boolean(id),
  });
}

export function useClosePlan(id: string, rule: CloseRule | '', enabled = true) {
  return useQuery({
    queryKey: kittyKeys.closePlan(id, rule),
    queryFn: ({ signal }) => kittyApi.closePlan(id, rule, signal),
    enabled: Boolean(id) && enabled,
  });
}

/**
 * Montra's rate for 1 unit of `from` in `to` today (GET /fx/convert), to
 * prefill a rate the person confirms. Null when Montra has none.
 */
export function useMontraRate(from: string, to: string, enabled: boolean) {
  return useQuery({
    queryKey: kittyKeys.rate(from, to),
    queryFn: async ({ signal }) => {
      try {
        return await fxApi.convert({ amount: '1', from, to, policy: 'current' }, signal);
      } catch (error) {
        if (hasErrorCode(error, 'NOT_FOUND')) return null;
        throw error;
      }
    },
    enabled: enabled && Boolean(from) && Boolean(to) && from !== to,
    staleTime: 5 * 60_000,
    retry: false,
  });
}

export function useKittyDenominations(currency: string, enabled: boolean) {
  return useQuery({
    queryKey: kittyKeys.denominations(currency),
    queryFn: ({ signal }) => kittyApi.denominations(currency, signal),
    enabled: enabled && Boolean(currency),
    staleTime: 5 * 60_000,
  });
}
