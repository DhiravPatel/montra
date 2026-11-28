import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { iouPath, paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useLendBorrowSummary } from '../api';
import { WidgetCard } from '../components/WidgetCard';

/**
 * Lend & Borrow (§9 widget `lend_borrow`): owed to me and I owe per currency
 * (never added across currencies) and the next promise date. Loads its own data.
 */
export function LendBorrowWidget({ title }: { title: string }) {
  const { t, formatLocale } = useI18n();
  const summary = useLendBorrowSummary();
  const scope = t('dashboard.lendBorrow.scope');
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.lendBorrow.loading')}>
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
            title={t('dashboard.lendBorrow.error')}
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
  const next = data.next_promise;
  if (data.totals.length === 0 && !next && data.items_lent_out + data.items_borrowed === 0) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="handshake"
          title={t('dashboard.lendBorrow.empty')}
          description={t('dashboard.lendBorrow.emptyBody')}
          action={
            <ButtonLink to={paths.lendBorrow} size="sm">
              {t('dashboard.lendBorrow.open')}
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
      drillDown={{ to: paths.lendBorrow, label: t('dashboard.lendBorrow.open') }}
    >
      <div className="space-y-4">
        {data.totals.length > 0 ? (
          <ul className="space-y-3">
            {data.totals.map((total) => (
              <li key={total.currency}>
                <dl
                  className="grid gap-3 sm:grid-cols-2"
                  aria-label={t('dashboard.lendBorrow.in', { currency: total.currency })}
                >
                  <div className="rounded-lg bg-surface-muted p-4">
                    <dt className="text-sm font-medium text-fg-muted">
                      {t('dashboard.lendBorrow.owedToMe')}
                    </dt>
                    <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                      <MoneyText money={total.owed_to_me} />
                    </dd>
                  </div>
                  <div className="rounded-lg bg-surface-muted p-4">
                    <dt className="text-sm font-medium text-fg-muted">
                      {t('dashboard.lendBorrow.iOwe')}
                    </dt>
                    <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                      <MoneyText money={total.i_owe} />
                    </dd>
                  </div>
                </dl>
              </li>
            ))}
          </ul>
        ) : null}
        <p className="flex items-start gap-2 text-sm text-fg">
          <Icon name="calendar" className="mt-0.5 size-4 shrink-0 text-fg-muted" />
          {next ? (
            <Link to={iouPath(next.iou_id)} className="underline-offset-4 hover:underline">
              {t(next.overdue ? 'dashboard.lendBorrow.nextOverdue' : 'dashboard.lendBorrow.next', {
                date: formatLocalDate(next.date, formatLocale),
              })}
            </Link>
          ) : (
            <span>{t('dashboard.lendBorrow.noNext')}</span>
          )}
        </p>
        {data.waiting_for_me > 0 ? (
          <p className="flex items-center gap-2 text-sm text-fg">
            <Icon name="bell" className="size-4 shrink-0 text-fg-muted" />
            {t('dashboard.lendBorrow.waiting', { count: data.waiting_for_me })}
          </p>
        ) : null}
        <p className="text-sm text-fg-muted">{t('dashboard.lendBorrow.label')}</p>
      </div>
    </WidgetCard>
  );
}
