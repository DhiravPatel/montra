import { useMutation, useQueryClient } from '@tanstack/react-query';
import { isStaleHolding } from './errors';
import { investmentKeys } from './keys';
import type { HoldingDetail } from './types';

/**
 * Runs a write that answers the holding's detail: the detail is replaced in
 * the cache and every investments and net-worth view is refreshed. When the
 * holding changed somewhere else (409 VERSION_CONFLICT, archived or ended
 * meanwhile) it is reloaded, so the screen shows it as it is now; the
 * caller says so (investments.errors.changedElsewhere).
 */
export function useHoldingAction<V>(id: string, fn: (vars: V) => Promise<HoldingDetail>) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (detail) => {
      queryClient.setQueryData(investmentKeys.holding(id), detail);
      void queryClient.invalidateQueries({ queryKey: investmentKeys.all });
      void queryClient.invalidateQueries({ queryKey: ['search'] });
    },
    onError: (error) => {
      // Reloads this holding (its key is under `all`) and the lists showing it.
      if (isStaleHolding(error))
        void queryClient.invalidateQueries({ queryKey: investmentKeys.all });
    },
  });
}
