import { Card } from '@/shared/components/Card';
import { useT } from '@/shared/i18n/I18nContext';
import { usePriceFormat } from '../format';
import { matchTypeLabel } from '../labels';
import type { TrackedProductDetail } from '../types';
import { ExactPrice } from './ExactPrice';
import { PackChangeText } from './PackChangeText';

/** The 12-month change per currency, with the averages and point counts it compares. */
export function ChangesCard({ product }: { product: TrackedProductDetail }) {
  const t = useT();
  const format = usePriceFormat();
  return (
    <Card title={t('priceBook.change.title')} description={t('priceBook.change.description')}>
      {product.changes.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('priceBook.change.noneLong')}</p>
      ) : (
        <div className="space-y-4">
          {product.changes.map((change) => (
            <div key={change.currency} className="space-y-2 text-sm">
              <p className="font-medium text-fg">
                {t('priceBook.change.inCurrency', { currency: change.currency })}
              </p>
              <dl className="space-y-2">
                <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                  <dt className="text-fg-muted">
                    {t('priceBook.change.old', { count: change.earlier_points })}
                  </dt>
                  <dd className="text-end text-fg">
                    <ExactPrice value={change.old_average} unit={product.unit} />
                  </dd>
                </div>
                <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                  <dt className="text-fg-muted">
                    {t('priceBook.change.new', { count: change.recent_points })}
                  </dt>
                  <dd className="text-end text-fg">
                    <ExactPrice value={change.new_average} unit={product.unit} />
                  </dd>
                </div>
                <div className="flex flex-wrap items-baseline justify-between gap-x-3 border-t border-line pt-2">
                  <dt className="font-medium text-fg">{t('priceBook.change.change')}</dt>
                  <dd className="font-semibold tabular-nums text-fg">
                    {format.percent(change.change)}
                  </dd>
                </div>
              </dl>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}

/** Where you paid least per unit in the last 90 days (bought prices with a store), per currency. */
export function CheapestCard({ product }: { product: TrackedProductDetail }) {
  const t = useT();
  const format = usePriceFormat();
  return (
    <Card title={t('priceBook.cheapest.title')}>
      {product.cheapest_90d.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('priceBook.cheapest.none')}</p>
      ) : (
        <ul className="space-y-3">
          {product.cheapest_90d.map((cheapest) => (
            <li key={cheapest.currency} className="space-y-1">
              <p className="font-semibold text-fg">{cheapest.store.name}</p>
              <ExactPrice value={cheapest.per_unit} unit={product.unit} className="text-fg" />
              <p className="text-sm text-fg-muted">
                {t('priceBook.cheapest.detail', {
                  date: format.date(cheapest.observed_on),
                  count: cheapest.considered,
                  stores: cheapest.stores,
                })}
              </p>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

/** Pack-size changes at the same store, oldest first; shrinkflation flagged. */
export function PackChangesCard({ product }: { product: TrackedProductDetail }) {
  const t = useT();
  return (
    <Card title={t('priceBook.pack.title')}>
      {product.pack_changes.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('priceBook.pack.none')}</p>
      ) : (
        <ul className="space-y-4">
          {product.pack_changes.map((change) => (
            <li key={`${change.from_point_id}-${change.to_point_id}`}>
              <PackChangeText change={change} />
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

/** The auto-capture rules that match reviewed receipt lines. */
export function RulesCard({ product }: { product: TrackedProductDetail }) {
  const t = useT();
  return (
    <Card title={t('priceBook.rules.title')}>
      {product.capture_rules.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('priceBook.rules.none')}</p>
      ) : (
        <ul className="space-y-2 text-sm text-fg">
          {product.capture_rules.map((rule, index) => (
            <li key={index}>
              {t('priceBook.rules.rule', {
                match: t(matchTypeLabel[rule.match_type]),
                pattern: rule.pattern,
              })}
              <span className="block text-fg-muted">
                {rule.merchant_names.length > 0
                  ? t('priceBook.rules.at', { stores: rule.merchant_names.join(', ') })
                  : t('priceBook.rules.anyStore')}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
