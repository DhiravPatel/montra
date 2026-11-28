import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { TextArea } from '@/shared/components/TextArea';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { thinkTwiceItemPath } from '@/shared/config/paths';
import { invalidateFinance } from '@/shared/finance/keys';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDate, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ownedApi } from '../api';
import { ownedErrorMessage } from '../errors';
import { REGRET_ANSWERS, regretLabel } from '../labels';
import type { OwnedWishlistLink, RegretAnswer } from '../types';

/**
 * The Think Twice "Worth it?" check for an item bought from the wishlist
 * (spec §9): answered here or there, the same answer shows on both.
 */
export function RegretCheckCard({ link }: { link: OwnedWishlistLink }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [answer, setAnswer] = useState<RegretAnswer | ''>('');
  const [note, setNote] = useState('');
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const mutation = useMutation({
    mutationFn: (input: { answer: RegretAnswer; note: string }) =>
      ownedApi.answerRegret(link.wishlist_item_id, link.wishlist_version, input.answer, input.note),
    onSettled: () => invalidateFinance(queryClient),
  });
  const wishlistLink = (
    <TextLink to={thinkTwiceItemPath(link.wishlist_item_id)}>
      {t('thingsIOwn.regret.openWishlist')}
    </TextLink>
  );

  if (link.regret_answer) {
    const at = parseTimestamp(link.reviewed_at);
    return (
      <Card title={t('thingsIOwn.regret.title')}>
        <p className="font-semibold text-fg">{t(regretLabel[link.regret_answer])}</p>
        {at ? (
          <p className="mt-1 text-sm text-fg-muted">
            {t('thingsIOwn.regret.answeredOn', {
              date: formatDate(at, formatLocale, user.timezone),
            })}
          </p>
        ) : null}
        <p className="mt-2 text-sm">{wishlistLink}</p>
      </Card>
    );
  }

  return (
    <Card
      title={t('thingsIOwn.regret.title')}
      description={
        link.regret_due_on
          ? t('thingsIOwn.regret.due', { date: formatLocalDate(link.regret_due_on, formatLocale) })
          : t('thingsIOwn.regret.description')
      }
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (mutation.isPending) return;
          if (!answer) {
            setFieldError(t('thingsIOwn.regret.required'));
            return;
          }
          setFieldError(undefined);
          setError(null);
          mutation.mutate(
            { answer, note: note.trim() },
            {
              onSuccess: () => {
                toast.show({ tone: 'success', title: t('thingsIOwn.regret.done') });
              },
              onError: (failure) => {
                setError(
                  hasErrorCode(failure, 'VERSION_CONFLICT')
                    ? t('thingsIOwn.errors.changedElsewhere')
                    : ownedErrorMessage(failure, t),
                );
              },
            },
          );
        }}
      >
        <FormAlert message={error} />
        <RadioGroup
          legend={t('thingsIOwn.regret.question')}
          value={answer}
          onChange={setAnswer}
          options={REGRET_ANSWERS.map((value) => ({ value, label: t(regretLabel[value]) }))}
          error={fieldError}
        />
        <TextArea
          label={t('thingsIOwn.regret.note')}
          optional
          maxLength={500}
          value={note}
          onChange={(event) => {
            setNote(event.target.value);
          }}
        />
        <div className="flex flex-wrap items-center justify-between gap-3">
          <span className="text-sm">{wishlistLink}</span>
          <Button type="submit" loading={mutation.isPending}>
            {t('thingsIOwn.regret.submit')}
          </Button>
        </div>
      </form>
    </Card>
  );
}
