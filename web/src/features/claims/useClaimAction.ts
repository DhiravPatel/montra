import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { afterClaimWrite } from './api';
import { claimsErrorMessage, isStaleClaimError } from './errors';
import { claimsKeys } from './keys';
import type { Claim } from './types';

/**
 * Runs one claim change: on success the claim shows at once and finance
 * data refreshes; a stale version or status reloads the claim and explains.
 */
export function useClaimAction<I>(
  claimId: string,
  run: (input: I) => Promise<Claim>,
  done: MessageKey,
) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const mutation = useMutation({
    mutationFn: run,
    onSuccess: (claim) => {
      afterClaimWrite(queryClient, claim);
      toast.show({ tone: 'success', title: t(done) });
    },
  });
  const submit = async (input: I): Promise<boolean> => {
    if (mutation.isPending) return false;
    setError(null);
    try {
      await mutation.mutateAsync(input);
      return true;
    } catch (failure) {
      setError(claimsErrorMessage(failure, t, formatLocale));
      if (isStaleClaimError(failure))
        void queryClient.invalidateQueries({ queryKey: claimsKeys.claim(claimId) });
      return false;
    }
  };
  return {
    submit,
    pending: mutation.isPending,
    error,
    clearError: () => {
      setError(null);
    },
  };
}
