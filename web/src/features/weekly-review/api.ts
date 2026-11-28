import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData, apiEnvelope } from '@/shared/api/request';
import { reviewKeys } from './keys';
import type {
  ReviewListItem,
  ReviewRecord,
  ReviewSettings,
  ReviewSettingsInput,
  ReviewSummary,
  TaskCode,
  WeeklyReview,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

/** One cursor page of past reviews. */
export interface HistoryPage {
  items: ReviewListItem[];
  nextCursor: string | null;
}

/**
 * Weekly Review (WAVE4 §6). Every task count, the streak and the week in
 * numbers are the server's: nothing is counted or added up here. Finishing
 * carries an Idempotency-Key; the note and settings carry the version the
 * screen showed (409 VERSION_CONFLICT → reload).
 */
export const reviewApi = {
  current: (signal?: AbortSignal): Promise<WeeklyReview> =>
    apiData(api.GET('/weekly-review', signalOption(signal))),
  summary: (signal?: AbortSignal): Promise<ReviewSummary> =>
    apiData(api.GET('/weekly-review/summary', signalOption(signal))),
  skip: (code: TaskCode, weekStart: string): Promise<WeeklyReview> =>
    apiData(
      api.POST('/weekly-review/tasks/{code}/skip', {
        params: { path: { code } },
        body: { week_start: weekStart },
      }),
    ),
  unskip: (code: TaskCode, weekStart: string): Promise<WeeklyReview> =>
    apiData(
      api.POST('/weekly-review/tasks/{code}/unskip', {
        params: { path: { code } },
        body: { week_start: weekStart },
      }),
    ),
  finish: (weekStart: string, note: string, key: string): Promise<ReviewRecord> =>
    apiData(
      api.POST('/weekly-review/finish', {
        params: { header: { 'Idempotency-Key': key } },
        body: { week_start: weekStart, ...(note.trim() ? { note } : {}) },
      }),
    ),
  history: async (cursor: string, signal?: AbortSignal): Promise<HistoryPage> => {
    const envelope = await apiEnvelope(
      api.GET('/weekly-review/history', {
        params: { query: cursor ? { cursor } : {} },
        ...signalOption(signal),
      }),
    );
    const more = envelope.meta.has_more ?? Boolean(envelope.meta.next_cursor);
    return {
      items: envelope.data,
      nextCursor: more && envelope.meta.next_cursor ? envelope.meta.next_cursor : null,
    };
  },
  record: (id: string, signal?: AbortSignal): Promise<ReviewRecord> =>
    apiData(
      api.GET('/weekly-review/history/{id}', { params: { path: { id } }, ...signalOption(signal) }),
    ),
  updateNote: (id: string, note: string, version: number): Promise<ReviewRecord> =>
    apiData(
      api.PATCH('/weekly-review/history/{id}', {
        params: { path: { id } },
        body: { note, version },
      }),
    ),
  settings: (signal?: AbortSignal): Promise<ReviewSettings> =>
    apiData(api.GET('/weekly-review/settings', signalOption(signal))),
  saveSettings: (body: ReviewSettingsInput): Promise<ReviewSettings> =>
    apiData(api.PUT('/weekly-review/settings', { body })),
};

export function useWeeklyReview() {
  return useQuery({
    queryKey: reviewKeys.current(),
    queryFn: ({ signal }) => reviewApi.current(signal),
    placeholderData: keepPreviousData,
  });
}

export function useReviewSummary() {
  return useQuery({
    queryKey: reviewKeys.summary(),
    queryFn: ({ signal }) => reviewApi.summary(signal),
  });
}

export function useReviewHistory() {
  return useInfiniteQuery({
    queryKey: reviewKeys.history(),
    queryFn: ({ pageParam, signal }) => reviewApi.history(pageParam, signal),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
}

export function useReviewRecord(id: string) {
  return useQuery({
    queryKey: reviewKeys.record(id),
    queryFn: ({ signal }) => reviewApi.record(id, signal),
    enabled: Boolean(id),
  });
}

export function useReviewSettings() {
  return useQuery({
    queryKey: reviewKeys.settings(),
    queryFn: ({ signal }) => reviewApi.settings(signal),
  });
}

/**
 * A write that changes the review (skip, finish, note, settings): when the
 * answer is the new review it is shown at once; every review query is
 * refreshed afterwards.
 */
export function useReviewAction() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (fn: () => Promise<unknown>) => fn(),
    onSuccess: (data) => {
      if (data && typeof data === 'object' && 'tasks' in data && 'streak' in data) {
        queryClient.setQueryData(reviewKeys.current(), data);
      }
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: reviewKeys.all }),
  });
}
