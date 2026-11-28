import { ChartFrame, ChartLegend, ChartTable } from '@/shared/components/charts/ChartFrame';
import { axisDateLabels, formatAxisMoney, linearScale } from '@/shared/components/charts/scale';
import { useElementWidth } from '@/shared/components/charts/useElementWidth';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { useT } from '@/shared/i18n/I18nContext';
import { usePriceFormat } from '../format';
import { kindLabel } from '../labels';
import type { PriceStoreSeries, PriceUnit } from '../types';

/*
 * The per-unit price chart (spec §6.4): one line per store, in one
 * currency. Bought prices are filled markers, price checks ("seen, not
 * bought") hollow ones. The x axis is proportional to time. It follows the
 * shared chart conventions (ChartFrame summary + table view, 2px lines, 8px
 * markers with a surface ring, the chart color tokens); stores are also told
 * apart by dash pattern and by name in the legend and table, never by
 * color alone.
 */

const COLORS = [
  { stroke: 'stroke-chart-1', fill: 'fill-chart-1', swatch: 'bg-chart-1' },
  { stroke: 'stroke-chart-2', fill: 'fill-chart-2', swatch: 'bg-chart-2' },
  { stroke: 'stroke-chart-context', fill: 'fill-chart-context', swatch: 'bg-chart-context' },
] as const;
const DASHES = [undefined, '6 4', '2 4'] as const;

const MARGIN = { top: 12, right: 16, bottom: 28, left: 72 };
const FALLBACK_WIDTH = 640;
const HEIGHT = 240;
const DAY_MS = 86_400_000;

function dayNumber(date: string): number {
  const [year = 1970, month = 1, day = 1] = date.split('-').map(Number);
  return Date.UTC(year, month - 1, day) / DAY_MS;
}

function styleAt(index: number) {
  // Colors repeat after three stores; the dash pattern shifts each round so no two lines match.
  const color = COLORS[index % COLORS.length] ?? COLORS[0];
  const dash = DASHES[(index + Math.floor(index / COLORS.length)) % DASHES.length];
  return { ...color, dash };
}

/**
 * Which date labels to draw on a time-proportional axis so none collide:
 * the first and the last, then any whose position leaves room on both
 * sides. Every date stays readable in the table view and hover titles.
 */
function spacedLabels(labels: readonly string[], positions: readonly number[]): number[] {
  if (labels.length === 0) return [];
  // ~7px per character at 12px plus breathing room.
  const room = Math.max(...labels.map((label) => label.length)) * 7 + 16;
  const last = labels.length - 1;
  const lastX = positions[last] ?? 0;
  const chosen = [0];
  let previous = positions[0] ?? 0;
  for (let index = 1; index < last; index += 1) {
    const at = positions[index] ?? 0;
    if (at - previous >= room && lastX - at >= room) {
      chosen.push(index);
      previous = at;
    }
  }
  if (last > 0 && lastX - (positions[0] ?? 0) >= room) chosen.push(last);
  return chosen;
}

interface PriceChartProps {
  currency: string;
  series: readonly PriceStoreSeries[];
  unit: PriceUnit;
}

export function PriceChart({ currency, series, unit }: PriceChartProps) {
  const t = useT();
  const format = usePriceFormat();
  const currencies = useCurrencies();
  const [ref, measured] = useElementWidth();
  const exponent = exponentFor(currencies.data, currency);
  const width = measured > 0 ? measured : FALLBACK_WIDTH;
  const plotWidth = Math.max(1, width - MARGIN.left - MARGIN.right);
  const plotHeight = HEIGHT - MARGIN.top - MARGIN.bottom;

  const lines = series.map((item, index) => ({
    key: `${item.store?.merchant_id ?? item.store?.name ?? 'none'}-${index}`,
    label: item.store?.name ?? t('priceBook.noStore'),
    style: styleAt(index),
    points: [...item.points].sort((a, b) => a.observed_on.localeCompare(b.observed_on)),
  }));
  const allPoints = lines.flatMap((line) => line.points);
  const dates = [...new Set(allPoints.map((point) => point.observed_on))].sort();
  const first = dates[0] ?? '';
  const last = dates[dates.length - 1] ?? first;
  const start = dayNumber(first);
  const span = Math.max(1, dayNumber(last) - start);
  const scale = linearScale(allPoints.map((point) => point.per_unit.amount_minor));
  const x = (date: string) =>
    MARGIN.left +
    (dates.length <= 1 ? plotWidth / 2 : ((dayNumber(date) - start) / span) * plotWidth);
  const y = (value: number) =>
    MARGIN.top + plotHeight * (1 - (value - scale.min) / (scale.max - scale.min));
  const dateLabels = axisDateLabels(dates, format.locale);
  const labelIndexes = spacedLabels(dateLabels, dates.map(x));
  const seenCount = allPoints.filter((point) => point.kind === 'seen').length;

  const rows = lines
    .flatMap((line) => line.points.map((point) => ({ line, point })))
    .sort((a, b) => b.point.observed_on.localeCompare(a.point.observed_on));

  return (
    <ChartFrame
      label={t('priceBook.chart.label', { currency })}
      summary={
        <p>
          {t('priceBook.chart.summary', {
            count: allPoints.length,
            stores: lines.length,
            currency,
            from: format.date(first),
            to: format.date(last),
          })}
          {seenCount > 0 ? ` ${t('priceBook.chart.hollow')}` : ''}
        </p>
      }
      legend={
        <div className="space-y-1">
          <ChartLegend
            items={lines.map((line) => ({
              key: line.key,
              label: line.label,
              swatchClass: line.style.swatch,
              shape: 'line',
            }))}
          />
          <p className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-fg-muted" aria-hidden="true">
            <span className="inline-flex items-center gap-2">
              <span className="inline-block size-3 rounded-full bg-fg-muted" />
              {t(kindLabel.bought)}
            </span>
            <span className="inline-flex items-center gap-2">
              <span className="inline-block size-3 rounded-full border-2 border-fg-muted" />
              {t(kindLabel.seen)}
            </span>
          </p>
        </div>
      }
      table={
        <div className="max-h-80 overflow-y-auto">
          <ChartTable
            caption={t('priceBook.chart.label', { currency })}
            columns={[
              t('priceBook.points.date'),
              t('priceBook.points.store'),
              t('priceBook.points.perUnit'),
              t('priceBook.points.kind'),
            ]}
            rows={rows.map(({ line, point }) => ({
              key: point.point_id,
              cells: [
                format.date(point.observed_on),
                line.label,
                format.perUnit(point.per_unit, unit),
                t(kindLabel[point.kind]),
              ],
            }))}
          />
        </div>
      }
    >
      <div ref={ref} className="w-full">
        <svg
          width={width}
          height={HEIGHT}
          aria-hidden="true"
          focusable="false"
          className="block max-w-full overflow-visible"
        >
          {scale.ticks.map((tick) => (
            <g key={tick}>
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
                {formatAxisMoney(tick, currency, exponent, format.locale)}
              </text>
            </g>
          ))}
          {labelIndexes.map((index) => {
            const date = dates[index] ?? first;
            return (
              <text
                key={date}
                x={x(date)}
                y={HEIGHT - 8}
                textAnchor={
                  dates.length <= 1
                    ? 'middle'
                    : index === 0
                      ? 'start'
                      : index === dates.length - 1
                        ? 'end'
                        : 'middle'
                }
                className="fill-fg-muted text-xs"
              >
                {dateLabels[index]}
              </text>
            );
          })}
          {lines.map((line) => (
            <g key={line.key}>
              {line.points.length > 1 ? (
                <path
                  d={line.points
                    .map(
                      (point, index) =>
                        `${index === 0 ? 'M' : 'L'}${x(point.observed_on).toFixed(1)},${y(point.per_unit.amount_minor).toFixed(1)}`,
                    )
                    .join(' ')}
                  fill="none"
                  strokeWidth={2}
                  strokeLinejoin="round"
                  strokeLinecap="round"
                  strokeDasharray={line.style.dash}
                  className={line.style.stroke}
                />
              ) : null}
              {line.points.map((point) => (
                <g key={point.point_id}>
                  {point.kind === 'seen' ? (
                    <circle
                      cx={x(point.observed_on)}
                      cy={y(point.per_unit.amount_minor)}
                      r={4}
                      strokeWidth={2}
                      className={`fill-surface ${line.style.stroke}`}
                    />
                  ) : (
                    <circle
                      cx={x(point.observed_on)}
                      cy={y(point.per_unit.amount_minor)}
                      r={4}
                      strokeWidth={2}
                      className={`${line.style.fill} stroke-surface`}
                    />
                  )}
                  <circle
                    cx={x(point.observed_on)}
                    cy={y(point.per_unit.amount_minor)}
                    r={12}
                    fill="transparent"
                  >
                    <title>
                      {t('priceBook.chart.pointTitle', {
                        store: line.label,
                        date: format.date(point.observed_on),
                        price: format.perUnit(point.per_unit, unit),
                        kind: t(kindLabel[point.kind]),
                      })}
                    </title>
                  </circle>
                </g>
              ))}
            </g>
          ))}
        </svg>
      </div>
    </ChartFrame>
  );
}
