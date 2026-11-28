import { useState } from 'react';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { ownedErrorMessage } from '../errors';
import { useItemMutation } from '../hooks';
import type { OwnedItemDetail } from '../types';

/**
 * One write on an item from a card or dialog: shows the error in place
 * (coded rules, field problems, a stale version), a toast on success, and
 * reloads the item when it changed elsewhere.
 */
export function useItemAction<V>(
  itemId: string,
  run: (variables: V) => Promise<OwnedItemDetail>,
  doneTitle: MessageKey,
  onDone?: (item: OwnedItemDetail) => void,
  /** Also called with the failure (e.g. to place field problems next to their fields). */
  onFailure?: (failure: unknown) => void,
) {
  const { t } = useI18n();
  const toast = useToast();
  const [error, setError] = useState<string | null>(null);
  const mutation = useItemMutation(itemId, run);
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
        onSuccess: (item) => {
          toast.show({ tone: 'success', title: t(doneTitle) });
          onDone?.(item);
        },
        onError: (failure) => {
          setError(ownedErrorMessage(failure, t));
          onFailure?.(failure);
        },
      });
    },
  };
}
