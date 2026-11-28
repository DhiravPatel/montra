import type { IconName } from '@/shared/components/Icon';
import type { Translate } from '@/shared/i18n/types';
import { descriptionCodeLabel, transactionTypeLabel } from './labels';
import type { Transaction, TransactionType } from './types';

const typeIcon: Readonly<Record<TransactionType, IconName>> = {
  expense: 'shopping-bag',
  income: 'trending-up',
  transfer: 'arrow-left-right',
  refund: 'undo',
  reimbursement: 'undo',
  adjustment: 'sliders',
  opening_balance: 'wallet',
  group_expense: 'users',
  settlement: 'users',
  lending_transfer: 'handshake',
  kitty_transfer: 'wallet',
};

export function transactionIcon(type: TransactionType): IconName {
  return typeIcon[type];
}

/**
 * The best short name for a transaction: merchant, then the description the
 * person typed, then the name of a transaction Montra recorded for them
 * (`description_code`, in their language), then its type.
 */
export function transactionTitle(transaction: Transaction, t: Translate): string {
  return (
    transaction.merchant?.name ||
    transaction.description ||
    (transaction.description_code ? t(descriptionCodeLabel[transaction.description_code]) : '') ||
    t(transactionTypeLabel[transaction.type])
  );
}
