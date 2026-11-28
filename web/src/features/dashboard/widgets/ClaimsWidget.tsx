import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useClaimsSummary } from '../api';
import { WidgetCard } from '../components/WidgetCard';

/**
 * Reimbursement Claims (WAVE3 §9 widget `claims`): what employers owe per
 * currency (approved and unpaid plus submitted; never added across
 * currencies), open claims and the oldest wait. Loads its own data.
 */
export function ClaimsWidget({ title }: { title: string }) {
  const { t } = useI18n();
  const summary = useClaimsSummary();
  const scope = t('dashboard.claims.scope');
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.claims.loading')}>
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
            title={t('dashboard.claims.error')}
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
  if (data.totals.length === 0 && data.counts.open === 0) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="receipt"
          title={t('dashboard.claims.empty')}
          description={t('dashboard.claims.emptyBody')}
          action={
            <ButtonLink to={paths.claims} size="sm">
              {t('dashboard.claims.open')}
            </ButtonLink>
          }
        />
      </WidgetCard>
    );
  }
  return (
    <WidgetCard
      title={title}
      scopeLabel={scope}
      drillDown={{ to: paths.claims, label: t('dashboard.claims.open') }}
    >
      <div className="space-y-3">
        {data.totals.length > 0 ? (
          <ul className="space-y-2">
            {data.totals.map((total) => (
              <li key={total.currency} className="rounded-lg bg-surface-muted p-4">
                <p className="text-sm font-medium text-fg-muted">
                  {t('dashboard.claims.owed', { currency: total.currency })}
                </p>
                <p className="mt-1 text-2xl font-bold tracking-tight text-fg">
                  <MoneyText money={total.total} />
                </p>
              </li>
            ))}
          </ul>
        ) : null}
        <p className="text-sm text-fg">
          {t('dashboard.claims.openCount', { count: data.counts.open })}
        </p>
        {data.oldest_waiting_days !== undefined ? (
          <p className="text-sm text-fg">
            {t('dashboard.claims.oldest', { count: data.oldest_waiting_days })}
          </p>
        ) : null}
        <p className="text-sm text-fg-muted">{t('dashboard.claims.label')}</p>
      </div>
    </WidgetCard>
  );
}
