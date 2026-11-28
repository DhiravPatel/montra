import { useState } from 'react';
import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { formatDate, formatLocalDateRange, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { reviewApi, useReviewAction, useReviewRecord } from '../api';
import { NoteField } from '../components/NoteField';
import { ReviewNav } from '../components/ReviewNav';
import { WeekNumbersCard } from '../components/WeekNumbersCard';
import { noteFieldError, reviewErrorMessage } from '../errors';
import { isKnownTask, statusLook, taskLook } from '../labels';
import type { ReviewRecord } from '../types';

function NoteCard({ record }: { record: ReviewRecord }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const save = useReviewAction();
  const [note, setNote] = useState(record.note ?? '');
  const [noteError, setNoteError] = useState<string | undefined>(undefined);
  const [error, setError] = useState<{ stale: boolean; message: string } | null>(null);
  const changed = note.trim() !== (record.note ?? '');
  const updated = parseTimestamp(record.note_updated_at);

  function submit() {
    setError(null);
    setNoteError(undefined);
    save.mutate(() => reviewApi.updateNote(record.id, note.trim(), record.version), {
      onSuccess: () => {
        toast.show({ tone: 'success', title: t('weeklyReview.note.saved') });
      },
      onError: (err) => {
        const field = noteFieldError(err, t);
        if (field) setNoteError(field);
        else
          setError({
            stale: hasErrorCode(err, 'VERSION_CONFLICT'),
            message: reviewErrorMessage(err, t, formatLocale),
          });
      },
    });
  }

  return (
    <Card title={t('weeklyReview.note.title')} description={t('weeklyReview.note.private')}>
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <NoteField value={note} onChange={setNote} error={noteError} disabled={save.isPending} />
        {updated ? (
          <p className="text-sm text-fg-muted">
            {t('weeklyReview.note.updatedOn', { date: formatDate(updated, formatLocale) })}
          </p>
        ) : null}
        {error ? (
          <Alert
            tone={error.stale ? 'warning' : 'danger'}
            live="assertive"
            title={error.stale ? t('weeklyReview.reloaded') : t('weeklyReview.actionFailed')}
          >
            {error.message}
          </Alert>
        ) : null}
        <Button type="submit" variant="secondary" disabled={!changed} loading={save.isPending}>
          {t('weeklyReview.note.save')}
        </Button>
      </form>
    </Card>
  );
}

/** One finished review: its snapshot (never changes), the note and that week's numbers. */
export function ReviewRecordPage() {
  const { t, formatLocale } = useI18n();
  const { reviewId = '' } = useParams<{ reviewId: string }>();
  const record = useReviewRecord(reviewId);
  const range = record.data
    ? formatLocalDateRange(record.data.week.start, record.data.week.end, formatLocale)
    : '';
  useDocumentTitle(range ? t('weeklyReview.week', { range }) : t('weeklyReview.record.title'));

  let body;
  if (record.isPending) body = <LoadingState label={t('weeklyReview.record.loading')} />;
  else if (record.isError) {
    if (hasErrorCode(record.error, 'NOT_FOUND')) {
      body = (
        <EmptyState
          titleAs="h2"
          icon="history"
          title={t('weeklyReview.record.notFound')}
          description={t('weeklyReview.record.notFoundBody')}
          action={<ButtonLink to={paths.reviewHistory}>{t('weeklyReview.record.back')}</ButtonLink>}
        />
      );
    } else if (hasErrorCode(record.error, 'FORBIDDEN')) body = <PermissionDenied titleAs="h2" />;
    else {
      body = (
        <ErrorState
          titleAs="h2"
          title={t('weeklyReview.record.error')}
          error={record.error}
          retrying={record.isFetching}
          onRetry={() => {
            void record.refetch();
          }}
        />
      );
    }
  } else {
    const data = record.data;
    const at = parseTimestamp(data.finished_at);
    const tasks = data.tasks.filter((task) => isKnownTask(task.code));
    body = (
      <div className="space-y-6">
        <Card
          title={t('weeklyReview.record.snapshot')}
          description={
            at
              ? t('weeklyReview.history.finishedOn', { date: formatDate(at, formatLocale) })
              : undefined
          }
        >
          {data.counts_for_week.start !== data.week.start ? (
            <p className="mb-3 text-sm text-fg-muted">
              {t('weeklyReview.record.countsFor', {
                range: formatLocalDateRange(
                  data.counts_for_week.start,
                  data.counts_for_week.end,
                  formatLocale,
                ),
              })}
            </p>
          ) : null}
          {tasks.length === 0 ? (
            <p className="text-sm text-fg-muted">{t('weeklyReview.record.noTasks')}</p>
          ) : (
            <table className="w-full text-sm">
              <caption className="sr-only">{t('weeklyReview.record.snapshot')}</caption>
              <thead>
                <tr className="text-start text-fg-muted">
                  <th scope="col" className="py-2 text-start font-semibold">
                    {t('weeklyReview.record.task')}
                  </th>
                  <th scope="col" className="py-2 text-end font-semibold">
                    {t('weeklyReview.record.count')}
                  </th>
                  <th scope="col" className="py-2 text-end font-semibold">
                    {t('weeklyReview.record.status')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {tasks.map((task) => {
                  if (!isKnownTask(task.code)) return null;
                  const status = statusLook[task.status];
                  return (
                    <tr key={task.code} className="border-t border-line">
                      <th scope="row" className="py-2 text-start font-normal">
                        {t(taskLook[task.code].title)}
                      </th>
                      <td className="py-2 text-end tabular-nums">{task.count}</td>
                      <td className="py-2 text-end">
                        <StatusBadge tone={status.tone} icon={status.icon}>
                          {t(status.label)}
                        </StatusBadge>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </Card>
        <NoteCard record={data} />
        {data.numbers ? <WeekNumbersCard numbers={data.numbers} /> : null}
      </div>
    );
  }

  return (
    <>
      <PageHeader
        title={range ? t('weeklyReview.week', { range }) : t('weeklyReview.record.title')}
        description={t('weeklyReview.record.description')}
      />
      <ReviewNav />
      {body}
    </>
  );
}
