import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { WEEKDAYS, statusLook, unitLabel, weekdayShort } from '../labels';
import { isoWeekday } from '../month';
import type { HisaabDay, HisaabItem, HisaabMonth } from '../types';

const toneClass = {
  success: 'bg-success-soft text-fg',
  danger: 'bg-danger-soft text-fg',
  warning: 'bg-warning-soft text-fg',
  info: 'bg-info-soft text-fg',
  neutral: 'bg-surface text-fg-muted',
} as const;

/**
 * The month as a Monday-first grid. Every day inside the item's dates is
 * a button that opens the day; a day you marked has a ring, so the
 * exceptions stand out from the usual.
 */
export function MonthCalendar({
  item,
  month,
  onPick,
}: {
  item: HisaabItem;
  month: HisaabMonth;
  onPick: (day: HisaabDay) => void;
}) {
  const { t, formatLocale } = useI18n();
  const first = month.days[0];
  const lead = first ? isoWeekday(first.date) - 1 : 0;
  const unit = item.unit ? t(unitLabel[item.unit]) : '';
  const describe = (day: HisaabDay) => {
    const parts = [
      formatLocalDate(day.date, formatLocale, 'long'),
      t(statusLook[day.status].label),
    ];
    if (day.quantity) parts.push(`${day.quantity} ${unit}`);
    if (day.marked) parts.push(t('hisaab.day.markedByYou'));
    return parts.join(', ');
  };
  return (
    <div>
      <div
        className="grid grid-cols-7 gap-1 text-center text-xs font-medium text-fg-muted"
        aria-hidden="true"
      >
        {WEEKDAYS.map((d) => (
          <span key={d}>{t(weekdayShort[d] ?? 'hisaab.weekday.1')}</span>
        ))}
      </div>
      <ul className="mt-1 grid grid-cols-7 gap-1" aria-label={t('hisaab.day.calendar')}>
        {Array.from({ length: lead }, (_, i) => (
          <li key={`lead-${String(i)}`} aria-hidden="true" />
        ))}
        {month.days.map((day) => {
          const look = statusLook[day.status];
          const n = Number(day.date.slice(8));
          const body = (
            <>
              <span className="block text-sm font-semibold">{n}</span>
              <span className="block truncate text-[11px] leading-tight">
                {day.status === 'delivered' && day.quantity ? day.quantity : t(look.short)}
              </span>
            </>
          );
          return (
            <li key={day.date}>
              {day.in_range ? (
                <button
                  type="button"
                  aria-label={describe(day)}
                  onClick={() => {
                    onPick(day);
                  }}
                  className={cx(
                    'w-full rounded-md border border-line px-1 py-1.5 text-center hover:border-accent focus-visible:outline-2',
                    toneClass[look.tone],
                    day.marked && 'ring-2 ring-accent',
                    day.future && 'opacity-70',
                  )}
                >
                  {body}
                </button>
              ) : (
                <div
                  aria-label={describe(day)}
                  className="w-full rounded-md px-1 py-1.5 text-center text-fg-muted opacity-50"
                >
                  {body}
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}
