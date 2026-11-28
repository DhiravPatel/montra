import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import type { Translate } from '@/shared/i18n/types';

export type AmountResult = { ok: true; value: string } | { ok: false; message: string };

/** Reads a typed positive amount exactly (never a float) as the API's decimal string. */
export function readAmount(
  raw: string,
  locale: string,
  currency: string,
  exponent: number,
  t: Translate,
): AmountResult {
  const result = normalizeDecimalInput(raw, locale, { exponent });
  return result.ok
    ? { ok: true, value: result.value }
    : { ok: false, message: decimalIssueMessage(result.issue, t, currency, exponent) };
}

/** Today's date (YYYY-MM-DD) in the browser's time zone. */
export function todayLocal(now: Date = new Date()): string {
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}
