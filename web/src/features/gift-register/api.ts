import { type QueryClient, useQuery } from '@tanstack/react-query';
import { useSearchParams } from 'react-router';
import { api } from '@/shared/api/client';
import { apiData, apiEnvelope } from '@/shared/api/request';
import { loadFilePreview } from '@/shared/files/preview';
import { invalidateFinance } from '@/shared/finance/keys';
import { giftKeys } from './keys';
import type {
  DenominationSet,
  EventTab,
  FriendProfile,
  Gift,
  GiftCountInput,
  GiftDepositInput,
  GiftEnvelopeEntryResult,
  GiftEnvelopeInput,
  GiftEnvelopeSession,
  GiftEvent,
  GiftEventDetail,
  GiftEventInput,
  GiftEventPatch,
  GiftFamily,
  GiftFamilyDetail,
  GiftFamilyInput,
  GiftDirection,
  GiftFamilyPatch,
  GiftInput,
  GiftInvitation,
  GiftMarkGivenInput,
  GiftPatch,
  GiftRegister,
  GiftRegisterPatch,
  GiftRegisterSummary,
  GiftSeason,
  GiftSeasonInput,
  GiftSeasonPatch,
  GiftSuggestion,
  GiftUpcoming,
  GiftVoidInput,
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

/** `register_id` only when a co-edited register is open ('' is your own). */
function registerQuery(register: string) {
  return register ? { register_id: register } : {};
}

export interface Page<T> {
  items: T[];
  nextCursor: string | null;
}

/** Pages of 200 read for the linked transactions: up to the 5,000-gift fair-use cap. */
const LINKED_PAGE_SIZE = 200;
const LINKED_MAX_PAGES = 25;

/**
 * Shagun & Gift Register (spec §3). Every create carries an Idempotency-Key
 * (a retry replays the first result) and every edit the version the screen
 * showed (a change made elsewhere answers 409 VERSION_CONFLICT). Anything
 * outside a register you own or co-edit answers 404.
 */
export const giftApi = {
  registers: (signal?: AbortSignal): Promise<GiftRegisterSummary[]> =>
    apiData(api.GET('/gift-register/registers', signalOption(signal))),
  register: (register: string, signal?: AbortSignal): Promise<GiftRegister> =>
    apiData(
      api.GET('/gift-register', {
        params: { query: registerQuery(register) },
        ...signalOption(signal),
      }),
    ),
  updateRegister: (body: GiftRegisterPatch): Promise<GiftRegister> =>
    apiData(api.PATCH('/gift-register', { body })),
  /**
   * Invites one friend as co-editor: a pending invitation (register.invitation)
   * until they accept. Inviting the same person again answers the register unchanged.
   */
  inviteCoEditor: (userId: string, version: number): Promise<GiftRegister> =>
    apiData(api.PUT('/gift-register/co-editor', { body: { user_id: userId, version } })),
  /** Withdraws the pending invitation (404 when it was answered meanwhile). */
  cancelInvitation: (version: number): Promise<GiftRegister> =>
    apiData(api.DELETE('/gift-register/co-editor/invitation', { params: { query: { version } } })),
  /** Removes the co-editor: their access ends at once. */
  removeCoEditor: (version: number): Promise<GiftRegister> =>
    apiData(api.DELETE('/gift-register/co-editor', { params: { query: { version } } })),
  /** The co-editor stops co-editing: their access ends at once. */
  leave: (register: string): Promise<unknown> =>
    apiData(api.POST('/gift-register/registers/{id}/leave', path(register))),
  /** Pending invitations addressed to you, newest first. */
  invitations: (signal?: AbortSignal): Promise<GiftInvitation[]> =>
    apiData(api.GET('/gift-register/invitations', signalOption(signal))),
  acceptInvitation: (id: string): Promise<GiftRegister> =>
    apiData(api.POST('/gift-register/invitations/{id}/accept', path(id))),
  declineInvitation: (id: string): Promise<unknown> =>
    apiData(api.POST('/gift-register/invitations/{id}/decline', path(id))),

  families: async (
    register: string,
    q: string,
    status: 'active' | 'archived' | 'all',
    cursor: string,
    signal?: AbortSignal,
  ): Promise<Page<GiftFamily>> => {
    const envelope = await apiEnvelope(
      api.GET('/gift-register/families', {
        params: {
          query: {
            ...registerQuery(register),
            ...(q ? { q } : {}),
            status,
            ...(cursor ? { cursor } : {}),
          },
        },
        ...signalOption(signal),
      }),
    );
    return { items: envelope.data, nextCursor: envelope.meta.next_cursor || null };
  },
  createFamily: (body: GiftFamilyInput, key: string): Promise<GiftFamilyDetail> =>
    apiData(api.POST('/gift-register/families', { params: { header: idempotent(key) }, body })),
  family: (id: string, signal?: AbortSignal): Promise<GiftFamilyDetail> =>
    apiData(api.GET('/gift-register/families/{id}', { ...path(id), ...signalOption(signal) })),
  updateFamily: (id: string, body: GiftFamilyPatch): Promise<GiftFamilyDetail> =>
    apiData(api.PATCH('/gift-register/families/{id}', { ...path(id), body })),
  archiveFamily: (id: string, version: number, archived: boolean): Promise<GiftFamilyDetail> =>
    archived
      ? apiData(
          api.POST('/gift-register/families/{id}/archive', { ...path(id), body: { version } }),
        )
      : apiData(
          api.POST('/gift-register/families/{id}/unarchive', { ...path(id), body: { version } }),
        ),
  deleteFamily: (id: string, version: number): Promise<unknown> =>
    apiData(
      api.DELETE('/gift-register/families/{id}', { params: { path: { id }, query: { version } } }),
    ),

  events: async (
    register: string,
    tab: EventTab,
    cursor: string,
    signal?: AbortSignal,
  ): Promise<Page<GiftEvent>> => {
    const envelope = await apiEnvelope(
      api.GET('/gift-register/events', {
        params: { query: { ...registerQuery(register), tab, ...(cursor ? { cursor } : {}) } },
        ...signalOption(signal),
      }),
    );
    return { items: envelope.data, nextCursor: envelope.meta.next_cursor || null };
  },
  createEvent: (body: GiftEventInput, key: string): Promise<GiftEventDetail> =>
    apiData(api.POST('/gift-register/events', { params: { header: idempotent(key) }, body })),
  event: (id: string, signal?: AbortSignal): Promise<GiftEventDetail> =>
    apiData(api.GET('/gift-register/events/{id}', { ...path(id), ...signalOption(signal) })),
  updateEvent: (id: string, body: GiftEventPatch): Promise<GiftEventDetail> =>
    apiData(api.PATCH('/gift-register/events/{id}', { ...path(id), body })),
  deleteEvent: (id: string, version: number): Promise<unknown> =>
    apiData(
      api.DELETE('/gift-register/events/{id}', { params: { path: { id }, query: { version } } }),
    ),
  markGiven: (id: string, body: GiftMarkGivenInput, key: string): Promise<GiftEventDetail> =>
    apiData(
      api.POST('/gift-register/events/{id}/mark-given', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),

  envelopes: (id: string, signal?: AbortSignal): Promise<GiftEnvelopeSession> =>
    apiData(
      api.GET('/gift-register/events/{id}/envelopes', { ...path(id), ...signalOption(signal) }),
    ),
  addEnvelope: (
    id: string,
    body: GiftEnvelopeInput,
    key: string,
  ): Promise<GiftEnvelopeEntryResult> =>
    apiData(
      api.POST('/gift-register/events/{id}/envelopes', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  count: (id: string, body: GiftCountInput, key: string): Promise<GiftEnvelopeSession> =>
    apiData(
      api.POST('/gift-register/events/{id}/envelopes/count', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  deposit: (id: string, body: GiftDepositInput, key: string): Promise<GiftEnvelopeSession> =>
    apiData(
      api.POST('/gift-register/events/{id}/envelopes/deposit', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),

  gifts: async (register: string, signal?: AbortSignal): Promise<Gift[]> =>
    apiData(
      api.GET('/gift-register/gifts', {
        params: { query: { ...registerQuery(register), limit: 10 } },
        ...signalOption(signal),
      }),
    ),
  /**
   * The transactions already linked to a gift that counts (the server shows
   * a link only to the person whose transaction it is), so the picker never
   * offers them again.
   */
  linkedTransactions: async (
    register: string,
    direction: GiftDirection,
    signal?: AbortSignal,
  ): Promise<string[]> => {
    const ids: string[] = [];
    let cursor = '';
    for (let page = 0; page < LINKED_MAX_PAGES; page += 1) {
      const envelope = await apiEnvelope(
        api.GET('/gift-register/gifts', {
          params: {
            query: {
              ...registerQuery(register),
              direction,
              status: 'active',
              limit: LINKED_PAGE_SIZE,
              ...(cursor ? { cursor } : {}),
            },
          },
          ...signalOption(signal),
        }),
      );
      for (const gift of envelope.data) {
        if (gift.linked_transaction_id) ids.push(gift.linked_transaction_id);
      }
      cursor = envelope.meta.next_cursor ?? '';
      if (!cursor) break;
    }
    return ids;
  },
  gift: (id: string, signal?: AbortSignal): Promise<Gift> =>
    apiData(api.GET('/gift-register/gifts/{id}', { ...path(id), ...signalOption(signal) })),
  createGift: (body: GiftInput, key: string): Promise<Gift> =>
    apiData(api.POST('/gift-register/gifts', { params: { header: idempotent(key) }, body })),
  updateGift: (id: string, body: GiftPatch): Promise<Gift> =>
    apiData(api.PATCH('/gift-register/gifts/{id}', { ...path(id), body })),
  /** Voids a gift entered by mistake: kept in the history, counted nowhere, restorable. */
  voidGift: (id: string, body: GiftVoidInput): Promise<Gift> =>
    apiData(api.POST('/gift-register/gifts/{id}/void', { ...path(id), body })),
  restoreGift: (id: string, version: number): Promise<Gift> =>
    apiData(api.POST('/gift-register/gifts/{id}/restore', { ...path(id), body: { version } })),

  seasons: (register: string, signal?: AbortSignal): Promise<GiftSeason[]> =>
    apiData(
      api.GET('/gift-register/seasons', {
        params: { query: registerQuery(register) },
        ...signalOption(signal),
      }),
    ),
  createSeason: (body: GiftSeasonInput, key: string): Promise<GiftSeason> =>
    apiData(api.POST('/gift-register/seasons', { params: { header: idempotent(key) }, body })),
  season: (id: string, signal?: AbortSignal): Promise<GiftSeason> =>
    apiData(api.GET('/gift-register/seasons/{id}', { ...path(id), ...signalOption(signal) })),
  updateSeason: (id: string, body: GiftSeasonPatch): Promise<GiftSeason> =>
    apiData(api.PATCH('/gift-register/seasons/{id}', { ...path(id), body })),
  deleteSeason: (id: string, version: number): Promise<unknown> =>
    apiData(
      api.DELETE('/gift-register/seasons/{id}', { params: { path: { id }, query: { version } } }),
    ),

  suggestion: (familyId: string, currency: string, signal?: AbortSignal): Promise<GiftSuggestion> =>
    apiData(
      api.GET('/gift-register/suggestion', {
        params: { query: { family_id: familyId, ...(currency ? { currency } : {}) } },
        ...signalOption(signal),
      }),
    ),
  upcoming: (signal?: AbortSignal): Promise<GiftUpcoming> =>
    apiData(
      api.GET('/gift-register/upcoming', {
        params: { query: { days: 30, limit: 5 } },
        ...signalOption(signal),
      }),
    ),
  /** The export file (CSV or PDF) as a blob. */
  export: (register: string, eventId: string, format: 'csv' | 'pdf'): Promise<Blob> =>
    apiEnvelope(
      api.GET('/gift-register/export', {
        params: {
          query: { ...registerQuery(register), ...(eventId ? { event_id: eventId } : {}), format },
        },
        parseAs: 'blob',
      }),
    ),

  friends: (signal?: AbortSignal): Promise<FriendProfile[]> =>
    apiData(api.GET('/connections', signalOption(signal))),
  denominations: (currency: string, signal?: AbortSignal): Promise<DenominationSet> =>
    apiData(
      api.GET('/cash-denominations', { params: { query: { currency } }, ...signalOption(signal) }),
    ),
};

/** After a write: show the new record at once and refresh everything derived from it. */
export function afterGiftWrite(queryClient: QueryClient): void {
  void invalidateFinance(queryClient);
}

/** The open register: `?register=<id>` for a co-edited one, '' for your own. */
export function useRegisterParam(): string {
  const [params] = useSearchParams();
  return params.get('register') ?? '';
}

export function useRegisters() {
  return useQuery({
    queryKey: giftKeys.registers(),
    queryFn: ({ signal }) => giftApi.registers(signal),
  });
}

/** Co-editor invitations addressed to you (the inbox at /gifts/invitations). */
export function useInvitations() {
  return useQuery({
    queryKey: giftKeys.invitations(),
    queryFn: ({ signal }) => giftApi.invitations(signal),
  });
}

/** Your transactions already linked to a gift that counts, read when a picker needs them. */
export function useLinkedTransactions(
  register: string,
  direction: GiftDirection,
  enabled: boolean,
) {
  return useQuery({
    queryKey: giftKeys.linked(register, direction),
    queryFn: ({ signal }) => giftApi.linkedTransactions(register, direction, signal),
    enabled,
  });
}

export function useRegister(register: string) {
  return useQuery({
    queryKey: giftKeys.register(register),
    queryFn: ({ signal }) => giftApi.register(register, signal),
  });
}

export function useFamilies(
  register: string,
  q: string,
  status: 'active' | 'archived' | 'all' = 'active',
) {
  return useQuery({
    queryKey: giftKeys.families(register, q, status),
    queryFn: ({ signal }) => giftApi.families(register, q, status, '', signal),
  });
}

export function useFamily(id: string) {
  return useQuery({
    queryKey: giftKeys.family(id),
    queryFn: ({ signal }) => giftApi.family(id, signal),
    enabled: Boolean(id),
  });
}

export function useEvents(register: string, tab: EventTab) {
  return useQuery({
    queryKey: giftKeys.events(register, tab),
    queryFn: ({ signal }) => giftApi.events(register, tab, '', signal),
  });
}

export function useEvent(id: string) {
  return useQuery({
    queryKey: giftKeys.event(id),
    queryFn: ({ signal }) => giftApi.event(id, signal),
    enabled: Boolean(id),
  });
}

export function useEnvelopes(id: string) {
  return useQuery({
    queryKey: giftKeys.envelopes(id),
    queryFn: ({ signal }) => giftApi.envelopes(id, signal),
    enabled: Boolean(id),
  });
}

export function useRecentGifts(register: string) {
  return useQuery({
    queryKey: giftKeys.gifts(register),
    queryFn: ({ signal }) => giftApi.gifts(register, signal),
  });
}

export function useSeasons(register: string) {
  return useQuery({
    queryKey: giftKeys.seasons(register),
    queryFn: ({ signal }) => giftApi.seasons(register, signal),
  });
}

export function useSeason(id: string) {
  return useQuery({
    queryKey: giftKeys.season(id),
    queryFn: ({ signal }) => giftApi.season(id, signal),
    enabled: Boolean(id),
  });
}

export function useSuggestion(familyId: string, currency: string) {
  return useQuery({
    queryKey: giftKeys.suggestion(familyId, currency),
    queryFn: ({ signal }) => giftApi.suggestion(familyId, currency, signal),
    enabled: Boolean(familyId),
  });
}

export function useFriends(enabled = true) {
  return useQuery({
    queryKey: giftKeys.friends(),
    queryFn: ({ signal }) => giftApi.friends(signal),
    enabled,
    staleTime: 60_000,
  });
}

export function useDenominations(currency: string) {
  return useQuery({
    queryKey: giftKeys.denominations(currency),
    queryFn: ({ signal }) => giftApi.denominations(currency, signal),
    enabled: Boolean(currency),
    staleTime: 5 * 60_000,
  });
}

/** A gift's photo through a short-lived signed link (kept in memory). */
export function useGiftPhoto(fileId: string | undefined, variant: 'thumb' | 'preview') {
  return useQuery({
    queryKey: giftKeys.photo(fileId ?? '', variant),
    queryFn: ({ signal }) => loadFilePreview(fileId ?? '', signal, variant),
    enabled: Boolean(fileId),
    staleTime: 5 * 60_000,
  });
}
