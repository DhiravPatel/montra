import { MoneyText } from '@/shared/components/MoneyText';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { noEstimateLabel } from '../labels';
import type { ShoppingItem } from '../types';

/** An item's estimate with its label, or why it has none (never a blank). */
export function Estimate({ item }: { item: ShoppingItem }) {
  const t = useT();
  const { formatLocale } = useI18n();
  const estimate = item.estimate;
  if (!estimate) {
    return (
      <span className="text-sm text-fg-muted">
        {item.no_estimate_reason ? noEstimateLabel(t, item.no_estimate_reason) : null}
      </span>
    );
  }
  return (
    <span className="flex flex-col items-end text-end">
      <MoneyText money={estimate.amount} className="font-semibold tabular-nums" />
      <span className="text-xs text-fg-muted">
        {estimate.source === 'last_price' && estimate.price_date
          ? t('shopping.estimate.lastPrice', {
              date: formatLocalDate(estimate.price_date, formatLocale),
            })
          : t('shopping.estimate.typed')}
      </span>
    </span>
  );
}

/** "Why this number": the per-unit price × the units, with the exact value before rounding. */
export function EstimateWhy({ item, currency }: { item: ShoppingItem; currency: string }) {
  const t = useT();
  const { formatLocale } = useI18n();
  const last = item.last_price;
  if (!last?.per_unit || !last.units || !last.unit || !last.exact_decimal) return null;
  const unit = last.unit;
  return (
    <div className="rounded-lg bg-surface-muted p-4 text-sm">
      <p className="font-semibold text-fg">{t('shopping.estimate.why')}</p>
      <p className="mt-1 text-fg-muted">
        {t('shopping.estimate.formula', {
          perUnit: `${last.per_unit_decimal ?? last.per_unit.amount} ${currency}`,
          unit,
          units: last.units,
          exact: `${last.exact_decimal} ${currency}`,
          amount: `${last.amount.amount} ${currency}`,
        })}
      </p>
      {item.estimate?.source === 'typed' && last.price_date ? (
        <p className="mt-1 text-fg-muted">
          {t('shopping.estimate.overridden', {
            amount: `${last.amount.amount} ${currency}`,
            date: formatLocalDate(last.price_date, formatLocale),
          })}
        </p>
      ) : null}
    </div>
  );
}
