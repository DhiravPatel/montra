import { exponentFor } from '@/shared/currency/api';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import type { Translate } from '@/shared/i18n/types';

export type AmountResult = { ok: true; value: string } | { ok: false; error: string };

/**
 * Reads a typed amount into the API's exact decimal string (never a float).
 * Empty input is fine when `optional`, and reads as ''.
 */
export function readAmount(
  raw: string,
  currency: string,
  locale: string,
  t: Translate,
  { optional = false, allowZero = false }: { optional?: boolean; allowZero?: boolean } = {},
): AmountResult {
  if (optional && raw.trim() === '') return { ok: true, value: '' };
  const exponent = exponentFor(undefined, currency);
  const result = normalizeDecimalInput(raw, locale, { exponent, allowZero });
  if (result.ok) return { ok: true, value: result.value };
  return { ok: false, error: decimalIssueMessage(result.issue, t, currency, exponent) };
}
