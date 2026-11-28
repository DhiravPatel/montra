import type { Transaction } from '@/shared/finance/types';

/** Most characters a template name may have (the API counts code points). */
export const NAME_MAX = 40;

/** Characters as the API counts them (Unicode code points, like Go runes). */
export function runeLength(text: string): number {
  return Array.from(text).length;
}

/** The first `max` characters as the API counts them. */
export function truncateRunes(text: string, max: number): string {
  return Array.from(text).slice(0, max).join('');
}

/** Whether a transaction can be saved as a template: your own expense, income or transfer. */
export function canSaveAsTemplate(transaction: Transaction): boolean {
  if (!transaction.owned || transaction.status === 'voided') return false;
  if (transaction.type === 'transfer') return Boolean(transaction.transfer_id);
  return transaction.type === 'expense' || transaction.type === 'income';
}
