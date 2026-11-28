import { useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { FilterNotice } from '@/shared/components/FilterNotice';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { type GoalStatusFilter, useGoalReport, useGoals } from '../api';
import { GoalCard } from '../components/GoalCard';
import { GOAL_STATUS_FILTERS, goalFilterLabel, isGoalStatusFilter } from '../labels';
import { HelpGuideLink } from '@/shared/help/HelpGuideLink';

/** Saved and target per currency (the API never adds currencies together). */
function GoalTotals() {
  const t = useT();
  const formatMoney = useFormatMoney();
  const report = useGoalReport();
  if (report.isPending) return null;
  if (report.isError) {
    return (
      <div
        role="status"
        className="mb-6 flex flex-wrap items-center gap-3 rounded-2xl border border-line bg-surface px-5 py-4 text-sm text-fg-muted shadow-card"
      >
        <Icon name="info" className="size-4" />
        <span className="flex-1">{t('goals.totals.error')}</span>
        <Button
          variant="ghost"
          size="sm"
          loading={report.isFetching}
          onClick={() => {
            void report.refetch();
          }}
        >
          {t('common.retry')}
        </Button>
      </div>
    );
  }
  const totals = report.data.totals;
  if (totals.length === 0) return null;
  return (
    <Card
      title={t('goals.totals.title')}
      description={t('goals.totals.description')}
      className="mb-6"
    >
      <ul className={cx('grid gap-4', totals.length > 1 && 'lg:grid-cols-2')}>
        {totals.map((total) => (
          <li key={total.currency} className="hero-surface rounded-2xl p-5 sm:p-7">
            <p className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
              {total.currency}
            </p>
            <p className="mt-2 text-4xl font-extrabold tracking-tight break-words text-fg sm:text-5xl">
              {t('goals.totals.line', {
                saved: formatMoney(total.saved),
                target: formatMoney(total.target),
              })}
            </p>
            <p className="mt-4 border-t border-line pt-4 text-sm text-fg-muted">
              {[
                t('goals.totals.count', { count: total.count }),
                t('goals.totals.achieved', { count: total.achieved }),
              ].join(' · ')}
            </p>
          </li>
        ))}
      </ul>
    </Card>
  );
}

export function GoalsPage() {
  const t = useT();
  useDocumentTitle(t('goals.title'));
  const [searchParams, setSearchParams] = useSearchParams();
  const requested = searchParams.get('status');
  const status: GoalStatusFilter = isGoalStatusFilter(requested) ? requested : 'active';
  // `?pace=behind` (a Weekly Review task): goals behind their pace.
  const behind = searchParams.get('pace') === 'behind';
  const goals = useGoals(status, behind);

  const addButton = (
    <ButtonLink to={paths.goalNew}>
      <Icon name="plus" className="size-4" />
      {t('goals.add')}
    </ButtonLink>
  );

  let content;
  if (goals.isPending) {
    content = <LoadingState label={t('goals.list.loading')} />;
  } else if (goals.isError) {
    content = hasErrorCode(goals.error, 'FORBIDDEN') ? (
      <PermissionDenied />
    ) : (
      <ErrorState
        title={t('goals.list.error')}
        error={goals.error}
        retrying={goals.isFetching}
        onRetry={() => {
          void goals.refetch();
        }}
      />
    );
  } else if (goals.data.length === 0) {
    content = behind ? (
      <EmptyState icon="target" title={t('goals.empty.behind')} />
    ) : status === 'active' || status === 'all' ? (
      <EmptyState
        icon="target"
        title={t('goals.empty.title')}
        description={t('goals.empty.body')}
        action={
          <ButtonLink to={paths.goalNew}>
            <Icon name="plus" className="size-4" />
            {t('goals.empty.action')}
          </ButtonLink>
        }
      />
    ) : (
      <EmptyState
        icon="target"
        title={t('goals.empty.filtered')}
        description={t('goals.empty.filteredBody')}
      />
    );
  } else {
    content = (
      <ul className="grid gap-4 md:grid-cols-2">
        {goals.data.map((goal) => (
          <li key={goal.id}>
            <GoalCard goal={goal} />
          </li>
        ))}
      </ul>
    );
  }

  return (
    <>
      <PageHeader
        help={<HelpGuideLink guide="goals" />}
        title={t('goals.title')}
        description={t('goals.description')}
        actions={addButton}
      />
      <GoalTotals />
      {behind ? <FilterNotice label={t('goals.filter.behind')} clearTo={paths.goals} /> : null}
      <section aria-labelledby="goals-list-heading" className="space-y-4">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <h2 id="goals-list-heading" className="text-lg font-bold tracking-tight text-fg">
            {t('goals.list.heading')}
          </h2>
          <Select
            label={t('goals.list.filter')}
            className="w-full sm:w-56"
            value={status}
            options={GOAL_STATUS_FILTERS.map((value) => ({
              value,
              label: t(goalFilterLabel[value]),
            }))}
            onChange={(event) => {
              const next = event.target.value;
              const query: Record<string, string> = next === 'active' ? {} : { status: next };
              if (behind) query.pace = 'behind';
              setSearchParams(query, { replace: true });
            }}
          />
        </div>
        {content}
      </section>
    </>
  );
}
