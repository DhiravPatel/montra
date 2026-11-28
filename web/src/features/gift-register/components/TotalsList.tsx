import { MoneyText } from '@/shared/components/MoneyText';
import { useT } from '@/shared/i18n/I18nContext';
import type { GiftTotals } from '../types';

/** Totals per currency, both ways (never added across currencies; items marked estimated). */
export function TotalsList({ totals }: { totals: readonly GiftTotals[] }) {
  const t = useT();
  if (totals.length === 0) return <p className="text-fg-muted">{t('gifts.totals.none')}</p>;
  return (
    <ul className="space-y-3">
      {totals.map((total) => (
        <li key={total.currency}>
          <dl
            className="grid gap-3 sm:grid-cols-2"
            aria-label={t('gifts.totals.in', { currency: total.currency })}
          >
            <div className="rounded-lg bg-surface-muted p-4">
              <dt className="text-sm font-medium text-fg-muted">
                {t('gifts.totals.received', { count: total.received.count })}
              </dt>
              <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                <MoneyText money={total.received.cash} />
              </dd>
              {total.received.items_estimated.amount_minor > 0 ? (
                <dd className="text-sm text-fg-muted">
                  {t('gifts.totals.itemsEstimated')}{' '}
                  <MoneyText money={total.received.items_estimated} />
                </dd>
              ) : null}
            </div>
            <div className="rounded-lg bg-surface-muted p-4">
              <dt className="text-sm font-medium text-fg-muted">
                {t('gifts.totals.given', { count: total.given.count })}
              </dt>
              <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                <MoneyText money={total.given.cash} />
              </dd>
              {total.given.items_estimated.amount_minor > 0 ? (
                <dd className="text-sm text-fg-muted">
                  {t('gifts.totals.itemsEstimated')}{' '}
                  <MoneyText money={total.given.items_estimated} />
                </dd>
              ) : null}
            </div>
          </dl>
        </li>
      ))}
    </ul>
  );
}
