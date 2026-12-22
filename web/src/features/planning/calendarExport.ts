import type { CalendarItem } from '@/shared/finance/types';
import { addDaysToLocalDate } from '@/shared/formatting/dates';
import type { Translate } from '@/shared/i18n/types';
import type { IcsEvent } from './ics';
import { calendarItemTitle, calendarKindLook } from './labels';

/** How far ahead an export reaches. */
export const EXPORT_RANGES = ['30', '90', '365'] as const;
export type ExportRange = (typeof EXPORT_RANGES)[number];

/** GET /calendar answers at most 93 days per request. */
const MAX_REQUEST_DAYS = 93;

/** Inclusive [from, to] windows covering `days` days from `today`, each within the API's limit. */
export function exportWindows(today: string, days: number): { from: string; to: string }[] {
  const windows: { from: string; to: string }[] = [];
  const last = addDaysToLocalDate(today, days - 1);
  let from = today;
  while (from <= last) {
    const end = addDaysToLocalDate(from, MAX_REQUEST_DAYS - 1);
    const to = end < last ? end : last;
    windows.push({ from, to });
    from = addDaysToLocalDate(to, 1);
  }
  return windows;
}

/** Skipped occurrences and already-settled dates are left out: the export is for what is coming. */
const LEFT_OUT: ReadonlySet<string> = new Set(['skipped', 'paid', 'posted']);

function kindLabel(item: CalendarItem, t: Translate): string {
  return Object.hasOwn(calendarKindLook, item.kind)
    ? t(calendarKindLook[item.kind].label)
    : t('calendar.export.kindOther');
}

/**
 * Calendar items as all-day events: "Kind: title", with the amount only when
 * asked for (a phone calendar is often visible on the lock screen). The UID
 * is built from the item's identity, so importing a later export again
 * updates events instead of adding copies.
 */
export function calendarEvents(
  items: readonly CalendarItem[],
  options: {
    t: Translate;
    includeAmounts: boolean;
    formatAmount: (amount: NonNullable<CalendarItem['amount']>) => string;
  },
): IcsEvent[] {
  const { t } = options;
  const seen = new Set<string>();
  const events: IcsEvent[] = [];
  for (const item of items) {
    if (LEFT_OUT.has(item.status)) continue;
    const uid = `${item.kind}-${item.entity_type}-${item.entity_id}-${item.occurrence_id ?? item.date}@montra`;
    if (seen.has(uid)) continue;
    seen.add(uid);
    const label = kindLabel(item, t);
    const title = calendarItemTitle(item, t).trim();
    let summary = title ? t('calendar.export.summary', { kind: label, title }) : label;
    if (options.includeAmounts && item.amount) {
      summary = t('calendar.export.summaryAmount', {
        summary,
        amount: options.formatAmount(item.amount),
      });
    }
    events.push({ uid, date: item.date, summary, description: t('calendar.export.description') });
  }
  return events;
}
