/**
 * Exact arithmetic for counting physical cash (mirrors the backend's
 * domain/cashcount). Amounts are canonical decimal strings from the API
 * ("500.00") turned into BigInt minor units: no floating point, no
 * rounding. Nothing here knows about accounts or envelopes, so any
 * screen that counts notes and coins (Cash Drawer, a kitty held in cash,
 * an envelope at a wedding) can use it.
 */

export type DenominationKind = 'note' | 'coin';

/** A note or coin: its kind and canonical decimal value. */
export interface CounterDenomination {
  kind: DenominationKind;
  value: string;
}

/** Pieces counted of one denomination. */
export interface CounterLine extends CounterDenomination {
  quantity: number;
}

/** Most pieces of one denomination a count accepts (as the API). */
export const MAX_QUANTITY = 1_000_000;

/** Stable key of a denomination: kind and value (INR has a ₹20 note and a ₹20 coin). */
export function denominationKey(d: CounterDenomination): string {
  return `${d.kind}:${d.value}`;
}

/** "500.00" with exponent 2 → 50000n. Throws on anything that is not a canonical decimal. */
export function decimalToMinor(value: string, exponent: number): bigint {
  const match = /^(-)?(\d+)(?:\.(\d+))?$/.exec(value.trim());
  if (!match) throw new RangeError(`decimalToMinor: not a decimal: ${value}`);
  const [, sign, int = '0', frac = ''] = match;
  if (frac.length > exponent && /[1-9]/.test(frac.slice(exponent))) {
    throw new RangeError(`decimalToMinor: too precise: ${value}`);
  }
  const digits = int + frac.slice(0, exponent).padEnd(exponent, '0');
  const minor = BigInt(digits);
  return sign ? -minor : minor;
}

/** 50000n with exponent 2 → "500.00". */
export function minorToDecimalString(minor: bigint, exponent: number): string {
  const negative = minor < 0n;
  const digits = (negative ? -minor : minor).toString().padStart(exponent + 1, '0');
  const value = exponent > 0 ? `${digits.slice(0, -exponent)}.${digits.slice(-exponent)}` : digits;
  return negative ? `-${value}` : value;
}

/** Clamps typed quantities to whole pieces between 0 and MAX_QUANTITY. */
export function clampQuantity(n: number): number {
  if (!Number.isFinite(n) || n < 0) return 0;
  return Math.min(MAX_QUANTITY, Math.trunc(n));
}

/** value × quantity, exactly. */
export function lineSubtotal(line: CounterLine, exponent: number): bigint {
  return decimalToMinor(line.value, exponent) * BigInt(clampQuantity(line.quantity));
}

/** The exact sum of value × quantity over the lines. */
export function countTotal(lines: readonly CounterLine[], exponent: number): bigint {
  return lines.reduce((sum, line) => sum + lineSubtotal(line, exponent), 0n);
}

/** Something the person forgot to record while resolving a count. */
export interface ForgottenAmount {
  income: boolean;
  /** Canonical positive decimal. */
  amount: string;
}

/**
 * What is still unexplained after recording the items: counted − (expected
 * − expenses + incomes). Zero means the items explain the difference.
 */
export function remainingDifference(
  totalMinor: bigint,
  expectedMinor: bigint,
  items: readonly ForgottenAmount[],
  exponent: number,
): bigint {
  let expected = expectedMinor;
  for (const item of items) {
    const amount = decimalToMinor(item.amount, exponent);
    expected = item.income ? expected + amount : expected - amount;
  }
  return totalMinor - expected;
}

/** Notes first, then coins, each largest first (the counter's order). */
export function sortDenominations<T extends CounterDenomination>(
  list: readonly T[],
  exponent: number,
): T[] {
  return [...list].sort((a, b) => {
    if (a.kind !== b.kind) return a.kind === 'note' ? -1 : 1;
    const va = decimalToMinor(a.value, exponent);
    const vb = decimalToMinor(b.value, exponent);
    return va === vb ? 0 : va > vb ? -1 : 1;
  });
}
