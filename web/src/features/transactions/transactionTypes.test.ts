import { describe, expect, it } from 'vitest';
import { TRANSACTION_TYPES, transactionTypeLabel } from '@/shared/finance/labels';
import { transactionIcon } from '@/shared/finance/transactionDisplay';
import { en } from '@/shared/i18n/locales/en';
import { hi } from '@/shared/i18n/locales/hi';
import { readUrlFilters } from './filters';
import { METADATA_ONLY_TYPES } from './formValues';

/**
 * Every transaction type the server sends (backend/internal/domain/ledger)
 * has a label in English and Hindi, an icon and a filter option; the types
 * owned by their own workflow (Lend & Borrow, Kitty, groups, transfers) are
 * edited as metadata only, as the API enforces.
 */
/** A catalog's text for a key (Hindi falls back to English for keys it lacks). */
function text(catalog: object, key: string): unknown {
  return (catalog as Record<string, unknown>)[key];
}

const LEDGER_TYPES = [
  'expense',
  'income',
  'transfer',
  'refund',
  'reimbursement',
  'adjustment',
  'opening_balance',
  'group_expense',
  'settlement',
  'lending_transfer',
  'kitty_transfer',
];

describe('transaction types', () => {
  it('covers every ledger type', () => {
    expect([...TRANSACTION_TYPES].sort()).toEqual([...LEDGER_TYPES].sort());
  });

  it.each([
    ['en', en],
    ['hi', hi],
  ] as const)('has a distinct %s label for every type', (_locale, catalog) => {
    const labels = TRANSACTION_TYPES.map((type) => {
      const label = text(catalog, transactionTypeLabel[type]);
      expect(typeof label === 'string' && label.length > 0, type).toBe(true);
      return label;
    });
    expect(new Set(labels).size).toBe(TRANSACTION_TYPES.length);
  });

  it('labels lending and kitty transfers', () => {
    expect(text(en, transactionTypeLabel.lending_transfer)).toBe('Lending transfer');
    expect(text(en, transactionTypeLabel.kitty_transfer)).toBe('Kitty transfer');
    expect(text(hi, transactionTypeLabel.lending_transfer)).toBe('उधार ट्रांसफ़र');
    expect(text(hi, transactionTypeLabel.kitty_transfer)).toBe('किटी ट्रांसफ़र');
  });

  it('has an icon for every type', () => {
    for (const type of TRANSACTION_TYPES) expect(transactionIcon(type), type).toBeTruthy();
  });

  it('accepts every type as a list filter', () => {
    const filters = readUrlFilters(new URLSearchParams({ type: LEDGER_TYPES.join(',') }));
    expect([...filters.types].sort()).toEqual([...LEDGER_TYPES].sort());
  });

  it('edits only the metadata of workflow-owned types', () => {
    for (const type of [
      'lending_transfer',
      'kitty_transfer',
      'group_expense',
      'settlement',
    ] as const)
      expect(METADATA_ONLY_TYPES.has(type), type).toBe(true);
    for (const type of ['expense', 'income', 'refund', 'reimbursement'] as const)
      expect(METADATA_ONLY_TYPES.has(type), type).toBe(false);
  });
});
