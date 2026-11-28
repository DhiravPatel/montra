import { Disclosure } from '@/shared/components/Disclosure';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { ProgressMeter } from '@/shared/components/ProgressMeter';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Card, CardUtilization } from '../types';

/**
 * Utilization (outstanding ÷ credit limit) as a meter with the same value
 * in words, the gentle note above 30 % and, when asked, how it is worked
 * out. The percentage comes from the API (basis points, rounded half up);
 * nothing is computed here.
 */
export function UtilizationBar({
  name,
  utilization,
  explain = false,
  onTile = false,
}: {
  name: string;
  utilization: CardUtilization;
  explain?: boolean;
  /** The bar sits on a filled tile: its track uses the card surface so it stays visible. */
  onTile?: boolean;
}) {
  const { t } = useI18n();
  const formatMoney = useFormatMoney();
  const used = t('creditCards.utilization.used', { percent: utilization.percent });
  const valueText = t('creditCards.utilization.valueText', {
    percent: utilization.percent,
    outstanding: formatMoney(utilization.outstanding),
    limit: formatMoney(utilization.limit),
  });
  return (
    <div className="space-y-2">
      <ProgressMeter
        percentBp={utilization.basis_points}
        label={t('creditCards.utilization.label', { name })}
        valueText={valueText}
        tone={utilization.above_note ? 'warning' : 'accent'}
        className={onTile ? 'bg-surface!' : undefined}
      />
      <p className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 text-sm">
        <span className="font-semibold text-fg">{used}</span>
        <span className="text-fg-muted">
          {t('creditCards.utilization.ofLimit', {
            outstanding: formatMoney(utilization.outstanding),
            limit: formatMoney(utilization.limit),
          })}
        </span>
      </p>
      {utilization.above_note ? (
        <p className="flex items-start gap-2 text-sm text-fg">
          <Icon name="info" className="mt-0.5 size-4 shrink-0 text-fg-muted" />
          {t('creditCards.utilization.note')}
        </p>
      ) : null}
      {explain ? (
        <Disclosure summary={t('creditCards.utilization.how')}>
          <div className="space-y-2 border-s-2 border-accent py-1 ps-4 text-sm text-fg">
            <p>
              {t('creditCards.utilization.howBody', {
                outstanding: formatMoney(utilization.outstanding),
                limit: formatMoney(utilization.limit),
                percent: utilization.percent,
              })}
            </p>
            <p className="text-fg-muted">{t('creditCards.utilization.rounding')}</p>
            <p>
              <span className="font-medium text-fg-muted">{t('creditCards.explain.formula')} </span>
              <code className="font-mono break-words whitespace-pre-wrap">
                {utilization.formula}
              </code>
            </p>
          </div>
        </Disclosure>
      ) : null}
    </div>
  );
}

/** "Spend today, pay by {date} — {n} days" (from the card's statement and due days). */
export function InterestFreeLine({ card }: { card: Card }) {
  const { t, formatLocale } = useI18n();
  if (!card.interest_free) return null;
  return (
    <p className="flex items-start gap-2 text-sm text-fg">
      <Icon name="calendar" className="mt-0.5 size-4 shrink-0 text-fg-muted" />
      {t('creditCards.interestFree', {
        date: formatLocalDate(card.interest_free.pay_by, formatLocale),
        count: card.interest_free.days,
      })}
    </p>
  );
}

/** Outstanding today (what the account owes), shown when there is no limit to compare with. */
export function OutstandingLine({ card }: { card: Card }) {
  const { t } = useI18n();
  return (
    <p className="text-sm text-fg">
      <span className="text-fg-muted">{t('creditCards.balance')} </span>
      <MoneyText money={card.balance} className="font-semibold" />
    </p>
  );
}
