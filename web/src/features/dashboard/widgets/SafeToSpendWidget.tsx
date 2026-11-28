import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Skeleton } from '@/shared/components/Skeleton';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useSafeToSpend } from '@/features/forecast/api';
import {
  SafeToSpendFigure,
  SafeToSpendWindow,
} from '@/features/forecast/components/SafeToSpendCard';
import { WidgetCard } from '../components/WidgetCard';

/**
 * Safe to spend (WAVE4 §1 widget `safe_to_spend`): per currency, today's
 * spending balances minus what is scheduled to leave them before money next
 * comes in, minus their buffers; a shortfall reads "Short by X before
 * <date>". Loads its own data; the formula is on the forecast screen.
 */
export function SafeToSpendWidget({ title }: { title: string }) {
  const { t, formatLocale } = useI18n();
  const summary = useSafeToSpend();
  const scope = t('dashboard.safeToSpend.scope');
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.safeToSpend.loading')}>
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
            title={t('dashboard.safeToSpend.error')}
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
  if (!data.has_accounts) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="wallet"
          title={t('dashboard.safeToSpend.empty')}
          description={t('dashboard.safeToSpend.emptyBody')}
          action={
            <ButtonLink to={paths.accounts}>{t('dashboard.safeToSpend.addAccount')}</ButtonLink>
          }
        />
      </WidgetCard>
    );
  }
  return (
    <WidgetCard title={title} scopeLabel={scope}>
      {data.safe_to_spend.length === 0 ? (
        <p className="text-sm text-fg-muted">
          {t('dashboard.safeToSpend.noSpending')}{' '}
          <TextLink to={paths.forecastSettings}>{t('dashboard.safeToSpend.choose')}</TextLink>
        </p>
      ) : (
        <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {data.safe_to_spend.map((safe) => (
            <li key={safe.currency} className="rounded-lg bg-surface-muted p-4 sm:p-5">
              <span className="block text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
                {safe.currency}
              </span>
              <SafeToSpendFigure
                safe={safe}
                className="mt-1.5 text-2xl font-bold tracking-tight break-words text-fg"
              />
              <p className="mt-1.5 text-sm text-fg-muted">
                <SafeToSpendWindow safe={safe} horizonDays={data.horizon_days} />
              </p>
            </li>
          ))}
        </ul>
      )}
      <div className="mt-3 flex flex-wrap gap-2 text-sm">
        {data.low_days > 0 ? (
          <StatusBadge tone="warning" icon="alert-triangle">
            {data.first_low_on
              ? t('dashboard.safeToSpend.lowFrom', {
                  count: data.low_days,
                  date: formatLocalDate(data.first_low_on, formatLocale),
                })
              : t('dashboard.safeToSpend.low', { count: data.low_days })}
          </StatusBadge>
        ) : (
          <StatusBadge tone="success" icon="check-circle">
            {t('dashboard.safeToSpend.noLow', { count: data.horizon_days })}
          </StatusBadge>
        )}
        {data.excluded_count > 0 ? (
          <StatusBadge tone="info" icon="info">
            {t('dashboard.safeToSpend.excluded', { count: data.excluded_count })}
          </StatusBadge>
        ) : null}
      </div>
      <p className="mt-3 text-sm text-fg-muted">{t('dashboard.safeToSpend.onlyScheduled')}</p>
      <p className="mt-3">
        <TextLink to={paths.forecast}>{t('dashboard.safeToSpend.open')}</TextLink>
      </p>
    </WidgetCard>
  );
}
