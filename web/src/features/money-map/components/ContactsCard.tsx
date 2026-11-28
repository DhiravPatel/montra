import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { isReauthCancelled, useReauth } from '@/shared/auth/reauth/ReauthContext';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { moneyMapPreviewPath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { moneyMapApi, useMapFriends } from '../api';
import { moneyMapErrorMessage } from '../errors';
import { moneyMapKeys } from '../keys';
import { sectionLabel } from '../labels';
import type { MoneyMapContact, MoneyMapHome, MoneyMapSectionKey } from '../types';
import { SectionChoices } from './SectionChoices';

const MAX_CONTACTS = 3;

function refresh(queryClient: ReturnType<typeof useQueryClient>) {
  void queryClient.invalidateQueries({ queryKey: moneyMapKeys.all });
}

/** Name a friend and choose what they can see (re-authentication required). */
function AddContactDialog({
  open,
  onOpenChange,
  existing,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  existing: readonly MoneyMapContact[];
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const toast = useToast();
  const { withReauth } = useReauth();
  const friends = useMapFriends(open);
  const [friend, setFriend] = useState('');
  const [sections, setSections] = useState<Set<MoneyMapSectionKey>>(() => new Set());
  const [errors, setErrors] = useState<{ friend?: string; sections?: string }>({});
  const [error, setError] = useState<string | null>(null);
  const [key] = useState(newIdempotencyKey);
  const add = useMutation({
    mutationFn: () =>
      withReauth(() => moneyMapApi.addContact({ user_id: friend, sections: [...sections] }, key)),
    onSuccess: () => {
      refresh(queryClient);
      toast.show({ tone: 'success', title: t('moneyMap.contacts.added') });
      onOpenChange(false);
    },
    onError: (failure) => {
      if (isReauthCancelled(failure)) return;
      setError(moneyMapErrorMessage(failure, t));
    },
  });
  const taken = new Set(existing.map((contact) => contact.user_id));
  const options = (friends.data ?? [])
    .filter((profile) => profile.connection === 'friend' && !taken.has(profile.user_id))
    .map((profile) => ({ value: profile.user_id, label: profile.display_name }));
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('moneyMap.contacts.addTitle')}
      description={t('moneyMap.contacts.addHelp')}
      busy={add.isPending}
      size="lg"
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          const next: { friend?: string; sections?: string } = {};
          if (!friend) next.friend = t('moneyMap.contacts.friendRequired');
          if (sections.size === 0) next.sections = t('moneyMap.contacts.sectionsRequired');
          setErrors(next);
          if (next.friend || next.sections) return;
          setError(null);
          add.mutate();
        }}
      >
        <FormAlert message={error} />
        {friends.isPending ? (
          <LoadingState label={t('moneyMap.contacts.friendsLoading')} />
        ) : friends.isError ? (
          <ErrorState
            title={t('moneyMap.contacts.friendsError')}
            error={friends.error}
            retrying={friends.isFetching}
            onRetry={() => {
              void friends.refetch();
            }}
          />
        ) : options.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('moneyMap.contacts.noFriends')}</p>
        ) : (
          <Select
            label={t('moneyMap.contacts.friend')}
            placeholder={t('moneyMap.contacts.chooseFriend')}
            options={options}
            value={friend}
            error={errors.friend}
            onChange={(event) => {
              setFriend(event.target.value);
            }}
          />
        )}
        <SectionChoices value={sections} onChange={setSections} error={errors.sections} />
        <div className="flex justify-end gap-2">
          <Button
            variant="secondary"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={add.isPending} disabled={options.length === 0}>
            {t('moneyMap.contacts.add')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

/** Change which sections a contact can see (re-authentication required). */
function EditSectionsDialog({
  contact,
  onClose,
  onConflict,
}: {
  contact: MoneyMapContact;
  onClose: () => void;
  /** The contact changed somewhere else: the row reloads it and says so. */
  onConflict: (message: string) => void;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const toast = useToast();
  const { withReauth } = useReauth();
  const [sections, setSections] = useState<Set<MoneyMapSectionKey>>(
    () => new Set(contact.sections),
  );
  const [sectionsError, setSectionsError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: () =>
      withReauth(() => moneyMapApi.updateContact(contact.id, [...sections], contact.version)),
    onSuccess: () => {
      refresh(queryClient);
      toast.show({ tone: 'success', title: t('moneyMap.contacts.sectionsSaved') });
      onClose();
    },
    onError: (failure) => {
      if (isReauthCancelled(failure)) return;
      if (hasErrorCode(failure, 'VERSION_CONFLICT')) {
        // Never save over a change made elsewhere: reload it and let the person choose again.
        refresh(queryClient);
        onConflict(moneyMapErrorMessage(failure, t));
        return;
      }
      setError(moneyMapErrorMessage(failure, t));
    },
  });
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t('moneyMap.contacts.editTitle', { name: contact.display_name })}
      description={t('moneyMap.contacts.editHelp')}
      busy={save.isPending}
      size="lg"
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (sections.size === 0) {
            setSectionsError(t('moneyMap.contacts.sectionsRequired'));
            return;
          }
          setSectionsError(undefined);
          save.mutate();
        }}
      >
        <FormAlert message={error} />
        <SectionChoices value={sections} onChange={setSections} error={sectionsError} />
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={save.isPending}>
            {t('common.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

/**
 * Whether removing `contact` turns "two contacts must both ask" into any one
 * contact: the server switches when fewer than two contacts who can ask
 * (named or accepted) remain, and tells the person.
 */
function removalSwitchesMode(home: MoneyMapHome, contact: MoneyMapContact): boolean {
  if (home.rules.request_mode !== 'two_required') return false;
  const left = home.contacts.filter(
    (other) =>
      other.id !== contact.id && (other.status === 'invited' || other.status === 'accepted'),
  );
  return left.length < 2;
}

function ContactRow({
  contact,
  switchesMode,
}: {
  contact: MoneyMapContact;
  /** Removing this contact switches who can ask to any one contact. */
  switchesMode: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const toast = useToast();
  const { withReauth } = useReauth();
  const [editing, setEditing] = useState(false);
  const [confirmRemove, setConfirmRemove] = useState(false);
  const [confirmShare, setConfirmShare] = useState(false);
  const [error, setError] = useState<string | null>(null);
  /** The last failure of the open confirmation (shown inside it). */
  const [confirmError, setConfirmError] = useState<string | null>(null);
  const onError = (failure: unknown) => {
    if (isReauthCancelled(failure)) return;
    setError(moneyMapErrorMessage(failure, t));
    refresh(queryClient);
  };
  const onConfirmError = (failure: unknown) => {
    if (isReauthCancelled(failure)) return;
    setConfirmError(moneyMapErrorMessage(failure, t));
    refresh(queryClient);
  };
  const remove = useMutation({
    mutationFn: () => withReauth(() => moneyMapApi.removeContact(contact.id, contact.version)),
    onSuccess: () => {
      setConfirmRemove(false);
      toast.show({ tone: 'success', title: t('moneyMap.contacts.removed') });
      refresh(queryClient);
    },
    onError: onConfirmError,
  });
  const share = useMutation({
    mutationFn: () => withReauth(() => moneyMapApi.share(contact.id)),
    onSuccess: () => {
      setConfirmShare(false);
      toast.show({ tone: 'success', title: t('moneyMap.contacts.sharedToast') });
      refresh(queryClient);
    },
    onError: onConfirmError,
  });
  const unshare = useMutation({
    mutationFn: () => moneyMapApi.unshare(contact.id),
    onSuccess: () => {
      setError(null);
      toast.show({ tone: 'success', title: t('moneyMap.contacts.unsharedToast') });
      refresh(queryClient);
    },
    onError,
  });
  const invited = parseTimestamp(contact.invited_at);
  const responded = parseTimestamp(contact.responded_at);
  const manual = contact.share?.kind === 'manual';
  const sharedAt = parseTimestamp(contact.share?.taken_at);
  return (
    <li className="space-y-2 py-4">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="font-semibold text-fg">{contact.display_name}</h3>
        {contact.status === 'accepted' ? (
          <StatusBadge tone="success" icon="check-circle">
            {t('moneyMap.contacts.status.accepted')}
          </StatusBadge>
        ) : (
          <StatusBadge tone="info" icon="clock">
            {t('moneyMap.contacts.status.invited')}
          </StatusBadge>
        )}
        {contact.share ? (
          <StatusBadge tone="warning" icon="eye">
            {manual ? t('moneyMap.contacts.sharedNow') : t('moneyMap.contacts.hasRelease')}
          </StatusBadge>
        ) : null}
      </div>
      <p className="text-sm text-fg-muted">
        {contact.status === 'accepted' && responded
          ? t('moneyMap.contacts.acceptedOn', { date: formatDate(responded, formatLocale) })
          : invited
            ? t('moneyMap.contacts.invitedOn', { date: formatDate(invited, formatLocale) })
            : null}
      </p>
      {contact.share && sharedAt ? (
        <p className="text-sm text-fg-muted">
          {manual
            ? t('moneyMap.contacts.sharedOn', { date: formatDate(sharedAt, formatLocale) })
            : t('moneyMap.contacts.releasedOn', { date: formatDate(sharedAt, formatLocale) })}
        </p>
      ) : null}
      <p className="text-sm text-fg">
        {t('moneyMap.contacts.canSee', {
          sections: contact.sections.map((key) => t(sectionLabel[key])).join(', '),
        })}
      </p>
      <FormAlert message={error} />
      <div className="flex flex-wrap gap-2">
        <ButtonLink
          to={moneyMapPreviewPath(contact.id)}
          variant="secondary"
          size="sm"
          aria-label={t('moneyMap.contacts.previewNamed', { name: contact.display_name })}
        >
          {t('moneyMap.contacts.preview')}
        </ButtonLink>
        <Button
          variant="secondary"
          size="sm"
          onClick={() => {
            setError(null);
            setEditing(true);
          }}
        >
          {t('moneyMap.contacts.edit')}
        </Button>
        {contact.status === 'accepted' ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setConfirmError(null);
              setConfirmShare(true);
            }}
          >
            {manual ? t('moneyMap.contacts.shareAgain') : t('moneyMap.contacts.shareNow')}
          </Button>
        ) : null}
        {manual ? (
          <Button
            variant="secondary"
            size="sm"
            loading={unshare.isPending}
            onClick={() => {
              unshare.mutate();
            }}
          >
            {t('moneyMap.contacts.stopSharing')}
          </Button>
        ) : null}
        <Button
          variant="danger"
          size="sm"
          onClick={() => {
            setConfirmError(null);
            setConfirmRemove(true);
          }}
        >
          {t('moneyMap.contacts.remove')}
        </Button>
      </div>
      {editing ? (
        <EditSectionsDialog
          contact={contact}
          onClose={() => {
            setEditing(false);
          }}
          onConflict={(message) => {
            setEditing(false);
            setError(message);
          }}
        />
      ) : null}
      <ConfirmDialog
        open={confirmShare}
        onOpenChange={setConfirmShare}
        tone="primary"
        title={t('moneyMap.contacts.shareTitle', { name: contact.display_name })}
        description={t('moneyMap.contacts.shareBody')}
        confirmLabel={t('moneyMap.contacts.shareNow')}
        pending={share.isPending}
        error={confirmShare ? confirmError : null}
        onConfirm={() => {
          share.mutate();
        }}
      />
      <ConfirmDialog
        open={confirmRemove}
        onOpenChange={setConfirmRemove}
        title={t('moneyMap.contacts.removeTitle', { name: contact.display_name })}
        description={
          switchesMode ? (
            <>
              <p>{t('moneyMap.contacts.removeBody')}</p>
              <p className="mt-2">{t('moneyMap.contacts.removeSwitchesMode')}</p>
            </>
          ) : (
            t('moneyMap.contacts.removeBody')
          )
        }
        confirmLabel={t('moneyMap.contacts.remove')}
        pending={remove.isPending}
        error={confirmRemove ? confirmError : null}
        onConfirm={() => {
          remove.mutate();
        }}
      />
    </li>
  );
}

/** Trusted contacts: 1–3 friends, with the sections each can see. */
export function ContactsCard({ home }: { home: MoneyMapHome }) {
  const t = useT();
  const [adding, setAdding] = useState(false);
  const full = home.contacts.length >= MAX_CONTACTS;
  return (
    <Card
      title={t('moneyMap.contacts.title')}
      description={t('moneyMap.contacts.description')}
      actions={
        <Button
          size="sm"
          disabled={full}
          onClick={() => {
            setAdding(true);
          }}
        >
          {t('moneyMap.contacts.addAction')}
        </Button>
      }
    >
      {full ? <p className="text-sm text-fg-muted">{t('moneyMap.contacts.full')}</p> : null}
      {home.contacts.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('moneyMap.contacts.empty')}</p>
      ) : (
        <ul className="divide-y divide-line">
          {home.contacts.map((contact) => (
            <ContactRow
              key={contact.id}
              contact={contact}
              switchesMode={removalSwitchesMode(home, contact)}
            />
          ))}
        </ul>
      )}
      {adding ? (
        <AddContactDialog open={adding} onOpenChange={setAdding} existing={home.contacts} />
      ) : null}
    </Card>
  );
}
