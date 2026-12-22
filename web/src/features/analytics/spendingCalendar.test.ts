import { describe, expect, it } from 'vitest';
import { money } from '@/tests/financeFixtures';
import {
  calendarMonthRange,
  monthWeeks,
  parseCalendarMonth,
  seriesCurrencies,
  shiftCalendarMonth,
  spendingMonth,
  weekdayOrder,
} from './spendingCalendar';

function point(bucket: string, spent: string, currency = 'INR') {
  return {
    bucket,
    currency,
    income: money('0.00', currency),
    net_expense: money(spent, currency),
    net: money(spent.startsWith('-') ? spent.slice(1) : `-${spent}`, currency),
  };
}

describe('month helpers', () => {
  it('parses, shifts across years and bounds months', () => {
    expect(parseCalendarMonth('2026-13')).toBeNull();
    expect(parseCalendarMonth('2026-02')).toBe('2026-02');
    expect(shiftCalendarMonth('2026-12', 1)).toBe('2027-01');
    expect(shiftCalendarMonth('2026-01', -1)).toBe('2025-12');
    expect(calendarMonthRange('2028-02')).toEqual({ from: '2028-02-01', to: '2028-02-29' });
  });

  it('lays a month out in weeks from the chosen first weekday', () => {
    // 1 Nov 2026 is a Sunday.
    const mondayFirst = monthWeeks('2026-11', 1);
    expect(mondayFirst[0]).toEqual([null, null, null, null, null, null, '2026-11-01']);
    expect(mondayFirst.at(-1)).toEqual(['2026-11-30', null, null, null, null, null, null]);
    expect(mondayFirst.flat().filter(Boolean)).toHaveLength(30);
    expect(monthWeeks('2026-11', 0)[0]?.[0]).toBe('2026-11-01');
    expect(weekdayOrder(1)).toEqual([1, 2, 3, 4, 5, 6, 0]);
  });
});

describe('spendingMonth', () => {
  const series = [
    point('2026-11-01', '0.00'),
    point('2026-11-02', '400.00'),
    point('2026-11-03', '0.00'),
    point('2026-11-04', '-50.00'),
    point('2026-11-05', '100.00'),
    point('2026-11-06', '0.00'),
    point('2026-11-02', '9.00', 'USD'),
  ];

  it('counts no-spend days and the longest run up to today only', () => {
    const month = spendingMonth(series, 'INR', '2026-11-05');
    expect(month.elapsed).toBe(5);
    expect(month.noSpendDays).toBe(3);
    expect(month.longestNoSpendRun).toBe(2);
    expect(month.biggest?.date).toBe('2026-11-02');
    expect(month.days.get('2026-11-06')).toMatchObject({ future: true, noSpend: false });
    expect(month.days.get('2026-11-04')).toMatchObject({ noSpend: true, level: 0 });
  });

  it('grades days against the biggest one', () => {
    const month = spendingMonth(series, 'INR', '2026-11-06');
    expect(month.days.get('2026-11-02')?.level).toBe(4);
    expect(month.days.get('2026-11-05')?.level).toBe(1);
  });

  it('keeps currencies apart and puts the base currency first', () => {
    expect(spendingMonth(series, 'USD', '2026-11-05').biggest?.spent.amount).toBe('9.00');
    expect(seriesCurrencies(series, 'USD')).toEqual(['USD', 'INR']);
  });
});
