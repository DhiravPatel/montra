import { formatLocalDate } from '@/shared/formatting/dates';
import type { Translate } from '@/shared/i18n/types';
import type { UpcomingPremium } from './types';

/** "Due in 5 days (12 Dec)", "Due today", "3 days past due (grace until …)". */
export function dueLine(item: UpcomingPremium, t: Translate, locale: string): string {
  const date = formatLocalDate(item.due_on, locale);
  if (item.days_left > 0) return t('insurance.upcoming.inDays', { count: item.days_left, date });
  if (item.days_left === 0) return t('insurance.upcoming.today', { date });
  if (item.state === 'in_grace') {
    return t('insurance.upcoming.inGrace', {
      count: -item.days_left,
      date: formatLocalDate(item.grace_ends_on, locale),
    });
  }
  return t('insurance.upcoming.overdue', { count: -item.days_left, date });
}
