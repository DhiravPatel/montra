import { Link } from 'react-router';
import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { giftEventPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { eventTypeLabel } from '../labels';
import type { GiftHistoryEntry, GiftReciprocity } from '../types';
import { EstimatedBadge } from './EstimatedBadge';
import { TotalsList } from './TotalsList';

function Entry({ entry }: { entry: GiftHistoryEntry }) {
  const { t, formatLocale } = useI18n();
  const what = entry.event_title ?? (entry.event_type ? t(eventTypeLabel[entry.event_type]) : '');
  return (
    <li className="flex flex-wrap items-baseline justify-between gap-2 py-2">
      <span className="min-w-0">
        {entry.event_id && what ? (
          <Link
            to={giftEventPath(entry.event_id)}
            className="font-medium text-fg underline-offset-4 hover:underline"
          >
            {what}
          </Link>
        ) : (
          <span className="font-semibold text-fg">{what || t('gifts.history.noEvent')}</span>
        )}
        <span className="block text-sm text-fg-muted">
          {formatLocalDate(entry.date, formatLocale)}
          {entry.item_name ? ` · ${entry.item_name}` : ''}
        </span>
      </span>
      <span className="flex items-center gap-2">
        <MoneyText money={entry.amount} className="font-semibold text-fg" />
        {entry.estimated ? <EstimatedBadge /> : null}
      </span>
    </li>
  );
}

/**
 * The reciprocity card: what they gave you and what you gave them, at
 * which events and when, with totals per currency. History, never a debt:
 * it says "This is a record, not money owed." and never uses the words
 * owe, due or debt.
 */
export function ReciprocityCard({
  reciprocity,
  title,
}: {
  reciprocity: GiftReciprocity;
  title?: string;
}) {
  const { t } = useI18n();
  return (
    <Card title={title ?? t('gifts.reciprocity.title', { name: reciprocity.family_name })}>
      <div className="space-y-5" data-testid="reciprocity-card">
        <p className="rounded-lg bg-surface-muted p-4 text-sm text-fg">
          {t('gifts.reciprocity.notice')}
        </p>
        <section aria-label={t('gifts.reciprocity.received')}>
          <h3 className="font-semibold text-fg">{t('gifts.reciprocity.received')}</h3>
          {reciprocity.received.length === 0 ? (
            <p className="text-sm text-fg-muted">{t('gifts.reciprocity.receivedNone')}</p>
          ) : (
            <ul className="divide-y divide-line">
              {reciprocity.received.map((entry) => (
                <Entry key={entry.gift_id} entry={entry} />
              ))}
            </ul>
          )}
        </section>
        <section aria-label={t('gifts.reciprocity.given')}>
          <h3 className="font-semibold text-fg">{t('gifts.reciprocity.given')}</h3>
          {reciprocity.given.length === 0 ? (
            <p className="text-sm text-fg-muted">{t('gifts.reciprocity.givenNone')}</p>
          ) : (
            <ul className="divide-y divide-line">
              {reciprocity.given.map((entry) => (
                <Entry key={entry.gift_id} entry={entry} />
              ))}
            </ul>
          )}
        </section>
        <section aria-label={t('gifts.totals.title')}>
          <h3 className="mb-2 font-semibold text-fg">{t('gifts.totals.title')}</h3>
          <TotalsList totals={reciprocity.totals} />
        </section>
      </div>
    </Card>
  );
}
