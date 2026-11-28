import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { investmentKeys } from './keys';
import type {
  Holding,
  HoldingDetail,
  HoldingInput,
  HoldingMatureInput,
  HoldingPatch,
  InvestmentCalcInput,
  InvestmentCalcResult,
  InvestmentFlowInput,
  InvestmentLinkCandidate,
  InvestmentSettings,
  InvestmentSIPSuggestions,
  InvestmentValueInput,
  NetWorthBreakdown,
  NetWorthTimeline,
  Portfolio,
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

/**
 * Investments & Net Worth (WAVE3 §3). Creates carry an Idempotency-Key so a
 * retry never records a flow twice; edits carry the version the screen
 * showed (409 VERSION_CONFLICT → reload). Every figure comes from the
 * server exactly: maturity values, XIRR and net worth are never computed
 * here.
 */
export const investmentsApi = {
  portfolio: (display: string, signal?: AbortSignal): Promise<Portfolio> =>
    apiData(
      api.GET('/investments/portfolio', {
        params: { query: display ? { display_currency: display } : {} },
        ...signalOption(signal),
      }),
    ),
  list: (status: 'open' | 'ended' | 'archived' | 'all', signal?: AbortSignal): Promise<Holding[]> =>
    apiData(
      api.GET('/investments/holdings', { params: { query: { status } }, ...signalOption(signal) }),
    ),
  create: (body: HoldingInput, key: string): Promise<HoldingDetail> =>
    apiData(api.POST('/investments/holdings', { params: { header: idempotent(key) }, body })),
  calculate: (body: InvestmentCalcInput): Promise<InvestmentCalcResult> =>
    apiData(api.POST('/investments/calculate', { body })),
  get: (id: string, signal?: AbortSignal): Promise<HoldingDetail> =>
    apiData(api.GET('/investments/holdings/{id}', { ...path(id), ...signalOption(signal) })),
  update: (id: string, body: HoldingPatch): Promise<HoldingDetail> =>
    apiData(api.PATCH('/investments/holdings/{id}', { ...path(id), body })),
  archive: (id: string, version: number): Promise<HoldingDetail> =>
    apiData(api.POST('/investments/holdings/{id}/archive', { ...path(id), body: { version } })),
  restore: (id: string, version: number): Promise<HoldingDetail> =>
    apiData(api.POST('/investments/holdings/{id}/restore', { ...path(id), body: { version } })),
  close: (id: string, version: number, date: string): Promise<HoldingDetail> =>
    apiData(api.POST('/investments/holdings/{id}/close', { ...path(id), body: { version, date } })),
  mature: (id: string, body: HoldingMatureInput): Promise<HoldingDetail> =>
    apiData(api.POST('/investments/holdings/{id}/mature', { ...path(id), body })),
  addFlow: (id: string, body: InvestmentFlowInput, key: string): Promise<HoldingDetail> =>
    apiData(
      api.POST('/investments/holdings/{id}/flows', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  voidFlow: (id: string, flowId: string): Promise<HoldingDetail> =>
    apiData(
      api.POST('/investments/holdings/{id}/flows/{flowId}/void', {
        params: { path: { id, flowId } },
      }),
    ),
  addValue: (id: string, body: InvestmentValueInput, key: string): Promise<HoldingDetail> =>
    apiData(
      api.POST('/investments/holdings/{id}/values', {
        params: { path: { id }, header: idempotent(key) },
        body,
      }),
    ),
  voidValue: (id: string, valueId: string): Promise<HoldingDetail> =>
    apiData(
      api.POST('/investments/holdings/{id}/values/{valueId}/void', {
        params: { path: { id, valueId } },
      }),
    ),
  candidates: (
    id: string,
    query: { kind: InvestmentFlowInput['kind']; amount: string; date: string },
    signal?: AbortSignal,
  ): Promise<InvestmentLinkCandidate[]> =>
    apiData(
      api.GET('/investments/holdings/{id}/link-candidates', {
        params: { path: { id }, query },
        ...signalOption(signal),
      }),
    ),
  sip: (id: string, signal?: AbortSignal): Promise<InvestmentSIPSuggestions> =>
    apiData(
      api.GET('/investments/holdings/{id}/sip-suggestions', {
        ...path(id),
        ...signalOption(signal),
      }),
    ),
  settings: (signal?: AbortSignal): Promise<InvestmentSettings> =>
    apiData(api.GET('/investments/settings', { ...signalOption(signal) })),
  saveSettings: (body: { value_reminder: boolean; version: number }): Promise<InvestmentSettings> =>
    apiData(api.PUT('/investments/settings', { body })),
  netWorth: (days: number, display: string, signal?: AbortSignal): Promise<NetWorthTimeline> =>
    apiData(
      api.GET('/net-worth', {
        params: { query: { days, ...(display ? { display_currency: display } : {}) } },
        ...signalOption(signal),
      }),
    ),
  breakdown: (date: string, display: string, signal?: AbortSignal): Promise<NetWorthBreakdown> =>
    apiData(
      api.GET('/net-worth/breakdown', {
        params: {
          query: { ...(date ? { date } : {}), ...(display ? { display_currency: display } : {}) },
        },
        ...signalOption(signal),
      }),
    ),
};

export function usePortfolio(display: string) {
  return useQuery({
    queryKey: investmentKeys.portfolio(display),
    queryFn: ({ signal }) => investmentsApi.portfolio(display, signal),
    placeholderData: keepPreviousData,
  });
}

export function useEndedHoldings(status: 'ended' | 'archived') {
  return useQuery({
    queryKey: investmentKeys.list(status),
    queryFn: ({ signal }) => investmentsApi.list(status, signal),
  });
}

export function useHolding(id: string) {
  return useQuery({
    queryKey: investmentKeys.holding(id),
    queryFn: ({ signal }) => investmentsApi.get(id, signal),
  });
}

export function useSipSuggestions(id: string, enabled: boolean) {
  return useQuery({
    queryKey: investmentKeys.sip(id),
    queryFn: ({ signal }) => investmentsApi.sip(id, signal),
    enabled,
  });
}

export function useInvestmentSettings() {
  return useQuery({
    queryKey: investmentKeys.settings(),
    queryFn: ({ signal }) => investmentsApi.settings(signal),
  });
}

export function useNetWorth(days: number, display: string) {
  return useQuery({
    queryKey: investmentKeys.netWorth(days, display),
    queryFn: ({ signal }) => investmentsApi.netWorth(days, display, signal),
    placeholderData: keepPreviousData,
  });
}

export function useNetWorthBreakdown(date: string, display: string) {
  return useQuery({
    queryKey: investmentKeys.breakdown(date, display),
    queryFn: ({ signal }) => investmentsApi.breakdown(date, display, signal),
  });
}
