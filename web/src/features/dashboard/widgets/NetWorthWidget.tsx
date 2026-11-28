import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useNetWorth } from '@/features/investments/api';
import { WidgetCard } from '../components/WidgetCard';

/**
 * Net worth (§9 widget `net_worth`): today's net worth per currency
 * (accounts, holdings not counted in an account, recorded Lend & Borrow and
 * claims), never added across currencies. Loads its own data.
 */
export function NetWorthWidget({ title }: { title: string }) {
  const { t } = useI18n();
  const timeline = useNetWorth(30, '');
  const scope = t('dashboard.netWorth.scope');
  if (timeline.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.netWorth.loading')}>
          <Skeleton className="h-16 w-full" aria-hidden="true" />
        </LoadingState>
      </WidgetCard>
    );
  }
  if (timeline.isError) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        {hasErrorCode(timeline.error, 'FORBIDDEN') ? (
          <PermissionDenied titleAs="p" />
        ) : (
          <ErrorState
            titleAs="p"
            title={t('dashboard.netWorth.error')}
            error={timeline.error}
            retrying={timeline.isFetching}
            onRetry={() => {
              void timeline.refetch();
            }}
          />
        )}
      </WidgetCard>
    );
  }
  const parts = timeline.data.current.currencies;
  if (parts.length === 0) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="line-chart"
          title={t('dashboard.netWorth.empty')}
          description={t('dashboard.netWorth.emptyBody')}
          action={<ButtonLink to={paths.investmentsNew}>{t('dashboard.netWorth.add')}</ButtonLink>}
        />
      </WidgetCard>
    );
  }
  return (
    <WidgetCard title={title} scopeLabel={scope}>
      <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {parts.map((part) => (
          <li key={part.currency} className="rounded-lg bg-surface-muted p-4 sm:p-5">
            <span className="block text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
              {part.currency}
            </span>
            <MoneyText
              money={part.total}
              className="mt-1.5 block text-2xl font-bold tracking-tight text-fg"
            />
          </li>
        ))}
      </ul>
      <p className="mt-3 text-sm text-fg-muted">{t('dashboard.netWorth.recorded')}</p>
      <p className="mt-3">
        <TextLink to={paths.netWorth}>{t('dashboard.netWorth.open')}</TextLink>
      </p>
    </WidgetCard>
  );
}
