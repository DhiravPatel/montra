import { describe, expect, it } from 'vitest';
import { createTranslator } from '@/shared/i18n/translate';
import { descriptionCodeLabel } from './labels';
import { transactionTitle } from './transactionDisplay';
import type { DescriptionCode, Transaction } from './types';

const en = createTranslator('en', 'en-IN');
const hi = createTranslator('hi', 'hi-IN');

function tx(over: Partial<Transaction>): Transaction {
  return { type: 'transfer', ...over } as Transaction;
}

describe('transactionTitle', () => {
  it('names a transaction Montra recorded by its code, in the interface language', () => {
    const atm = tx({ type: 'transfer', description_code: 'atm_withdrawal' });
    expect(transactionTitle(atm, en)).toBe('ATM withdrawal');
    expect(transactionTitle(atm, hi)).toBe('ATM निकासी');
    const unexplained = tx({ type: 'adjustment', description_code: 'cash_count_unexplained' });
    expect(transactionTitle(unexplained, en)).toBe('Unexplained cash difference');
    expect(transactionTitle(unexplained, hi)).toBe('नकदी का अस्पष्ट अंतर');
  });

  it('prefers the merchant and the description the person typed over the code', () => {
    expect(
      transactionTitle(tx({ description: 'SBI ATM', description_code: 'atm_withdrawal' }), hi),
    ).toBe('SBI ATM');
    expect(
      transactionTitle(
        tx({ type: 'expense', merchant: { id: 'm', name: 'Bank' }, description_code: 'atm_fee' }),
        hi,
      ),
    ).toBe('Bank');
    expect(transactionTitle(tx({ type: 'transfer' }), en)).toBe('Transfer');
  });

  it('has an English and a Hindi label for every code', () => {
    for (const code of Object.keys(descriptionCodeLabel) as DescriptionCode[]) {
      const key = descriptionCodeLabel[code];
      expect(en(key)).not.toBe(key);
      expect(hi(key)).not.toBe(key);
      expect(hi(key)).not.toBe(en(key));
    }
  });
});
