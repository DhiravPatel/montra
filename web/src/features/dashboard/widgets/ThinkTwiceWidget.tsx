import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { paths, withQuery } from '@/shared/config/paths';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useThinkTwiceSummary } from '../api';
import { WidgetCard } from '../components/WidgetCard';

/**
 * Think Twice (§9 widget `think_twice`): items ready to decide, items
 * waiting, money kept this month per currency (never added together) and
 * bought items with a possible purchase found. Loads its own data.
 */
export function ThinkTwiceWidget({ title }: { title: string }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const summary = useThinkTwiceSummary();
  const scope = t('dashboard.thinkTwice.scope');
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.thinkTwice.loading')}>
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
            title={t('dashboard.thinkTwice.error')}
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
  if (
    data.ready_to_decide === 0 &&
    data.waiting === 0 &&
    data.kept_this_month.length === 0 &&
    data.possible_purchases === 0
  ) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="shopping-bag"
          title={t('dashboard.thinkTwice.empty')}
          description={t('dashboard.thinkTwice.emptyBody')}
          action={
            <ButtonLink to={paths.thinkTwiceNew} size="sm" variant="secondary">
              <Icon name="plus" className="size-4" />
              {t('dashboard.thinkTwice.add')}
            </ButtonLink>
          }
        />
      </WidgetCard>
    );
  }
  const next = parseTimestamp(data.next_decision_at);
  return (
    <WidgetCard
      title={title}
      scopeLabel={scope}
      drillDown={{ to: paths.thinkTwice, label: t('dashboard.thinkTwice.open') }}
    >
      <dl className="grid gap-3 sm:grid-cols-3">
        <div className="space-y-1.5 rounded-lg bg-surface-muted p-4 sm:p-5">
          <dt className="text-sm font-medium text-fg-muted">{t('dashboard.thinkTwice.ready')}</dt>
          <dd className="text-2xl font-bold tracking-tight text-fg">
            {data.ready_to_decide > 0 ? (
              <TextLink to={withQuery(paths.thinkTwice, { tab: 'decide' })}>
                {data.ready_to_decide}
              </TextLink>
            ) : (
              data.ready_to_decide
            )}
          </dd>
        </div>
        <div className="space-y-1.5 rounded-lg bg-surface-muted p-4 sm:p-5">
          <dt className="text-sm font-medium text-fg-muted">{t('dashboard.thinkTwice.waiting')}</dt>
          <dd className="text-2xl font-bold tracking-tight text-fg">{data.waiting}</dd>
          {next ? (
            <dd className="text-sm text-fg-muted">
              {t('dashboard.thinkTwice.next', {
                date: formatDateTime(next, formatLocale, user.timezone),
              })}
            </dd>
          ) : null}
        </div>
        <div className="space-y-1.5 rounded-lg bg-surface-muted p-4 sm:p-5">
          <dt className="text-sm font-medium text-fg-muted">{t('dashboard.thinkTwice.kept')}</dt>
          {data.kept_this_month.length === 0 ? (
            <dd className="text-2xl font-bold tracking-tight text-fg">
              {t('dashboard.thinkTwice.keptNone')}
            </dd>
          ) : (
            data.kept_this_month.map((kept) => (
              <dd key={kept.currency} className="text-2xl font-bold tracking-tight text-fg">
                <MoneyText money={kept} />
              </dd>
            ))
          )}
        </div>
      </dl>
      {data.possible_purchases > 0 ? (
        <p className="mt-4 text-sm">
          <TextLink to={withQuery(paths.thinkTwice, { tab: 'bought' })}>
            <Icon name="search" className="me-1 inline size-4" />
            {t('dashboard.thinkTwice.possiblePurchases', { count: data.possible_purchases })}
          </TextLink>
        </p>
      ) : null}
      <p className="mt-4 text-sm text-fg-muted">{t('dashboard.thinkTwice.keptNote')}</p>
    </WidgetCard>
  );
}
