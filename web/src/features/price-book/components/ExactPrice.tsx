import { useT } from '@/shared/i18n/I18nContext';
import { usePriceFormat } from '../format';
import type { PriceExactAmount, PriceUnit } from '../types';

/**
 * A per-unit (or per-pack) price as the server computed it: the rounded
 * value, and when rounding happened, the exact value it came from
 * ("₹54.666667 → ₹54.67"), so no figure hides its rounding.
 */
export function ExactPrice({
  value,
  unit,
  className,
}: {
  value: PriceExactAmount;
  /** Shown as "/L" after the price; omit for a plain amount. */
  unit?: PriceUnit;
  className?: string;
}) {
  const t = useT();
  const format = usePriceFormat();
  const full = format.unrounded(value);
  return (
    <span className={className}>
      <data value={value.rounded.amount} className="tabular-nums">
        {unit ? format.perUnit(value.rounded, unit) : format.rounded(value)}
      </data>
      {full ? (
        <span className="block text-xs font-normal text-fg-muted">
          {t('priceBook.roundedFrom', { exact: full })}
        </span>
      ) : null}
    </span>
  );
}
