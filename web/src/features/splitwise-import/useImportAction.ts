import { useMutation, useQueryClient } from '@tanstack/react-query';
import { splitwiseApi } from './api';
import { isStaleError } from './errors';
import { refreshAfterImport, refreshHistory, splitwiseKeys } from './keys';
import type { SplitwiseAction, SplitwiseBatch, SplitwiseUpdate } from './types';

/**
 * Confirm, undo or discard an import (with the version the screen showed).
 * The answer replaces the import at once; an import or undo refreshes
 * balances, expenses and activity. A stale answer reloads the import.
 */
export function useImportAction(groupId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      batchId,
      action,
      version,
    }: {
      batchId: string;
      action: SplitwiseAction;
      version: number;
    }) => splitwiseApi.act(groupId, batchId, action, version),
    onSuccess: (batch: SplitwiseBatch, { action }) => {
      queryClient.setQueryData(splitwiseKeys.batch(groupId, batch.id), batch);
      void (action === 'discard'
        ? refreshHistory(queryClient, groupId)
        : refreshAfterImport(queryClient));
    },
    onError: (error) => {
      if (isStaleError(error)) {
        void queryClient.invalidateQueries({ queryKey: splitwiseKeys.all(groupId) });
      }
    },
  });
}

/** Map members or enter rates on a draft (versioned). */
export function useUpdateImport(groupId: string, batchId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: SplitwiseUpdate) => splitwiseApi.update(groupId, batchId, body),
    onSuccess: (batch: SplitwiseBatch) => {
      queryClient.setQueryData(splitwiseKeys.batch(groupId, batch.id), batch);
      void refreshHistory(queryClient, groupId);
    },
    onError: (error) => {
      if (isStaleError(error)) {
        void queryClient.invalidateQueries({ queryKey: splitwiseKeys.all(groupId) });
      }
    },
  });
}
