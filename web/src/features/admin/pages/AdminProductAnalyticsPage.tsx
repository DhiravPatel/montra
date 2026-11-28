import { useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { Skeleton } from '@/shared/components/Skeleton';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { useProductAnalytics } from '../api';
import { CountTable } from '../components/CountTable';
import type { ProductAnalyticsEvent, ProductAnalyticsReport } from '../types';

const WINDOWS = ['7', '30', '90'] as const;
type WindowDays = (typeof WINDOWS)[number];
const DEFAULT_WINDOW: WindowDays = '30';

const EVENTS = [
  'screen_view',
  'feature_used',
  'onboarding_step',
  'error_shown',
] as const satisfies readonly ProductAnalyticsEvent[];

const eventLabels: Readonly<Record<ProductAnalyticsEvent, MessageKey>> = {
  screen_view: 'adminProductAnalytics.event.screen_view',
  feature_used: 'adminProductAnalytics.event.feature_used',
  onboarding_step: 'adminProductAnalytics.event.onboarding_step',
  error_shown: 'adminProductAnalytics.event.error_shown',
};

/** The suppression threshold the API applies (shown before the first answer). */
const DEFAULT_THRESHOLD = 10;

function isWindow(value: unknown): value is WindowDays {
  return typeof value === 'string' && (WINDOWS as readonly string[]).includes(value);
}

function isEvent(value: unknown): value is ProductAnalyticsEvent {
  return typeof value === 'string' && (EVENTS as readonly string[]).includes(value);
}

function ReportView({ report, split }: { report: ProductAnalyticsReport; split: boolean }) {
  const { t, formatLocale } = useI18n();
  const numbers = new Intl.NumberFormat(formatLocale);
  const columns = [
    t('adminProductAnalytics.table.day'),
    t('adminProductAnalytics.table.event'),
    t('adminProductAnalytics.table.dimension'),
    ...(split
      ? [t('adminProductAnalytics.table.client'), t('adminProductAnalytics.table.version')]
      : []),
    t('adminProductAnalytics.table.count'),
  ];
  const rows = report.rows.map((row) => ({
    key: [row.day, row.event, row.dimension, row.client_kind ?? '', row.app_version ?? ''].join(
      '|',
    ),
    cells: [
      <time key="day" dateTime={row.day}>
        {row.day}
      </time>,
      t(eventLabels[row.event]),
      <code key="dimension">{row.dimension}</code>,
      ...(split
        ? [
            <code key="client">{row.client_kind ?? ''}</code>,
            <code key="version">{row.app_version ?? ''}</code>,
          ]
        : []),
      numbers.format(row.count),
    ],
  }));
  return (
    <div className="space-y-4">
      <p className="text-sm text-fg-muted">
        {t('adminProductAnalytics.range', { from: report.from, to: report.to })}{' '}
        {report.suppressed_buckets > 0
          ? t('adminProductAnalytics.suppressed', {
              count: report.suppressed_buckets,
              threshold: report.threshold,
            })
          : t('adminProductAnalytics.noneSuppressed')}
      </p>
      {report.truncated ? (
        <Alert tone="warning" title={t('adminProductAnalytics.truncated')} />
      ) : null}
      <Card>
        <CountTable
          caption={t('adminProductAnalytics.table.caption')}
          columns={columns}
          rows={rows}
          empty={t('adminProductAnalytics.empty', { threshold: report.threshold })}
        />
      </Card>
    </div>
  );
}

/**
 * Product analytics (PA-001, platform admins): daily counts per event and
 * detail from people who opted in. Buckets under the threshold are hidden by
 * the API; this page never sees them.
 */
export function AdminProductAnalyticsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('adminProductAnalytics.title'));
  const [params, setParams] = useSearchParams();
  const daysParam = params.get('days');
  const days: WindowDays = isWindow(daysParam) ? daysParam : DEFAULT_WINDOW;
  const eventParam = params.get('event');
  const event: ProductAnalyticsEvent | '' = isEvent(eventParam) ? eventParam : '';
  const split = params.get('split') === 'true';
  const report = useProductAnalytics({ days: Number(days), event, split });

  const update = (key: string, value: string | null) => {
    setParams(
      (current) => {
        const next = new URLSearchParams(current);
        if (value) next.set(key, value);
        else next.delete(key);
        return next;
      },
      { replace: true },
    );
  };

  let content;
  if (report.isPending) {
    content = (
      <LoadingState label={t('adminProductAnalytics.loading')}>
        <Skeleton className="h-64 w-full" />
      </LoadingState>
    );
  } else if (report.isError && !report.data) {
    content = hasErrorCode(report.error, 'FORBIDDEN') ? (
      <PermissionDenied
        titleAs="h2"
        title={t('adminProductAnalytics.forbidden.title')}
        description={t('adminProductAnalytics.forbidden.body')}
      />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('adminProductAnalytics.error')}
        error={report.error}
        retrying={report.isFetching}
        onRetry={() => {
          void report.refetch();
        }}
      />
    );
  } else {
    const refreshing = report.isPlaceholderData && report.isFetching;
    content = (
      <div
        aria-busy={refreshing || undefined}
        className={refreshing ? 'opacity-60 transition-opacity motion-reduce:transition-none' : ''}
      >
        <ReportView report={report.data} split={split} />
      </div>
    );
  }

  return (
    <>
      <PageHeader
        title={t('adminProductAnalytics.title')}
        description={t('adminProductAnalytics.description')}
      />
      <div className="space-y-6">
        <Alert tone="info" title={t('adminProductAnalytics.privacy.title')}>
          <p>
            {t('adminProductAnalytics.privacy.body', {
              threshold: report.data?.threshold ?? DEFAULT_THRESHOLD,
            })}
          </p>
        </Alert>
        <div className="grid gap-4 md:grid-cols-[2fr_1fr] md:items-end">
          <RadioGroup
            legend={t('adminProductAnalytics.windowLegend')}
            value={days}
            onChange={(next) => {
              update('days', next);
            }}
            options={WINDOWS.map((value) => ({
              value,
              label: t('adminProductAnalytics.lastDays', { count: Number(value) }),
            }))}
          />
          <Select
            label={t('adminProductAnalytics.eventFilter')}
            value={event}
            onChange={(e) => {
              update('event', e.target.value || null);
            }}
            options={[
              { value: '', label: t('adminProductAnalytics.allEvents') },
              ...EVENTS.map((value) => ({ value, label: t(eventLabels[value]) })),
            ]}
          />
        </div>
        <Checkbox
          label={t('adminProductAnalytics.split')}
          description={t('adminProductAnalytics.splitHelp')}
          checked={split}
          onChange={(e) => {
            update('split', e.target.checked ? 'true' : null);
          }}
        />
        {content}
      </div>
    </>
  );
}
