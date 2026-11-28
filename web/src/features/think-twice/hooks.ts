import { useMutation, useQueryClient } from '@tanstack/react-query';
import { afterItemWrite } from './api';
import { isStaleItemError } from './errors';
import { thinkTwiceKeys } from './keys';
import type { WishlistItemDetail } from './types';

/**
 * A write on one item: the answer replaces the cached item and refreshes
 * everything derived from it; a stale version or a status that moved on
 * reloads the item so the screen shows what is true now.
 */
export function useItemMutation<V>(
  itemId: string,
  run: (variables: V) => Promise<WishlistItemDetail>,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: run,
    onSuccess: (item) => {
      afterItemWrite(queryClient, item);
    },
    onError: (error) => {
      if (isStaleItemError(error)) {
        void queryClient.invalidateQueries({ queryKey: thinkTwiceKeys.item(itemId) });
        void queryClient.invalidateQueries({ queryKey: thinkTwiceKeys.decision(itemId) });
      }
    },
  });
}
