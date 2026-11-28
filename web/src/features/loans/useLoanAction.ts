import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useT } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { afterLoanWrite } from './api';
import { isStaleLoanError, loanErrorMessage } from './errors';
import { loanKeys } from './keys';
import type { LoanDetail } from './types';

/**
 * One change to a loan: shows the new loan at once, says what happened,
 * and on failure keeps a localized message. When the loan changed
 * elsewhere (409 VERSION_CONFLICT and friends) it reloads the loan, so the
 * next try acts on what the person can see.
 */
export function useLoanAction<V>(
  loanId: string,
  run: (variables: V) => Promise<LoanDetail>,
  done: MessageKey,
  onDone?: (loan: LoanDetail) => void,
) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const mutation = useMutation({
    mutationFn: run,
    onMutate: () => {
      setError(null);
    },
    onSuccess: (loan) => {
      afterLoanWrite(queryClient, loan);
      toast.show({ tone: 'success', title: t(done) });
      onDone?.(loan);
    },
    onError: (failure) => {
      setError(loanErrorMessage(failure, t));
      if (isStaleLoanError(failure)) {
        void queryClient.invalidateQueries({ queryKey: loanKeys.detail(loanId) });
        void queryClient.invalidateQueries({ queryKey: loanKeys.all });
      }
    },
  });
  return {
    run: (variables: V) => {
      mutation.mutate(variables);
    },
    runAsync: (variables: V) => mutation.mutateAsync(variables),
    pending: mutation.isPending,
    error,
    clearError: () => {
      setError(null);
    },
  };
}
