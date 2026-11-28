import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextArea } from '@/shared/components/TextArea';
import { ExternalLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi, useBuddyRequest } from '../api';
import { BackLink } from '../components/ItemLoadProblem';
import { thinkTwiceErrorMessage } from '../errors';
import { thinkTwiceKeys } from '../keys';
import { buddyAnswerLabel, partyName, sharedDecisionText } from '../labels';
import type { WishlistBuddyAnswer, WishlistBuddyRequest } from '../types';

function AnswerForm({ request }: { request: WishlistBuddyRequest }) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [answer, setAnswer] = useState<WishlistBuddyAnswer | ''>(request.answer ?? '');
  const [comment, setComment] = useState(request.comment ?? '');
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const send = useMutation({
    mutationFn: (input: { answer: WishlistBuddyAnswer; comment: string }) =>
      thinkTwiceApi.answerBuddy(request.id, request.version, input.answer, input.comment),
    onSuccess: (updated) => {
      queryClient.setQueryData(thinkTwiceKeys.buddyRequest(updated.id), updated);
      // The inbox only: the cached request is already the server's answer.
      void queryClient.invalidateQueries({ queryKey: thinkTwiceKeys.buddyRequests(), exact: true });
    },
    onError: (failure) => {
      if (hasErrorCode(failure, 'VERSION_CONFLICT')) {
        void queryClient.invalidateQueries({ queryKey: thinkTwiceKeys.buddyRequest(request.id) });
      }
    },
  });
  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (send.isPending) return;
        if (!answer) {
          setFieldError(t('thinkTwice.answer.required'));
          return;
        }
        setFieldError(undefined);
        setError(null);
        send.mutate(
          { answer, comment: comment.trim() },
          {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('thinkTwice.answer.sent') });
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
        legend={t('thinkTwice.answer.question')}
        value={answer}
        onChange={setAnswer}
        options={[
          { value: 'yes', label: t(buddyAnswerLabel.yes) },
          { value: 'no', label: t(buddyAnswerLabel.no) },
        ]}
        error={fieldError}
      />
      <TextArea
        label={t('thinkTwice.answer.comment')}
        optional
        maxLength={280}
        help={t('thinkTwice.answer.commentHelp')}
        value={comment}
        onChange={(event) => {
          setComment(event.target.value);
        }}
      />
      <Button type="submit" loading={send.isPending}>
        {request.status === 'answered'
          ? t('thinkTwice.answer.change')
          : t('thinkTwice.answer.submit')}
      </Button>
    </form>
  );
}

/** A friend's question: only the shared fields, and a 👍 / 👎 answer only they see. */
export function BuddyRequestPage() {
  const t = useT();
  const { requestId = '' } = useParams();
  useDocumentTitle(t('thinkTwice.answer.documentTitle'));
  const query = useBuddyRequest(requestId);
  const back = <BackLink to={paths.thinkTwiceBuddy} label={t('thinkTwice.inbox.title')} />;

  if (query.isPending) {
    return (
      <>
        {back}
        <LoadingState label={t('thinkTwice.answer.loading')} />
      </>
    );
  }
  if (query.isError) {
    let problem;
    if (hasErrorCode(query.error, 'NOT_FOUND')) {
      problem = (
        <EmptyState
          titleAs="h2"
          icon="users"
          title={t('thinkTwice.answer.notFound')}
          description={t('thinkTwice.answer.notFoundBody')}
          action={<ButtonLink to={paths.thinkTwiceBuddy}>{t('thinkTwice.inbox.title')}</ButtonLink>}
        />
      );
    } else if (hasErrorCode(query.error, 'FORBIDDEN')) {
      problem = <PermissionDenied titleAs="h2" />;
    } else {
      problem = (
        <ErrorState
          titleAs="h2"
          title={t('thinkTwice.answer.error')}
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      );
    }
    return (
      <>
        {back}
        <PageHeader title={t('thinkTwice.answer.documentTitle')} />
        {problem}
      </>
    );
  }

  const request = query.data;
  const owner = partyName(request.owner_party_kind, request.owner_display_name, t);
  // Present only while the owner shares it: waiting, bought or skipped, nothing else.
  const decision = sharedDecisionText(request.decision, t);
  return (
    <>
      {back}
      <PageHeader
        title={t('thinkTwice.answer.title', { name: owner })}
        description={t('thinkTwice.answer.description')}
      />
      <div className="grid gap-6 lg:grid-cols-2">
        <Card title={request.item.name}>
          <Facts>
            <Fact label={t('thinkTwice.detail.priceNow')}>
              <MoneyText money={request.item.price} className="font-semibold" />
            </Fact>
            {request.item.reason ? (
              <Fact label={t('thinkTwice.answer.theirReason')}>
                <p className="whitespace-pre-line">{request.item.reason}</p>
              </Fact>
            ) : null}
            {request.item.link_url ? (
              <Fact label={t('thinkTwice.detail.link')}>
                <ExternalLink href={request.item.link_url} newTab className="break-all">
                  {request.item.link_url}
                </ExternalLink>
                <p className="mt-1 text-sm text-fg-muted">{t('thinkTwice.detail.linkNote')}</p>
              </Fact>
            ) : null}
          </Facts>
          {decision ? (
            <p className="mt-4 font-semibold text-fg">
              {t('thinkTwice.answer.theirDecision', { decision })}
            </p>
          ) : null}
          <p className="mt-4 text-sm text-fg-muted">{t('thinkTwice.answer.onlyShared')}</p>
        </Card>
        <Card
          title={t('thinkTwice.answer.yourAnswer')}
          description={t('thinkTwice.answer.privacy', { name: owner })}
        >
          <AnswerForm key={request.version} request={request} />
        </Card>
      </div>
    </>
  );
}
