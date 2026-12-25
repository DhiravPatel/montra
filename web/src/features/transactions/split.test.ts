import { describe, expect, it } from 'vitest';
import { makeTransaction, money } from '@/tests/financeFixtures';
import {
  canSplit,
  decimalToMinor,
  draftLine,
  initialSplitLines,
  minorToCanonical,
  splitRemaining,
  toSplitInput,
} from './split';

describe('split helpers', () => {
  it('converts between canonical decimals and exact minor units', () => {
    expect(decimalToMinor('3000.00')).toBe(300000n);
    expect(decimalToMinor('-0.05')).toBe(-5n);
    expect(decimalToMinor('120')).toBe(120n);
    expect(minorToCanonical(300000n, 2)).toBe('3000.00');
    expect(minorToCanonical(-5n, 2)).toBe('-0.05');
    expect(minorToCanonical(7n, 0)).toBe('7');
    // Beyond 2^53: still exact.
    expect(minorToCanonical(decimalToMinor('90071992547409.93') + 1n, 2)).toBe('90071992547409.94');
  });

  it('shows what is left to assign, exactly', () => {
    const lines = [{ amount: '2,000' }, { amount: '700.10' }, { amount: '' }];
    expect(splitRemaining('3000.00', lines, 'en-IN', 2)).toBe('299.90');
    expect(splitRemaining('3000.00', [{ amount: '2000' }, { amount: '1000' }], 'en-IN', 2)).toBe(
      '0.00',
    );
    expect(splitRemaining('3000.00', [{ amount: '2000' }, { amount: '1500' }], 'en-IN', 2)).toBe(
      '-500.00',
    );
    expect(splitRemaining('3000.00', [{ amount: 'abc' }], 'en-IN', 2)).toBeNull();
    // 0.1 + 0.2 never drifts.
    expect(splitRemaining('0.30', [{ amount: '0.1' }, { amount: '0.2' }], 'en-IN', 2)).toBe('0.00');
  });

  it('starts from the current split, else the category and full amount', () => {
    const plain = initialSplitLines(makeTransaction({ amount: money('3000.00') }), 'en-IN');
    expect(plain.map(({ categoryId, amount }) => ({ categoryId, amount }))).toEqual([
      { categoryId: makeTransaction().category?.id, amount: '3000.00' },
      { categoryId: '', amount: '' },
    ]);
    const split = initialSplitLines(
      makeTransaction({
        is_split: true,
        splits: [
          {
            id: 'a',
            category: { id: 'c1', name: 'Groceries' },
            amount: money('2000.00'),
            note: 'Monthly',
          },
          { id: 'b', category: { id: 'c2', name: 'Clothes' }, amount: money('1000.00') },
        ],
      }),
      'en-IN',
    );
    expect(split.map(({ categoryId, note }) => ({ categoryId, note }))).toEqual([
      { categoryId: 'c1', note: 'Monthly' },
      { categoryId: 'c2', note: '' },
    ]);
    expect(new Set(split.map((line) => line.key)).size).toBe(2);
  });

  it('builds the request with canonical amounts and trimmed notes', () => {
    expect(
      toSplitInput(
        4,
        [
          draftLine({ categoryId: 'c1', amount: '2,000', note: '  ' }),
          draftLine({ categoryId: 'c2', amount: '1000.5', note: ' uniform ' }),
        ],
        'en-IN',
        2,
      ),
    ).toEqual({
      version: 4,
      lines: [
        { category_id: 'c1', amount: '2000.00' },
        { category_id: 'c2', amount: '1000.50', note: 'uniform' },
      ],
    });
  });

  it('offers splitting only for own, active expenses and income', () => {
    expect(canSplit(makeTransaction())).toBe(true);
    expect(canSplit(makeTransaction({ owned: false }))).toBe(false);
    expect(canSplit(makeTransaction({ status: 'voided' }))).toBe(false);
    expect(canSplit(makeTransaction({ type: 'refund', direction: 'inflow' }))).toBe(false);
  });
});
