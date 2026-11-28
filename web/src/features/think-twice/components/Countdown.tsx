import { parseTimestamp } from '@/shared/formatting/dates';
import { useNow } from '@/shared/hooks/useNow';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { formatDecideAt, formatTimeLeft } from '../wait';

/**
 * Time left before the decision ("Decide in 2 days 4 hours") with the exact
 * moment for screen readers and hover. Refreshes once a minute (no motion).
 */
export function Countdown({ endsAt }: { endsAt: string }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const now = useNow();
  const end = parseTimestamp(endsAt);
  if (!end) return null;
  const left = end.getTime() - now;
  const at = formatDecideAt(end, formatLocale, user.timezone);
  if (left <= 0) {
    return <p className="text-sm font-medium text-fg">{t('thinkTwice.countdown.ready')}</p>;
  }
  return (
    <p className="text-sm text-fg">
      <time dateTime={endsAt} title={at}>
        {t('thinkTwice.countdown.left', { time: formatTimeLeft(t, left) })}
      </time>
      <span className="sr-only"> {t('thinkTwice.countdown.at', { date: at })}</span>
    </p>
  );
}
