import type { Money } from '@/shared/api/types';
import { amountSign } from '@/shared/formatting/money';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { StatTile } from './Blocks';

/**
 * Unexplained cash from cash counts (Cash Drawer §7.3 A.4) in one currency:
 * cash missing (the API's positive amount) or found (negative) with no
 * explanation. It is its own line, never spending, net cash flow or a category.
 */
export function UnexplainedCash({ money }: { money: Money }) {
  const { t } = useI18n();
  const format = useFormatMoney();
  const amount = format({ ...money, amount: money.amount.replace('-', '') });
  return (
    <dl className="grid gap-3">
      <StatTile label={t('analytics.unexplained.title')} note={t('analytics.unexplained.note')}>
        {amountSign(money.amount) === -1
          ? t('analytics.unexplained.extra', { amount })
          : t('analytics.unexplained.missing', { amount })}
      </StatTile>
    </dl>
  );
}
