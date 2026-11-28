import { useCardCycle } from './api';
import type { CardDetail, CardTxn } from './types';

/**
 * Spends on the card in the current (unbilled) cycle and the last closed
 * one, newest first: what can be tagged as a fee or turned into an EMI.
 */
export function usePurchases(card: CardDetail) {
  const last = card.last_statement?.statement_date ?? '';
  const cycle = useCardCycle(card.id, last, Boolean(last));
  const current = card.current_cycle?.transactions ?? [];
  const previous = cycle.data?.in_cycle ?? [];
  const seen = new Set<string>();
  const spends: CardTxn[] = [];
  for (const txn of [...current, ...previous]) {
    if (txn.kind !== 'spend' || seen.has(txn.id)) continue;
    seen.add(txn.id);
    spends.push(txn);
  }
  spends.sort((a, b) => (a.local_date < b.local_date ? 1 : a.local_date > b.local_date ? -1 : 0));
  return { spends, loading: Boolean(last) && cycle.isPending };
}
