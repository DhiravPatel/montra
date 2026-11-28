import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { loanPath, paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useLoansSummary } from '../api';
import { WidgetCard } from '../components/WidgetCard';

/**
 * Loans & EMI Planner (WAVE3 §1.8 widget `loans`): what the schedules say is
 * owed and the monthly EMI per currency (never added across currencies),
 * the next EMI, overdue and due-soon counts and the debt-free date by
 * schedule. Loads its own data.
 */
export function LoansWidget({ title }: { title: string }) {
  const { t, formatLocale } = useI18n();
  const summary = useLoansSummary();
  const scope = t('dashboard.loans.scope');
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.loans.loading')}>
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
            title={t('dashboard.loans.error')}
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
  if (data.active_count === 0) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="landmark"
          title={t('dashboard.loans.empty')}
          description={t('dashboard.loans.emptyBody')}
          action={
            <ButtonLink to={paths.loans} size="sm">
              {t('dashboard.loans.open')}
            </ButtonLink>
          }
        />
      </WidgetCard>
    );
  }
  const next = data.next_emi;
  return (
    <WidgetCard
      title={title}
      scopeLabel={scope}
      drillDown={{ to: paths.loans, label: t('dashboard.loans.open') }}
    >
      <div className="space-y-4">
        <ul className="space-y-3">
          {data.outstanding.map((owed) => {
            const emi = data.monthly_emi.find((item) => item.currency === owed.currency);
            const free = data.debt_free.find((item) => item.currency === owed.currency);
            return (
              <li key={owed.currency}>
                <dl
                  className="grid gap-3 sm:grid-cols-2"
                  aria-label={t('dashboard.loans.in', { currency: owed.currency })}
                >
                  <div className="rounded-lg bg-surface-muted p-4">
                    <dt className="text-sm font-medium text-fg-muted">
                      {t('dashboard.loans.outstanding')}
                    </dt>
                    <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                      <MoneyText money={owed} />
                    </dd>
                  </div>
                  {emi ? (
                    <div className="rounded-lg bg-surface-muted p-4">
                      <dt className="text-sm font-medium text-fg-muted">
                        {t('dashboard.loans.monthlyEmi')}
                      </dt>
                      <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                        <MoneyText money={emi} />
                      </dd>
                    </div>
                  ) : null}
                  {free ? (
                    <div className="sm:col-span-2">
                      <dt className="sr-only">{t('dashboard.loans.debtFree')}</dt>
                      <dd className="text-sm text-fg">
                        {t('dashboard.loans.debtFreeOn', {
                          date: formatLocalDate(free.end_on, formatLocale),
                        })}
                      </dd>
                    </div>
                  ) : null}
                </dl>
              </li>
            );
          })}
        </ul>
        {next ? (
          <p className="flex flex-wrap items-start gap-2 text-sm text-fg">
            <Icon name="calendar" className="mt-0.5 size-4 shrink-0 text-fg-muted" />
            <Link to={loanPath(next.loan_id)} className="underline-offset-4 hover:underline">
              {t(
                next.status === 'overdue' ? 'dashboard.loans.nextOverdue' : 'dashboard.loans.next',
                {
                  number: next.number,
                  date: formatLocalDate(next.due_on, formatLocale),
                },
              )}
            </Link>
            <MoneyText money={next.amount} className="font-medium" />
          </p>
        ) : null}
        {data.overdue_count > 0 ? (
          <p className="flex items-center gap-2 text-sm text-fg">
            <Icon name="alert-circle" className="size-4 shrink-0 text-danger" />
            {t('dashboard.loans.overdue', { count: data.overdue_count })}
          </p>
        ) : null}
        {data.due_soon_count > 0 ? (
          <p className="flex items-center gap-2 text-sm text-fg">
            <Icon name="clock" className="size-4 shrink-0 text-fg-muted" />
            {t('dashboard.loans.dueSoon', { count: data.due_soon_count })}
          </p>
        ) : null}
        <p className="text-sm text-fg-muted">{t('dashboard.loans.label')}</p>
      </div>
    </WidgetCard>
  );
}
