import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import type { components } from '@/shared/api/schema';
import { paths, withQuery } from '@/shared/config/paths';

export type TrackPrompt = components['schemas']['TrackPrompt'];
export type TrackPromptReason = TrackPrompt['reason'];

/** Same prefix as the Things I Own keys, so their writes refresh the prompt. */
const trackPromptKey = (transactionId: string) =>
  ['finance', 'things-i-own', 'track-prompt', transactionId] as const;

/**
 * Things I Own's "Track warranty?" prompt for one expense (spec §5.4 A):
 * whether to show it and why (the rule the person set, never a guess).
 */
export function useTrackPrompt(transactionId: string, enabled: boolean) {
  return useQuery({
    queryKey: trackPromptKey(transactionId),
    queryFn: ({ signal }) =>
      apiData(
        api.GET('/owned-items/track-prompt', {
          params: { query: { transaction_id: transactionId } },
          signal,
        }),
      ),
    enabled: enabled && Boolean(transactionId),
  });
}

/** "Don't ask again for this": the prompt stays hidden for this expense. */
export function useDismissTrackPrompt(transactionId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () =>
      apiData(
        api.POST('/owned-items/track-prompt/dismissals', {
          body: { transaction_id: transactionId },
        }),
      ),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: trackPromptKey(transactionId) });
    },
  });
}

/** Where "Track this item" goes for an expense (the item form fills in from it). */
export function trackItemPath(transactionId: string): string {
  return withQuery(paths.thingsIOwnNew, { transaction_id: transactionId });
}
