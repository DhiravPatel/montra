import { useT } from '@/shared/i18n/I18nContext';
import { usePriceFormat } from '../format';
import type { PricePackChange } from '../types';

/**
 * A pack-size change at one store (spec §6.3 D): "Pack got smaller: 500 g →
 * 450 g at the same price. That's an 11.11 % per-unit increase." The pack
 * prices it compared are shown so the figure can be checked.
 */
export function PackChangeText({ change }: { change: PricePackChange }) {
  const t = useT();
  const format = usePriceFormat();
  const params = {
    from: format.pack(change.from_pack),
    to: format.pack(change.to_pack),
    percent: format.percent(change.per_unit_change, false),
    signed: format.percent(change.per_unit_change),
  };
  const bp = change.per_unit_change.basis_points;
  return (
    <div className="space-y-1">
      <p className="text-fg">
        {change.shrinkflation && bp > 0
          ? t('priceBook.pack.shrink', params)
          : t('priceBook.pack.changed', params)}
      </p>
      <p className="text-sm text-fg-muted">
        {t('priceBook.pack.detail', {
          store: change.store.name,
          fromDate: format.date(change.from_on),
          toDate: format.date(change.to_on),
          fromPrice: format.withRounding(change.from_per_pack),
          toPrice: format.withRounding(change.to_per_pack),
          packChange: format.percent(change.per_pack_change),
        })}
      </p>
    </div>
  );
}
