import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { afterCardWrite } from './api';
import { cardErrorMessage, isStaleCardError } from './errors';
import { cardKeys } from './keys';
import type { CardDetail } from './types';

/**
 * One change to a card: shows the new card at once, says what happened,
 * and on failure keeps a localized message. When the card changed
 * elsewhere (409 VERSION_CONFLICT and friends) it reloads the card, so the
 * next try acts on what the person can see.
 */
export function useCardAction<V>(
  cardId: string,
  run: (variables: V) => Promise<CardDetail>,
  done: MessageKey,
  onDone?: (card: CardDetail) => void,
) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const [stale, setStale] = useState(false);
  const mutation = useMutation({
    mutationFn: run,
    onMutate: () => {
      setError(null);
      setStale(false);
    },
    onSuccess: (card) => {
      afterCardWrite(queryClient, card);
      toast.show({ tone: 'success', title: t(done) });
      onDone?.(card);
    },
    onError: (failure) => {
      setError(cardErrorMessage(failure, t, formatLocale));
      if (isStaleCardError(failure)) {
        setStale(true);
        void queryClient.invalidateQueries({ queryKey: cardKeys.detail(cardId) });
        void queryClient.invalidateQueries({ queryKey: cardKeys.all });
      }
    },
  });
  return {
    run: (variables: V) => {
      mutation.mutate(variables);
    },
    pending: mutation.isPending,
    error,
    /** The last failure was a stale version: the card has been reloaded. */
    stale,
    clearError: () => {
      setError(null);
      setStale(false);
    },
  };
}
