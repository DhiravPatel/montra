import { Alert } from '@/shared/components/Alert';
import { useT } from '@/shared/i18n/I18nContext';
import { pointFormula, usePriceFormat } from '../format';
import { kindLabel } from '../labels';
import type { PricePoint, PriceUnit } from '../types';
import { PackChangeText } from './PackChangeText';
import { UsualHint } from './UsualHint';

/**
 * What a new price came to: its per-unit price with the formula and the
 * rounding, the usual-price hint (with the points it used) and any pack
 * change at that store.
 */
export function PointResult({ point, unit }: { point: PricePoint; unit: PriceUnit }) {
  const t = useT();
  const format = usePriceFormat();
  return (
    <div className="space-y-4" role="status">
      <div className="space-y-1">
        <p className="text-2xl font-bold tracking-tight text-fg">
          {t('priceBook.result.perUnit', { price: format.perUnit(point.per_unit.rounded, unit) })}
        </p>
        <p className="text-sm text-fg-muted">
          {t(kindLabel[point.kind])} · {format.date(point.observed_on)}
          {point.store ? ` · ${point.store.name}` : ''}
        </p>
        <p className="text-sm break-words text-fg">{pointFormula(point, unit, format, t)}</p>
      </div>
      {point.kind === 'seen' ? (
        <p className="text-sm text-fg-muted">{t('priceBook.result.seenNote')}</p>
      ) : null}
      <UsualHint point={point} unit={unit} />
      {point.pack_change ? (
        <Alert tone={point.pack_change.shrinkflation ? 'warning' : 'info'}>
          <PackChangeText change={point.pack_change} />
        </Alert>
      ) : null}
    </div>
  );
}
