import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ChartFrame, ChartLegend, ChartTable } from '@/shared/components/charts/ChartFrame';
import { LineChart } from '@/shared/components/charts/LineChart';
import { axisDateLabels, formatAxisMoney } from '@/shared/components/charts/scale';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { useNetWorth, useNetWorthBreakdown } from '../api';
import { ConvertedNote } from '../components/ConvertedNote';
import { InvestmentsNav } from '../components/InvestmentsNav';
import { holdingTypeLabel } from '../labels';
import type { NetWorthParts, NetWorthTimeline } from '../types';

const COLORS = [
  { stroke: 'stroke-chart-1', fill: 'fill-chart-1', swatch: 'bg-chart-1' },
  { stroke: 'stroke-chart-2', fill: 'fill-chart-2', swatch: 'bg-chart-2' },
  { stroke: 'stroke-chart-context', fill: 'fill-chart-context', swatch: 'bg-chart-context' },
] as const;

/** One date's parts: total = accounts + holdings + recorded (owed to me − I owe) + claims. */
export function PartsTable({
  parts,
  caption,
}: {
  parts: readonly NetWorthParts[];
  caption: string;
}) {
  const { t } = useI18n();
  return (
    <ChartTable
      caption={caption}
      columns={[t('investments.column.part'), ...parts.map((part) => part.currency)]}
      rows={(
        [
          ['accounts_assets', 'investments.networth.assets'],
          ['accounts_liabilities', 'investments.networth.liabilities'],
          ['holdings', 'investments.networth.holdings'],
          ['recorded_owed_to_me', 'investments.networth.owedToMe'],
          ['recorded_i_owe', 'investments.networth.iOwe'],
          ['claims_receivable', 'investments.networth.claims'],
          ['total', 'investments.networth.total'],
        ] as const
      ).map(([field, key]) => ({
        key: field,
        cells: [
          t(key),
          ...parts.map((part) => <MoneyText key={part.currency} money={part[field]} />),
        ],
      }))}
    />
  );
}

function Breakdown({ date, display }: { date: string; display: string }) {
  const { t, formatLocale } = useI18n();
  const breakdown = useNetWorthBreakdown(date, display);
  if (breakdown.isPending) return <LoadingState label={t('investments.loading')} />;
  if (breakdown.isError) {
    return (
      <ErrorState
        titleAs="h3"
        title={t('investments.networth.breakdownError')}
        error={breakdown.error}
        retrying={breakdown.isFetching}
        onRetry={() => {
          void breakdown.refetch();
        }}
      />
    );
  }
  const data = breakdown.data;
  return (
    <Card
      title={t('investments.networth.breakdownTitle', {
        date: formatLocalDate(data.date, formatLocale),
      })}
      description={data.live ? t('investments.networth.live') : t('investments.networth.snapshot')}
    >
      <div className="overflow-x-auto">
        <PartsTable
          parts={data.currencies}
          caption={t('investments.networth.breakdownTitle', { date: data.date })}
        />
      </div>
      {data.holdings.length > 0 ? (
        <ul className="mt-4 space-y-1 text-sm">
          {data.holdings.map((holding) => (
            <li key={holding.holding_id} className="flex flex-wrap justify-between gap-2">
              <span>
                {holding.label} · {t(holdingTypeLabel[holding.holding_type])}
                {holding.counted_in_account ? (
                  <>
                    {' '}
                    <StatusBadge tone="info" icon="info">
                      {t('investments.networth.inAccount')}
                    </StatusBadge>
                  </>
                ) : null}
              </span>
              <MoneyText money={holding.value} />
            </li>
          ))}
        </ul>
      ) : null}
      {data.converted ? (
        <div className="mt-4">
          <ConvertedNote
            converted={data.converted}
            label={t('investments.converted.total', { currency: display })}
          />
        </div>
      ) : null}
    </Card>
  );
}

function Timeline({ timeline, display }: { timeline: NetWorthTimeline; display: string }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const currencies = useCurrencies();
  const [selected, setSelected] = useState(timeline.current.date);
  const points = timeline.points;
  const codes = [
    ...new Set(points.flatMap((point) => point.currencies.map((part) => part.currency))),
  ].sort();
  const label = t('investments.networth.chart');
  const current = timeline.current;
  return (
    <div className="space-y-6">
      <Card title={t('investments.networth.today')}>
        {current.currencies.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('investments.networth.empty')}</p>
        ) : (
          <ul className={cx('grid gap-4', current.currencies.length > 1 && 'lg:grid-cols-2')}>
            {current.currencies.map((part) => (
              <li key={part.currency} className="hero-surface rounded-2xl p-5 sm:p-7">
                <span className="block text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
                  {part.currency}
                </span>
                <MoneyText
                  money={part.total}
                  className="mt-2 block text-4xl font-extrabold tracking-tight text-fg sm:text-5xl"
                />
              </li>
            ))}
          </ul>
        )}
        {current.converted ? (
          <div className="mt-4">
            <ConvertedNote
              converted={current.converted}
              label={t('investments.converted.total', { currency: display })}
            />
          </div>
        ) : null}
        <p className="mt-4 text-sm text-fg-muted">{t('investments.networth.recorded')}</p>
      </Card>
      {codes.map((code, index) => {
        const color = COLORS[index % COLORS.length] ?? COLORS[0];
        const series = points.flatMap((point) =>
          point.currencies
            .filter((part) => part.currency === code)
            .map((part) => ({ date: point.date, part })),
        );
        if (series.length === 0) return null;
        const exponent = exponentFor(currencies.data, code);
        return (
          <Card key={code} title={t('investments.networth.inCurrency', { currency: code })}>
            <ChartFrame
              label={`${label} (${code})`}
              summary={t('investments.networth.summary', {
                count: series.length,
                from: formatLocalDate(series[0]?.date ?? '', formatLocale),
                to: formatLocalDate(series[series.length - 1]?.date ?? '', formatLocale),
              })}
              legend={
                <ChartLegend
                  items={[{ key: code, label: code, swatchClass: color.swatch, shape: 'line' }]}
                />
              }
              table={
                <ChartTable
                  caption={`${label} (${code})`}
                  columns={[t('investments.column.date'), t('investments.networth.total')]}
                  rows={series.map((item) => ({
                    key: item.date,
                    cells: [
                      formatLocalDate(item.date, formatLocale),
                      <MoneyText key="t" money={item.part.total} />,
                    ],
                  }))}
                />
              }
            >
              <LineChart
                series={[
                  {
                    key: code,
                    label: code,
                    strokeClass: color.stroke,
                    fillClass: color.fill,
                    points: series.map((item) => ({
                      value: item.part.total.amount_minor,
                      valueText: formatMoney(item.part.total),
                    })),
                  },
                ]}
                xLabels={axisDateLabels(
                  series.map((item) => item.date),
                  formatLocale,
                )}
                formatTick={(value) => formatAxisMoney(value, code, exponent, formatLocale)}
              />
            </ChartFrame>
          </Card>
        );
      })}
      <Card
        title={t('investments.networth.dates')}
        description={t('investments.networth.datesHelp')}
      >
        <ul className="flex flex-wrap gap-2">
          {[...points].reverse().map((point) => (
            <li key={point.date}>
              <Button
                size="sm"
                variant={point.date === selected ? 'primary' : 'secondary'}
                aria-pressed={point.date === selected}
                onClick={() => {
                  setSelected(point.date);
                }}
              >
                {point.live
                  ? t('investments.networth.todayShort')
                  : formatLocalDate(point.date, formatLocale)}
              </Button>
            </li>
          ))}
        </ul>
      </Card>
      <Breakdown date={selected === current.date ? '' : selected} display={display} />
    </div>
  );
}

/**
 * Net-worth timeline (WAVE3 §3.2): per currency, every date's total equals
 * its listed parts; nothing is counted twice (the rule is shown); recorded
 * figures are labelled; an optional converted total discloses its rates.
 */
export function NetWorthPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('investments.networth.title'));
  const currencies = useCurrencies();
  const [days, setDays] = useState(90);
  const [display, setDisplay] = useState('');
  const timeline = useNetWorth(days, display);
  let body;
  if (timeline.isPending) body = <LoadingState label={t('investments.loading')} />;
  else if (timeline.isError) {
    body = hasErrorCode(timeline.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('investments.networth.error')}
        error={timeline.error}
        retrying={timeline.isFetching}
        onRetry={() => {
          void timeline.refetch();
        }}
      />
    );
  } else body = <Timeline key={`${days}-${display}`} timeline={timeline.data} display={display} />;
  return (
    <>
      <PageHeader
        title={t('investments.networth.title')}
        description={t('investments.networth.description')}
      />
      <InvestmentsNav />
      <Card title={t('investments.networth.ruleTitle')} className="mb-6">
        <p className="text-sm" data-testid="no-double-counting">
          {t('investments.networth.rule')}
        </p>
      </Card>
      <div className="mb-6 grid gap-4 sm:grid-cols-2">
        <Select
          label={t('investments.networth.range')}
          value={String(days)}
          onChange={(event) => {
            setDays(Number(event.target.value));
          }}
          options={[30, 90, 180, 365, 730].map((value) => ({
            value: String(value),
            label: t('investments.networth.days', { count: value }),
          }))}
        />
        <Select
          label={t('investments.converted.display')}
          help={t('investments.converted.displayHelp')}
          value={display}
          onChange={(event) => {
            setDisplay(event.target.value);
          }}
          options={[
            { value: '', label: t('investments.converted.none') },
            ...currencyOptions(currencies.data, formatLocale),
          ]}
        />
      </div>
      {body}
    </>
  );
}
