import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Dialog } from '@/shared/components/Dialog';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextArea } from '@/shared/components/TextArea';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { moneyMapSnapshotPath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDate, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { moneyMapApi, useTrusted } from '../api';
import { Disclaimer } from '../components/Disclaimer';
import { MoneyMapNav } from '../components/MoneyMapNav';
import { moneyMapErrorMessage, moneyMapFieldErrors } from '../errors';
import { moneyMapKeys } from '../keys';
import { trustedStateLabel } from '../labels';
import type { MoneyMapTrustedPerson } from '../types';

function RequestDialog({
  person,
  onClose,
}: {
  person: MoneyMapTrustedPerson;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const toast = useToast();
  const [note, setNote] = useState('');
  const [noteError, setNoteError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const [key] = useState(newIdempotencyKey);
  const request = useMutation({
    mutationFn: () => moneyMapApi.request(person.contact_id ?? '', note.trim(), key),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: moneyMapKeys.trusted() });
      toast.show({ tone: 'success', title: t('moneyMap.trusted.requested') });
      onClose();
    },
    onError: (failure) => {
      setNoteError(moneyMapFieldErrors(failure, t).note);
      setError(moneyMapErrorMessage(failure, t));
      void queryClient.invalidateQueries({ queryKey: moneyMapKeys.trusted() });
    },
  });
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t('moneyMap.trusted.requestTitle', { name: person.owner_name })}
      description={t('moneyMap.trusted.requestHelp')}
      busy={request.isPending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          request.mutate();
        }}
      >
        <FormAlert message={error} />
        <TextArea
          label={t('moneyMap.trusted.note')}
          optional
          help={t('moneyMap.entry.secretHint')}
          maxLength={500}
          value={note}
          error={noteError}
          onChange={(event) => {
            setNote(event.target.value);
          }}
        />
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={request.isPending}>
            {t('moneyMap.trusted.request')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function PersonCard({ person }: { person: MoneyMapTrustedPerson }) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const toast = useToast();
  const [requesting, setRequesting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const answer = useMutation({
    mutationFn: (accept: boolean) =>
      accept
        ? moneyMapApi.accept(person.contact_id ?? '', person.version)
        : moneyMapApi.decline(person.contact_id ?? '', person.version),
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: moneyMapKeys.trusted() });
    },
    onSuccess: (_answer, accept) => {
      setError(null);
      toast.show({
        tone: 'success',
        title: accept ? t('moneyMap.trusted.accepted') : t('moneyMap.trusted.declined'),
      });
    },
    onError: (failure) => {
      // A stale invitation (VERSION_CONFLICT) is reloaded by onSettled and said here.
      setError(moneyMapErrorMessage(failure, t));
    },
  });
  const blocked = parseTimestamp(person.request_blocked_until);
  const snapshotAt = parseTimestamp(person.snapshot_at);
  return (
    <li className="space-y-2 py-4">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="font-semibold text-fg">{person.owner_name}</h2>
        <StatusBadge tone={person.state === 'released' ? 'warning' : 'neutral'}>
          {t(trustedStateLabel[person.state])}
        </StatusBadge>
      </div>
      <FormAlert message={error} />
      {person.status === 'invited' ? (
        <div className="space-y-2">
          <p className="text-sm text-fg">
            {t('moneyMap.trusted.invited', { name: person.owner_name })}
          </p>
          <p className="text-sm text-fg-muted">{t('moneyMap.trusted.explainer')}</p>
          <div className="flex gap-2">
            <Button
              size="sm"
              loading={answer.isPending && answer.variables}
              onClick={() => {
                answer.mutate(true);
              }}
            >
              {t('moneyMap.trusted.accept')}
            </Button>
            <Button
              size="sm"
              variant="secondary"
              loading={answer.isPending && !answer.variables}
              onClick={() => {
                answer.mutate(false);
              }}
            >
              {t('moneyMap.trusted.decline')}
            </Button>
          </div>
        </div>
      ) : null}
      {person.status === 'accepted' && person.state === 'nothing_visible' && !blocked ? (
        <p className="text-sm text-fg-muted">
          {t('moneyMap.trusted.nothingVisible', { name: person.owner_name })}
        </p>
      ) : null}
      {/* A denied request blocks asking again for 30 days, whatever the state now. */}
      {blocked && person.state !== 'released' ? (
        <p className="text-sm text-fg-muted">
          {t('moneyMap.trusted.blocked', { date: formatDate(blocked, formatLocale) })}
        </p>
      ) : null}
      {person.state === 'can_request' ? (
        <div className="space-y-2">
          <p className="text-sm text-fg">
            {t('moneyMap.trusted.canRequest', { name: person.owner_name })}
          </p>
          <Button
            size="sm"
            onClick={() => {
              setRequesting(true);
            }}
          >
            {t('moneyMap.trusted.request')}
          </Button>
        </div>
      ) : null}
      {person.state === 'waiting' ? (
        <p className="text-sm text-fg-muted">
          {person.requested
            ? t('moneyMap.trusted.waitingMine', { name: person.owner_name })
            : t('moneyMap.trusted.waiting', { name: person.owner_name })}
        </p>
      ) : null}
      {person.state === 'released' && person.snapshot_id ? (
        <div className="space-y-2">
          <p className="text-sm text-fg">
            {t('moneyMap.trusted.released', {
              name: person.owner_name,
              date: snapshotAt ? formatDate(snapshotAt, formatLocale) : '',
            })}
          </p>
          <ButtonLink
            to={moneyMapSnapshotPath(person.snapshot_id)}
            size="sm"
            aria-label={t('moneyMap.trusted.openNamed', { name: person.owner_name })}
          >
            {t('moneyMap.trusted.open')}
          </ButtonLink>
        </div>
      ) : null}
      {requesting ? (
        <RequestDialog
          person={person}
          onClose={() => {
            setRequesting(false);
          }}
        />
      ) : null}
    </li>
  );
}

/** "People who trust you" (spec §8.7): each person's state, and their copy once released. */
export function MoneyMapTrustedPage() {
  const { t } = useI18n();
  useDocumentTitle(t('moneyMap.trusted.title'));
  const trusted = useTrusted();
  let content;
  if (trusted.isPending) content = <LoadingState label={t('moneyMap.trusted.loading')} />;
  else if (trusted.isError) {
    content = hasErrorCode(trusted.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('moneyMap.trusted.error')}
        error={trusted.error}
        retrying={trusted.isFetching}
        onRetry={() => {
          void trusted.refetch();
        }}
      />
    );
  } else if (trusted.data.length === 0) {
    content = (
      <EmptyState
        titleAs="h2"
        icon="users"
        title={t('moneyMap.trusted.emptyTitle')}
        description={t('moneyMap.trusted.empty')}
      />
    );
  } else {
    content = (
      <Card>
        <ul className="divide-y divide-line">
          {trusted.data.map((person) => (
            <PersonCard key={person.contact_id ?? person.snapshot_id} person={person} />
          ))}
        </ul>
      </Card>
    );
  }
  return (
    <>
      <PageHeader
        title={t('moneyMap.trusted.title')}
        description={t('moneyMap.trusted.description')}
      />
      <MoneyMapNav />
      <Disclaimer />
      <Alert tone="info" className="mb-6">
        {t('moneyMap.trusted.privacy')}
      </Alert>
      {content}
    </>
  );
}
