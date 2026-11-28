import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { thinkTwiceBuddyRequestPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { useBuddyRequests } from '../api';
import { ThinkTwiceNav } from '../components/ThinkTwiceNav';
import { buddyAnswerLabel, partyName, sharedDecisionText } from '../labels';

/** Opinions friends asked you for: only what they chose to share. */
export function BuddyInboxPage() {
  const t = useT();
  useDocumentTitle(t('thinkTwice.inbox.title'));
  const requests = useBuddyRequests();

  let content;
  if (requests.isPending) {
    content = <LoadingState label={t('thinkTwice.inbox.loading')} />;
  } else if (requests.isError) {
    content = hasErrorCode(requests.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('thinkTwice.inbox.error')}
        error={requests.error}
        retrying={requests.isFetching}
        onRetry={() => {
          void requests.refetch();
        }}
      />
    );
  } else if (requests.data.length === 0) {
    content = (
      <EmptyState
        titleAs="h2"
        icon="users"
        title={t('thinkTwice.inbox.emptyTitle')}
        description={t('thinkTwice.inbox.emptyBody')}
      />
    );
  } else {
    content = (
      <ul className="grid gap-4 md:grid-cols-2">
        {requests.data.map((request) => {
          const owner = partyName(request.owner_party_kind, request.owner_display_name, t);
          const decision = sharedDecisionText(request.decision, t);
          return (
            <li key={request.id}>
              <article className="h-full space-y-2 rounded-2xl border border-line bg-surface p-5 shadow-card">
                <p className="text-sm text-fg-muted">
                  {t('thinkTwice.inbox.asks', { name: owner })}
                </p>
                <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
                  <h2 className="min-w-0 font-semibold break-words text-fg">
                    <Link
                      to={thinkTwiceBuddyRequestPath(request.id)}
                      className="underline-offset-4 hover:underline"
                    >
                      {request.item.name}
                    </Link>
                  </h2>
                  <MoneyText money={request.item.price} className="font-semibold text-fg" />
                </div>
                {request.status === 'answered' && request.answer ? (
                  <StatusBadge tone="success" icon="check">
                    {t('thinkTwice.inbox.youAnswered', {
                      answer: t(buddyAnswerLabel[request.answer]),
                    })}
                  </StatusBadge>
                ) : (
                  <StatusBadge tone="info" icon="clock">
                    {t('thinkTwice.inbox.waitingForYou')}
                  </StatusBadge>
                )}
                {decision ? (
                  <p className="text-sm text-fg">
                    {t('thinkTwice.answer.theirDecision', { decision })}
                  </p>
                ) : null}
              </article>
            </li>
          );
        })}
      </ul>
    );
  }

  return (
    <>
      <PageHeader
        title={t('thinkTwice.inbox.title')}
        description={t('thinkTwice.inbox.description')}
      />
      <ThinkTwiceNav />
      {content}
    </>
  );
}
