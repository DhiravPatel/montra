import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { afterEntryWrite, afterYearWrite } from './api';
import { isStaleTaxError, taxErrorMessage } from './errors';
import { taxKeys } from './keys';
import type { TaxEntryDetail, TaxYearOverview } from './types';

/**
 * One change to a year or an entry: shows the new state at once, says what
 * happened, and on failure keeps a localized message. When the record
 * changed elsewhere (409 VERSION_CONFLICT and friends) it reloads the Tax
 * Saver, so the next try acts on what the person can see.
 */
function useTaxMutation<V, R>(
  run: (variables: V) => Promise<R>,
  apply: (result: R) => void,
  done: MessageKey | null,
  onDone?: (result: R) => void,
) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const mutation = useMutation({
    mutationFn: run,
    onMutate: () => {
      setError(null);
    },
    onSuccess: (result) => {
      apply(result);
      if (done) toast.show({ tone: 'success', title: t(done) });
      onDone?.(result);
    },
    onError: (failure) => {
      setError(taxErrorMessage(failure, t, formatLocale));
      if (isStaleTaxError(failure)) {
        void queryClient.invalidateQueries({ queryKey: taxKeys.all });
      }
    },
  });
  return {
    run: (variables: V) => {
      mutation.mutate(variables);
    },
    pending: mutation.isPending,
    variables: mutation.isPending ? mutation.variables : undefined,
    error,
    clearError: () => {
      setError(null);
    },
  };
}

export function useYearAction<V>(
  run: (variables: V) => Promise<TaxYearOverview>,
  done: MessageKey | null,
  onDone?: (overview: TaxYearOverview) => void,
) {
  const queryClient = useQueryClient();
  return useTaxMutation(
    run,
    (overview) => {
      afterYearWrite(queryClient, overview);
    },
    done,
    onDone,
  );
}

export function useEntryAction<V>(
  run: (variables: V) => Promise<TaxEntryDetail>,
  done: MessageKey | null,
  onDone?: (entry: TaxEntryDetail) => void,
) {
  const queryClient = useQueryClient();
  return useTaxMutation(
    run,
    (entry) => {
      afterEntryWrite(queryClient, entry);
    },
    done,
    onDone,
  );
}
