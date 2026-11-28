/** A positive decimal rate with at most 12 decimals. */
export const RATE = /^\d{1,15}(\.\d{1,12})?$/;

/** expense × rate in the claim currency, rounded half away from zero (a preview; the server decides). */
export function previewConversion(amount: string, rate: string, exponent: number): string | null {
  if (!RATE.test(rate.trim())) return null;
  const value = Number(amount) * Number(rate);
  if (!Number.isFinite(value)) return null;
  const factor = 10 ** exponent;
  return (Math.round(value * factor + Number.EPSILON) / factor).toFixed(exponent);
}

/** A usable exchange rate: a positive decimal (zero is refused). */
export function isValidRate(rate: string): boolean {
  const value = rate.trim();
  return RATE.test(value) && Number(value) > 0;
}

/** The expense currencies other than the claim's (sorted): each needs one rate. */
export function foreignCurrencies(
  expenses: readonly { amount: { currency: string } }[],
  claimCurrency: string,
): string[] {
  const codes = new Set<string>();
  for (const e of expenses) if (e.amount.currency !== claimCurrency) codes.add(e.amount.currency);
  return [...codes].sort();
}
