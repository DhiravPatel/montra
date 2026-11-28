import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ChartFrame, ChartTable } from '@/shared/components/charts/ChartFrame';
import { LineChart, type LineSeries } from '@/shared/components/charts/LineChart';
import { axisDateLabels } from '@/shared/components/charts/scale';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { useHealthHistory } from '../api';
import { BandBadge } from '../components/BandBadge';
import { HealthNav } from '../components/HealthNav';
import { MeasureCard } from '../components/MeasureCard';
import {
  bandInfo,
  figureText,
  formatMonths,
  formatPercentBP,
  measureName,
  thresholdsText,
} from '../labels';
import {
  isMeasureKey,
  type HealthHistoryPoint,
  type HealthMeasureHistory,
  type MeasureKey,
} from '../types';

/** The number a point is charted by (geometry only); null when it has no figure. */
function chartValue(p: HealthHistoryPoint): number | null {
  if (p.value_bp !== undefined) return p.value_bp;
  if (p.value_months) return Math.round(Number(p.value_months) * 100);
  if (p.value_days !== undefined) return p.value_days;
  if (p.value_count !== undefined) return p.value_count;
  return null;
}

function tickFormatter(key: MeasureKey, locale: string, t: Translate) {
  switch (key) {
    case 'cushion':
      return (v: number) => formatMonths(String(v / 100), locale);
    case 'records_up_to_date':
      return (v: number) => t('healthCheck.history.days', { count: v });
    case 'cover_on_record':
      return (v: number) => new Intl.NumberFormat(locale).format(v);
    default:
      return (v: number) => formatPercentBP(v, locale);
  }
}

function HistoryBody({ history }: { history: HealthMeasureHistory }) {
  const { t, formatLocale } = useI18n();
  const key = history.key;
  const name = t(measureName[key]);
  const charted = history.points.filter((p) => chartValue(p) !== null);
  const series: LineSeries[] = [
    {
      key: 'value',
      label: name,
      strokeClass: 'stroke-chart-1',
      fillClass: 'fill-chart-1',
      points: charted.map((p) => ({
        value: chartValue(p) ?? 0,
        valueText: figureText({ key, ...p }, t, formatLocale) ?? '',
      })),
    },
  ];
  const table = (
    <ChartTable
      caption={t('healthCheck.history.caption', { name })}
      columns={[
        t('healthCheck.history.date'),
        t('healthCheck.history.kind'),
        t('healthCheck.history.figure'),
        t('healthCheck.history.band'),
        t('healthCheck.history.thresholds'),
      ]}
      rows={history.points.map((p) => ({
        key: p.snapshot_id,
        cells: [
          formatLocalDate(p.taken_on, formatLocale),
          p.kind === 'monthly' ? t('healthCheck.history.monthly') : t('healthCheck.history.manual'),
          figureText({ key, ...p }, t, formatLocale) ?? t('healthCheck.history.noFigure'),
          t(bandInfo[p.band].label),
          thresholdsText(p.thresholds, t, formatLocale),
        ],
      }))}
    />
  );
  return (
    <div className="space-y-6">
      <MeasureCard measure={history.current} historyLink={false} />
      <Card
        title={t('healthCheck.history.title')}
        description={t('healthCheck.history.description')}
      >
        {history.points.length === 0 ? (
          <EmptyState
            titleAs="h3"
            icon="history"
            title={t('healthCheck.history.empty')}
            description={t('healthCheck.history.emptyBody')}
            action={<ButtonLink to={paths.healthCheck}>{t('healthCheck.history.back')}</ButtonLink>}
          />
        ) : (
          <div className="space-y-4">
            {charted.length > 1 ? (
              <ChartFrame
                label={t('healthCheck.history.chart', { name })}
                summary={t('healthCheck.history.summary', {
                  count: history.points.length,
                  from: formatLocalDate(history.points[0]?.taken_on ?? '', formatLocale),
                  to: formatLocalDate(
                    history.points[history.points.length - 1]?.taken_on ?? '',
                    formatLocale,
                  ),
                })}
                table={table}
              >
                <LineChart
                  series={series}
                  xLabels={axisDateLabels(
                    charted.map((p) => p.taken_on),
                    formatLocale,
                  )}
                  formatTick={tickFormatter(key, formatLocale, t)}
                />
              </ChartFrame>
            ) : (
              <div className="overflow-x-auto">{table}</div>
            )}
            <ul className="divide-y divide-line" aria-label={t('healthCheck.history.list')}>
              {[...history.points].reverse().map((p) => (
                <li
                  key={p.snapshot_id}
                  className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3"
                >
                  <span className="text-fg">
                    {formatLocalDate(p.taken_on, formatLocale)} ·{' '}
                    {p.kind === 'monthly'
                      ? t('healthCheck.history.monthly')
                      : t('healthCheck.history.manual')}
                  </span>
                  <span className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold text-fg tabular-nums">
                      {figureText({ key, ...p }, t, formatLocale) ??
                        t('healthCheck.history.noFigure')}
                    </span>
                    <BandBadge band={p.band} />
                  </span>
                </li>
              ))}
            </ul>
          </div>
        )}
      </Card>
    </div>
  );
}

function History({ measureKey }: { measureKey: MeasureKey }) {
  const { t } = useI18n();
  const history = useHealthHistory(measureKey);
  if (history.isPending) return <LoadingState label={t('healthCheck.history.loading')} />;
  if (history.isError) {
    return hasErrorCode(history.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('healthCheck.history.error')}
        error={history.error}
        retrying={history.isFetching}
        onRetry={() => {
          void history.refetch();
        }}
      />
    );
  }
  return <HistoryBody history={history.data} />;
}

/** One measure today and in every saved snapshot: a line chart with its table equivalent. */
export function HealthMeasurePage() {
  const { t } = useI18n();
  const { key } = useParams();
  const valid = isMeasureKey(key);
  const name = valid ? t(measureName[key]) : t('healthCheck.history.unknownTitle');
  useDocumentTitle(name);
  return (
    <>
      <PageHeader
        title={name}
        description={t('healthCheck.history.pageDescription')}
        actions={
          <ButtonLink to={paths.healthCheck} variant="ghost">
            {t('healthCheck.history.back')}
          </ButtonLink>
        }
      />
      <HealthNav />
      {valid ? (
        <History measureKey={key} />
      ) : (
        <EmptyState
          titleAs="h2"
          icon="search"
          title={t('healthCheck.history.unknown')}
          description={t('healthCheck.history.unknownBody')}
          action={<ButtonLink to={paths.healthCheck}>{t('healthCheck.history.back')}</ButtonLink>}
        />
      )}
    </>
  );
}
