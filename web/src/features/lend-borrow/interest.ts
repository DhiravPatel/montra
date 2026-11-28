/**
 * Display helpers for the server's interest calculation (simple interest,
 * actual/365, rounded half away from zero). Nothing is computed here: the
 * figures are the API's, only moved between minor and major units as exact
 * decimal strings (never floating point).
 */

const DECIMAL = /^(-)?(\d+)(?:\.(\d+))?$/;

/**
 * An exact amount in minor units ("14794.520548") as an exact decimal in
 * major units ("147.94520548") for a currency with `exponent` minor digits.
 * Returns null for anything that is not a plain decimal.
 */
export function exactMinorToMajor(exactMinor: string, exponent: number): string | null {
  const match = DECIMAL.exec(exactMinor.trim());
  if (!match) return null;
  const sign = match[1] ?? '';
  const whole = match[2] ?? '0';
  const fraction = match[3] ?? '';
  const padded = whole.padStart(exponent + 1, '0');
  const integer = exponent > 0 ? padded.slice(0, -exponent) : padded;
  const moved = exponent > 0 ? padded.slice(-exponent) : '';
  const digits = `${moved}${fraction}`.replace(/0+$/, '');
  const trimmedInteger = integer.replace(/^0+(?=\d)/, '');
  const isZero = /^0+$/.test(trimmedInteger) && digits === '';
  const body = digits ? `${trimmedInteger}.${digits}` : trimmedInteger;
  return isZero ? '0' : `${sign}${body}`;
}

/** Basis points as a percentage with up to two decimals ("12 %", "12.25 %"). */
export function formatRate(basisPoints: number, locale: string): string {
  return new Intl.NumberFormat(locale, {
    style: 'percent',
    maximumFractionDigits: 2,
  }).format(basisPoints / 10_000);
}

/** A percentage typed by a person ("12", "12.5") as basis points, or null when not valid. */
export function percentToBasisPoints(value: string): number | null {
  const text = value.trim().replace(',', '.');
  if (!/^\d{1,3}(?:\.\d{1,2})?$/.test(text)) return null;
  const [whole = '0', fraction = ''] = text.split('.');
  const bp = Number(whole) * 100 + Number(fraction.padEnd(2, '0'));
  return Number.isSafeInteger(bp) ? bp : null;
}

/** Basis points back into the percentage a person types ("1250" → "12.5"). */
export function basisPointsToPercent(basisPoints: number): string {
  const whole = Math.trunc(basisPoints / 100);
  const fraction = String(basisPoints % 100)
    .padStart(2, '0')
    .replace(/0+$/, '');
  return fraction ? `${whole}.${fraction}` : String(whole);
}
