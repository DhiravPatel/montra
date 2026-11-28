import { useState } from 'react';
import { ChartFrame, ChartLegend, ChartTable } from '@/shared/components/charts/ChartFrame';
import { LineChart, type LineSeries } from '@/shared/components/charts/LineChart';
import { axisDateLabels, formatAxisMoney } from '@/shared/components/charts/scale';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import type { Money } from '@/shared/api/types';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { CashForecast, ForecastDay } from '../types';

/** One line the chart can show: an account, or one currency's asset accounts together. */
interface Line {
  id: string;
  label: string;
  currency: string;
  days: readonly ForecastDay[];
  buffer: Money | null;
  liability: boolean;
  opening: Money;
  closing: Money;
  lowest: { date: string; balance: Money };
  pendingNet: Money | null;
  currencyTotal: boolean;
}

function linesOf(forecast: CashForecast, totalLabel: (currency: string) => string): Line[] {
  const accounts = forecast.accounts.map<Line>((account) => ({
    id: account.account_id,
    label: account.name,
    currency: account.currency,
    days: account.days,
    buffer: account.buffer ?? null,
    liability: account.is_liability,
    opening: account.opening,
    closing: account.closing,
    lowest: account.lowest,
    pendingNet: account.pending_net,
    currencyTotal: false,
  }));
  const totals = forecast.currencies.map<Line>((currency) => ({
    id: `currency:${currency.currency}`,
    label: totalLabel(currency.currency),
    currency: currency.currency,
    days: currency.days,
    buffer: null,
    liability: false,
    opening: currency.opening,
    closing: currency.closing,
    lowest: currency.lowest,
    pendingNet: null,
    currencyTotal: true,
  }));
  return [...accounts, ...totals];
}

/** True when a decimal string is not zero (no arithmetic). */
function nonZero(amount: string): boolean {
  return /[1-9]/.test(amount);
}

/**
 * Projected balance of one account (or one currency's asset accounts) with
 * the buffer as a reference line. The day-by-day table is the chart's
 * accessible equivalent: every date, balance and change, with a low day
 * marked in words.
 */
export function BalanceChart({ forecast }: { forecast: CashForecast }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const currencies = useCurrencies();
  const lines = linesOf(forecast, (currency) => t('forecast.chart.currencyTotal', { currency }));
  const [selected, setSelected] = useState(lines[0]?.id ?? '');
  const line = lines.find((item) => item.id === selected) ?? lines[0];
  if (!line) return null;
  const exponent = exponentFor(currencies.data, line.currency);
  const title = t('forecast.chart.title', { name: line.label });
  const buffer = line.buffer && nonZero(line.buffer.amount) ? line.buffer : null;
  const series: LineSeries[] = [
    {
      key: 'balance',
      label: t('forecast.chart.balance'),
      strokeClass: 'stroke-chart-1',
      fillClass: 'fill-chart-1',
      points: line.days.map((day) => ({
        value: day.balance.amount_minor,
        valueText: formatMoney(day.balance),
      })),
    },
  ];
  if (buffer) {
    series.push({
      key: 'buffer',
      label: t('forecast.chart.buffer'),
      strokeClass: 'stroke-chart-context',
      fillClass: 'fill-chart-context',
      points: line.days.map(() => ({ value: buffer.amount_minor, valueText: formatMoney(buffer) })),
    });
  }
  const lowCount = line.days.filter((day) => day.low).length;
  const first = line.days[0]?.date ?? forecast.today;
  const last = line.days[line.days.length - 1]?.date ?? forecast.to;
  return (
    <div className="space-y-4">
      <Select
        label={t('forecast.chart.show')}
        value={line.id}
        onChange={(event) => {
          setSelected(event.target.value);
        }}
        options={lines.map((item) => ({ value: item.id, label: item.label }))}
      />
      <Facts>
        <Fact label={t('forecast.chart.today')}>
          <MoneyText money={line.opening} />
          {line.pendingNet && nonZero(line.pendingNet.amount) ? (
            <span className="block text-sm text-fg-muted">
              {forecast.include_pending
                ? t('forecast.chart.pendingIncluded', { amount: formatMoney(line.pendingNet) })
                : t('forecast.chart.pendingExcluded', { amount: formatMoney(line.pendingNet) })}
            </span>
          ) : null}
        </Fact>
        <Fact label={t('forecast.chart.lastDay', { date: formatLocalDate(last, formatLocale) })}>
          <MoneyText money={line.closing} />
        </Fact>
        <Fact label={t('forecast.chart.lowest')}>
          <MoneyText money={line.lowest.balance} />
          <span className="block text-sm text-fg-muted">
            {t('forecast.chart.on', { date: formatLocalDate(line.lowest.date, formatLocale) })}
          </span>
        </Fact>
        <Fact label={t('forecast.chart.buffer')}>
          {line.liability ? (
            <span className="text-sm text-fg-muted">{t('forecast.chart.noBufferLiability')}</span>
          ) : line.currencyTotal ? (
            <span className="text-sm text-fg-muted">{t('forecast.chart.noBufferTotal')}</span>
          ) : line.buffer ? (
            <MoneyText money={line.buffer} />
          ) : (
            <span className="text-sm text-fg-muted">{t('forecast.chart.noBuffer')}</span>
          )}
        </Fact>
      </Facts>
      <ChartFrame
        label={title}
        summary={
          <>
            {t('forecast.chart.summary', {
              name: line.label,
              from: formatLocalDate(first, formatLocale),
              to: formatLocalDate(last, formatLocale),
              opening: formatMoney(line.opening),
              closing: formatMoney(line.closing),
            })}{' '}
            {line.liability || line.currencyTotal
              ? null
              : lowCount > 0
                ? t('forecast.chart.lowSummary', { count: lowCount })
                : t('forecast.chart.noLowSummary')}
          </>
        }
        legend={
          buffer ? (
            <ChartLegend
              items={[
                {
                  key: 'balance',
                  label: t('forecast.chart.balance'),
                  swatchClass: 'bg-chart-1',
                  shape: 'line',
                },
                {
                  key: 'buffer',
                  label: t('forecast.chart.bufferLegend', { amount: formatMoney(buffer) }),
                  swatchClass: 'bg-chart-context',
                  shape: 'line',
                },
              ]}
            />
          ) : undefined
        }
        table={
          <DayTable caption={t('forecast.table.caption', { name: line.label })} days={line.days} />
        }
      >
        <LineChart
          series={series}
          xLabels={axisDateLabels(
            line.days.map((day) => day.date),
            formatLocale,
          )}
          formatTick={(value) => formatAxisMoney(value, line.currency, exponent, formatLocale)}
        />
      </ChartFrame>
    </div>
  );
}

/** Every day of the forecast: date, balance, change and whether it is under the buffer. */
export function DayTable({ caption, days }: { caption: string; days: readonly ForecastDay[] }) {
  const { t, formatLocale } = useI18n();
  return (
    <ChartTable
      caption={caption}
      columns={[
        t('forecast.table.date'),
        t('forecast.table.balance'),
        t('forecast.table.change'),
        t('forecast.table.status'),
      ]}
      rows={days.map((day) => ({
        key: day.date,
        cells: [
          formatLocalDate(day.date, formatLocale),
          <MoneyText key="b" money={day.balance} />,
          nonZero(day.change.amount) ? (
            <MoneyText key="c" money={day.change} signDisplay="exceptZero" />
          ) : (
            <span key="c" className="text-fg-muted">
              {t('forecast.table.noChange')}
            </span>
          ),
          day.low ? (
            <StatusBadge key="s" tone="warning" icon="alert-triangle">
              {t('forecast.table.low')}
            </StatusBadge>
          ) : (
            <span key="s" className="text-fg-muted">
              {t('forecast.table.ok')}
            </span>
          ),
        ],
      }))}
    />
  );
}
