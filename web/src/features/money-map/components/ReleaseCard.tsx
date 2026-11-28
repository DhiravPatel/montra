import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { isReauthCancelled, useReauth } from '@/shared/auth/reauth/ReauthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDate, formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterMapWrite, moneyMapApi } from '../api';
import { moneyMapErrorMessage } from '../errors';
import { stateLabel } from '../labels';
import type { MoneyMapHome, MoneyMapRequest, MoneyMapState } from '../types';

const stateTone: Readonly<Record<MoneyMapState, 'neutral' | 'warning' | 'danger'>> = {
  active_owner: 'neutral',
  check_in_pending: 'warning',
  contact_may_request: 'warning',
  waiting_period: 'danger',
  released: 'warning',
};

function when(value: string | undefined, locale: string): string {
  const date = parseTimestamp(value);
  return date ? formatDate(date, locale) : '';
}

/**
 * Where release stands (spec §8.5): check-ins waiting for "I'm here",
 * requests to deny during the waiting period, and "released" with Revoke.
 */
export function ReleaseCard({ home }: { home: MoneyMapHome }) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const toast = useToast();
  const { withReauth } = useReauth();
  const [confirmRevoke, setConfirmRevoke] = useState(false);
  const [denying, setDenying] = useState<MoneyMapRequest | null>(null);
  const [error, setError] = useState<string | null>(null);
  /** The last failure of the open confirmation (shown inside it). */
  const [confirmError, setConfirmError] = useState<string | null>(null);
  const reload = () => {
    void queryClient.invalidateQueries({ queryKey: ['finance', 'money-map'] });
  };
  const checkIn = useMutation({
    mutationFn: moneyMapApi.checkIn,
    onSuccess: (home) => {
      setError(null);
      afterMapWrite(queryClient, home);
      toast.show({ tone: 'success', title: t('moneyMap.release.checkedIn') });
    },
    onError: (failure) => {
      setError(moneyMapErrorMessage(failure, t));
      reload();
    },
  });
  const onConfirmError = (failure: unknown) => {
    if (isReauthCancelled(failure)) return;
    setConfirmError(moneyMapErrorMessage(failure, t));
    reload();
  };
  const deny = useMutation({
    mutationFn: (requestId: string) => withReauth(() => moneyMapApi.deny(requestId)),
    onSuccess: (home) => {
      setDenying(null);
      setConfirmError(null);
      afterMapWrite(queryClient, home);
      toast.show({ tone: 'success', title: t('moneyMap.release.denied') });
    },
    onError: onConfirmError,
  });
  const revoke = useMutation({
    mutationFn: () => moneyMapApi.revoke(home.version),
    onSuccess: (next) => {
      setConfirmRevoke(false);
      setConfirmError(null);
      afterMapWrite(queryClient, next);
      toast.show({ tone: 'success', title: t('moneyMap.release.revoked') });
    },
    onError: onConfirmError,
  });
  const { release } = home;
  const imHere = (
    <Button
      loading={checkIn.isPending}
      onClick={() => {
        checkIn.mutate();
      }}
    >
      {t('moneyMap.release.imHere')}
    </Button>
  );
  const requests =
    home.pending_requests.length > 0 ? (
      <ul className="mt-3 space-y-3" aria-label={t('moneyMap.release.requestsLabel')}>
        {home.pending_requests.map((request) => {
          const at = parseTimestamp(request.requested_at);
          return (
            <li key={request.id} className="rounded-lg bg-surface-muted p-4">
              <p className="font-semibold text-fg">
                {t('moneyMap.release.requestedBy', {
                  name: request.contact_name,
                  date: at ? formatDateTime(at, formatLocale) : '',
                })}
              </p>
              {request.note ? (
                <p className="mt-1 whitespace-pre-wrap text-sm text-fg-muted">
                  {t('moneyMap.release.note', { note: request.note })}
                </p>
              ) : null}
              <Button
                className="mt-2"
                variant="danger"
                size="sm"
                onClick={() => {
                  setConfirmError(null);
                  setDenying(request);
                }}
              >
                {t('moneyMap.release.deny', { name: request.contact_name })}
              </Button>
            </li>
          );
        })}
      </ul>
    ) : null;

  let content = null;
  switch (release.state) {
    case 'check_in_pending':
      content = (
        <Alert tone="warning" title={t('moneyMap.release.checkInTitle')}>
          <p>{t('moneyMap.release.checkInBody')}</p>
          {requests}
          <div className="mt-3">{imHere}</div>
        </Alert>
      );
      break;
    case 'contact_may_request':
      content = (
        <Alert tone="warning" title={t('moneyMap.release.mayRequestTitle')}>
          <p>{t('moneyMap.release.mayRequestBody')}</p>
          {requests}
          <div className="mt-3">{imHere}</div>
        </Alert>
      );
      break;
    case 'waiting_period':
      content = (
        <Alert tone="danger" title={t('moneyMap.release.waitingTitle')}>
          <p>
            {t('moneyMap.release.waitingBody', {
              date: when(release.waiting_ends_at, formatLocale),
            })}
          </p>
          {requests}
          <div className="mt-3">{imHere}</div>
        </Alert>
      );
      break;
    case 'released':
      content = (
        <Alert
          tone="warning"
          title={t('moneyMap.release.releasedTitle', {
            date: when(release.released_at, formatLocale),
          })}
        >
          <p>{t('moneyMap.release.releasedBody')}</p>
          <Button
            className="mt-3"
            variant="danger"
            onClick={() => {
              setConfirmError(null);
              setConfirmRevoke(true);
            }}
          >
            {t('moneyMap.release.revoke')}
          </Button>
        </Alert>
      );
      break;
    case 'active_owner':
      // A request still open (it is normally answered with the state) can be denied here too.
      content = requests;
      break;
  }
  return (
    <div className="mb-6 space-y-3">
      <p className="flex flex-wrap items-center gap-2 text-sm text-fg">
        <span>{t('moneyMap.release.stateTitle')}</span>
        <StatusBadge tone={stateTone[release.state]}>{t(stateLabel[release.state])}</StatusBadge>
      </p>
      <FormAlert message={error} />
      {content}
      <ConfirmDialog
        open={confirmRevoke}
        onOpenChange={setConfirmRevoke}
        title={t('moneyMap.release.revokeTitle')}
        description={t('moneyMap.release.revokeBody')}
        confirmLabel={t('moneyMap.release.revoke')}
        pending={revoke.isPending}
        error={confirmRevoke ? confirmError : null}
        onConfirm={() => {
          revoke.mutate();
        }}
      />
      <ConfirmDialog
        open={denying !== null}
        onOpenChange={(open) => {
          if (!open) setDenying(null);
        }}
        title={t('moneyMap.release.denyTitle', { name: denying?.contact_name ?? '' })}
        description={t('moneyMap.release.denyBody', { name: denying?.contact_name ?? '' })}
        confirmLabel={t('moneyMap.release.denyConfirm')}
        pending={deny.isPending}
        error={denying ? confirmError : null}
        onConfirm={() => {
          if (denying) deny.mutate(denying.id);
        }}
      />
    </div>
  );
}
