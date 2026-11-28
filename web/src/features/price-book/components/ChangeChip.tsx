import { StatusBadge } from '@/shared/components/StatusBadge';
import { useT } from '@/shared/i18n/I18nContext';
import { usePriceFormat } from '../format';
import type { PriceChange } from '../types';

/** The 12-month change ("+8.33 % in 12 months"): an arrow and words, never color alone. */
export function ChangeChip({ change }: { change: PriceChange }) {
  const t = useT();
  const format = usePriceFormat();
  const bp = change.change.basis_points;
  const tone = bp > 0 ? 'warning' : bp < 0 ? 'success' : 'neutral';
  const icon = bp > 0 ? 'trending-up' : bp < 0 ? 'trending-down' : 'minus';
  return (
    <StatusBadge tone={tone} icon={icon}>
      {t('priceBook.change.chip', {
        percent: format.percent(change.change),
        currency: change.currency,
      })}
    </StatusBadge>
  );
}
