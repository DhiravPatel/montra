import type { Transaction } from '@/shared/finance/types';
import type { GiftDirection } from './types';

/** How a gift's money is recorded: not at all, an existing transaction linked, or a new one. */
export type PaymentMode = 'none' | 'link' | 'record';

/** The transaction type a gift links: an expense for a gift given, an income for one received. */
export function linkType(direction: GiftDirection): 'expense' | 'income' {
  return direction === 'given' ? 'expense' : 'income';
}

/**
 * The picked transaction while it still fits the gift (its type and
 * currency), else null: changing the direction or currency un-picks it.
 */
export function fittingLink(
  transaction: Transaction | null,
  direction: GiftDirection,
  currency: string,
): Transaction | null {
  if (!transaction) return null;
  return transaction.type === linkType(direction) &&
    transaction.amount.currency === currency &&
    transaction.status !== 'voided'
    ? transaction
    : null;
}
