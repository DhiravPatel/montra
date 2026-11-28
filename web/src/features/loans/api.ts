import { keepPreviousData, type QueryClient, skipToken, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { invalidateFinance } from '@/shared/finance/keys';
import type { Transaction } from '@/shared/finance/types';
import { loanKeys } from './keys';
import type {
  LoanComparison,
  LoanDetail,
  LoanEventCreate,
  LoanEventInput,
  LoanFinancialYears,
  LoanInput,
  LoanLenderCSVResult,
  LoanLenderRowInput,
  LoanLinkInput,
  Loan,
  LoanListStatus,
  LoanPlannerInput,
  LoanPlannerResult,
  LoanPlannerSetup,
  LoanPreview,
  LoanSchedule,
  LoanSuggestions,
  LoansSummary,
  LoanTimelineEntry,
  LoanUpdate,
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
 * Loans & EMI Planner (WAVE3 §1). A loan is a plan beside the ledger: no
 * call here ever changes an account balance. Every change carries the
 * version the screen showed, so a change made elsewhere answers 409
 * VERSION_CONFLICT instead of acting on a loan the person has not seen.
 * Previews, what-ifs and planner runs are never saved.
 */
export const loansApi = {
  list: (status: LoanListStatus, signal?: AbortSignal): Promise<Loan[]> =>
    apiData(api.GET('/loans', { params: { query: { status } }, ...signalOption(signal) })),
  summary: (signal?: AbortSignal): Promise<LoansSummary> =>
    apiData(api.GET('/loans/summary', signalOption(signal))),
  preview: (body: LoanInput, signal?: AbortSignal): Promise<LoanPreview> =>
    apiData(api.POST('/loans/preview', { body, ...signalOption(signal) })),
  /** A retry with the same key replays the first result instead of adding the loan twice. */
  create: (body: LoanInput, key: string): Promise<LoanDetail> =>
    apiData(api.POST('/loans', { params: { header: idempotent(key) }, body })),
  get: (id: string, signal?: AbortSignal): Promise<LoanDetail> =>
    apiData(api.GET('/loans/{id}', { ...path(id), ...signalOption(signal) })),
  update: (id: string, body: LoanUpdate): Promise<LoanDetail> =>
    apiData(api.PATCH('/loans/{id}', { ...path(id), body })),
  archive: (id: string, version: number): Promise<LoanDetail> =>
    apiData(api.POST('/loans/{id}/archive', { ...path(id), body: { version } })),
  unarchive: (id: string, version: number): Promise<LoanDetail> =>
    apiData(api.POST('/loans/{id}/unarchive', { ...path(id), body: { version } })),
  schedule: (id: string, signal?: AbortSignal): Promise<LoanSchedule> =>
    apiData(api.GET('/loans/{id}/schedule', { ...path(id), ...signalOption(signal) })),
  /** Old and new schedules side by side. Nothing is saved. */
  whatIf: (id: string, events: LoanEventInput[], signal?: AbortSignal): Promise<LoanComparison> =>
    apiData(
      api.POST('/loans/{id}/what-if', { ...path(id), body: { events }, ...signalOption(signal) }),
    ),
  /** A retry with the same key replays the first result instead of recording it twice. */
  recordEvent: (id: string, body: LoanEventCreate, key: string): Promise<LoanDetail> =>
    apiData(
      api.POST('/loans/{id}/events', { params: { path: { id }, header: idempotent(key) }, body }),
    ),
  confirmEvent: (id: string, eventId: string, version: number): Promise<LoanDetail> =>
    apiData(
      api.POST('/loans/{id}/events/{event_id}/confirm', {
        params: { path: { id, event_id: eventId } },
        body: { version },
      }),
    ),
  voidEvent: (id: string, eventId: string, version: number, reason: string): Promise<LoanDetail> =>
    apiData(
      api.POST('/loans/{id}/events/{event_id}/void', {
        params: { path: { id, event_id: eventId } },
        body: { version, ...(reason ? { reason } : {}) },
      }),
    ),
  timeline: (id: string, signal?: AbortSignal): Promise<LoanTimelineEntry[]> =>
    apiData(api.GET('/loans/{id}/timeline', { ...path(id), ...signalOption(signal) })),
  financialYears: (id: string, signal?: AbortSignal): Promise<LoanFinancialYears> =>
    apiData(api.GET('/loans/{id}/financial-years', { ...path(id), ...signalOption(signal) })),
  suggestions: (id: string, signal?: AbortSignal): Promise<LoanSuggestions> =>
    apiData(api.GET('/loans/{id}/suggestions', { ...path(id), ...signalOption(signal) })),
  /** "This is EMI #n": links only; no balance changes. */
  link: (id: string, version: number, links: LoanLinkInput[], key: string): Promise<LoanDetail> =>
    apiData(
      api.POST('/loans/{id}/links', {
        params: { path: { id }, header: idempotent(key) },
        body: { version, links },
      }),
    ),
  unlink: (id: string, linkId: string, version: number): Promise<LoanDetail> =>
    apiData(
      api.DELETE('/loans/{id}/links/{link_id}', {
        params: { path: { id, link_id: linkId }, query: { version } },
      }),
    ),
  /** Reads a pasted lender table. Nothing is saved. */
  parseLenderSchedule: (currency: string, csv: string): Promise<LoanLenderCSVResult> =>
    apiData(api.POST('/loans/lender-schedule/parse', { body: { currency, csv } })),
  replaceLenderSchedule: (
    id: string,
    version: number,
    rows: LoanLenderRowInput[],
  ): Promise<LoanDetail> =>
    apiData(api.PUT('/loans/{id}/lender-schedule', { ...path(id), body: { version, rows } })),
  useFormula: (id: string, version: number): Promise<LoanDetail> =>
    apiData(api.POST('/loans/{id}/use-formula', { ...path(id), body: { version } })),
  planner: (signal?: AbortSignal): Promise<LoanPlannerSetup> =>
    apiData(api.GET('/loans/planner', signalOption(signal))),
  /** Runs the plan. Nothing is saved. */
  simulate: (body: LoanPlannerInput, signal?: AbortSignal): Promise<LoanPlannerResult> =>
    apiData(api.POST('/loans/planner/simulate', { body, ...signalOption(signal) })),
  savePreset: (body: LoanPlannerInput): Promise<LoanPlannerSetup> =>
    apiData(api.PUT('/loans/planner/preset', { body })),
  /** Your posted transactions in one currency (newest first), for linking a payment by hand. */
  transactions: (currency: string, q: string, signal?: AbortSignal): Promise<Transaction[]> =>
    apiData(
      api.GET('/transactions', {
        params: { query: { currency, status: 'posted', limit: 50, ...(q ? { q } : {}) } },
        ...signalOption(signal),
      }),
    ),
};

/** After a loan write: show the new loan at once and refresh everything derived from it. */
export function afterLoanWrite(queryClient: QueryClient, loan: LoanDetail): void {
  queryClient.setQueryData(loanKeys.detail(loan.id), loan);
  void invalidateFinance(queryClient);
}

export function useLoans(status: LoanListStatus) {
  return useQuery({
    queryKey: loanKeys.list(status),
    queryFn: ({ signal }) => loansApi.list(status, signal),
  });
}

export function useLoansSummary() {
  return useQuery({
    queryKey: loanKeys.summary(),
    queryFn: ({ signal }) => loansApi.summary(signal),
  });
}

/** The add form's live preview; null input waits for complete terms. */
export function useLoanPreview(body: LoanInput | null) {
  return useQuery({
    queryKey: loanKeys.preview(body ?? {}),
    queryFn: body ? ({ signal }) => loansApi.preview(body, signal) : skipToken,
    placeholderData: keepPreviousData,
    retry: false,
  });
}

export function useLoan(id: string) {
  return useQuery({
    queryKey: loanKeys.detail(id),
    queryFn: ({ signal }) => loansApi.get(id, signal),
    enabled: Boolean(id),
  });
}

export function useLoanSchedule(id: string) {
  return useQuery({
    queryKey: loanKeys.schedule(id),
    queryFn: ({ signal }) => loansApi.schedule(id, signal),
    enabled: Boolean(id),
  });
}

export function useLoanTimeline(id: string) {
  return useQuery({
    queryKey: loanKeys.timeline(id),
    queryFn: ({ signal }) => loansApi.timeline(id, signal),
    enabled: Boolean(id),
  });
}

export function useLoanFinancialYears(id: string) {
  return useQuery({
    queryKey: loanKeys.financialYears(id),
    queryFn: ({ signal }) => loansApi.financialYears(id, signal),
    enabled: Boolean(id),
  });
}

export function useLoanSuggestions(id: string, enabled = true) {
  return useQuery({
    queryKey: loanKeys.suggestions(id),
    queryFn: ({ signal }) => loansApi.suggestions(id, signal),
    enabled: enabled && Boolean(id),
  });
}

/** A what-if comparison for a set of hypothetical events (null waits). Never saved. */
export function useWhatIf(id: string, events: LoanEventInput[] | null) {
  return useQuery({
    queryKey: loanKeys.whatIf(id, { events: events ?? [] }),
    queryFn: ({ signal }) => loansApi.whatIf(id, events ?? [], signal),
    enabled: events !== null && events.length > 0,
    placeholderData: keepPreviousData,
    retry: false,
  });
}

export function useLoanTransactions(currency: string, q: string, enabled: boolean) {
  return useQuery({
    queryKey: loanKeys.transactions(currency, q),
    queryFn: ({ signal }) => loansApi.transactions(currency, q, signal),
    enabled: enabled && Boolean(currency),
    placeholderData: keepPreviousData,
  });
}

export function usePlannerSetup() {
  return useQuery({
    queryKey: loanKeys.planner(),
    queryFn: ({ signal }) => loansApi.planner(signal),
  });
}
