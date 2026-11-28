import { hasErrorCode } from '@/shared/api/errors';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths, reviewRecordPath } from '@/shared/config/paths';
import { formatDate, formatLocalDateRange, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useReviewHistory } from '../api';
import { ReviewNav } from '../components/ReviewNav';
import type { ReviewListItem } from '../types';

function HistoryRow({ item }: { item: ReviewListItem }) {
  const { t, formatLocale } = useI18n();
  const at = parseTimestamp(item.finished_at);
  const range = formatLocalDateRange(item.week_start, item.week_end, formatLocale);
  return (
    <li className="rounded-lg bg-surface-muted p-4" data-testid="review-history-item">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-1">
          <h3 className="font-semibold">
            <TextLink to={reviewRecordPath(item.id)}>{t('weeklyReview.week', { range })}</TextLink>
          </h3>
          <p className="text-sm text-fg-muted">
            {at
              ? t('weeklyReview.history.finishedOn', { date: formatDate(at, formatLocale) })
              : null}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <StatusBadge tone="neutral" icon="list">
            {t('weeklyReview.history.tasks', { count: item.task_count })}
          </StatusBadge>
          {item.open_tasks > 0 ? (
            <StatusBadge tone="info" icon="circle">
              {t('weeklyReview.history.open', { count: item.open_tasks })}
            </StatusBadge>
          ) : null}
          {item.has_note ? (
            <StatusBadge tone="neutral" icon="pencil">
              {t('weeklyReview.history.hasNote')}
            </StatusBadge>
          ) : null}
        </div>
      </div>
    </li>
  );
}

/** Past reviews, newest week first. */
export function ReviewHistoryPage() {
  const { t } = useI18n();
  useDocumentTitle(t('weeklyReview.history.title'));
  const history = useReviewHistory();

  let body;
  if (history.isPending) body = <LoadingState label={t('weeklyReview.history.loading')} />;
  else if (history.isError) {
    body = hasErrorCode(history.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('weeklyReview.history.error')}
        error={history.error}
        retrying={history.isFetching}
        onRetry={() => {
          void history.refetch();
        }}
      />
    );
  } else {
    const items = history.data.pages.flatMap((page) => page.items);
    body =
      items.length === 0 ? (
        <EmptyState
          titleAs="h2"
          icon="history"
          title={t('weeklyReview.history.empty')}
          description={t('weeklyReview.history.emptyBody')}
          action={
            <ButtonLink to={paths.review}>{t('weeklyReview.history.openThisWeek')}</ButtonLink>
          }
        />
      ) : (
        <Card title={t('weeklyReview.history.listTitle')}>
          <ul className="space-y-3">
            {items.map((item) => (
              <HistoryRow key={item.id} item={item} />
            ))}
          </ul>
          {history.hasNextPage ? (
            <div className="mt-4">
              <Button
                variant="secondary"
                loading={history.isFetchingNextPage}
                onClick={() => {
                  void history.fetchNextPage();
                }}
              >
                <Icon name="chevron-down" className="size-4" />
                {t('weeklyReview.history.more')}
              </Button>
            </div>
          ) : null}
        </Card>
      );
  }

  return (
    <>
      <PageHeader
        title={t('weeklyReview.history.title')}
        description={t('weeklyReview.history.description')}
      />
      <ReviewNav />
      {body}
    </>
  );
}
