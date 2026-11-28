import { useMutation, useQueryClient } from '@tanstack/react-query';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { healthApi, useHealthCheck } from '../api';
import { HealthNav } from '../components/HealthNav';
import { MeasureCard } from '../components/MeasureCard';
import { healthErrorMessage } from '../errors';
import { healthKeys } from '../keys';
import { measureName, noteText } from '../labels';
import type { HealthCheck } from '../types';

/** The one headline figure: x of y measures in the good band. No score. */
function Hero({ check }: { check: HealthCheck }) {
  const { t } = useI18n();
  const h = check.headline;
  return (
    <div className="hero-surface rounded-2xl p-5 sm:p-7" data-testid="health-hero">
      <h2 className="text-sm font-medium text-fg-muted">{t('healthCheck.hero.title')}</h2>
      <p className="mt-2 text-4xl font-extrabold tracking-tight text-fg sm:text-5xl">
        {t('healthCheck.hero.headline', { good: h.good, shown: h.shown })}
      </p>
      <p className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-sm text-fg-muted">
        <span>{t('healthCheck.hero.watch', { count: h.watch })}</span>
        <span>{t('healthCheck.hero.attention', { count: h.attention })}</span>
        <span>{t('healthCheck.hero.notEnough', { count: h.not_enough_data })}</span>
      </p>
    </div>
  );
}

function SaveSnapshotButton({ check }: { check: HealthCheck }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const save = useMutation({
    mutationFn: () => healthApi.saveSnapshot(idempotency.key),
    onSuccess: () => {
      idempotency.renew();
      toast.show({ tone: 'success', title: t('healthCheck.snapshot.saved') });
      void queryClient.invalidateQueries({ queryKey: healthKeys.all });
    },
    onError: (error) => {
      toast.show({ tone: 'danger', title: healthErrorMessage(error, t, formatLocale) });
      void queryClient.invalidateQueries({ queryKey: healthKeys.check() });
    },
  });
  return (
    <Button
      variant="secondary"
      loading={save.isPending}
      disabled={check.snapshots.saved_today}
      aria-describedby="health-snapshot-status"
      onClick={() => {
        save.mutate();
      }}
    >
      {t('healthCheck.snapshot.save')}
    </Button>
  );
}

function SnapshotStatus({ check }: { check: HealthCheck }) {
  const { t, formatLocale } = useI18n();
  const s = check.snapshots;
  return (
    <p id="health-snapshot-status" className="text-sm text-fg-muted">
      {s.saved_today ? t('healthCheck.snapshot.savedToday') : null}{' '}
      {s.last_snapshot_on
        ? t('healthCheck.snapshot.last', {
            date: formatLocalDate(s.last_snapshot_on, formatLocale),
          })
        : t('healthCheck.snapshot.none')}{' '}
      {t('healthCheck.snapshot.nextMonthly', {
        date: formatLocalDate(s.next_monthly_on, formatLocale),
      })}
    </p>
  );
}

function Body({ check }: { check: HealthCheck }) {
  const { t, formatLocale } = useI18n();
  const shown = check.measures.filter((m) => m.band !== 'hidden');
  const hidden = check.measures.filter((m) => m.band === 'hidden');
  const nothingYet =
    check.headline.shown > 0 && check.headline.not_enough_data >= check.headline.shown - 1;
  return (
    <div className="space-y-6">
      <Hero check={check} />
      <SnapshotStatus check={check} />
      <Alert tone="info">
        {check.note_codes
          .map((code) => t(noteText[code], { currency: check.base_currency }))
          .join(' ')}
      </Alert>
      {check.liquid_source === 'default' ? (
        <p className="text-sm text-fg-muted">
          {t('healthCheck.liquidDefault')}{' '}
          <TextLink to={paths.healthCheckSettings}>{t('healthCheck.chooseLiquid')}</TextLink>
        </p>
      ) : null}
      {nothingYet ? (
        <Alert tone="neutral" title={t('healthCheck.empty.title')}>
          {t('healthCheck.empty.body')}{' '}
          <TextLink to={paths.accounts}>{t('healthCheck.empty.action')}</TextLink>
        </Alert>
      ) : null}
      {shown.length === 0 ? (
        <p className="text-fg-muted">
          {t('healthCheck.allHidden')}{' '}
          <TextLink to={paths.healthCheckSettings}>{t('healthCheck.showMeasures')}</TextLink>
        </p>
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          {shown.map((m) => (
            <MeasureCard key={m.key} measure={m} />
          ))}
        </div>
      )}
      {hidden.length > 0 ? (
        <Card title={t('healthCheck.hidden.title')}>
          <p className="text-sm text-fg-muted">
            {hidden.map((m) => t(measureName[m.key])).join(', ')}.{' '}
            <TextLink to={paths.healthCheckSettings}>{t('healthCheck.hidden.change')}</TextLink>
          </p>
        </Card>
      ) : null}
      <p className="text-sm text-fg-muted">
        {t('healthCheck.asOf', { date: formatLocalDate(check.as_of, formatLocale) })}{' '}
        {check.reimbursement_view === 'net' ? t('healthCheck.viewNet') : t('healthCheck.viewGross')}
      </p>
    </div>
  );
}

/**
 * Money Health Check (WAVE4 §5): a short checklist of measures of your own
 * money, each with its number, how it was worked out, the thresholds in
 * use and how it has moved. No hidden score, nothing is advice: each
 * measure only links to where its inputs live.
 */
export function HealthCheckPage() {
  const { t } = useI18n();
  useDocumentTitle(t('healthCheck.title'));
  const check = useHealthCheck();
  let body;
  if (check.isPending) body = <LoadingState label={t('healthCheck.loading')} />;
  else if (check.isError) {
    body = hasErrorCode(check.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('healthCheck.error')}
        error={check.error}
        retrying={check.isFetching}
        onRetry={() => {
          void check.refetch();
        }}
      />
    );
  } else body = <Body check={check.data} />;
  return (
    <>
      <Header check={check.data} />
      <HealthNav />
      {body}
    </>
  );
}

function Header({ check }: { check: HealthCheck | undefined }) {
  const { t } = useI18n();
  return (
    <PageHeader
      title={t('healthCheck.title')}
      description={t('healthCheck.description')}
      actions={
        <>
          {check ? <SaveSnapshotButton check={check} /> : null}
          <ButtonLink to={paths.healthCheckSettings} variant="ghost">
            {t('healthCheck.nav.settings')}
          </ButtonLink>
        </>
      }
    />
  );
}
