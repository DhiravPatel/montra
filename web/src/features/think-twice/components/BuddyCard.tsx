import { useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { Select } from '@/shared/components/Select';
import { Spinner } from '@/shared/components/Spinner';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { paths } from '@/shared/config/paths';
import { formatDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi, useFriends } from '../api';
import { thinkTwiceErrorMessage } from '../errors';
import { useItemMutation } from '../hooks';
import { buddyAnswerLabel, isOpen, partyName, sharedDecisionText } from '../labels';
import type { WishlistBuddy, WishlistBuddyAskInput, WishlistItemDetail } from '../types';

function AskForm({ item }: { item: WishlistItemDetail }) {
  const { t } = useI18n();
  const toast = useToast();
  const friends = useFriends();
  const [buddy, setBuddy] = useState('');
  const [shareReason, setShareReason] = useState(false);
  const [shareDecision, setShareDecision] = useState(false);
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const ask = useItemMutation(item.id, (body: WishlistBuddyAskInput) =>
    thinkTwiceApi.askBuddy(item.id, body),
  );

  if (friends.isPending) return <Spinner size="sm" label={t('thinkTwice.buddy.friendsLoading')} />;
  if (friends.isError) {
    return (
      <div className="flex flex-wrap items-center gap-3 text-sm">
        <p className="text-fg">{t('thinkTwice.buddy.friendsError')}</p>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            void friends.refetch();
          }}
        >
          {t('common.retry')}
        </Button>
      </div>
    );
  }
  const choices = friends.data.filter(
    (person) => person.connection !== 'self' && !person.blocked_by_me,
  );
  if (choices.length === 0) {
    return (
      <div className="space-y-3 text-sm">
        <p className="text-fg-muted">{t('thinkTwice.buddy.noFriends')}</p>
        <ButtonLink to={paths.friends} variant="secondary" size="sm">
          <Icon name="user-plus" className="size-4" />
          {t('thinkTwice.buddy.findFriends')}
        </ButtonLink>
      </div>
    );
  }
  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (ask.isPending) return;
        if (!buddy) {
          setFieldError(t('thinkTwice.buddy.chooseRequired'));
          return;
        }
        setFieldError(undefined);
        setError(null);
        ask.mutate(
          {
            version: item.version,
            buddy_user_id: buddy,
            ...(shareReason && item.reason ? { share_reason: true } : {}),
            ...(shareDecision ? { share_decision: true } : {}),
          },
          {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('thinkTwice.buddy.asked') });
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
      <Select
        label={t('thinkTwice.buddy.friend')}
        placeholder={t('thinkTwice.buddy.choose')}
        options={choices.map((person) => ({
          value: person.user_id,
          label: person.username
            ? `${person.display_name} (@${person.username})`
            : person.display_name,
        }))}
        value={buddy}
        error={fieldError}
        onChange={(event) => {
          setBuddy(event.target.value);
        }}
      />
      {item.reason ? (
        <Checkbox
          label={t('thinkTwice.buddy.shareReason')}
          description={t('thinkTwice.buddy.shareReasonHelp')}
          checked={shareReason}
          onChange={(event) => {
            setShareReason(event.target.checked);
          }}
        />
      ) : null}
      <Checkbox
        label={t('thinkTwice.buddy.askShareDecision')}
        description={t('thinkTwice.buddy.askShareDecisionHelp')}
        checked={shareDecision}
        onChange={(event) => {
          setShareDecision(event.target.checked);
        }}
      />
      <Button type="submit" loading={ask.isPending}>
        {t('thinkTwice.buddy.ask')}
      </Button>
    </form>
  );
}

/**
 * "Share my decision with {buddy}": the buddy then sees only "still
 * waiting", "bought" or "skipped" on their request, nothing else. Saved at
 * once with the item's version (a stale one reloads the item).
 */
function ShareDecision({
  item,
  buddy,
  name,
}: {
  item: WishlistItemDetail;
  buddy: WishlistBuddy;
  name: string;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const [error, setError] = useState<string | null>(null);
  const share = useItemMutation(item.id, (next: boolean) =>
    thinkTwiceApi.shareDecision(item.id, item.version, next),
  );
  const checked = share.isPending ? share.variables : buddy.share_decision;
  const seen = buddy.share_decision ? sharedDecisionText(buddy.shared_decision, t) : null;
  return (
    <div className="space-y-2 rounded-lg bg-surface-muted p-4">
      {error ? (
        <Alert tone="danger" live="assertive">
          {error}
        </Alert>
      ) : null}
      <Checkbox
        label={t('thinkTwice.buddy.shareDecision', { name })}
        description={t('thinkTwice.buddy.shareDecisionHelp', { name })}
        checked={checked}
        disabled={share.isPending}
        onChange={(event) => {
          if (share.isPending) return;
          const next = event.target.checked;
          setError(null);
          share.mutate(next, {
            onSuccess: () => {
              toast.show({
                tone: 'success',
                title: next
                  ? t('thinkTwice.buddy.shareDecisionOn')
                  : t('thinkTwice.buddy.shareDecisionOff'),
              });
            },
            onError: (failure) => {
              setError(thinkTwiceErrorMessage(failure, t));
            },
          });
        }}
      />
      {seen ? (
        <p className="text-sm text-fg">{t('thinkTwice.buddy.theySee', { name, decision: seen })}</p>
      ) : null}
    </div>
  );
}

/**
 * One friend's yes/no opinion. They see only the name, price, link and
 * (when shared) the "why" and your decision; their answer is visible to
 * the owner only.
 */
export function BuddyCard({ item }: { item: WishlistItemDetail }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const [withdrawing, setWithdrawing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const withdraw = useItemMutation(item.id, () =>
    thinkTwiceApi.withdrawBuddy(item.id, item.version),
  );
  const buddy = item.buddy;
  const open = isOpen(item.status);
  if (!buddy && !open) return null;

  const name = buddy
    ? partyName(buddy.party_kind, buddy.display_name, t)
    : t('thinkTwice.buddy.someone');
  const answeredAt = parseTimestamp(buddy?.answered_at);

  return (
    <Card title={t('thinkTwice.buddy.title')} description={t('thinkTwice.buddy.description')}>
      {buddy ? (
        <div className="space-y-3">
          {buddy.status === 'answered' && buddy.answer ? (
            <>
              <p className="text-fg">
                {t('thinkTwice.buddy.answeredBy', { name })}{' '}
                <strong className="font-semibold">{t(buddyAnswerLabel[buddy.answer])}</strong>
              </p>
              {buddy.comment ? (
                <blockquote className="border-s-4 border-line ps-3 whitespace-pre-line text-fg">
                  {buddy.comment}
                </blockquote>
              ) : null}
              {answeredAt ? (
                <p className="text-sm text-fg-muted">
                  {formatDate(answeredAt, formatLocale, user.timezone)}
                </p>
              ) : null}
              <p className="text-sm text-fg-muted">{t('thinkTwice.buddy.onlyYou')}</p>
            </>
          ) : (
            <p className="text-fg">{t('thinkTwice.buddy.pending', { name })}</p>
          )}
          <p className="text-sm text-fg-muted">
            {buddy.share_reason
              ? t('thinkTwice.buddy.sharedWithReason')
              : t('thinkTwice.buddy.sharedNoReason')}
          </p>
          {item.status === 'removed' ? null : buddy.party_kind === 'deleted' ? (
            <p className="text-sm text-fg-muted">{t('thinkTwice.buddy.deletedNoShare')}</p>
          ) : (
            <ShareDecision item={item} buddy={buddy} name={name} />
          )}
          {open ? (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setError(null);
                setWithdrawing(true);
              }}
            >
              {t('thinkTwice.buddy.withdraw')}
            </Button>
          ) : null}
        </div>
      ) : (
        <AskForm key={item.version} item={item} />
      )}
      <ConfirmDialog
        open={withdrawing}
        onOpenChange={setWithdrawing}
        title={t('thinkTwice.buddy.withdrawTitle')}
        description={t('thinkTwice.buddy.withdrawBody', { name })}
        confirmLabel={t('thinkTwice.buddy.withdrawConfirm')}
        pending={withdraw.isPending}
        error={error}
        onConfirm={() => {
          if (withdraw.isPending) return;
          setError(null);
          withdraw.mutate(undefined, {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('thinkTwice.buddy.withdrawn') });
              setWithdrawing(false);
            },
            onError: (failure) => {
              setError(thinkTwiceErrorMessage(failure, t));
            },
          });
        }}
      />
    </Card>
  );
}
