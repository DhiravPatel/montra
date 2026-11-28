import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { afterProductWrite } from './api';
import { isStaleError, priceBookErrorMessage } from './errors';
import { priceBookKeys } from './keys';
import type { TrackedProductDetail } from './types';

/** Anything a write answers that carries the product it changed. */
type ProductAnswer = TrackedProductDetail | { product: TrackedProductDetail };

function productOf(answer: ProductAnswer): TrackedProductDetail {
  return 'product' in answer ? answer.product : answer;
}

/**
 * One write on a product from a card or dialog: the answer replaces the
 * cached product, the error shows in place (coded rules, field problems, a
 * stale version), a toast confirms success, and a product that changed
 * elsewhere is reloaded so the screen shows what is true now.
 */
export function useProductAction<V, R extends ProductAnswer>(
  productId: string,
  run: (variables: V) => Promise<R>,
  doneTitle: MessageKey | null,
  onDone?: (answer: R) => void,
  /** Also called with the failure (e.g. to place field problems next to their fields). */
  onFailure?: (failure: unknown) => void,
) {
  const { t } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const mutation = useMutation({
    mutationFn: run,
    onSuccess: (answer) => {
      afterProductWrite(queryClient, productOf(answer));
    },
    onError: (failure) => {
      if (isStaleError(failure)) {
        void queryClient.invalidateQueries({ queryKey: priceBookKeys.product(productId) });
      }
    },
  });
  return {
    pending: mutation.isPending,
    error,
    reset: () => {
      setError(null);
    },
    run: (variables: V) => {
      if (mutation.isPending) return;
      setError(null);
      mutation.mutate(variables, {
        onSuccess: (answer) => {
          if (doneTitle) toast.show({ tone: 'success', title: t(doneTitle) });
          onDone?.(answer);
        },
        onError: (failure) => {
          setError(priceBookErrorMessage(failure, t));
          onFailure?.(failure);
        },
      });
    },
  };
}
