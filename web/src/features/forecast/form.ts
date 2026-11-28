import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import type { Translate } from '@/shared/i18n/types';

/**
 * A typed amount (greater than 0) as the API's exact decimal string, or the
 * reason it cannot be read, in the interface language. String operations
 * only: no floating point.
 */
export function readAmount(
  value: string,
  locale: string,
  currency: string,
  exponent: number,
  t: Translate,
): { ok: true; value: string } | { ok: false; message: string } {
  const result = normalizeDecimalInput(value, locale, { exponent });
  if (result.ok) return { ok: true, value: result.value };
  return { ok: false, message: decimalIssueMessage(result.issue, t, currency, exponent) };
}

/** YYYY-MM-DD dates compare as text. */
export function dateWithin(value: string, min: string, max: string): boolean {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) && value >= min && value <= max;
}
