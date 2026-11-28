import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { timelineEntryLabel } from '../labels';
import { partyName } from '../person';
import type { TimelineEntry } from '../types';

/** What happened, oldest first: given, confirmed, repayments, reminders and changes. */
export function TimelineCard({ entries }: { entries: readonly TimelineEntry[] }) {
  const { t, formatLocale } = useI18n();
  return (
    <Card title={t('lendBorrow.timeline.title')}>
      {entries.length === 0 ? (
        <p className="text-fg-muted">{t('lendBorrow.timeline.empty')}</p>
      ) : (
        <ol className="space-y-4 border-s-2 border-line ps-4">
          {entries.map((entry) => {
            const at = parseTimestamp(entry.at);
            return (
              <li key={entry.id} className="space-y-1">
                <p className="font-semibold text-fg">{t(timelineEntryLabel(entry))}</p>
                <p className="text-sm text-fg-muted">
                  {entry.actor_is_me
                    ? t('lendBorrow.timeline.byYou')
                    : t('lendBorrow.timeline.by', {
                        name: partyName(entry.actor_kind, entry.actor_name, t),
                      })}
                  {at ? (
                    <>
                      {' · '}
                      <time dateTime={entry.at}>{formatDateTime(at, formatLocale)}</time>
                    </>
                  ) : null}
                </p>
                {entry.amount || entry.remaining_after ? (
                  <p className="text-sm text-fg">
                    {entry.amount ? (
                      <MoneyText money={entry.amount} className="font-medium" />
                    ) : null}
                    {entry.amount && entry.remaining_after ? ' · ' : null}
                    {entry.remaining_after ? (
                      <>
                        {t('lendBorrow.timeline.remainingAfter')}{' '}
                        <MoneyText money={entry.remaining_after} />
                      </>
                    ) : null}
                  </p>
                ) : null}
              </li>
            );
          })}
        </ol>
      )}
    </Card>
  );
}
