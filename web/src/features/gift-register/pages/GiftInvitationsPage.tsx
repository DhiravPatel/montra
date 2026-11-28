import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useId, useState } from 'react';
import { useNavigate } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths, withQuery } from '@/shared/config/paths';
import { errorDetailCode } from '@/shared/finance/domainErrors';
import { formatRelativeTime, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { giftApi, useInvitations } from '../api';
import { GiftNav } from '../components/GiftNav';
import { giftErrorMessage } from '../errors';
import { giftKeys } from '../keys';
import type { GiftInvitation } from '../types';

/** The invitation was answered, withdrawn or is gone: it leaves the list. */
function isGone(error: unknown): boolean {
  return hasErrorCode(error, 'NOT_FOUND') || errorDetailCode(error) === 'invitation_not_pending';
}

function answerError(error: unknown, name: string, t: Translate): string {
  if (errorDetailCode(error) === 'co_editor_must_be_friend') {
    return t('gifts.invitations.notFriends', { name });
  }
  if (hasErrorCode(error, 'NOT_FOUND')) return t('gifts.invitations.gone');
  return giftErrorMessage(error, t);
}

/**
 * One invitation: who invited you and when, what accepting means, and
 * Accept (you become the co-editor and the register opens) or Decline
 * (confirmed; nothing of the register was ever shared).
 */
function InvitationCard({ invitation }: { invitation: GiftInvitation }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const headingId = useId();
  const [confirmDecline, setConfirmDecline] = useState(false);
  const name = invitation.owner.display_name ?? t('gifts.register.someone');
  const invited = parseTimestamp(invitation.invited_at);
  const gone = (error: unknown) => {
    toast.show({ tone: 'danger', title: answerError(error, name, t) });
    void queryClient.invalidateQueries({ queryKey: giftKeys.invitations() });
  };
  const accept = useMutation({
    mutationFn: () => giftApi.acceptInvitation(invitation.id),
    onSuccess: (register) => {
      void queryClient.invalidateQueries({ queryKey: giftKeys.all });
      toast.show({ tone: 'success', title: t('gifts.invitations.accepted', { name }) });
      void navigate(withQuery(paths.gifts, { register: register.id }));
    },
    onError: (error) => {
      if (isGone(error)) gone(error);
    },
  });
  const decline = useMutation({
    mutationFn: () => giftApi.declineInvitation(invitation.id),
    onSuccess: () => {
      setConfirmDecline(false);
      toast.show({ tone: 'success', title: t('gifts.invitations.declined') });
      void queryClient.invalidateQueries({ queryKey: giftKeys.invitations() });
    },
    onError: (error) => {
      if (!isGone(error)) return;
      setConfirmDecline(false);
      gone(error);
    },
  });
  const busy = accept.isPending || decline.isPending;
  return (
    <li>
      <article
        aria-labelledby={headingId}
        className="h-full space-y-3 rounded-2xl border border-line bg-surface p-5 shadow-card"
      >
        <h2 id={headingId} className="flex items-start gap-2 font-semibold text-fg">
          <Icon name="user-plus" className="mt-0.5 size-4 shrink-0 text-fg-muted" />
          <span className="min-w-0 break-words">{t('gifts.invitations.from', { name })}</span>
        </h2>
        {invited ? (
          <p className="text-sm text-fg-muted">
            <time dateTime={invitation.invited_at}>
              {t('gifts.invitations.invitedOn', {
                when: formatRelativeTime(invited, formatLocale),
              })}
            </time>
          </p>
        ) : null}
        <p className="text-sm text-fg">{t('gifts.invitations.whatYouGet')}</p>
        {accept.isError && !isGone(accept.error) ? (
          <Alert tone="danger" live="assertive">
            {answerError(accept.error, name, t)}
          </Alert>
        ) : null}
        <div className="flex flex-wrap gap-2">
          <Button
            loading={accept.isPending}
            disabled={decline.isPending}
            aria-label={t('gifts.invitations.acceptFrom', { name })}
            onClick={() => {
              if (!busy) accept.mutate();
            }}
          >
            <Icon name="check" className="size-4" />
            {t('gifts.invitations.accept')}
          </Button>
          <Button
            variant="secondary"
            disabled={busy}
            aria-label={t('gifts.invitations.declineFrom', { name })}
            onClick={() => {
              setConfirmDecline(true);
            }}
          >
            <Icon name="x" className="size-4" />
            {t('gifts.invitations.decline')}
          </Button>
        </div>
      </article>
      <ConfirmDialog
        open={confirmDecline}
        onOpenChange={setConfirmDecline}
        title={t('gifts.invitations.declineTitle')}
        description={t('gifts.invitations.declineBody', { name })}
        confirmLabel={t('gifts.invitations.decline')}
        tone="danger"
        pending={decline.isPending}
        error={
          decline.isError && !isGone(decline.error) ? answerError(decline.error, name, t) : null
        }
        onConfirm={() => {
          decline.mutate();
        }}
      />
    </li>
  );
}

/**
 * Co-editor invitations addressed to you (spec §3.4 E; notifications
 * deep-link here): accept to see and edit a friend's whole register, or
 * decline. Until you accept, nothing of their register is shown to you.
 */
export function GiftInvitationsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('gifts.invitations.title'));
  const invitations = useInvitations();
  let content;
  if (invitations.isPending) {
    content = <LoadingState label={t('gifts.invitations.loading')} />;
  } else if (invitations.isError) {
    content = hasErrorCode(invitations.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('gifts.invitations.error')}
        error={invitations.error}
        retrying={invitations.isFetching}
        onRetry={() => {
          void invitations.refetch();
        }}
      />
    );
  } else {
    const pending = invitations.data.filter((invitation) => invitation.status === 'pending');
    content =
      pending.length === 0 ? (
        <EmptyState
          titleAs="h2"
          icon="mail"
          title={t('gifts.invitations.empty')}
          description={t('gifts.invitations.emptyBody')}
          action={<ButtonLink to={paths.gifts}>{t('gifts.backHome')}</ButtonLink>}
        />
      ) : (
        <ul className="grid gap-4 md:grid-cols-2" aria-label={t('gifts.invitations.title')}>
          {pending.map((invitation) => (
            <InvitationCard key={invitation.id} invitation={invitation} />
          ))}
        </ul>
      );
  }
  return (
    <>
      <PageHeader
        title={t('gifts.invitations.title')}
        description={t('gifts.invitations.description')}
      />
      <GiftNav />
      {content}
    </>
  );
}
