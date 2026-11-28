import type { QueryClient } from '@tanstack/react-query';
import { invalidateFinance } from '@/shared/finance/keys';

/**
 * Splitwise import query keys. They sit under the group's own key
 * (`['finance', 'groups', 'group', id]`), so refreshing a group (or any
 * finance write) also refreshes its import history and drafts.
 */
export const splitwiseKeys = {
  /** The group the imports belong to; the group pages' own key. */
  group: (groupId: string) => ['finance', 'groups', 'group', groupId] as const,
  all: (groupId: string) => ['finance', 'groups', 'group', groupId, 'splitwise-imports'] as const,
  list: (groupId: string) =>
    ['finance', 'groups', 'group', groupId, 'splitwise-imports', 'list'] as const,
  batch: (groupId: string, batchId: string) =>
    ['finance', 'groups', 'group', groupId, 'splitwise-imports', 'batch', batchId] as const,
};

/** After an import or an undo: balances, expenses, settlements and activity all change. */
export function refreshAfterImport(queryClient: QueryClient): Promise<void> {
  return invalidateFinance(queryClient);
}

/** After a draft change: only the history needs refreshing (the draft itself is set from the answer). */
export function refreshHistory(queryClient: QueryClient, groupId: string): Promise<void> {
  return queryClient.invalidateQueries({ queryKey: splitwiseKeys.list(groupId) });
}
