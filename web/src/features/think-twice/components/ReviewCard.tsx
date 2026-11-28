import { useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { TextArea } from '@/shared/components/TextArea';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { formatDate, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi } from '../api';
import { thinkTwiceErrorMessage } from '../errors';
import { useItemMutation } from '../hooks';
import { REVIEW_ANSWERS, reviewLabel } from '../labels';
import type { WishlistItemDetail, WishlistReviewAnswer } from '../types';

/** "Worth it?" after buying: Worth it / Meh / Regret with an optional note (spec §4.5 D). */
export function ReviewCard({ item }: { item: WishlistItemDetail }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const [answer, setAnswer] = useState<WishlistReviewAnswer | ''>('');
  const [note, setNote] = useState('');
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const mutation = useItemMutation(
    item.id,
    (input: { answer: WishlistReviewAnswer; note: string }) =>
      thinkTwiceApi.review(item.id, item.version, input.answer, input.note),
  );

  if (item.review) {
    const at = parseTimestamp(item.review.reviewed_at);
    return (
      <Card title={t('thinkTwice.review.title')}>
        <p className="font-semibold text-fg">{t(reviewLabel[item.review.answer])}</p>
        {item.review.note ? (
          <p className="mt-2 whitespace-pre-line text-fg">{item.review.note}</p>
        ) : null}
        {at ? (
          <p className="mt-2 text-sm text-fg-muted">
            {t('thinkTwice.review.answeredOn', {
              date: formatDate(at, formatLocale, user.timezone),
            })}
          </p>
        ) : null}
      </Card>
    );
  }

  return (
    <Card
      title={t('thinkTwice.review.title')}
      description={
        item.regret_due_on
          ? t('thinkTwice.review.due', { date: formatLocalDate(item.regret_due_on, formatLocale) })
          : t('thinkTwice.review.description')
      }
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (mutation.isPending) return;
          if (!answer) {
            setFieldError(t('thinkTwice.review.required'));
            return;
          }
          setFieldError(undefined);
          setError(null);
          mutation.mutate(
            { answer, note: note.trim() },
            {
              onSuccess: () => {
                toast.show({ tone: 'success', title: t('thinkTwice.review.done') });
              },
              onError: (failure) => {
                setError(thinkTwiceErrorMessage(failure, t));
              },
            },
          );
        }}
      >
        {error ? (
          <Alert tone="danger" live="assertive">
            {error}
          </Alert>
        ) : null}
        <RadioGroup
          legend={t('thinkTwice.review.question')}
          value={answer}
          onChange={setAnswer}
          options={REVIEW_ANSWERS.map((value) => ({ value, label: t(reviewLabel[value]) }))}
          error={fieldError}
        />
        <TextArea
          label={t('thinkTwice.review.note')}
          optional
          maxLength={500}
          value={note}
          onChange={(event) => {
            setNote(event.target.value);
          }}
        />
        <div className="flex justify-end">
          <Button type="submit" loading={mutation.isPending}>
            {t('thinkTwice.review.submit')}
          </Button>
        </div>
      </form>
    </Card>
  );
}
