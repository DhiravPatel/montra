import { Card } from '@/shared/components/Card';
import { ChartFrame, ChartTable } from '@/shared/components/charts/ChartFrame';
import { LineChart } from '@/shared/components/charts/LineChart';
import { axisDateLabels, formatAxisMoney } from '@/shared/components/charts/scale';
import { MoneyText } from '@/shared/components/MoneyText';
import { TextLink } from '@/shared/components/TextLink';
import { ownedItemEditPath } from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { perUnitLabel, usageMethodLabel } from '../labels';
import type { OwnedCostPerUse } from '../types';
import { Estimated } from './Estimated';

const sentenceKey: Readonly<Record<OwnedCostPerUse['unit'], MessageKey>> = {
  use: 'thingsIOwn.costPerUse.downFrom.use',
  km: 'thingsIOwn.costPerUse.downFrom.km',
  hours: 'thingsIOwn.costPerUse.downFrom.hours',
};

const usesKey: Readonly<Record<OwnedCostPerUse['unit'], MessageKey>> = {
  use: 'thingsIOwn.costPerUse.uses.use',
  km: 'thingsIOwn.costPerUse.uses.km',
  hours: 'thingsIOwn.costPerUse.uses.hours',
};

function monthDate(month: string): string {
  return `${month}-01`;
}

/**
 * Cost per use as a falling curve (spec §5.4 D): "₹38 per use, down from
 * ₹2,400 in month one". Estimated uses are always labelled "estimated";
 * the chart has a text summary and a table view.
 */
export function CostPerUseCard({
  itemId,
  perUse,
  editable,
}: {
  itemId: string;
  perUse: OwnedCostPerUse | undefined;
  editable: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const currencies = useCurrencies();
  if (!perUse) {
    return (
      <Card title={t('thingsIOwn.costPerUse.title')}>
        <p className="text-sm text-fg-muted">{t('thingsIOwn.costPerUse.notSet')}</p>
        {editable ? (
          <p className="mt-2 text-sm">
            <TextLink to={ownedItemEditPath(itemId)}>{t('thingsIOwn.costPerUse.setUp')}</TextLink>
          </p>
        ) : null}
      </Card>
    );
  }
  const per = t(perUnitLabel[perUse.unit]);
  const currency = perUse.cost.currency;
  const exponent = exponentFor(currencies.data, currency);
  const first = perUse.first_month;
  const curve = perUse.curve;
  const sentence =
    perUse.per_use && first && first.per_use.amount !== perUse.per_use.amount
      ? t(sentenceKey[perUse.unit], {
          now: formatMoney(perUse.per_use),
          first: formatMoney(first.per_use),
        })
      : null;
  return (
    <Card
      title={t('thingsIOwn.costPerUse.title')}
      description={t('thingsIOwn.costPerUse.method', {
        method: t(usageMethodLabel[perUse.method]),
      })}
    >
      <div className="space-y-4">
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-2">
          {perUse.per_use ? (
            <p className="text-2xl font-bold tracking-tight text-fg">
              <MoneyText money={perUse.per_use} /> <span className="text-base">{per}</span>
            </p>
          ) : (
            <p className="text-fg">{t('thingsIOwn.costPerUse.noUses')}</p>
          )}
          {perUse.estimated ? <Estimated /> : null}
        </div>
        {sentence ? <p className="text-fg">{sentence}</p> : null}
        <p className="text-sm text-fg-muted">
          {t(usesKey[perUse.unit], { count: perUse.uses })}
          {perUse.estimated ? ` (${t('thingsIOwn.estimated')})` : ''} ·{' '}
          {t('thingsIOwn.costPerUse.cost', { amount: formatMoney(perUse.cost) })}
        </p>
        {perUse.excluded_currencies.length > 0 ? (
          <p className="text-sm text-fg-muted">
            {t('thingsIOwn.costPerUse.excluded', {
              currencies: perUse.excluded_currencies.join(', '),
            })}
          </p>
        ) : null}
        {curve.length > 1 ? (
          <ChartFrame
            label={t('thingsIOwn.costPerUse.chartLabel')}
            summary={
              <p>
                {sentence ?? t('thingsIOwn.costPerUse.chartSummary', { count: curve.length })}
                {perUse.estimated ? ` ${t('thingsIOwn.costPerUse.chartEstimated')}` : ''}
              </p>
            }
            table={
              <div className="max-h-80 overflow-y-auto">
                <ChartTable
                  caption={t('thingsIOwn.costPerUse.chartLabel')}
                  columns={[
                    t('thingsIOwn.costPerUse.month'),
                    t('thingsIOwn.costPerUse.perUseColumn', { per }),
                    t('thingsIOwn.costPerUse.usesColumn'),
                  ]}
                  rows={[...curve].reverse().map((point) => ({
                    key: point.month,
                    cells: [
                      axisDateLabels([monthDate(point.month)], formatLocale, 'month')[0] ??
                        point.month,
                      <MoneyText key="per" money={point.per_use} />,
                      String(point.uses),
                    ],
                  }))}
                />
              </div>
            }
          >
            <LineChart
              series={[
                {
                  key: 'per-use',
                  label: t('thingsIOwn.costPerUse.perUseColumn', { per }),
                  strokeClass: 'stroke-chart-1',
                  fillClass: 'fill-chart-1',
                  points: curve.map((point) => ({
                    value: point.per_use.amount_minor,
                    valueText: formatMoney(point.per_use),
                  })),
                },
              ]}
              xLabels={axisDateLabels(
                curve.map((point) => monthDate(point.month)),
                formatLocale,
                'month',
              )}
              formatTick={(value) => formatAxisMoney(value, currency, exponent, formatLocale)}
            />
          </ChartFrame>
        ) : null}
      </div>
    </Card>
  );
}
