import { useState } from 'react';
import { useNavigate } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { useFriends, useGroups } from '@/shared/finance/sharing';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { useQueryClient } from '@tanstack/react-query';
import { shoppingApi, useListMutation } from '../api';
import { shoppingErrorMessage } from '../errors';
import { shoppingKeys } from '../keys';
import type { ShoppingListDetail, ShoppingMember } from '../types';

function roleLabel(t: ReturnType<typeof useT>, role: ShoppingMember['role']) {
  switch (role) {
    case 'owner':
      return t('shopping.people.role.owner');
    case 'friend':
      return t('shopping.people.role.friend');
    case 'group':
      return t('shopping.people.role.group');
  }
}

/** Who can open the list, and (for the owner) sharing with friends or a group. */
export function PeoplePanel({ detail }: { detail: ShoppingListDetail }) {
  const t = useT();
  const { formatLocale } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { list, people, can } = detail;
  const owner = can.manage_members;
  const friends = useFriends(owner);
  const groups = useGroups(owner);
  const [friendId, setFriendId] = useState('');
  const [groupId, setGroupId] = useState('');
  const [leaving, setLeaving] = useState(false);
  const share = useListMutation((userId: string) => shoppingApi.addMember(list.id, userId));
  const shareGroup = useListMutation((id: string) => shoppingApi.shareGroup(list.id, id));
  const unshareGroup = useListMutation(() => shoppingApi.unshareGroup(list.id));
  const [removeError, setRemoveError] = useState<unknown>(null);
  const [leaveError, setLeaveError] = useState<unknown>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const remove = async (person: ShoppingMember) => {
    setBusyId(person.user_id);
    setRemoveError(null);
    try {
      await shoppingApi.removeMember(list.id, person.user_id);
      toast.show({ tone: 'success', title: t('shopping.people.removed', { name: person.name }) });
      await queryClient.invalidateQueries({ queryKey: shoppingKeys.list(list.id) });
    } catch (error) {
      setRemoveError(error);
    } finally {
      setBusyId(null);
    }
  };

  const me = people.find((person) => person.is_you);
  const leave = async () => {
    if (!me) return;
    setLeaveError(null);
    try {
      await shoppingApi.removeMember(list.id, me.user_id);
      toast.show({ tone: 'success', title: t('shopping.people.left') });
      queryClient.removeQueries({ queryKey: shoppingKeys.list(list.id) });
      void queryClient.invalidateQueries({ queryKey: shoppingKeys.all });
      void navigate(paths.shopping);
    } catch (error) {
      setLeaveError(error);
    }
  };

  const onList = new Set(people.map((person) => person.user_id));
  const friendOptions = (friends.data ?? [])
    .filter((friend) => !onList.has(friend.user_id))
    .map((friend) => ({ value: friend.user_id, label: friend.display_name }));
  const groupOptions = (groups.data ?? []).map((group) => ({ value: group.id, label: group.name }));
  const error = share.error ?? shareGroup.error ?? unshareGroup.error ?? removeError ?? leaveError;

  return (
    <Card title={t('shopping.people.title')}>
      <ul className="divide-y divide-line">
        {people.map((person) => (
          <li
            key={person.user_id}
            className="flex flex-wrap items-center justify-between gap-3 py-3"
          >
            <span className="flex min-w-0 items-center gap-3 [overflow-wrap:anywhere]">
              <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-muted">
                <Icon name={person.role === 'group' ? 'users' : 'user'} className="size-5" />
              </span>
              <span>
                <span className="font-semibold text-fg">
                  {person.name}
                  {person.is_you ? ` (${t('shopping.people.you')})` : ''}
                </span>
                <span className="block text-sm text-fg-muted">{roleLabel(t, person.role)}</span>
              </span>
            </span>
            {owner && person.role === 'friend' ? (
              <Button
                size="sm"
                variant="secondary"
                loading={busyId === person.user_id}
                onClick={() => {
                  void remove(person);
                }}
              >
                {t('shopping.people.remove', { name: person.name })}
              </Button>
            ) : null}
          </li>
        ))}
      </ul>
      {list.group ? (
        <p className="mt-3">
          <StatusBadge tone="info" icon="users">
            {t('shopping.people.groupShared', {
              name: list.group.name ?? t('shopping.people.groupUnknown'),
            })}
          </StatusBadge>
        </p>
      ) : null}
      {owner ? (
        <div className="mt-5 space-y-4 border-t border-line pt-5">
          {friendOptions.length > 0 ? (
            <form
              className="flex flex-wrap items-end gap-3"
              onSubmit={(event) => {
                event.preventDefault();
                if (!friendId) return;
                const name = friendOptions.find((option) => option.value === friendId)?.label ?? '';
                share.mutate(friendId, {
                  onSuccess: () => {
                    toast.show({ tone: 'success', title: t('shopping.people.shared', { name }) });
                    setFriendId('');
                  },
                });
              }}
            >
              <Select
                className="min-w-48 flex-1"
                label={t('shopping.people.addFriend')}
                placeholder={t('shopping.people.friend')}
                value={friendId}
                onChange={(event) => {
                  setFriendId(event.target.value);
                }}
                options={friendOptions}
              />
              <Button
                type="submit"
                variant="secondary"
                loading={share.isPending}
                disabled={!friendId}
              >
                {t('shopping.people.share')}
              </Button>
            </form>
          ) : friends.isSuccess ? (
            <p className="text-sm text-fg-muted">{t('shopping.people.noFriends')}</p>
          ) : null}
          {list.group ? (
            <Button
              variant="secondary"
              loading={unshareGroup.isPending}
              onClick={() => {
                unshareGroup.mutate(undefined, {
                  onSuccess: () => {
                    toast.show({ tone: 'success', title: t('shopping.people.unshared') });
                  },
                });
              }}
            >
              {t('shopping.people.unshareGroup')}
            </Button>
          ) : groupOptions.length > 0 ? (
            <form
              className="flex flex-wrap items-end gap-3"
              onSubmit={(event) => {
                event.preventDefault();
                if (!groupId) return;
                const name = groupOptions.find((option) => option.value === groupId)?.label ?? '';
                shareGroup.mutate(groupId, {
                  onSuccess: () => {
                    toast.show({
                      tone: 'success',
                      title: t('shopping.people.groupShared', { name }),
                    });
                    setGroupId('');
                  },
                });
              }}
            >
              <Select
                className="min-w-48 flex-1"
                label={t('shopping.people.group')}
                help={t('shopping.people.groupHelp')}
                placeholder={t('shopping.people.groupNone')}
                value={groupId}
                onChange={(event) => {
                  setGroupId(event.target.value);
                }}
                options={groupOptions}
              />
              <Button
                type="submit"
                variant="secondary"
                loading={shareGroup.isPending}
                disabled={!groupId}
              >
                {t('shopping.people.share')}
              </Button>
            </form>
          ) : null}
        </div>
      ) : (
        <p className="mt-3 text-sm text-fg-muted">{t('shopping.people.ownerOnly')}</p>
      )}
      {can.leave ? (
        <div className="mt-5 border-t border-line pt-5">
          <Button
            variant="secondary"
            onClick={() => {
              setLeaving(true);
            }}
          >
            {t('shopping.people.leave')}
          </Button>
          <ConfirmDialog
            open={leaving}
            onOpenChange={setLeaving}
            title={t('shopping.people.leaveTitle')}
            description={t('shopping.people.leaveBody')}
            confirmLabel={t('shopping.people.leave')}
            onConfirm={() => {
              void leave();
            }}
            error={leaveError ? shoppingErrorMessage(leaveError, t, formatLocale) : null}
          />
        </div>
      ) : null}
      {error && !leaveError ? (
        <Alert tone="danger" className="mt-4">
          {shoppingErrorMessage(error, t, formatLocale)}
        </Alert>
      ) : null}
    </Card>
  );
}
