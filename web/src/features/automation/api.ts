import { keepPreviousData, type QueryClient, skipToken, useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { automationKeys } from './keys';
import type {
  AutomationHistoryEntry,
  AutomationPreview,
  AutomationPreviewInput,
  AutomationRule,
  AutomationRuleInput,
  AutomationRulePatch,
  AutomationRules,
  AutomationRun,
  AutomationSuggestion,
  AutomationUndoResult,
  CashDrawer,
  GroupSummary,
  SuggestionFilter,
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
 * Automation Rules (WAVE3 §5): "when a transaction looks like this, do
 * that". Every edit carries the version the screen showed (409
 * VERSION_CONFLICT when it changed elsewhere); creates, duplicates and runs
 * carry an Idempotency-Key so a retry replays the first result.
 */
export const automationApi = {
  rules: (signal?: AbortSignal): Promise<AutomationRules> =>
    apiData(api.GET('/automation/rules', signalOption(signal))),
  rule: (id: string, signal?: AbortSignal): Promise<AutomationRule> =>
    apiData(api.GET('/automation/rules/{id}', { ...path(id), ...signalOption(signal) })),
  create: (body: AutomationRuleInput, key: string): Promise<AutomationRule> =>
    apiData(api.POST('/automation/rules', { params: { header: idempotent(key) }, body })),
  update: (id: string, body: AutomationRulePatch): Promise<AutomationRule> =>
    apiData(api.PATCH('/automation/rules/{id}', { ...path(id), body })),
  remove: async (id: string, version: number): Promise<void> => {
    await apiData(
      api.DELETE('/automation/rules/{id}', { params: { path: { id }, query: { version } } }),
    );
  },
  /** The copy is disabled and placed right after the original. */
  duplicate: (id: string, key: string): Promise<AutomationRule> =>
    apiData(
      api.POST('/automation/rules/{id}/duplicate', {
        params: { path: { id }, header: idempotent(key) },
      }),
    ),
  /** Every rule id in the new order (409 rules_changed when the set differs). */
  reorder: (ruleIds: string[]): Promise<AutomationRules> =>
    apiData(api.POST('/automation/rules/reorder', { body: { rule_ids: ruleIds } })),
  preview: (body: AutomationPreviewInput, signal?: AbortSignal): Promise<AutomationPreview> =>
    apiData(api.POST('/automation/preview', { body, ...signalOption(signal) })),
  startRun: (
    ruleId: string,
    body: { from: string; to: string; version: number },
    key: string,
  ): Promise<AutomationRun> =>
    apiData(
      api.POST('/automation/rules/{id}/runs', {
        params: { path: { id: ruleId }, header: idempotent(key) },
        body,
      }),
    ),
  runs: (signal?: AbortSignal): Promise<AutomationRun[]> =>
    apiData(api.GET('/automation/runs', signalOption(signal))),
  run: (id: string, signal?: AbortSignal): Promise<AutomationRun> =>
    apiData(api.GET('/automation/runs/{id}', { ...path(id), ...signalOption(signal) })),
  cancelRun: (id: string, version: number): Promise<AutomationRun> =>
    apiData(api.POST('/automation/runs/{id}/cancel', { ...path(id), body: { version } })),
  undoRun: (id: string, version: number): Promise<AutomationRun> =>
    apiData(api.POST('/automation/runs/{id}/undo', { ...path(id), body: { version } })),
  history: (transactionId: string, signal?: AbortSignal): Promise<AutomationHistoryEntry[]> =>
    apiData(
      api.GET('/automation/transactions/{id}/history', {
        ...path(transactionId),
        ...signalOption(signal),
      }),
    ),
  /** One rule's changes (applicationId), or every rule change still in effect. */
  undoTransaction: (
    transactionId: string,
    applicationId: string | null,
  ): Promise<AutomationUndoResult> =>
    apiData(
      api.POST('/automation/transactions/{id}/undo', {
        ...path(transactionId),
        body: applicationId ? { application_id: applicationId } : {},
      }),
    ),
  suggestions: (filter: SuggestionFilter, signal?: AbortSignal): Promise<AutomationSuggestion[]> =>
    apiData(
      api.GET('/automation/suggestions', {
        params: { query: { status: filter } },
        ...signalOption(signal),
      }),
    ),
  /** Creates the group expense: the only way a rule's proposal is ever shared. */
  confirmSuggestion: (id: string, version: number): Promise<AutomationSuggestion> =>
    apiData(api.POST('/automation/suggestions/{id}/confirm', { ...path(id), body: { version } })),
  dismissSuggestion: (id: string, version: number): Promise<AutomationSuggestion> =>
    apiData(api.POST('/automation/suggestions/{id}/dismiss', { ...path(id), body: { version } })),
  /** Cash accounts and their envelopes (envelope picker). */
  drawers: (signal?: AbortSignal): Promise<CashDrawer[]> =>
    apiData(api.GET('/cash-drawer', signalOption(signal))),
  /** Your groups (group picker). */
  groups: (signal?: AbortSignal): Promise<GroupSummary[]> =>
    apiData(api.GET('/groups', { params: { query: {} }, ...signalOption(signal) })),
};

/** Refreshes every automation screen (rules, runs, suggestions, histories). */
export function invalidateAutomation(queryClient: QueryClient): Promise<void> {
  return queryClient.invalidateQueries({ queryKey: automationKeys.all });
}

export function useRules() {
  return useQuery({
    queryKey: automationKeys.rules(),
    queryFn: ({ signal }) => automationApi.rules(signal),
  });
}

export function useRule(id: string) {
  return useQuery({
    queryKey: automationKeys.rule(id),
    queryFn: ({ signal }) => automationApi.rule(id, signal),
    enabled: Boolean(id),
  });
}

/**
 * The live preview of a draft or saved rule. `input` is null while the
 * draft is incomplete (nothing to ask); the last answer stays on screen
 * while the next one loads.
 */
export function usePreview(input: AutomationPreviewInput | null) {
  const serialized = input ? JSON.stringify(input) : '';
  return useQuery({
    queryKey: automationKeys.preview(serialized),
    queryFn: input ? ({ signal }) => automationApi.preview(input, signal) : skipToken,
    placeholderData: keepPreviousData,
    staleTime: 30_000,
  });
}

export function useRuns() {
  return useQuery({
    queryKey: automationKeys.runs(),
    queryFn: ({ signal }) => automationApi.runs(signal),
  });
}

/** True while the run or its undo is still working (the page polls). */
export function runIsActive(run: AutomationRun | undefined): boolean {
  if (!run) return false;
  return (
    run.status === 'queued' ||
    run.status === 'running' ||
    run.undo_status === 'queued' ||
    run.undo_status === 'running'
  );
}

export const RUN_POLL_MS = 1500;

export function useRun(id: string) {
  return useQuery({
    queryKey: automationKeys.run(id),
    queryFn: ({ signal }) => automationApi.run(id, signal),
    enabled: Boolean(id),
    refetchInterval: (query) => (runIsActive(query.state.data) ? RUN_POLL_MS : false),
    refetchIntervalInBackground: false,
  });
}

export function useSuggestions(filter: SuggestionFilter) {
  return useQuery({
    queryKey: automationKeys.suggestions(filter),
    queryFn: ({ signal }) => automationApi.suggestions(filter, signal),
  });
}

export function useAutomationHistory(transactionId: string) {
  return useQuery({
    queryKey: automationKeys.history(transactionId),
    queryFn: ({ signal }) => automationApi.history(transactionId, signal),
    enabled: Boolean(transactionId),
  });
}

export function useDrawers(enabled: boolean) {
  return useQuery({
    queryKey: automationKeys.drawers(),
    queryFn: ({ signal }) => automationApi.drawers(signal),
    enabled,
    staleTime: 60_000,
  });
}

export function useGroups(enabled: boolean) {
  return useQuery({
    queryKey: automationKeys.groups(),
    queryFn: ({ signal }) => automationApi.groups(signal),
    enabled,
    staleTime: 60_000,
  });
}
