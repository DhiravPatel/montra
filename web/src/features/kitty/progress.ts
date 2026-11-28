import type { Money } from './types';

/**
 * Display share of `part` in `whole` in basis points (10000 = 100 %), from
 * exact minor units (BigInt, no floating point). Only drives a bar; the
 * amounts themselves are always shown as text next to it.
 */
export function shareBp(part: Money, whole: Money): number {
  if (whole.amount_minor <= 0 || part.amount_minor <= 0) return 0;
  return Number((BigInt(part.amount_minor) * 10000n) / BigInt(whole.amount_minor));
}

/** Sign of a money value: -1, 0 or 1. */
export function sign(money: Money): -1 | 0 | 1 {
  return money.amount_minor > 0 ? 1 : money.amount_minor < 0 ? -1 : 0;
}

/** The same money, positive. */
export function abs(money: Money): Money {
  if (money.amount_minor >= 0) return money;
  return {
    ...money,
    amount_minor: -money.amount_minor,
    amount: money.amount.replace(/^-/, ''),
  };
}
