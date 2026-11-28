import { ChartFrame, ChartTable } from '@/shared/components/charts/ChartFrame';
import {
  formatAxisMoney,
  linearScale,
  visibleLabelIndexes,
} from '@/shared/components/charts/scale';
import { useElementWidth } from '@/shared/components/charts/useElementWidth';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { minorToDecimal } from '@/shared/formatting/decimal';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { formatMonth } from '../format';
import type { LoanPlannerResult } from '../types';

/*
 * Balance per debt over time (WAVE3 §1.5 D). Inline SVG with role="img"
 * and a plain-language summary as its name; the lines are told apart by
 * color, dash pattern and the legend's words, and nothing animates (so
 * reduced motion is honoured). ChartFrame adds the visible "Show as table"
 * toggle with every month's balance per debt. Balances are the API's
 * integer minor units; they are only scaled for drawing, and every shown
 * value is formatted from the exact integer.
 */

const STYLES = [
  { stroke: 'stroke-chart-1', swatch: 'bg-chart-1', dash: undefined },
  { stroke: 'stroke-chart-2', swatch: 'bg-chart-2', dash: '6 4' },
  { stroke: 'stroke-chart-context', swatch: 'bg-chart-context', dash: '2 4' },
  { stroke: 'stroke-chart-1', swatch: 'bg-chart-1', dash: '10 4 2 4' },
  { stroke: 'stroke-chart-2', swatch: 'bg-chart-2', dash: '2 2' },
  { stroke: 'stroke-chart-context', swatch: 'bg-chart-context', dash: '12 6' },
] as const;

function styleAt(index: number) {
  return STYLES[index % STYLES.length] ?? STYLES[0];
}

const MARGIN = { top: 12, right: 16, bottom: 28, left: 72 };
const FALLBACK_WIDTH = 640;
const HEIGHT = 240;

export function PlannerChart({ result }: { result: LoanPlannerResult }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const currencies = useCurrencies();
  const [ref, measured] = useElementWidth();
  const { plan, currency } = result;
  const exponent = exponentFor(currencies.data, currency);
  const money = (minor: number) => {
    try {
      return formatMoney({ amount: minorToDecimal(minor, exponent), currency });
    } catch {
      return String(minor);
    }
  };
  const months = plan.months_detail;
  const debts = plan.debts;
  const width = measured > 0 ? measured : FALLBACK_WIDTH;
  const plotWidth = Math.max(1, width - MARGIN.left - MARGIN.right);
  const plotHeight = HEIGHT - MARGIN.top - MARGIN.bottom;
  const values = months.flatMap((month) => month.balance_minor);
  const scale = linearScale(values.length > 0 ? values : [0]);
  const count = months.length;
  const x = (index: number) =>
    MARGIN.left + (count <= 1 ? plotWidth / 2 : (index * plotWidth) / (count - 1));
  const y = (value: number) =>
    MARGIN.top + plotHeight * (1 - (value - scale.min) / (scale.max - scale.min));
  const labels = months.map((month) => formatMonth(month.month, formatLocale));
  const labelIndexes = visibleLabelIndexes(labels, plotWidth);

  const summary = plan.finished
    ? t('loans.planner.chart.summary', {
        count: debts.length,
        months: plan.months,
        date: plan.debt_free_on ? formatMonth(plan.debt_free_on, formatLocale) : '',
      })
    : t('loans.planner.chart.summaryUnfinished', { count: debts.length, months: plan.months });

  return (
    <ChartFrame
      label={t('loans.planner.chart.label')}
      summary={<p>{summary}</p>}
      legend={
        <ul className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-fg-muted" aria-hidden="true">
          {debts.map((debt, index) => {
            const style = styleAt(index);
            return (
              <li key={debt.id} className="inline-flex items-center gap-2">
                <svg width="24" height="8" aria-hidden="true">
                  <line
                    x1="0"
                    x2="24"
                    y1="4"
                    y2="4"
                    strokeWidth={2}
                    strokeDasharray={style.dash}
                    className={style.stroke}
                  />
                </svg>
                {debt.label}
              </li>
            );
          })}
        </ul>
      }
      table={
        <ChartTable
          caption={t('loans.planner.chart.tableCaption')}
          columns={[t('loans.planner.month'), ...debts.map((debt) => debt.label)]}
          rows={months.map((month) => ({
            key: month.month,
            cells: [
              formatMonth(month.month, formatLocale),
              ...debts.map((_, index) => money(month.balance_minor[index] ?? 0)),
            ],
          }))}
        />
      }
    >
      <div ref={ref} className="w-full">
        <svg
          role="img"
          aria-label={summary}
          width={width}
          height={HEIGHT}
          className="block max-w-full overflow-visible"
        >
          {scale.ticks.map((tick) => (
            <g key={tick} aria-hidden="true">
              <line
                x1={MARGIN.left}
                x2={width - MARGIN.right}
                y1={y(tick)}
                y2={y(tick)}
                strokeWidth={1}
                className={tick === 0 ? 'stroke-line-strong' : 'stroke-line'}
              />
              <text
                x={MARGIN.left - 8}
                y={y(tick)}
                dy="0.32em"
                textAnchor="end"
                className="fill-fg-muted text-xs tabular-nums"
              >
                {formatAxisMoney(tick, currency, exponent, formatLocale)}
              </text>
            </g>
          ))}
          {labelIndexes.map((index) => (
            <text
              key={index}
              aria-hidden="true"
              x={x(index)}
              y={HEIGHT - 8}
              textAnchor={
                count <= 1
                  ? 'middle'
                  : index === 0
                    ? 'start'
                    : index === count - 1
                      ? 'end'
                      : 'middle'
              }
              className="fill-fg-muted text-xs"
            >
              {labels[index]}
            </text>
          ))}
          {debts.map((debt, debtIndex) => {
            const style = styleAt(debtIndex);
            const path = months
              .map(
                (month, index) =>
                  `${index === 0 ? 'M' : 'L'}${x(index).toFixed(1)},${y(month.balance_minor[debtIndex] ?? 0).toFixed(1)}`,
              )
              .join(' ');
            return (
              <path
                key={debt.id}
                d={path}
                fill="none"
                strokeWidth={2}
                strokeLinejoin="round"
                strokeLinecap="round"
                strokeDasharray={style.dash}
                className={style.stroke}
                aria-hidden="true"
              />
            );
          })}
        </svg>
      </div>
    </ChartFrame>
  );
}
