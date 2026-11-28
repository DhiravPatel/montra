import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { reviewRecordPath } from '@/shared/config/paths';
import { formatDate, formatLocalDateRange, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { reviewApi, useReviewAction, useWeeklyReview } from '../api';
import { NoteField } from '../components/NoteField';
import { ReminderCard } from '../components/ReminderCard';
import { ReviewNav } from '../components/ReviewNav';
import { TaskList } from '../components/TaskList';
import { WeekNumbersCard } from '../components/WeekNumbersCard';
import { isStaleWeek, noteFieldError, reviewErrorMessage } from '../errors';
import { isKnownTask } from '../labels';
import type { TaskCode, WeeklyReview } from '../types';

type Notice = { tone: 'warning' | 'danger'; title: string; message: string } | null;

/** The one headline: the week and the streak of weeks finished in a row. */
function WeekHero({ review }: { review: WeeklyReview }) {
  const { t, formatLocale } = useI18n();
  const streak = review.streak;
  return (
    <section aria-labelledby="review-week" className="hero-surface mb-6 rounded-2xl p-5 sm:p-7">
      <h2 id="review-week" className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
        {t('weeklyReview.week', {
          range: formatLocalDateRange(review.week.start, review.week.end, formatLocale),
        })}
      </h2>
      <p
        className="mt-2 text-4xl font-extrabold tracking-tight text-fg sm:text-5xl"
        data-testid="streak"
      >
        {t('weeklyReview.streak.weeks', { count: streak.weeks })}
      </p>
      <p className="mt-2 text-sm text-fg-muted">
        {streak.weeks === 0
          ? t('weeklyReview.streak.none')
          : streak.finished_this_week
            ? t('weeklyReview.streak.includesThisWeek')
            : t('weeklyReview.streak.untilLastWeek')}
        {streak.longest > streak.weeks
          ? ` ${t('weeklyReview.streak.longest', { count: streak.longest })}`
          : ''}
      </p>
      <div className="mt-3 flex flex-wrap gap-2">
        <StatusBadge
          tone={review.status === 'finished' ? 'success' : 'info'}
          icon={review.status === 'finished' ? 'check-circle' : 'circle'}
        >
          {review.status === 'finished'
            ? t('weeklyReview.finishedBadge')
            : t('weeklyReview.openTasks', { count: review.open_tasks })}
        </StatusBadge>
      </div>
    </section>
  );
}

function FinishCard({
  review,
  onStale,
}: {
  review: WeeklyReview;
  onStale: (message: string) => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const finish = useReviewAction();
  const idem = useIdempotencyKey();
  const [note, setNote] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [noteError, setNoteError] = useState<string | undefined>(undefined);

  if (review.status === 'finished' && review.finished_review) {
    const record = review.finished_review;
    const at = parseTimestamp(record.finished_at);
    return (
      <Card title={t('weeklyReview.finish.title')}>
        <Alert tone="success" title={t('weeklyReview.finish.doneTitle')}>
          <p>
            {at ? t('weeklyReview.finish.doneOn', { date: formatDate(at, formatLocale) }) : null}{' '}
            <TextLink to={reviewRecordPath(record.id)}>{t('weeklyReview.finish.view')}</TextLink>
          </p>
        </Alert>
      </Card>
    );
  }

  function submit() {
    setError(null);
    setNoteError(undefined);
    finish.mutate(() => reviewApi.finish(review.week.start, note, idem.key), {
      onSuccess: () => {
        idem.renew();
        setNote('');
        toast.show({ tone: 'success', title: t('weeklyReview.finish.finished') });
      },
      onError: (err) => {
        const field = noteFieldError(err, t);
        if (field) {
          setNoteError(field);
          return;
        }
        const message = reviewErrorMessage(err, t, formatLocale);
        if (isStaleWeek(err)) {
          idem.renew();
          onStale(message);
        } else setError(message);
      },
    });
  }

  return (
    <Card title={t('weeklyReview.finish.title')} description={t('weeklyReview.finish.description')}>
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <NoteField value={note} onChange={setNote} error={noteError} disabled={finish.isPending} />
        {error ? (
          <Alert tone="danger" live="assertive" title={t('weeklyReview.actionFailed')}>
            {error}
          </Alert>
        ) : null}
        <Button type="submit" loading={finish.isPending}>
          {t('weeklyReview.finish.action')}
        </Button>
        {review.open_tasks > 0 ? (
          <p className="text-sm text-fg-muted">
            {t('weeklyReview.finish.openTasksNote', { count: review.open_tasks })}
          </p>
        ) : null}
      </form>
    </Card>
  );
}

/**
 * Weekly Review (WAVE4 §6): this week's tasks computed live from your own
 * records, each linking to the screen and filter its count comes from; the
 * week in numbers; finishing with an optional private note; the streak;
 * and the optional reminder. Counts and links only: no praise or blame.
 */
export function WeeklyReviewPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('weeklyReview.title'));
  const review = useWeeklyReview();
  const action = useReviewAction();
  const [notice, setNotice] = useState<Notice>(null);

  function stale(message: string) {
    setNotice({ tone: 'warning', title: t('weeklyReview.reloaded'), message });
    void review.refetch();
  }

  function skip(code: TaskCode, undo: boolean) {
    if (!review.data) return;
    const week = review.data.week.start;
    setNotice(null);
    action.mutate(() => (undo ? reviewApi.unskip(code, week) : reviewApi.skip(code, week)), {
      onError: (error) => {
        const message = reviewErrorMessage(error, t, formatLocale);
        if (isStaleWeek(error)) stale(message);
        else setNotice({ tone: 'danger', title: t('weeklyReview.actionFailed'), message });
      },
    });
  }

  let body;
  if (review.isPending) body = <LoadingState label={t('weeklyReview.loading')} />;
  else if (review.isError) {
    body = hasErrorCode(review.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('weeklyReview.error')}
        error={review.error}
        retrying={review.isFetching}
        onRetry={() => {
          void review.refetch();
        }}
      />
    );
  } else {
    const data = review.data;
    const tasks = data.tasks.filter((task) => isKnownTask(task.code));
    body = (
      <>
        <WeekHero review={data} />
        <div className="space-y-6">
          <Card
            title={t('weeklyReview.tasks.title')}
            description={
              tasks.length > 0
                ? t('weeklyReview.tasks.summary', {
                    open: data.open_tasks,
                    done: data.done_tasks,
                    skipped: data.skipped_tasks,
                  })
                : undefined
            }
          >
            {tasks.length === 0 ? (
              <EmptyState
                titleAs="p"
                icon="check-circle"
                title={t('weeklyReview.tasks.emptyTitle')}
                description={t('weeklyReview.tasks.emptyBody')}
              />
            ) : (
              <TaskList
                tasks={tasks}
                busy={action.isPending}
                onSkip={(code) => {
                  skip(code, false);
                }}
                onUnskip={(code) => {
                  skip(code, true);
                }}
              />
            )}
          </Card>
          <WeekNumbersCard numbers={data.numbers} />
          <FinishCard review={data} onStale={stale} />
          <ReminderCard />
        </div>
      </>
    );
  }

  return (
    <>
      <PageHeader title={t('weeklyReview.title')} description={t('weeklyReview.description')} />
      <ReviewNav />
      {notice ? (
        <div className="mb-6">
          <Alert tone={notice.tone} live="assertive" title={notice.title}>
            {notice.message}
          </Alert>
        </div>
      ) : null}
      {body}
    </>
  );
}
