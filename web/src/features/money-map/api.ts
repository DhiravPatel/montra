import { type QueryClient, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData, apiEnvelope } from '@/shared/api/request';
import { moneyMapKeys } from './keys';
import type {
  MoneyMapAccessEntry,
  MoneyMapContact,
  MoneyMapContactInput,
  MoneyMapDocument,
  MoneyMapEntry,
  MoneyMapEntryInput,
  MoneyMapFields,
  MoneyMapFriend,
  MoneyMapHome,
  MoneyMapLetter,
  MoneyMapPullSection,
  MoneyMapRulesInput,
  MoneyMapSection,
  MoneyMapSectionKey,
  MoneyMapSourceOption,
  MoneyMapTrustedPerson,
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
 * Money Map & Trusted Contact (spec §8). Edits carry the version the screen
 * showed, so a change made elsewhere answers 409 VERSION_CONFLICT. Adding,
 * changing or removing a contact, saving the release rules, sharing now and
 * denying a request need a recent re-authentication: call them through
 * useReauth().withReauth(). The server re-checks everything.
 */
export const moneyMapApi = {
  home: (signal?: AbortSignal): Promise<MoneyMapHome> =>
    apiData(api.GET('/money-map', signalOption(signal))),
  start: (): Promise<MoneyMapHome> => apiData(api.POST('/money-map/start')),
  section: (section: MoneyMapSectionKey, signal?: AbortSignal): Promise<MoneyMapSection> =>
    apiData(
      api.GET('/money-map/sections/{section}', {
        params: { path: { section } },
        ...signalOption(signal),
      }),
    ),
  setRelevant: (
    section: MoneyMapSectionKey,
    relevant: boolean,
    version: number,
  ): Promise<MoneyMapHome> =>
    apiData(
      api.PATCH('/money-map/sections/{section}', {
        params: { path: { section } },
        body: { relevant, version },
      }),
    ),
  letter: (signal?: AbortSignal): Promise<MoneyMapLetter> =>
    apiData(api.GET('/money-map/letter', signalOption(signal))),
  setLetter: (letter: string, version: number): Promise<MoneyMapHome> =>
    apiData(api.PUT('/money-map/letter', { body: { letter, version } })),
  review: (version: number): Promise<MoneyMapHome> =>
    apiData(api.POST('/money-map/review', { body: { version } })),
  checkIn: (): Promise<MoneyMapHome> => apiData(api.POST('/money-map/check-in')),
  sources: (section: MoneyMapPullSection, signal?: AbortSignal): Promise<MoneyMapSourceOption[]> =>
    apiData(
      api.GET('/money-map/sources', { params: { query: { section } }, ...signalOption(signal) }),
    ),
  /** A retry with the same key replays the first result instead of adding the entry twice. */
  createEntry: (body: MoneyMapEntryInput, key: string): Promise<MoneyMapEntry> =>
    apiData(api.POST('/money-map/entries', { params: { header: idempotent(key) }, body })),
  updateEntry: (id: string, fields: MoneyMapFields, version: number): Promise<MoneyMapEntry> =>
    apiData(api.PATCH('/money-map/entries/{id}', { ...path(id), body: { fields, version } })),
  deleteEntry: (id: string, version: number): Promise<unknown> =>
    apiData(
      api.DELETE('/money-map/entries/{id}', { params: { path: { id }, query: { version } } }),
    ),
  saveRules: (body: MoneyMapRulesInput): Promise<MoneyMapHome> =>
    apiData(api.PUT('/money-map/release-settings', { body })),
  addContact: (body: MoneyMapContactInput, key: string): Promise<MoneyMapContact> =>
    apiData(api.POST('/money-map/contacts', { params: { header: idempotent(key) }, body })),
  updateContact: (
    id: string,
    sections: MoneyMapContactInput['sections'],
    version: number,
  ): Promise<MoneyMapContact> =>
    apiData(api.PATCH('/money-map/contacts/{id}', { ...path(id), body: { sections, version } })),
  removeContact: (id: string, version: number): Promise<unknown> =>
    apiData(
      api.DELETE('/money-map/contacts/{id}', { params: { path: { id }, query: { version } } }),
    ),
  preview: (id: string, signal?: AbortSignal): Promise<MoneyMapDocument> =>
    apiData(api.GET('/money-map/contacts/{id}/preview', { ...path(id), ...signalOption(signal) })),
  share: (id: string): Promise<MoneyMapContact> =>
    apiData(api.POST('/money-map/contacts/{id}/share', path(id))),
  unshare: (id: string): Promise<MoneyMapContact> =>
    apiData(api.DELETE('/money-map/contacts/{id}/share', path(id))),
  deny: (requestId: string): Promise<MoneyMapHome> =>
    apiData(api.POST('/money-map/requests/{id}/deny', path(requestId))),
  revoke: (version: number): Promise<MoneyMapHome> =>
    apiData(api.POST('/money-map/revoke', { body: { version } })),
  accessLog: (signal?: AbortSignal): Promise<MoneyMapAccessEntry[]> =>
    apiData(
      api.GET('/money-map/access-log', {
        params: { query: { limit: 100 } },
        ...signalOption(signal),
      }),
    ),
  /** Your friends: the people you can name as trusted contacts. */
  friends: (signal?: AbortSignal): Promise<MoneyMapFriend[]> =>
    apiData(api.GET('/connections', signalOption(signal))),

  // Contact side
  trusted: (signal?: AbortSignal): Promise<MoneyMapTrustedPerson[]> =>
    apiData(api.GET('/money-map/trusted', signalOption(signal))),
  accept: (id: string, version: number): Promise<MoneyMapTrustedPerson> =>
    apiData(api.POST('/money-map/trusted/{id}/accept', { ...path(id), body: { version } })),
  decline: (id: string, version: number): Promise<MoneyMapTrustedPerson> =>
    apiData(api.POST('/money-map/trusted/{id}/decline', { ...path(id), body: { version } })),
  /** A retry with the same key replays the first request instead of asking twice. */
  request: (id: string, note: string, key: string): Promise<MoneyMapTrustedPerson> =>
    apiData(
      api.POST('/money-map/trusted/{id}/request', {
        params: { path: { id }, header: idempotent(key) },
        body: note ? { note } : {},
      }),
    ),
  /** Every open is in the person's access log. */
  snapshot: (id: string, signal?: AbortSignal): Promise<MoneyMapDocument> =>
    apiData(api.GET('/money-map/snapshots/{id}', { ...path(id), ...signalOption(signal) })),
  /** The watermarked PDF, streamed in the response (no public link). Logged as a download. */
  snapshotPdf: (id: string): Promise<Blob> =>
    apiEnvelope(api.GET('/money-map/snapshots/{id}/pdf', { ...path(id), parseAs: 'blob' })),
};

/** After an owner write: refresh the map, its sections and the access log. */
export function afterMapWrite(queryClient: QueryClient, home?: MoneyMapHome): void {
  if (home) queryClient.setQueryData(moneyMapKeys.home(), home);
  void queryClient.invalidateQueries({ queryKey: moneyMapKeys.all });
}

export function useMoneyMapHome() {
  return useQuery({
    queryKey: moneyMapKeys.home(),
    queryFn: ({ signal }) => moneyMapApi.home(signal),
  });
}

export function useMoneyMapSection(section: MoneyMapSectionKey, enabled = true) {
  return useQuery({
    queryKey: moneyMapKeys.section(section),
    queryFn: ({ signal }) => moneyMapApi.section(section, signal),
    enabled,
  });
}

export function useMoneyMapSources(section: MoneyMapPullSection, enabled: boolean) {
  return useQuery({
    queryKey: moneyMapKeys.sources(section),
    queryFn: ({ signal }) => moneyMapApi.sources(section, signal),
    enabled,
  });
}

export function useMoneyMapLetter(enabled = true) {
  return useQuery({
    queryKey: moneyMapKeys.letter(),
    queryFn: ({ signal }) => moneyMapApi.letter(signal),
    enabled,
  });
}

export function useAccessLog() {
  return useQuery({
    queryKey: moneyMapKeys.accessLog(),
    queryFn: ({ signal }) => moneyMapApi.accessLog(signal),
  });
}

export function usePreview(contactId: string) {
  return useQuery({
    queryKey: moneyMapKeys.preview(contactId),
    queryFn: ({ signal }) => moneyMapApi.preview(contactId, signal),
    enabled: Boolean(contactId),
  });
}

export function useMapFriends(enabled: boolean) {
  return useQuery({
    queryKey: moneyMapKeys.friends(),
    queryFn: ({ signal }) => moneyMapApi.friends(signal),
    enabled,
    staleTime: 60_000,
  });
}

export function useTrusted() {
  return useQuery({
    queryKey: moneyMapKeys.trusted(),
    queryFn: ({ signal }) => moneyMapApi.trusted(signal),
  });
}

export function useSnapshot(id: string) {
  return useQuery({
    queryKey: moneyMapKeys.snapshot(id),
    queryFn: ({ signal }) => moneyMapApi.snapshot(id, signal),
    enabled: Boolean(id),
    // A view is logged for the person: open it once per visit, not on every focus.
    refetchOnWindowFocus: false,
    staleTime: Infinity,
    gcTime: 0,
  });
}
