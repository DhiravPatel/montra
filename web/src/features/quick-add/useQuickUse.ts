import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useCallback, useRef } from 'react';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { invalidateFinance } from '@/shared/finance/keys';
import { quickAddApi } from './api';
import { keepsKey } from './errors';
import type { QuickAddUseInput, QuickAddUseResult } from './types';

interface UseVariables {
  templateId: string;
  body: QuickAddUseInput;
}

/**
 * One-tap use with one Idempotency-Key per tap intent: a double tap or a
 * retry after a lost response replays the first result (the API records
 * once). The key is renewed after a success, or after an answer that a
 * retry cannot change.
 */
export function useQuickUse() {
  const queryClient = useQueryClient();
  const keys = useRef(new Map<string, string>());
  const keyFor = useCallback((templateId: string, body: QuickAddUseInput) => {
    const id = `${templateId}|${body.amount ?? ''}|${body.to_amount ?? ''}`;
    let key = keys.current.get(id);
    if (!key) {
      key = newIdempotencyKey();
      keys.current.set(id, key);
    }
    return { id, key };
  }, []);
  return useMutation<QuickAddUseResult, unknown, UseVariables, { id: string }>({
    onMutate: ({ templateId, body }) => ({ id: keyFor(templateId, body).id }),
    mutationFn: ({ templateId, body }) =>
      quickAddApi.use(templateId, body, keyFor(templateId, body).key),
    onSuccess: (_result, _vars, context) => {
      keys.current.delete(context.id);
      void invalidateFinance(queryClient);
    },
    onError: (error, _vars, context) => {
      if (context && !keepsKey(error)) keys.current.delete(context.id);
    },
  });
}

/** Undo a one-tap use: the existing void of the transaction or transfer. */
export function useUndoUse() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (result: QuickAddUseResult) =>
      result.transfer
        ? quickAddApi.voidTransfer(result.transfer.id)
        : quickAddApi.voidTransaction(result.transaction?.id ?? ''),
    onSuccess: () => {
      void invalidateFinance(queryClient);
    },
  });
}
