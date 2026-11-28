import { useMutation, useQueryClient } from '@tanstack/react-query';
import { isStalePolicy } from './errors';
import { insuranceKeys } from './keys';
import type { PolicyDetail } from './types';

/**
 * Runs a write that answers the policy's detail: the detail replaces the
 * cached one and every Insurance view (and the calendar and search) is
 * refreshed. When the policy changed elsewhere it is reloaded, so the
 * screen shows it as it is now; the caller says so.
 */
export function usePolicyAction<V>(id: string, fn: (vars: V) => Promise<PolicyDetail>) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (detail) => {
      queryClient.setQueryData(insuranceKeys.policy(id), detail);
      void queryClient.invalidateQueries({ queryKey: insuranceKeys.all });
      void queryClient.invalidateQueries({ queryKey: ['search'] });
    },
    onError: (error) => {
      if (isStalePolicy(error)) void queryClient.invalidateQueries({ queryKey: insuranceKeys.all });
    },
  });
}
