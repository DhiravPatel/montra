import type { SplitInput, Transaction } from '@/shared/finance/types';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';

/** Split line limits (the API checks the same). */
export const MIN_SPLIT_LINES = 2;
export const MAX_SPLIT_LINES = 20;

export interface SplitDraftLine {
  /** Client-only key for the editor row. */
  key: string;
  categoryId: string;
  amount: string;
  note: string;
}

let nextKey = 0;

/** An editor row (empty unless given values). */
export function draftLine(values: Partial<Omit<SplitDraftLine, 'key'>> = {}): SplitDraftLine {
  nextKey += 1;
  return { key: `line-${String(nextKey)}`, categoryId: '', amount: '', note: '', ...values };
}

/** A canonical decimal ("1234.50") as exact minor units. */
export function decimalToMinor(value: string): bigint {
  const negative = value.startsWith('-');
  const digits = (negative ? value.slice(1) : value).replace('.', '');
  const minor = BigInt(digits === '' ? '0' : digits);
  return negative ? -minor : minor;
}

/** Exact minor units back to a canonical decimal string. */
export function minorToCanonical(minor: bigint, exponent: number): string {
  const negative = minor < 0n;
  const digits = (negative ? -minor : minor).toString().padStart(exponent + 1, '0');
  const value = exponent > 0 ? `${digits.slice(0, -exponent)}.${digits.slice(-exponent)}` : digits;
  return negative ? `-${value}` : value;
}

/**
 * What is left to assign: the transaction amount minus the lines typed so
 * far (blank lines count as zero). Null while a line cannot be read.
 * Negative when the lines add up to more than the amount.
 */
export function splitRemaining(
  total: string,
  lines: readonly Pick<SplitDraftLine, 'amount'>[],
  locale: string,
  exponent: number,
): string | null {
  let left = decimalToMinor(total);
  for (const line of lines) {
    if (line.amount.trim() === '') continue;
    const parsed = normalizeDecimalInput(line.amount, locale, { exponent });
    if (!parsed.ok) return null;
    left -= decimalToMinor(parsed.value);
  }
  return minorToCanonical(left, exponent);
}

/** The editor's starting lines: the current split, else the category and the whole amount plus an empty line. */
export function initialSplitLines(transaction: Transaction, locale: string): SplitDraftLine[] {
  if (transaction.splits && transaction.splits.length > 0) {
    return transaction.splits.map((line) =>
      draftLine({
        categoryId: line.category.id,
        amount: decimalToInput(line.amount.amount, locale),
        note: line.note ?? '',
      }),
    );
  }
  return [
    draftLine({
      categoryId: transaction.category?.id ?? '',
      amount: decimalToInput(transaction.amount.amount, locale),
    }),
    draftLine(),
  ];
}

/** The request body for lines that already passed validation. */
export function toSplitInput(
  version: number,
  lines: readonly SplitDraftLine[],
  locale: string,
  exponent: number,
): SplitInput {
  return {
    version,
    lines: lines.map((line) => {
      const parsed = normalizeDecimalInput(line.amount, locale, { exponent });
      const note = line.note.trim();
      return {
        category_id: line.categoryId,
        amount: parsed.ok ? parsed.value : line.amount,
        ...(note ? { note } : {}),
      };
    }),
  };
}

/** Whether the person may split this transaction (the server checks again). */
export function canSplit(transaction: Transaction): boolean {
  return (
    transaction.owned &&
    transaction.status !== 'voided' &&
    (transaction.type === 'expense' || transaction.type === 'income') &&
    !transaction.transfer_id
  );
}
