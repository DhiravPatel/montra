import { Card } from '@/shared/components/Card';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { automationRunPath } from '@/shared/config/paths';
import { formatLocalDateRange } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useRuns } from '../api';
import { runTone } from '../runLook';

const SHOWN = 10;

/** The latest apply-to-past runs, each linking to its progress and undo page. */
export function RunsCard() {
  const { t, formatLocale } = useI18n();
  const runs = useRuns();
  let content;
  if (runs.isPending) {
    content = <LoadingState label={t('automation.runs.loading')} />;
  } else if (runs.isError) {
    content = (
      <ErrorState
        title={t('automation.runs.error')}
        error={runs.error}
        retrying={runs.isFetching}
        onRetry={() => {
          void runs.refetch();
        }}
      />
    );
  } else if (runs.data.length === 0) {
    content = (
      <EmptyState
        icon="history"
        title={t('automation.runs.empty')}
        description={t('automation.runs.emptyBody')}
      />
    );
  } else {
    content = (
      <ul className="divide-y divide-line">
        {runs.data.slice(0, SHOWN).map((run) => (
          <li
            key={run.id}
            className="flex flex-wrap items-center justify-between gap-2 py-3.5 first:pt-0 last:pb-0"
          >
            <div className="min-w-0 space-y-0.5">
              <TextLink to={automationRunPath(run.id)}>
                {t('automation.runs.item', { name: run.rule_name })}
              </TextLink>
              <p className="text-sm text-fg-muted">
                {formatLocalDateRange(run.from, run.to, formatLocale)} ·{' '}
                {t('automation.runs.changed', { count: run.changed })}
              </p>
            </div>
            <StatusBadge tone={runTone(run)}>
              {run.undo_status === 'none'
                ? t(`automation.runStatus.${run.status}`)
                : t(`automation.undoStatus.${run.undo_status}`)}
            </StatusBadge>
          </li>
        ))}
      </ul>
    );
  }
  return (
    <Card title={t('automation.runs.title')} description={t('automation.runs.description')}>
      {content}
    </Card>
  );
}
