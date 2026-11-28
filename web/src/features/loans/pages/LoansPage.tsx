import { Link, useSearchParams } from 'react-router';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState } from '@/shared/components/states';
import { loanPath, paths, withQuery } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { useLoans, useLoansSummary } from '../api';
import { InstallmentStatusChip } from '../components/ScheduleTable';
import { LoanStateBadge, QueryState } from '../components/States';
import { isListStatus, LIST_STATUSES, listStatusLabel, loanTypeLabel } from '../labels';
import type { Loan, LoanListStatus } from '../types';

const tabClasses =
  'inline-flex min-h-11 items-center gap-2 border-b-4 border-transparent px-1 text-sm font-medium whitespace-nowrap text-fg-muted ' +
  'hover:text-fg aria-[current=page]:border-accent aria-[current=page]:font-semibold aria-[current=page]:text-fg';

/** Outstanding and EMIs per currency (never added across currencies), the next EMI and debt-free dates. */
function SummaryCard() {
  const { t, formatLocale } = useI18n();
  const summary = useLoansSummary();
  let content;
  if (summary.isPending || summary.isError) {
    content = (
      <QueryState
        isPending={summary.isPending}
        error={summary.error}
        retrying={summary.isFetching}
        onRetry={() => {
          void summary.refetch();
        }}
        loadingLabel={t('loans.summary.loading')}
        errorTitle={t('loans.summary.error')}
        titleAs="h3"
      />
    );
  } else {
    const data = summary.data;
    const next = data.next_emi;
    content =
      data.active_count === 0 ? (
        <p className="text-fg-muted">{t('loans.summary.none')}</p>
      ) : (
        <div className="space-y-5">
          <ul className={cx('grid gap-4', data.outstanding.length > 1 && 'lg:grid-cols-2')}>
            {data.outstanding.map((money) => {
              const emi = data.monthly_emi.find((item) => item.currency === money.currency);
              const free = data.debt_free.find((item) => item.currency === money.currency);
              return (
                <li key={money.currency}>
                  <dl
                    className="hero-surface flex flex-wrap gap-x-10 gap-y-5 rounded-2xl p-5 sm:p-7"
                    aria-label={t('loans.summary.in', { currency: money.currency })}
                  >
                    <div className="w-full min-w-0">
                      <dt className="text-sm font-medium text-fg-muted">
                        {t('loans.summary.outstanding')}
                      </dt>
                      <dd className="mt-2 text-4xl font-extrabold tracking-tight text-fg sm:text-5xl">
                        <MoneyText money={money} />
                      </dd>
                    </div>
                    {emi ? (
                      <div className="min-w-0 text-sm">
                        <dt className="text-fg-muted">{t('loans.summary.monthlyEmi')}</dt>
                        <dd className="mt-0.5 text-lg font-bold text-fg">
                          <MoneyText money={emi} />
                        </dd>
                      </div>
                    ) : null}
                    {free ? (
                      <div className="min-w-0 text-sm">
                        <dt className="text-fg-muted">{t('loans.summary.debtFree')}</dt>
                        <dd className="mt-0.5 text-lg font-bold text-fg">
                          {formatLocalDate(free.end_on, formatLocale)}
                        </dd>
                      </div>
                    ) : null}
                  </dl>
                </li>
              );
            })}
          </ul>
          <p className="text-sm text-fg-muted">{t('loans.summary.byScheduleNote')}</p>
          <ul className="space-y-2 text-sm text-fg">
            {next ? (
              <li className="flex flex-wrap items-center gap-2">
                <Icon name="calendar" className="size-4 text-fg-muted" />
                <Link to={loanPath(next.loan_id)} className="underline-offset-4 hover:underline">
                  {t('loans.summary.nextEmi', {
                    lender: next.lender_label,
                    number: next.number,
                    date: formatLocalDate(next.due_on, formatLocale),
                  })}
                </Link>
                <MoneyText money={next.amount} className="font-medium" />
                <InstallmentStatusChip status={next.status} />
              </li>
            ) : null}
            {data.overdue_count > 0 ? (
              <li className="flex items-center gap-2">
                <Icon name="alert-circle" className="size-4 text-danger" />
                {t('loans.summary.overdue', { count: data.overdue_count })}
              </li>
            ) : null}
            {data.due_soon_count > 0 ? (
              <li className="flex items-center gap-2">
                <Icon name="clock" className="size-4 text-fg-muted" />
                {t('loans.summary.dueSoon', { count: data.due_soon_count })}
              </li>
            ) : null}
          </ul>
        </div>
      );
  }
  return (
    <Card
      title={t('loans.summary.title')}
      description={t('loans.planBesideLedger')}
      className="mb-6"
    >
      {content}
    </Card>
  );
}

function LoanRowItem({ loan }: { loan: Loan }) {
  const { t, formatLocale } = useI18n();
  return (
    <li className="@container flex flex-col gap-3 py-4 first:pt-0 last:pb-0 sm:flex-row sm:items-start sm:justify-between">
      <div className="min-w-0 space-y-1">
        <Link
          to={loanPath(loan.id)}
          className="text-base font-semibold text-fg underline-offset-4 hover:underline"
        >
          {loan.lender_label}
        </Link>
        <p className="text-sm text-fg-muted">
          {[t(loanTypeLabel[loan.loan_type]), loan.account_name].join(' · ')}
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <LoanStateBadge state={loan.state} />
          {loan.next_due ? <InstallmentStatusChip status={loan.next_due.status} /> : null}
          {loan.overdue_installments > 0 ? (
            <span className="text-sm text-danger">
              {t('loans.list.overdue', { count: loan.overdue_installments })}
            </span>
          ) : null}
        </div>
      </div>
      {/* Figures beside their labels while they fit; under them with large
          text on a phone (the container query follows the text size). */}
      <dl className="grid shrink-0 grid-cols-1 gap-x-6 gap-y-1 text-sm @min-[16rem]:grid-cols-2 sm:text-end">
        <dt className="text-fg-muted">{t('loans.list.outstanding')}</dt>
        <dd className="font-semibold text-fg">
          <MoneyText money={loan.outstanding} />
        </dd>
        <dt className="text-fg-muted">{t('loans.list.emi')}</dt>
        <dd>
          <MoneyText money={loan.emi} />
        </dd>
        {loan.next_due ? (
          <>
            <dt className="text-fg-muted">{t('loans.list.nextDue')}</dt>
            <dd>{formatLocalDate(loan.next_due.due_on, formatLocale)}</dd>
          </>
        ) : null}
        <dt className="text-fg-muted">{t('loans.list.endOn')}</dt>
        <dd>{formatLocalDate(loan.end_on, formatLocale)}</dd>
      </dl>
    </li>
  );
}

function LoanList({ status }: { status: LoanListStatus }) {
  const { t } = useI18n();
  const loans = useLoans(status);
  if (loans.isPending || loans.isError) {
    return (
      <QueryState
        isPending={loans.isPending}
        error={loans.error}
        retrying={loans.isFetching}
        onRetry={() => {
          void loans.refetch();
        }}
        loadingLabel={t('loans.list.loading')}
        errorTitle={t('loans.list.error')}
        titleAs="h3"
      />
    );
  }
  if (loans.data.length === 0) {
    return status === 'active' ? (
      <EmptyState
        titleAs="h3"
        icon="landmark"
        title={t('loans.list.empty')}
        description={t('loans.list.emptyBody')}
        action={<ButtonLink to={paths.loanNew}>{t('loans.add')}</ButtonLink>}
      />
    ) : (
      <EmptyState titleAs="h3" icon="landmark" title={t('loans.list.emptyFiltered')} />
    );
  }
  return (
    <ul className="divide-y divide-line">
      {loans.data.map((loan) => (
        <LoanRowItem key={loan.id} loan={loan} />
      ))}
    </ul>
  );
}

/** Loans list (WAVE3 §1.8): what is owed, the next EMI and the debt-free date. */
export function LoansPage() {
  const { t } = useI18n();
  const [params] = useSearchParams();
  const raw = params.get('status');
  const status: LoanListStatus = isListStatus(raw) ? raw : 'active';
  useDocumentTitle(t('loans.title'));
  return (
    <>
      <PageHeader
        title={t('loans.title')}
        description={t('loans.description')}
        actions={
          <div className="flex flex-wrap gap-3">
            <ButtonLink to={paths.loanPlanner} variant="secondary">
              <Icon name="trending-down" className="size-4" />
              {t('loans.planner.link')}
            </ButtonLink>
            <ButtonLink to={paths.loanNew}>
              <Icon name="plus" className="size-4" />
              {t('loans.add')}
            </ButtonLink>
          </div>
        }
      />
      <SummaryCard />
      <Card title={t('loans.list.title')}>
        <nav aria-label={t('loans.filter.label')} className="mb-4 border-b border-line">
          <ul className="flex flex-wrap gap-x-6">
            {LIST_STATUSES.map((value) => (
              <li key={value}>
                <Link
                  to={value === 'active' ? paths.loans : withQuery(paths.loans, { status: value })}
                  aria-current={value === status ? 'page' : undefined}
                  className={tabClasses}
                >
                  {t(listStatusLabel[value])}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
        <LoanList status={status} />
      </Card>
    </>
  );
}
