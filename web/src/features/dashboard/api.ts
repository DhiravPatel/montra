import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { commaSeparatedArrays } from '@/shared/api/query';
import { apiData, apiEnvelope } from '@/shared/api/request';
import type { operations } from '@/shared/api/schema';
import { financeKeys } from '@/shared/finance/keys';
import type {
  DashboardPlanning,
  DashboardSummary,
  Widget,
  WidgetsPatch,
} from '@/shared/finance/types';

/** The planning cards' data and when the server produced it (`meta.timestamp`). */
export interface PlanningResult {
  planning: DashboardPlanning;
  generatedAt: string;
}

export type DashboardQuery = NonNullable<operations['dashboard-summary']['parameters']['query']>;

/** Dashboard endpoints (spec §4.2, §20B.3). Every figure is computed by the API. */
export const dashboardApi = {
  summary: (query: DashboardQuery, signal?: AbortSignal): Promise<DashboardSummary> =>
    apiData(
      api.GET('/dashboard/summary', {
        params: { query },
        querySerializer: commaSeparatedArrays,
        ...(signal ? { signal } : {}),
      }),
    ),
  widgets: (signal?: AbortSignal): Promise<Widget[]> =>
    apiData(api.GET('/dashboard/widgets', signal ? { signal } : {})),
  updateWidgets: (body: WidgetsPatch): Promise<Widget[]> =>
    apiData(api.PATCH('/dashboard/widgets', { body })),
  /**
   * Budget alerts, budgets (fullest first), upcoming items (overdue first),
   * renewals, recurring commitments, goals and group balances with their
   * counts: one request for every planning card.
   */
  planning: async (signal?: AbortSignal): Promise<PlanningResult> => {
    const envelope = await apiEnvelope(api.GET('/dashboard/planning', signal ? { signal } : {}));
    return { planning: envelope.data, generatedAt: envelope.meta.timestamp };
  },
};

/**
 * Think Twice at a glance (the think_twice widget; GET /think-twice/summary).
 * Same key as the Think Twice screens, so their writes refresh it.
 */
export function useThinkTwiceSummary() {
  return useQuery({
    queryKey: [...financeKeys.all, 'think-twice', 'summary'] as const,
    queryFn: ({ signal }) => apiData(api.GET('/think-twice/summary', { signal })),
  });
}

/** What employers owe and open claims (the claims widget; same key as Reimbursement Claims). */
export function useClaimsSummary() {
  return useQuery({
    queryKey: [...financeKeys.all, 'claims', 'summary'] as const,
    queryFn: ({ signal }) => apiData(api.GET('/claims/summary', { signal })),
  });
}

/** Lend & Borrow totals and the next promise date (the lend_borrow widget; same key as the feature's). */
export function useLendBorrowSummary() {
  return useQuery({
    queryKey: [...financeKeys.all, 'lend-borrow', 'summary'] as const,
    queryFn: ({ signal }) => apiData(api.GET('/lend-borrow/summary', { signal })),
  });
}

/**
 * Open loans: outstanding and monthly EMI per currency, the next EMI and
 * the debt-free date (the loans widget; same key as the Loans screens).
 */
export function useLoansSummary() {
  return useQuery({
    queryKey: [...financeKeys.all, 'loans', 'summary'] as const,
    queryFn: ({ signal }) => apiData(api.GET('/loans/summary', { signal })),
  });
}

/**
 * Tax Saver this financial year: each category against its limit, sources to
 * confirm and the limits table's FY, Act and review status (the tax_saver
 * widget; same key as the Tax Saver screens). `show` says whether to draw it
 * (January–March, or pinned).
 */
export function useTaxSaverSummary() {
  return useQuery({
    queryKey: [...financeKeys.all, 'tax-saver', 'summary'] as const,
    queryFn: ({ signal }) => apiData(api.GET('/tax-saver/summary', { signal })),
  });
}

/**
 * Managed credit cards: outstanding, limits and utilization per currency,
 * the soonest due date and what needs attention (the cards widget; same key
 * as the Credit Card Manager screens).
 */
export function useCardsSummary() {
  return useQuery({
    queryKey: [...financeKeys.all, 'cards', 'summary'] as const,
    queryFn: ({ signal }) => apiData(api.GET('/cards/summary', { signal })),
  });
}

/**
 * Upcoming gift events in your register and the one you co-edit (the
 * gift_events widget; same key as the Gift Register screens).
 */
export function useGiftUpcoming() {
  return useQuery({
    queryKey: [...financeKeys.all, 'gift-register', 'upcoming', 30, 5] as const,
    queryFn: ({ signal }) =>
      apiData(
        api.GET('/gift-register/upcoming', { params: { query: { days: 30, limit: 5 } }, signal }),
      ),
  });
}

/**
 * Things I Own at a glance: coverage ending soon and services due (the
 * ownership widget; same key as the Things I Own screens).
 */
export function useOwnershipSummary() {
  return useQuery({
    queryKey: [...financeKeys.all, 'things-i-own', 'summary'] as const,
    queryFn: ({ signal }) => apiData(api.GET('/owned-items/summary', { signal })),
  });
}

/**
 * My open kitties across groups with cash on hand and my position (the
 * kitty widget; same key as the Kitty screens, so their writes refresh it).
 */
export function useMyKitties() {
  return useQuery({
    queryKey: [...financeKeys.all, 'kitty', 'mine'] as const,
    queryFn: ({ signal }) => apiData(api.GET('/kitties', { signal })),
  });
}

/** The caller's cash drawers (the cash_drawer widget; GET /cash-drawer). */
export function useCashDrawers() {
  return useQuery({
    queryKey: [...financeKeys.all, 'cash-drawer', 'drawers'] as const,
    queryFn: ({ signal }) => apiData(api.GET('/cash-drawer', { signal })),
  });
}

export function useDashboardSummary(query: DashboardQuery, enabled: boolean) {
  return useQuery({
    queryKey: financeKeys.dashboard(query),
    queryFn: ({ signal }) => dashboardApi.summary(query, signal),
    enabled,
    placeholderData: keepPreviousData,
  });
}

export function useWidgetLayout() {
  return useQuery({
    queryKey: financeKeys.widgets(),
    queryFn: ({ signal }) => dashboardApi.widgets(signal),
    staleTime: 5 * 60_000,
  });
}

/** Shared by every planning card; fetched only while at least one of them is shown. */
export function useDashboardPlanning(enabled: boolean) {
  return useQuery({
    queryKey: financeKeys.dashboardPlanning(),
    queryFn: ({ signal }) => dashboardApi.planning(signal),
    enabled,
  });
}
