import type { TaxYears } from './types';

/**
 * The year a screen shows: the one asked for when Montra has a table for
 * it, else the current financial year, else the newest table.
 */
export function chooseYear(years: TaxYears, asked: number | null): number | null {
  const known = years.years.map((item) => item.limits.start_year);
  if (asked !== null && known.includes(asked)) return asked;
  if (known.includes(years.current_start_year)) return years.current_start_year;
  return known[0] ?? null;
}

/** `?year=2026` as a number, or null. */
export function yearParam(value: string | null): number | null {
  if (!value || !/^\d{4}$/.test(value)) return null;
  return Number(value);
}
