import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { forecastKeys } from './keys';
import type {
  CashForecast,
  ForecastSettings,
  ForecastSettingsInput,
  LinkCandidate,
  PlannedItem,
  PlannedItemDoneInput,
  PlannedItemInput,
  PlannedItemPatch,
  PlannedStatusFilter,
  SafeToSpendSummary,
  WhatIfInput,
} from './types';
import { HORIZONS } from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

function path(id: string) {
  return { params: { path: { id } } };
}

/** 0 means "use the saved horizon"; null means "use the saved pending choice". */
function forecastQuery(horizon: number, includePending: boolean | null) {
  const days = HORIZONS.find((value) => value === horizon);
  return {
    ...(days ? { horizon_days: days } : {}),
    ...(includePending === null
      ? {}
      : { include_pending: includePending ? ('true' as const) : ('false' as const) }),
  };
}

/**
 * Cash-flow Forecast & Safe to Spend (WAVE4 §1). Every figure (balances,
 * low days, safe to spend) is the server's: nothing is added up here.
 * Creates carry an Idempotency-Key; edits carry the version the screen
 * showed (409 VERSION_CONFLICT → reload). A what-if is a POST that saves
 * nothing.
 */
export const forecastApi = {
  get: (
    horizon: number,
    includePending: boolean | null,
    signal?: AbortSignal,
  ): Promise<CashForecast> =>
    apiData(
      api.GET('/forecast', {
        params: { query: forecastQuery(horizon, includePending) },
        ...signalOption(signal),
      }),
    ),
  whatIf: (body: WhatIfInput): Promise<CashForecast> =>
    apiData(api.POST('/forecast/what-if', { body })),
  safeToSpend: (signal?: AbortSignal): Promise<SafeToSpendSummary> =>
    apiData(api.GET('/forecast/safe-to-spend', signalOption(signal))),
  planned: (status: PlannedStatusFilter, signal?: AbortSignal): Promise<PlannedItem[]> =>
    apiData(
      api.GET('/forecast/planned', { params: { query: { status } }, ...signalOption(signal) }),
    ),
  createPlanned: (body: PlannedItemInput, key: string): Promise<PlannedItem> =>
    apiData(
      api.POST('/forecast/planned', { params: { header: { 'Idempotency-Key': key } }, body }),
    ),
  updatePlanned: (id: string, body: PlannedItemPatch): Promise<PlannedItem> =>
    apiData(api.PATCH('/forecast/planned/{id}', { ...path(id), body })),
  markDone: (id: string, body: PlannedItemDoneInput): Promise<PlannedItem> =>
    apiData(api.POST('/forecast/planned/{id}/done', { ...path(id), body })),
  reopen: (id: string, version: number): Promise<PlannedItem> =>
    apiData(api.POST('/forecast/planned/{id}/reopen', { ...path(id), body: { version } })),
  remove: (id: string, version: number): Promise<unknown> =>
    apiData(api.DELETE('/forecast/planned/{id}', { params: { path: { id }, query: { version } } })),
  candidates: (id: string, signal?: AbortSignal): Promise<LinkCandidate[]> =>
    apiData(
      api.GET('/forecast/planned/{id}/link-candidates', { ...path(id), ...signalOption(signal) }),
    ),
  settings: (signal?: AbortSignal): Promise<ForecastSettings> =>
    apiData(api.GET('/forecast/settings', signalOption(signal))),
  saveSettings: (body: ForecastSettingsInput): Promise<ForecastSettings> =>
    apiData(api.PUT('/forecast/settings', { body })),
};

/** The forecast; horizon 0 and includePending null use the saved settings. */
export function useForecast(horizon: number, includePending: boolean | null) {
  return useQuery({
    queryKey: forecastKeys.forecast(horizon, includePending),
    queryFn: ({ signal }) => forecastApi.get(horizon, includePending, signal),
    placeholderData: keepPreviousData,
  });
}

export function useSafeToSpend() {
  return useQuery({
    queryKey: forecastKeys.safeToSpend(),
    queryFn: ({ signal }) => forecastApi.safeToSpend(signal),
  });
}

export function usePlannedItems(status: PlannedStatusFilter) {
  return useQuery({
    queryKey: forecastKeys.planned(status),
    queryFn: ({ signal }) => forecastApi.planned(status, signal),
  });
}

export function useLinkCandidates(id: string, enabled: boolean) {
  return useQuery({
    queryKey: forecastKeys.candidates(id),
    queryFn: ({ signal }) => forecastApi.candidates(id, signal),
    enabled,
  });
}

export function useForecastSettings() {
  return useQuery({
    queryKey: forecastKeys.settings(),
    queryFn: ({ signal }) => forecastApi.settings(signal),
  });
}
