import { hasErrorCode } from '@/shared/api/errors';
import { Skeleton } from '@/shared/components/Skeleton';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useReviewSummary } from '@/features/weekly-review/api';
import { WidgetCard } from '../components/WidgetCard';

/**
 * Weekly review (WAVE4 §6 widget `weekly_review`): this week's open task
 * count and the weeks finished in a row, linking to the review. Counts
 * only, no amounts; loads its own data.
 */
export function WeeklyReviewWidget({ title }: { title: string }) {
  const { t } = useI18n();
  const summary = useReviewSummary();
  const scope = t('dashboard.weeklyReview.scope');
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.weeklyReview.loading')}>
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
            title={t('dashboard.weeklyReview.error')}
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
  return (
    <WidgetCard title={title} scopeLabel={scope}>
      <div className="rounded-lg bg-surface-muted p-4 sm:p-5">
        <p className="text-2xl font-bold tracking-tight text-fg" data-testid="review-open-tasks">
          {data.open_tasks > 0
            ? t('dashboard.weeklyReview.open', { count: data.open_tasks })
            : t('dashboard.weeklyReview.none')}
        </p>
        <p className="mt-1.5 text-sm text-fg-muted">
          {t('dashboard.weeklyReview.streak', { count: data.streak.weeks })}
        </p>
      </div>
      {data.status === 'finished' ? (
        <div className="mt-3">
          <StatusBadge tone="success" icon="check-circle">
            {t('dashboard.weeklyReview.finished')}
          </StatusBadge>
        </div>
      ) : null}
      <p className="mt-3">
        <TextLink to={paths.review}>{t('dashboard.weeklyReview.action')}</TextLink>
      </p>
    </WidgetCard>
  );
}
