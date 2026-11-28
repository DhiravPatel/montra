import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { afterItemWrite, afterIouWrite } from './api';
import { isStaleError, lendBorrowErrorMessage } from './errors';
import { lendBorrowKeys } from './keys';
import type { IouDetail, ItemLoan } from './types';

interface Options<V, R> {
  /** The record the action changes (reloaded when it changed elsewhere). */
  recordKey: readonly unknown[];
  run: (variables: V) => Promise<R>;
  after: (result: R) => void;
  done: MessageKey | ((result: R) => MessageKey);
  onDone?: (result: R) => void;
}

/**
 * One action on a record: shows the new record at once, says what happened,
 * and on failure keeps a localized message (and reloads the record when it
 * changed elsewhere, so the next try acts on what the person can see).
 */
function useRecordAction<V, R>({ recordKey, run, after, done, onDone }: Options<V, R>) {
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
      after(result);
      toast.show({ tone: 'success', title: t(typeof done === 'function' ? done(result) : done) });
      onDone?.(result);
    },
    onError: (failure) => {
      setError(lendBorrowErrorMessage(failure, t, formatLocale));
      if (isStaleError(failure)) void queryClient.invalidateQueries({ queryKey: recordKey });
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

export function useIouAction<V>(
  iouId: string,
  run: (variables: V) => Promise<IouDetail>,
  done: MessageKey | ((iou: IouDetail) => MessageKey),
  onDone?: (iou: IouDetail) => void,
) {
  const queryClient = useQueryClient();
  return useRecordAction<V, IouDetail>({
    recordKey: lendBorrowKeys.iou(iouId),
    run,
    after: (iou) => {
      afterIouWrite(queryClient, iou);
    },
    done,
    ...(onDone ? { onDone } : {}),
  });
}

export function useItemAction<V>(
  itemId: string,
  run: (variables: V) => Promise<ItemLoan>,
  done: MessageKey | ((item: ItemLoan) => MessageKey),
  onDone?: (item: ItemLoan) => void,
) {
  const queryClient = useQueryClient();
  return useRecordAction<V, ItemLoan>({
    recordKey: lendBorrowKeys.item(itemId),
    run,
    after: (item) => {
      afterItemWrite(queryClient, item);
    },
    done,
    ...(onDone ? { onDone } : {}),
  });
}
