import type { Money } from '@/shared/api/types';

/**
 * How full a bar is, in basis points of the limit (10000 = full), from the
 * API's exact minor units. `counted` never goes past the limit (the API
 * caps it), so neither does the bar. Display only: no figure is computed.
 */
export function shareOfLimitBp(
  counted: Pick<Money, 'amount_minor'>,
  limit: Pick<Money, 'amount_minor'>,
): number {
  const of = BigInt(limit.amount_minor);
  if (of <= 0n) return 0;
  const part = BigInt(Math.max(0, counted.amount_minor));
  const bp = (part * 10000n) / of;
  return Number(bp > 10000n ? 10000n : bp);
}

export function isPositive(money: Pick<Money, 'amount_minor'> | undefined): boolean {
  return money !== undefined && money.amount_minor > 0;
}

/** "2027-01" as a short month and year. */
export function formatMonth(month: string, locale: string): string {
  const [year, value] = month.split('-').map(Number);
  if (!year || !value) return month;
  return new Intl.DateTimeFormat(locale, {
    month: 'short',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(year, value - 1, 1)));
}

/** The 12 months of a financial year (April to March) as YYYY-MM. */
export function monthsOfYear(startYear: number): string[] {
  return Array.from({ length: 12 }, (_, index) => {
    const month = ((3 + index) % 12) + 1;
    const year = index < 9 ? startYear : startYear + 1;
    return `${year}-${String(month).padStart(2, '0')}`;
  });
}

/** Saves a file from a short-lived signed link (the link is used once and never kept). */
export function downloadFromLink(url: string, filename: string): void {
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  anchor.rel = 'noopener';
  document.body.append(anchor);
  anchor.click();
  anchor.remove();
}
