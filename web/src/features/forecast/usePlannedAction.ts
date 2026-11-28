import { useMutation, useQueryClient } from '@tanstack/react-query';
import { isStalePlanned } from './errors';
import { forecastKeys } from './keys';

/**
 * Runs a planned-item write and refreshes every forecast view (the list,
 * the forecast and safe to spend). When the item changed somewhere else
 * (409 VERSION_CONFLICT, done or reopened meanwhile) the list is reloaded,
 * so the screen shows it as it is now; the caller says so.
 */
export function usePlannedAction<V, R>(fn: (vars: V) => Promise<R>) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: forecastKeys.all });
    },
    onError: (error) => {
      if (isStalePlanned(error)) void queryClient.invalidateQueries({ queryKey: forecastKeys.all });
    },
  });
}
