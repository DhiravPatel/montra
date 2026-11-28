import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { cardPath, paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useCardsSummary } from '../api';
import { WidgetCard } from '../components/WidgetCard';

/**
 * Credit Card Manager (WAVE3 §2.6 widget `cards`): outstanding, limits and
 * utilization per currency (never added across currencies), the soonest
 * due date and what needs attention. Loads its own data.
 */
export function CardsWidget({ title }: { title: string }) {
  const { t, formatLocale } = useI18n();
  const summary = useCardsSummary();
  const scope = t('dashboard.cards.scope');
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.cards.loading')}>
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
            title={t('dashboard.cards.error')}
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
  if (data.count === 0) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="credit-card"
          title={t('dashboard.cards.empty')}
          description={t('dashboard.cards.emptyBody')}
          action={
            <ButtonLink to={paths.cards} size="sm">
              {t('dashboard.cards.open')}
            </ButtonLink>
          }
        />
      </WidgetCard>
    );
  }
  const next = data.next_due;
  const nextKey =
    next?.status === 'overdue'
      ? 'dashboard.cards.nextOverdue'
      : next?.estimated
        ? 'dashboard.cards.nextEstimated'
        : 'dashboard.cards.next';
  const anyAbove = data.totals.some((total) => total.above_note);
  return (
    <WidgetCard
      title={title}
      scopeLabel={scope}
      drillDown={{ to: paths.cards, label: t('dashboard.cards.open') }}
    >
      <div className="space-y-4">
        <ul className="space-y-3">
          {data.totals.map((total) => (
            <li key={total.currency}>
              <dl
                className="grid gap-3 sm:grid-cols-2"
                aria-label={t('dashboard.cards.in', { currency: total.currency })}
              >
                <div className="rounded-lg bg-surface-muted p-4">
                  <dt className="text-sm font-medium text-fg-muted">
                    {t('dashboard.cards.outstanding')}
                  </dt>
                  <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                    <MoneyText money={total.outstanding} />
                  </dd>
                </div>
                {total.limit ? (
                  <div className="rounded-lg bg-surface-muted p-4">
                    <dt className="text-sm font-medium text-fg-muted">
                      {t('dashboard.cards.limit')}
                    </dt>
                    <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                      <MoneyText money={total.limit} />
                    </dd>
                  </div>
                ) : null}
                {total.utilization ? (
                  <div className="sm:col-span-2">
                    <dt className="sr-only">{t('dashboard.cards.used')}</dt>
                    <dd className="text-sm text-fg">
                      {t('dashboard.cards.utilization', { percent: total.utilization })}
                    </dd>
                  </div>
                ) : null}
              </dl>
            </li>
          ))}
        </ul>
        {anyAbove ? (
          <p className="flex items-start gap-2 text-sm text-fg">
            <Icon name="info" className="mt-0.5 size-4 shrink-0 text-fg-muted" />
            {t('dashboard.cards.aboveNote')}
          </p>
        ) : null}
        {next ? (
          <p className="flex flex-wrap items-start gap-2 text-sm text-fg">
            <Icon name="calendar" className="mt-0.5 size-4 shrink-0 text-fg-muted" />
            <Link to={cardPath(next.card_id)} className="underline-offset-4 hover:underline">
              {t(nextKey, {
                name: next.name,
                date: formatLocalDate(next.due_date, formatLocale),
              })}
            </Link>
          </p>
        ) : null}
        {data.overdue > 0 ? (
          <p className="flex items-center gap-2 text-sm text-fg">
            <Icon name="alert-circle" className="size-4 shrink-0 text-danger" />
            {t('dashboard.cards.overdue', { count: data.overdue })}
          </p>
        ) : null}
        {data.due_soon > 0 ? (
          <p className="flex items-center gap-2 text-sm text-fg">
            <Icon name="clock" className="size-4 shrink-0 text-fg-muted" />
            {t('dashboard.cards.dueSoon', { count: data.due_soon })}
          </p>
        ) : null}
        {data.to_record > 0 ? (
          <p className="flex items-center gap-2 text-sm text-fg">
            <Icon name="file-text" className="size-4 shrink-0 text-fg-muted" />
            {t('dashboard.cards.toRecord', { count: data.to_record })}
          </p>
        ) : null}
        {data.needs_setup > 0 ? (
          <p className="flex items-center gap-2 text-sm text-fg">
            <Icon name="sliders" className="size-4 shrink-0 text-fg-muted" />
            {t('dashboard.cards.needsSetup', { count: data.needs_setup })}
          </p>
        ) : null}
        <p className="text-sm text-fg-muted">{t('dashboard.cards.label')}</p>
      </div>
    </WidgetCard>
  );
}
