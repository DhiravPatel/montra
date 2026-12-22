import { addDaysToLocalDate } from '@/shared/formatting/dates';
import type { CashFlowReport } from './types';

/*
 * The spending calendar (Analytics → Calendar): one month of daily net
 * spending from GET /analytics/expenses?granularity=day, laid out as weeks.
 * Every amount is the API's; this module only places and compares them.
 */

type SeriesPoint = CashFlowReport['series'][number];
type Money = SeriesPoint['net_expense'];

const MONTH = /^(\d{4})-(0[1-9]|1[0-2])$/;

export function parseCalendarMonth(value: string | null): string | null {
  return value && MONTH.test(value) ? value : null;
}

function monthParts(month: string): [number, number] {
  const [year = '1970', monthPart = '01'] = month.split('-');
  return [Number(year), Number(monthPart)];
}

export function shiftCalendarMonth(month: string, delta: number): string {
  const [year, monthNumber] = monthParts(month);
  const index = year * 12 + (monthNumber - 1) + delta;
  return `${String(Math.floor(index / 12)).padStart(4, '0')}-${String((index % 12) + 1).padStart(2, '0')}`;
}

/** First and last day of a month ("YYYY-MM-DD"). */
export function calendarMonthRange(month: string): { from: string; to: string } {
  const [year, monthNumber] = monthParts(month);
  const lastDay = new Date(Date.UTC(year, monthNumber, 0)).getUTCDate();
  return { from: `${month}-01`, to: `${month}-${String(lastDay).padStart(2, '0')}` };
}

function weekday(date: string): number {
  const [year = 1970, month = 1, day = 1] = date.split('-').map(Number);
  return new Date(Date.UTC(year, month - 1, day)).getUTCDay();
}

/**
 * The month as weeks of seven cells starting on `weekStart` (0 = Sunday);
 * cells outside the month are null.
 */
export function monthWeeks(month: string, weekStart: number): (string | null)[][] {
  const { from, to } = calendarMonthRange(month);
  const lead = (weekday(from) - weekStart + 7) % 7;
  const cells: (string | null)[] = Array.from({ length: lead }, () => null);
  for (let day = from; day <= to; day = addDaysToLocalDate(day, 1)) cells.push(day);
  while (cells.length % 7 !== 0) cells.push(null);
  const weeks: (string | null)[][] = [];
  for (let index = 0; index < cells.length; index += 7) weeks.push(cells.slice(index, index + 7));
  return weeks;
}

/** Weekday indexes (0 = Sunday) in display order. */
export function weekdayOrder(weekStart: number): number[] {
  return Array.from({ length: 7 }, (_, index) => (weekStart + index) % 7);
}

/** Currencies with daily figures, the person's base currency first. */
export function seriesCurrencies(series: readonly SeriesPoint[], base: string): string[] {
  const currencies = [...new Set(series.map((point) => point.currency))];
  return currencies.sort((a, b) => (a === base ? -1 : b === base ? 1 : a.localeCompare(b)));
}

export interface SpendingDay {
  date: string;
  spent: Money;
  /** 0 nothing spent, 1 to 4 from light to heavy relative to the month's biggest day. */
  level: 0 | 1 | 2 | 3 | 4;
  noSpend: boolean;
  future: boolean;
}

export interface SpendingMonth {
  days: Map<string, SpendingDay>;
  /** Days so far this month (or the whole month when it is over). */
  elapsed: number;
  noSpendDays: number;
  biggest: SpendingDay | null;
  /** Longest run of days in a row with nothing spent, up to today. */
  longestNoSpendRun: number;
}

/**
 * Days of one currency's series. A day counts as no-spend when its net
 * spending is zero or less (a refund can make it negative) and it is not in
 * the future.
 */
export function spendingMonth(
  series: readonly SeriesPoint[],
  currency: string,
  today: string,
): SpendingMonth {
  const points = series.filter((point) => point.currency === currency);
  const max = points.reduce((top, point) => Math.max(top, point.net_expense.amount_minor), 0);
  const days = new Map<string, SpendingDay>();
  let elapsed = 0;
  let noSpendDays = 0;
  let biggest: SpendingDay | null = null;
  let run = 0;
  let longestNoSpendRun = 0;
  for (const point of [...points].sort((a, b) => a.bucket.localeCompare(b.bucket))) {
    const value = point.net_expense.amount_minor;
    const future = point.bucket > today;
    const noSpend = !future && value <= 0;
    const level =
      value <= 0 || max <= 0 ? 0 : (Math.min(4, Math.ceil((value / max) * 4)) as 1 | 2 | 3 | 4);
    const day: SpendingDay = {
      date: point.bucket,
      spent: point.net_expense,
      level,
      noSpend,
      future,
    };
    days.set(point.bucket, day);
    if (future) continue;
    elapsed += 1;
    if (noSpend) {
      noSpendDays += 1;
      run += 1;
      longestNoSpendRun = Math.max(longestNoSpendRun, run);
    } else {
      run = 0;
    }
    if (value > 0 && (!biggest || value > biggest.spent.amount_minor)) biggest = day;
  }
  return { days, elapsed, noSpendDays, biggest, longestNoSpendRun };
}
