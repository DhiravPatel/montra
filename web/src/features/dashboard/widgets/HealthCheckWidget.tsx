import { hasErrorCode } from '@/shared/api/errors';
import { Skeleton } from '@/shared/components/Skeleton';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useHealthSummary } from '@/features/health-check/api';
import { measureName } from '@/features/health-check/labels';
import { WidgetCard } from '../components/WidgetCard';

/**
 * Money health check (WAVE4 §5 widget `health_check`): "x of y in the good
 * band", the measures in the attention band by name, and a link to the
 * screen with every formula. No score. Loads its own data.
 */
export function HealthCheckWidget({ title }: { title: string }) {
  const { t } = useI18n();
  const summary = useHealthSummary();
  const scope = t('dashboard.healthCheck.scope');
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.healthCheck.loading')}>
          <Skeleton className="h-16 w-full" aria-hidden="true" />
        </LoadingState>
      </WidgetCard>
    );
  }
  if (summary.isError) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        {hasErrorCode(summary.error, 'FORBIDDEN') ? (
          <PermissionDenied titleAs="p" />
        ) : (
          <ErrorState
            titleAs="p"
            title={t('dashboard.healthCheck.error')}
            error={summary.error}
            retrying={summary.isFetching}
            onRetry={() => {
              void summary.refetch();
            }}
          />
        )}
      </WidgetCard>
    );
  }
  const data = summary.data;
  return (
    <WidgetCard
      title={title}
      scopeLabel={scope}
      drillDown={{ to: paths.healthCheck, label: t('dashboard.healthCheck.open') }}
    >
      {data.headline.shown === 0 ? (
        <p className="text-sm text-fg-muted">
          {t('dashboard.healthCheck.allHidden')}{' '}
          <TextLink to={paths.healthCheckSettings}>{t('dashboard.healthCheck.settings')}</TextLink>
        </p>
      ) : (
        <div className="rounded-lg bg-surface-muted p-4 sm:p-5">
          <p className="text-2xl font-bold tracking-tight break-words text-fg">
            {t('dashboard.healthCheck.headline', {
              good: data.headline.good,
              shown: data.headline.shown,
            })}
          </p>
          <p className="mt-1.5 text-sm text-fg-muted">
            {data.attention.length > 0
              ? t('dashboard.healthCheck.attention', {
                  names: data.attention.map((key) => t(measureName[key])).join(', '),
                })
              : t('dashboard.healthCheck.noAttention')}
          </p>
        </div>
      )}
      <p className="mt-3 text-sm text-fg-muted">{t('dashboard.healthCheck.note')}</p>
    </WidgetCard>
  );
}
