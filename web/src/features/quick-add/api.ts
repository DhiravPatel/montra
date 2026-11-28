import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { quickAddKeys } from './keys';
import type {
  QuickAddDismissInput,
  QuickAddFavourites,
  QuickAddFromTransactionInput,
  QuickAddSort,
  QuickAddTemplate,
  QuickAddTemplateInput,
  QuickAddTemplateList,
  QuickAddTemplatePatch,
  QuickAddUseInput,
  QuickAddUseResult,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function idempotent(key: string) {
  return { 'Idempotency-Key': key };
}

/**
 * Quick Add (WAVE4 §3). Creates and uses carry an Idempotency-Key, so a
 * double tap records once; edits carry the template's version and pin
 * changes the pinned list's version (409 VERSION_CONFLICT → reload). A use
 * records an ordinary transaction on the server; Undo is the existing void.
 */
export const quickAddApi = {
  favourites: (signal?: AbortSignal): Promise<QuickAddFavourites> =>
    apiData(api.GET('/quick-add/favourites', { ...signalOption(signal) })),
  list: (sort: QuickAddSort, signal?: AbortSignal): Promise<QuickAddTemplateList> =>
    apiData(
      api.GET('/quick-add/templates', { params: { query: { sort } }, ...signalOption(signal) }),
    ),
  get: (id: string, signal?: AbortSignal): Promise<QuickAddTemplate> =>
    apiData(
      api.GET('/quick-add/templates/{id}', { params: { path: { id } }, ...signalOption(signal) }),
    ),
  create: (body: QuickAddTemplateInput, key: string): Promise<QuickAddTemplate> =>
    apiData(api.POST('/quick-add/templates', { params: { header: idempotent(key) }, body })),
  fromTransaction: (body: QuickAddFromTransactionInput, key: string): Promise<QuickAddTemplate> =>
    apiData(
      api.POST('/quick-add/templates/from-transaction', {
        params: { header: idempotent(key) },
        body,
      }),
    ),
  update: (id: string, body: QuickAddTemplatePatch): Promise<QuickAddTemplate> =>
    apiData(api.PATCH('/quick-add/templates/{id}', { params: { path: { id } }, body })),
  remove: (id: string): Promise<unknown> =>
    apiData(api.DELETE('/quick-add/templates/{id}', { params: { path: { id } } })),
  use: (id: string, body: QuickAddUseInput, key: string): Promise<QuickAddUseResult> =>
    apiData(
      api.POST('/quick-add/templates/{id}/use', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  setPins: (pinsVersion: number, templateIds: string[]): Promise<QuickAddTemplateList> =>
    apiData(
      api.PUT('/quick-add/pins', {
        body: { pins_version: pinsVersion, template_ids: templateIds },
      }),
    ),
  pin: (id: string, pinsVersion: number): Promise<QuickAddTemplateList> =>
    apiData(
      api.POST('/quick-add/templates/{id}/pin', {
        params: { path: { id } },
        body: { pins_version: pinsVersion },
      }),
    ),
  unpin: (id: string, pinsVersion: number): Promise<QuickAddTemplateList> =>
    apiData(
      api.POST('/quick-add/templates/{id}/unpin', {
        params: { path: { id } },
        body: { pins_version: pinsVersion },
      }),
    ),
  dismiss: (body: QuickAddDismissInput): Promise<unknown> =>
    apiData(api.POST('/quick-add/suggestions/dismissals', { body })),
  /** Undo a one-tap expense or income: the existing void. */
  voidTransaction: (id: string): Promise<unknown> =>
    apiData(api.DELETE('/transactions/{id}', { params: { path: { id } } })),
  /** Undo a one-tap transfer: the existing transfer void (both sides). */
  voidTransfer: (id: string): Promise<unknown> =>
    apiData(api.DELETE('/transactions/transfers/{id}', { params: { path: { id } } })),
};

export function useQuickAddFavourites() {
  return useQuery({
    queryKey: quickAddKeys.favourites(),
    queryFn: ({ signal }) => quickAddApi.favourites(signal),
  });
}

export function useQuickAddTemplates(sort: QuickAddSort) {
  return useQuery({
    queryKey: quickAddKeys.templates(sort),
    queryFn: ({ signal }) => quickAddApi.list(sort, signal),
    placeholderData: keepPreviousData,
  });
}

export function useQuickAddTemplate(id: string) {
  return useQuery({
    queryKey: quickAddKeys.template(id),
    queryFn: ({ signal }) => quickAddApi.get(id, signal),
    enabled: id !== '',
  });
}
