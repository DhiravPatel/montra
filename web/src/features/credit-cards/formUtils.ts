import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { parseLocalDate } from '@/shared/formatting/dates';
import type { Translate } from '@/shared/i18n/types';

export type Parsed = { ok: true; value: string | null } | { ok: false; error: string };

/**
 * An amount a person typed, as the exact decimal string the API takes
 * (never a float). Empty is null when the field is optional.
 */
export function parseAmount(
  raw: string,
  options: {
    locale: string;
    exponent: number;
    currency: string;
    t: Translate;
    allowZero?: boolean;
    optional?: boolean;
  },
): Parsed {
  if (raw.trim() === '' && options.optional) return { ok: true, value: null };
  const result = normalizeDecimalInput(raw, options.locale, {
    exponent: options.exponent,
    allowZero: options.allowZero ?? false,
  });
  if (!result.ok) {
    return {
      ok: false,
      error: decimalIssueMessage(result.issue, options.t, options.currency, options.exponent),
    };
  }
  return { ok: true, value: result.value };
}

/**
 * A percent typed by a person ("42", "3.5"), kept as text with at most
 * `decimals` places; the API checks the range.
 */
export function parsePercent(raw: string, decimals: number, locale: string): string | null {
  const result = normalizeDecimalInput(raw, locale, { exponent: decimals, allowZero: true });
  return result.ok ? result.value : null;
}

/** A day of the month 1–31, or null. */
export function parseDay(raw: string): number | null {
  if (!/^\d{1,2}$/.test(raw.trim())) return null;
  const day = Number(raw.trim());
  return day >= 1 && day <= 31 ? day : null;
}

/** Whole reward points 0–1,000,000,000, or null. */
export function parsePoints(raw: string): number | null {
  if (!/^\d{1,10}$/.test(raw.trim())) return null;
  const points = Number(raw.trim());
  return points <= 1_000_000_000 ? points : null;
}

/**
 * The same calendar day a year later, as "YYYY-MM-DD" (29 Feb → 1 Mar, as
 * the API counts it), or null for an invalid date.
 */
export function oneYearAfter(date: string): string | null {
  const parsed = parseLocalDate(date);
  if (!parsed) return null;
  parsed.setUTCFullYear(parsed.getUTCFullYear() + 1);
  return parsed.toISOString().slice(0, 10);
}
