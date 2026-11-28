import { BarList } from '@/shared/components/charts/BarList';
import { ChartFrame, ChartTable } from '@/shared/components/charts/ChartFrame';
import { MoneyText } from '@/shared/components/MoneyText';
import { useI18n } from '@/shared/i18n/I18nContext';
import { holdingTypeLabel } from '../labels';
import type { PortfolioCurrency } from '../types';

const BARS = ['bg-chart-1', 'bg-chart-2', 'bg-chart-context'] as const;

/** Allocation by type in one currency: bars with a table view (never color alone). */
export function AllocationChart({ currency }: { currency: PortfolioCurrency }) {
  const { t } = useI18n();
  const rows = currency.by_type.filter((share) => share.value.amount_minor > 0);
  const label = t('investments.allocation.byType', { currency: currency.currency });
  if (rows.length === 0)
    return <p className="text-sm text-fg-muted">{t('investments.allocation.empty')}</p>;
  return (
    <ChartFrame
      label={label}
      summary={t('investments.allocation.summary', {
        count: rows.length,
        largest: t(holdingTypeLabel[rows[0]?.holding_type ?? 'other']),
        share: rows[0]?.share_percent ?? '0',
      })}
      table={
        <ChartTable
          caption={label}
          columns={[
            t('investments.column.type'),
            t('investments.column.value'),
            t('investments.column.share'),
          ]}
          rows={rows.map((share) => ({
            key: share.holding_type,
            cells: [
              t(holdingTypeLabel[share.holding_type]),
              <MoneyText key="v" money={share.value} />,
              t('investments.percent', { value: share.share_percent }),
            ],
          }))}
        />
      }
    >
      <BarList
        rows={rows.map((share, index) => ({
          key: share.holding_type,
          label: t(holdingTypeLabel[share.holding_type]),
          valueText: (
            <>
              <MoneyText money={share.value} /> ·{' '}
              {t('investments.percent', { value: share.share_percent })}
            </>
          ),
          value: share.value.amount_minor,
          barClass: BARS[index % BARS.length] ?? 'bg-chart-1',
        }))}
      />
    </ChartFrame>
  );
}
