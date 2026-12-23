import { useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { renewalKeys } from './keys';
import type {
  ListShow,
  RenewalDocument,
  RenewalDocumentInput,
  RenewalDocumentPatch,
  RenewalRenewInput,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function path(id: string) {
  return { params: { path: { id } } };
}

/**
 * Renewals and Documents (FEATURES §3.55). Creates carry an Idempotency-Key
 * so a retry never adds a document twice; edits and actions carry the
 * version the screen showed (409 VERSION_CONFLICT → reload). The state and
 * the days left come from the server, on the person's own calendar.
 */
export const renewalsApi = {
  list: (show: ListShow, signal?: AbortSignal): Promise<RenewalDocument[]> =>
    apiData(api.GET('/renewals', { params: { query: { show } }, ...signalOption(signal) })),
  get: (id: string, signal?: AbortSignal): Promise<RenewalDocument> =>
    apiData(api.GET('/renewals/{id}', { ...path(id), ...signalOption(signal) })),
  create: (body: RenewalDocumentInput, key: string): Promise<RenewalDocument> =>
    apiData(api.POST('/renewals', { body, params: { header: { 'Idempotency-Key': key } } })),
  update: (id: string, body: RenewalDocumentPatch): Promise<RenewalDocument> =>
    apiData(api.PATCH('/renewals/{id}', { ...path(id), body })),
  renew: (id: string, body: RenewalRenewInput): Promise<RenewalDocument> =>
    apiData(api.POST('/renewals/{id}/renew', { ...path(id), body })),
  archive: (id: string, version: number): Promise<RenewalDocument> =>
    apiData(api.POST('/renewals/{id}/archive', { ...path(id), body: { version } })),
  restore: (id: string, version: number): Promise<RenewalDocument> =>
    apiData(api.POST('/renewals/{id}/restore', { ...path(id), body: { version } })),
  remove: (id: string, version: number) =>
    apiData(api.DELETE('/renewals/{id}', { params: { path: { id }, query: { version } } })),
};

export function useRenewals(show: ListShow) {
  return useQuery({
    queryKey: renewalKeys.list(show),
    queryFn: ({ signal }) => renewalsApi.list(show, signal),
  });
}

export function useRenewal(id: string) {
  return useQuery({
    queryKey: renewalKeys.document(id),
    queryFn: ({ signal }) => renewalsApi.get(id, signal),
  });
}
