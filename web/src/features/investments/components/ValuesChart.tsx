import { ChartFrame, ChartTable } from '@/shared/components/charts/ChartFrame';
import { LineChart } from '@/shared/components/charts/LineChart';
import { axisDateLabels, formatAxisMoney } from '@/shared/components/charts/scale';
import { MoneyText } from '@/shared/components/MoneyText';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { HoldingDetail } from '../types';

/** The values you recorded over time, with a table view. */
export function ValuesChart({ detail }: { detail: HoldingDetail }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const currencies = useCurrencies();
  const series = detail.value_series;
  const currency = detail.holding.currency;
  const label = t('investments.values.chart');
  if (series.length === 0)
    return <p className="text-sm text-fg-muted">{t('investments.values.none')}</p>;
  const exponent = exponentFor(currencies.data, currency);
  return (
    <ChartFrame
      label={label}
      summary={t('investments.values.summary', {
        count: series.length,
        from: formatLocalDate(series[0]?.date ?? '', formatLocale),
        to: formatLocalDate(series[series.length - 1]?.date ?? '', formatLocale),
      })}
      table={
        <ChartTable
          caption={label}
          columns={[t('investments.column.date'), t('investments.column.value')]}
          rows={series.map((point) => ({
            key: point.date,
            cells: [
              formatLocalDate(point.date, formatLocale),
              <MoneyText key="v" money={point.value} />,
            ],
          }))}
        />
      }
    >
      <LineChart
        series={[
          {
            key: 'value',
            label: t('investments.column.value'),
            strokeClass: 'stroke-chart-1',
            fillClass: 'fill-chart-1',
            points: series.map((point) => ({
              value: point.value.amount_minor,
              valueText: formatMoney(point.value),
            })),
          },
        ]}
        xLabels={axisDateLabels(
          series.map((point) => point.date),
          formatLocale,
        )}
        formatTick={(value) => formatAxisMoney(value, currency, exponent, formatLocale)}
      />
    </ChartFrame>
  );
}
