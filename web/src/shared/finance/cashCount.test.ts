import { describe, expect, it } from 'vitest';
import {
  clampQuantity,
  countTotal,
  decimalToMinor,
  denominationKey,
  lineSubtotal,
  minorToDecimalString,
  remainingDifference,
  sortDenominations,
} from './cashCount';

describe('cash count arithmetic', () => {
  it('parses and formats exact minor units', () => {
    expect(decimalToMinor('500.00', 2)).toBe(50000n);
    expect(decimalToMinor('0.50', 2)).toBe(50n);
    expect(decimalToMinor('-12.5', 2)).toBe(-1250n);
    expect(decimalToMinor('10000', 0)).toBe(10000n);
    expect(decimalToMinor('1.500', 2)).toBe(150n);
    expect(() => decimalToMinor('1.505', 2)).toThrow(RangeError);
    expect(() => decimalToMinor('1e3', 2)).toThrow(RangeError);
    expect(minorToDecimalString(66000n, 2)).toBe('660.00');
    expect(minorToDecimalString(-5n, 2)).toBe('-0.05');
    expect(minorToDecimalString(7n, 0)).toBe('7');
    // Far beyond 2^53: still exact.
    expect(minorToDecimalString(decimalToMinor('90071992547409.93', 2) * 3n, 2)).toBe(
      '270215977642229.79',
    );
  });

  it('totals value × quantity exactly', () => {
    const lines = [
      { kind: 'note' as const, value: '500.00', quantity: 1 },
      { kind: 'note' as const, value: '100.00', quantity: 1 },
      { kind: 'note' as const, value: '20.00', quantity: 2 },
      { kind: 'coin' as const, value: '10.00', quantity: 1 },
      { kind: 'coin' as const, value: '2.00', quantity: 4 },
      { kind: 'coin' as const, value: '1.00', quantity: 2 },
      { kind: 'coin' as const, value: '0.50', quantity: 3 },
    ];
    expect(lineSubtotal(lines[2]!, 2)).toBe(4000n);
    expect(countTotal(lines, 2)).toBe(66150n);
    expect(countTotal([], 2)).toBe(0n);
    expect(clampQuantity(-3)).toBe(0);
    expect(clampQuantity(2.7)).toBe(2);
    expect(clampQuantity(5_000_000)).toBe(1_000_000);
    expect(denominationKey({ kind: 'note', value: '20.00' })).not.toBe(
      denominationKey({ kind: 'coin', value: '20.00' }),
    );
  });

  it('works out the remaining difference as items are added', () => {
    const total = 66000n;
    const expected = 100000n;
    expect(remainingDifference(total, expected, [], 2)).toBe(-34000n);
    expect(remainingDifference(total, expected, [{ income: false, amount: '120.00' }], 2)).toBe(
      -22000n,
    );
    expect(
      remainingDifference(
        total,
        expected,
        [
          { income: false, amount: '120.00' },
          { income: false, amount: '220.00' },
        ],
        2,
      ),
    ).toBe(0n);
    expect(remainingDifference(150000n, expected, [{ income: true, amount: '500.00' }], 2)).toBe(
      0n,
    );
  });

  it('orders notes before coins, largest first', () => {
    const sorted = sortDenominations(
      [
        { kind: 'coin', value: '1.00' },
        { kind: 'note', value: '10.00' },
        { kind: 'coin', value: '20.00' },
        { kind: 'note', value: '2000.00' },
      ],
      2,
    );
    expect(sorted.map(denominationKey)).toEqual([
      'note:2000.00',
      'note:10.00',
      'coin:20.00',
      'coin:1.00',
    ]);
  });
});
