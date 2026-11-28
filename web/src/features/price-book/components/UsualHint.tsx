import { Alert } from '@/shared/components/Alert';
import { Disclosure } from '@/shared/components/Disclosure';
import { useT } from '@/shared/i18n/I18nContext';
import { usePriceFormat } from '../format';
import type { PricePoint, PriceUnit, UsualPrice } from '../types';

/** The earlier bought points a hint used (date, store, per-unit price), oldest first. */
function BasisList({ usual, unit }: { usual: UsualPrice; unit: PriceUnit }) {
  const t = useT();
  const format = usePriceFormat();
  return (
    <div className="space-y-2 text-sm">
      <p>
        {t('priceBook.hint.rule', {
          count: usual.basis.length,
          threshold: format.wholePercent(usual.threshold_pct),
        })}
      </p>
      <ol className="list-decimal space-y-1 ps-5">
        {usual.basis.map((basis) => (
          <li key={basis.point_id}>
            {t('priceBook.hint.basisRow', {
              date: format.date(basis.observed_on),
              store: basis.store || t('priceBook.noStore'),
              price: format.perUnit(basis.per_unit, unit),
            })}
          </li>
        ))}
      </ol>
      <p>
        {t('priceBook.hint.median', {
          usual: format.withRounding(usual.usual),
        })}
      </p>
    </div>
  );
}

/**
 * The usual-price hint (spec §6.3 C): "You usually pay ₹54/L. This is
 * ₹60/L (+11.11 %)" when a price is at least the threshold above the median
 * of the last 5 bought points (3 needed), with the points it used. `compact`
 * is for a table cell.
 */
export function UsualHint({
  point,
  unit,
  compact = false,
}: {
  point: PricePoint;
  unit: PriceUnit;
  compact?: boolean;
}) {
  const t = useT();
  const format = usePriceFormat();
  const usual = point.usual;
  if (!usual) {
    return compact ? (
      <span className="text-fg-muted">{t('priceBook.hint.notEnough')}</span>
    ) : (
      <p className="text-sm text-fg-muted">{t('priceBook.hint.notEnoughLong')}</p>
    );
  }
  const sentence = t('priceBook.hint.sentence', {
    usual: format.perUnit(usual.usual.rounded, unit),
    price: format.perUnit(point.per_unit.rounded, unit),
    change: format.percent(usual.change),
  });
  if (compact) {
    return (
      <div className="space-y-1">
        <p className={usual.triggered ? 'font-medium text-fg' : 'text-fg-muted'}>
          {usual.triggered
            ? sentence
            : t('priceBook.hint.within', {
                usual: format.perUnit(usual.usual.rounded, unit),
                change: format.percent(usual.change),
              })}
        </p>
        <Disclosure summary={t('priceBook.hint.why')}>
          <BasisList usual={usual} unit={unit} />
        </Disclosure>
      </div>
    );
  }
  if (!usual.triggered) {
    return (
      <div className="space-y-2">
        <p className="text-sm text-fg">
          {t('priceBook.hint.within', {
            usual: format.perUnit(usual.usual.rounded, unit),
            change: format.percent(usual.change),
          })}
        </p>
        <Disclosure summary={t('priceBook.hint.why')}>
          <BasisList usual={usual} unit={unit} />
        </Disclosure>
      </div>
    );
  }
  return (
    <Alert tone="warning" title={t('priceBook.hint.title')} live="polite">
      <p>{sentence}</p>
      <BasisList usual={usual} unit={unit} />
    </Alert>
  );
}
