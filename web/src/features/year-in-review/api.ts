import { useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { yearReviewKeys } from './keys';
import type {
  YearReviewOverview,
  YearReviewRecap,
  YearReviewSettings,
  YearReviewSettingsInput,
} from './types';

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

/**
 * Year in Review (WAVE3 §8). Every recap is computed by the server from
 * the person's own records when asked: nothing is estimated and currencies
 * are never added together. Settings carry the version the screen showed,
 * so a change made elsewhere answers 409 VERSION_CONFLICT.
 */
export const yearReviewApi = {
  overview: (signal?: AbortSignal): Promise<YearReviewOverview> =>
    apiData(api.GET('/year-in-review', signalOption(signal))),
  recap: (period: string, signal?: AbortSignal): Promise<YearReviewRecap> =>
    apiData(
      api.GET('/year-in-review/recaps/{period}', {
        params: { path: { period } },
        ...signalOption(signal),
      }),
    ),
  updateSettings: (body: YearReviewSettingsInput): Promise<YearReviewSettings> =>
    apiData(api.PUT('/year-in-review/settings', { body })),
};

export function useYearReviewOverview() {
  return useQuery({
    queryKey: yearReviewKeys.overview(),
    queryFn: ({ signal }) => yearReviewApi.overview(signal),
  });
}

export function useYearReviewRecap(period: string) {
  return useQuery({
    queryKey: yearReviewKeys.recap(period),
    queryFn: ({ signal }) => yearReviewApi.recap(period, signal),
    enabled: Boolean(period),
  });
}
