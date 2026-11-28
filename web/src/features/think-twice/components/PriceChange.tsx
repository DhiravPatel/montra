import type { Money } from '@/shared/api/types';
import { absDecimal } from '@/shared/formatting/decimal';
import { amountSign } from '@/shared/formatting/money';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';

/**
 * "↓ ₹1,200 since you added it": the change from the price when added, said
 * in words (the arrow is decoration). Nothing when the price is unchanged.
 */
export function PriceChange({ change, className }: { change: Money; className?: string }) {
  const t = useT();
  const formatMoney = useFormatMoney();
  const sign = amountSign(change.amount);
  if (sign === null || sign === 0) return null;
  const amount = formatMoney({ amount: absDecimal(change.amount), currency: change.currency });
  return (
    <p
      className={cx('text-sm font-medium', sign < 0 ? 'text-success' : 'text-fg-muted', className)}
    >
      <span aria-hidden="true">{sign < 0 ? '↓ ' : '↑ '}</span>
      {sign < 0 ? t('thinkTwice.price.down', { amount }) : t('thinkTwice.price.up', { amount })}
    </p>
  );
}
