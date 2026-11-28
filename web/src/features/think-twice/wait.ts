import type { Translate } from '@/shared/i18n/types';

/** Waits the API accepts: 1 hour to 1 year. */
export const MIN_WAIT_HOURS = 1;
export const MAX_WAIT_HOURS = 8760;

/** Waits offered in pickers (hours): 1, 2 and 3 days, 1 and 2 weeks, 30, 60 and 90 days. */
export const WAIT_PRESETS = [24, 48, 72, 168, 336, 720, 1440, 2160] as const;

/** "3 days" when the wait is whole days, else "36 hours". */
export function formatWaitHours(t: Translate, hours: number): string {
  if (hours >= 24 && hours % 24 === 0) return t('thinkTwice.wait.days', { count: hours / 24 });
  return t('thinkTwice.wait.hours', { count: hours });
}

/** The presets plus `extra` (the rule's or the current wait), ascending and without repeats. */
export function waitChoices(...extra: readonly (number | null | undefined)[]): number[] {
  const set = new Set<number>(WAIT_PRESETS);
  for (const hours of extra) {
    if (hours && hours >= MIN_WAIT_HOURS && hours <= MAX_WAIT_HOURS) set.add(hours);
  }
  return [...set].sort((a, b) => a - b);
}

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** "2 days 4 hours", "3 hours 10 minutes", "5 minutes" until a moment (rounded up). */
export function formatTimeLeft(t: Translate, ms: number): string {
  if (ms <= 0) return t('thinkTwice.wait.now');
  if (ms >= DAY) {
    const days = Math.floor(ms / DAY);
    const hours = Math.ceil((ms - days * DAY) / HOUR);
    if (hours === 0 || hours === 24) {
      return t('thinkTwice.wait.days', { count: hours === 24 ? days + 1 : days });
    }
    return t('thinkTwice.wait.daysHours', {
      days: t('thinkTwice.wait.days', { count: days }),
      hours: t('thinkTwice.wait.hours', { count: hours }),
    });
  }
  if (ms >= HOUR) {
    const hours = Math.floor(ms / HOUR);
    const minutes = Math.ceil((ms - hours * HOUR) / MINUTE);
    if (minutes === 0 || minutes === 60) {
      return t('thinkTwice.wait.hours', { count: minutes === 60 ? hours + 1 : hours });
    }
    return t('thinkTwice.wait.hoursMinutes', {
      hours: t('thinkTwice.wait.hours', { count: hours }),
      minutes: t('thinkTwice.wait.minutes', { count: minutes }),
    });
  }
  return t('thinkTwice.wait.minutes', { count: Math.max(1, Math.ceil(ms / MINUTE)) });
}

/** "Fri, 21 Nov, 3:40 pm": when a decision is due, in the person's time zone. */
export function formatDecideAt(date: Date, locale: string, timeZone?: string): string {
  return new Intl.DateTimeFormat(locale, {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    hour: 'numeric',
    minute: '2-digit',
    ...(timeZone ? { timeZone } : {}),
  }).format(date);
}

/** "7-day" / "36-hour" (for "You set a 7-day wait"). */
export function formatWaitAdjective(t: Translate, hours: number): string {
  if (hours >= 24 && hours % 24 === 0)
    return t('thinkTwice.wait.daysAdjective', { count: hours / 24 });
  return t('thinkTwice.wait.hoursAdjective', { count: hours });
}
