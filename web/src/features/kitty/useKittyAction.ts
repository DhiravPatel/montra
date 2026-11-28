import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { afterKittyWrite } from './api';
import { isStaleError, kittyErrorMessage } from './errors';
import { kittyKeys } from './keys';
import type { KittyDetail } from './types';

/**
 * One action on a kitty: shows the new kitty at once, says what happened,
 * and on failure keeps a localized message (and reloads the kitty when it
 * changed elsewhere, so the next try acts on what the person can see).
 * `onError` may take over an answer (return true), e.g. a count that differs.
 */
export function useKittyAction<V>(
  kittyId: string,
  run: (variables: V) => Promise<KittyDetail>,
  done: MessageKey | ((kitty: KittyDetail) => MessageKey),
  options: { onDone?: (kitty: KittyDetail) => void; onError?: (error: unknown) => boolean } = {},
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
    onSuccess: (kitty) => {
      afterKittyWrite(queryClient, kitty);
      toast.show({ tone: 'success', title: t(typeof done === 'function' ? done(kitty) : done) });
      options.onDone?.(kitty);
    },
    onError: (failure) => {
      if (options.onError?.(failure)) return;
      setError(kittyErrorMessage(failure, t, formatLocale));
      if (isStaleError(failure)) {
        void queryClient.invalidateQueries({ queryKey: kittyKeys.kitty(kittyId) });
      }
    },
  });
  return {
    run: (variables: V) => {
      mutation.mutate(variables);
    },
    pending: mutation.isPending,
    error,
    clearError: () => {
      setError(null);
    },
  };
}
