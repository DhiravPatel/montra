import { describe, expect, it } from 'vitest';
import type { CalendarItem } from '@/shared/finance/types';
import type { Translate } from '@/shared/i18n/types';
import { calendarEvents, exportWindows } from './calendarExport';

const t: Translate = (key, params) => (params ? `${key}${JSON.stringify(params)}` : key);

function item(overrides: Partial<CalendarItem>): CalendarItem {
  return {
    date: '2026-12-24',
    kind: 'bill',
    title: 'Rent',
    status: 'scheduled',
    entity_type: 'bill',
    entity_id: '11111111-1111-4111-8111-111111111111',
    amount: { amount: '15000.00', currency: 'INR' },
    ...overrides,
  } as CalendarItem;
}

describe('exportWindows', () => {
  it('splits a year into windows of at most 93 days that cover every day once', () => {
    const windows = exportWindows('2026-12-22', 365);
    expect(windows).toEqual([
      { from: '2026-12-22', to: '2027-03-24' },
      { from: '2027-03-25', to: '2027-06-25' },
      { from: '2027-06-26', to: '2027-09-26' },
      { from: '2027-09-27', to: '2027-12-21' },
    ]);
  });

  it('asks once for a short range', () => {
    expect(exportWindows('2026-12-22', 30)).toEqual([{ from: '2026-12-22', to: '2027-01-20' }]);
  });
});

describe('calendarEvents', () => {
  const formatAmount = (amount: { amount: string; currency: string }) =>
    `${amount.currency} ${amount.amount}`;

  it('leaves amounts out unless asked, and skips settled and duplicate items', () => {
    const items = [
      item({}),
      item({}),
      item({ status: 'paid', entity_id: '22222222-2222-4222-8222-222222222222' }),
      item({ status: 'skipped', entity_id: '33333333-3333-4333-8333-333333333333' }),
    ];
    const events = calendarEvents(items, { t, includeAmounts: false, formatAmount });
    expect(events).toHaveLength(1);
    expect(events[0]).toMatchObject({
      date: '2026-12-24',
      uid: 'bill-bill-11111111-1111-4111-8111-111111111111-2026-12-24@montra',
      summary: 'calendar.export.summary{"kind":"calendar.kind.bill","title":"Rent"}',
    });
    expect(events[0]?.summary).not.toContain('15000');
  });

  it('adds the amount when asked and keys an occurrence by its id', () => {
    const [event] = calendarEvents(
      [item({ kind: 'recurring', entity_type: 'recurring_rule', occurrence_id: 'occ-1' })],
      { t, includeAmounts: true, formatAmount },
    );
    expect(event?.uid).toBe(
      'recurring-recurring_rule-11111111-1111-4111-8111-111111111111-occ-1@montra',
    );
    expect(event?.summary).toContain('"amount":"INR 15000.00"');
  });

  it('uses the kind alone for an untitled item and a fallback for a newer kind', () => {
    const [untitled, newer] = calendarEvents(
      [
        item({ kind: 'low_balance', title: '' }),
        item({ kind: 'something_new' as CalendarItem['kind'], date: '2026-12-25' }),
      ],
      { t, includeAmounts: false, formatAmount },
    );
    expect(untitled?.summary).toBe('calendar.kind.low_balance');
    expect(newer?.summary).toContain('calendar.export.kindOther');
  });
});
