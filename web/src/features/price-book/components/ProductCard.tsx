import { Link } from 'react-router';
import { priceBookProductPath } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { usePriceFormat } from '../format';
import { kindLabel } from '../labels';
import type { TrackedProduct } from '../types';
import { ChangeChip } from './ChangeChip';
import { ExactPrice } from './ExactPrice';
import { ProductFlags } from './ProductFlags';

/** One product in the list: its latest per-unit price, the 12-month change and its flags. */
export function ProductCard({ product }: { product: TrackedProduct }) {
  const t = useT();
  const format = usePriceFormat();
  const latest = product.latest;
  return (
    <article className="flex h-full flex-col gap-2 rounded-2xl border border-line bg-surface p-5 shadow-card">
      <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
        <h4 className="min-w-0 font-bold tracking-tight break-words text-fg">
          <Link
            to={priceBookProductPath(product.id)}
            className="underline-offset-4 hover:underline"
          >
            {product.name}
          </Link>
        </h4>
        {latest ? (
          <ExactPrice
            value={latest.per_unit}
            unit={product.unit}
            className="text-end font-semibold text-fg"
          />
        ) : null}
      </div>
      {latest ? (
        <p className="text-sm text-fg-muted">
          {t('priceBook.card.latest', {
            date: format.date(latest.observed_on),
            store: latest.store?.name ?? t('priceBook.noStore'),
          })}
          {latest.kind === 'seen' ? ` · ${t(kindLabel.seen)}` : ''}
        </p>
      ) : (
        <p className="text-sm text-fg-muted">{t('priceBook.card.noPrices')}</p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {product.change_12m ? (
          <ChangeChip change={product.change_12m} />
        ) : (
          <span className="text-sm text-fg-muted">{t('priceBook.change.none')}</span>
        )}
      </div>
      <ProductFlags product={product} />
      <p className="mt-auto text-sm text-fg-muted">
        {t('priceBook.card.points', { count: product.point_count })}
        {product.is_fuel && product.vehicle_name
          ? ` · ${t('priceBook.card.vehicle', { name: product.vehicle_name })}`
          : ''}
      </p>
    </article>
  );
}
