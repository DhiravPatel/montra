import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { countOutcomeLabel, eventLabel, treatmentLabel } from '../labels';
import { usePersonName } from '../person';
import type { KittyDetail } from '../types';

function When({ at }: { at: string | undefined }) {
  const { formatLocale } = useI18n();
  const date = parseTimestamp(at);
  return date ? (
    <time dateTime={at} className="text-sm text-fg-muted">
      {formatDateTime(date, formatLocale)}
    </time>
  ) : null;
}

/**
 * Everything that happened, visible to every member (spec §1.6 E, G, §1.8):
 * holders with their dates, handovers, cash counts, discrepancies (who
 * recorded them), voids and every other change.
 */
export function HistoryTab({ kitty }: { kitty: KittyDetail }) {
  const { t } = useI18n();
  const name = usePersonName();
  return (
    <div className="space-y-6">
      <Card title={t('kitty.history.holders')}>
        <ol className="space-y-2">
          {kitty.holders.map((period) => (
            <li key={`${period.holder.user_id}-${period.from}`} className="text-sm text-fg">
              <span className="font-medium">{name(period.holder)}</span> · <When at={period.from} />{' '}
              – {period.to ? <When at={period.to} /> : t('kitty.history.now')}
            </li>
          ))}
        </ol>
      </Card>

      {kitty.handovers.length > 0 ? (
        <Card title={t('kitty.history.handovers')}>
          <ul className="divide-y divide-line">
            {kitty.handovers.map((handover) => (
              <li key={handover.id} className="space-y-1 py-3 text-sm first:pt-0 last:pb-0">
                <p className="text-fg">
                  {t('kitty.history.handoverLine', {
                    from: name(handover.from),
                    to: name(handover.to, true),
                  })}{' '}
                  · {t(`kitty.handover.status.${handover.status}`)}
                </p>
                {handover.expected && handover.received ? (
                  <p className="text-fg-muted">
                    {t('kitty.history.expected')} <MoneyText money={handover.expected} /> ·{' '}
                    {t('kitty.history.received')} <MoneyText money={handover.received} />
                  </p>
                ) : null}
                <When at={handover.created_at} />
              </li>
            ))}
          </ul>
        </Card>
      ) : null}

      <Card title={t('kitty.history.counts')}>
        {kitty.cash_counts.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('kitty.history.noCounts')}</p>
        ) : (
          <ul className="divide-y divide-line">
            {kitty.cash_counts.map((count) => (
              <li key={count.id} className="space-y-1 py-3 text-sm first:pt-0 last:pb-0">
                <p className="font-semibold text-fg">{t(countOutcomeLabel[count.outcome])}</p>
                <p className="text-fg-muted">
                  {t('kitty.history.counted')} <MoneyText money={count.counted} /> ·{' '}
                  {t('kitty.history.expected')} <MoneyText money={count.expected} />
                  {count.difference.amount_minor !== 0 ? (
                    <>
                      {' · '}
                      {t('kitty.history.difference')}{' '}
                      <MoneyText money={count.difference} emphasis="signed" />
                    </>
                  ) : null}
                </p>
                <p className="text-fg-muted">
                  {count.counted_by
                    ? t('kitty.history.by', { name: name(count.counted_by) })
                    : null}{' '}
                  <When at={count.created_at} />
                </p>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <Card
        title={t('kitty.history.discrepancies')}
        description={t('kitty.history.discrepanciesBody')}
      >
        {kitty.discrepancies.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('kitty.history.noDiscrepancies')}</p>
        ) : (
          <ul className="divide-y divide-line">
            {kitty.discrepancies.map((discrepancy) => (
              <li key={discrepancy.id} className="space-y-1 py-3 text-sm first:pt-0 last:pb-0">
                <p className="text-fg">
                  <MoneyText money={discrepancy.amount} emphasis="signed" className="font-medium" />{' '}
                  · {t(treatmentLabel[discrepancy.treatment])} ·{' '}
                  {discrepancy.source === 'handover'
                    ? t('kitty.history.fromHandover')
                    : t('kitty.history.fromCount')}
                </p>
                <p className="text-fg-muted">
                  {discrepancy.recorded_by
                    ? t('kitty.history.recordedBy', { name: name(discrepancy.recorded_by) })
                    : null}
                  {discrepancy.attributed_to
                    ? ` · ${t('kitty.history.attributedTo', { name: name(discrepancy.attributed_to) })}`
                    : null}{' '}
                  <When at={discrepancy.created_at} />
                </p>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <Card title={t('kitty.history.events')}>
        {kitty.history.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('kitty.history.noEvents')}</p>
        ) : (
          <ol className="divide-y divide-line">
            {kitty.history.map((event) => (
              <li key={event.id} className="space-y-0.5 py-3 text-sm first:pt-0 last:pb-0">
                <p className="text-fg">
                  {t(eventLabel(event.kind), {
                    actor: event.actor ? name(event.actor) : t('kitty.montra'),
                    subject: event.subject ? name(event.subject, true) : t('kitty.someone'),
                  })}
                  {event.amount ? (
                    <>
                      {' · '}
                      <MoneyText money={event.amount} />
                    </>
                  ) : null}
                </p>
                {typeof event.params.reason === 'string' && event.params.reason ? (
                  <p className="text-fg-muted">
                    {t('kitty.contribution.voidReason', { reason: event.params.reason })}
                  </p>
                ) : null}
                <When at={event.created_at} />
              </li>
            ))}
          </ol>
        )}
      </Card>
    </div>
  );
}
