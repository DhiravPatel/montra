import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useProviders } from '@/shared/auth/providers';
import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { sensitiveMutation } from '@/shared/api/mutationOptions';
import { useAuth, useCurrentUser } from '@/shared/auth/AuthContext';
import { isReauthCancelled, useReauth } from '@/shared/auth/reauth/ReauthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useToast } from '@/shared/components/toast/ToastContext';
import { describeError } from '@/shared/i18n/describeError';
import { useT } from '@/shared/i18n/I18nContext';
import { identitiesQueryKey, securityApi } from '../api';

/**
 * Connected accounts (AUTH-014): link Google (recent re-authentication,
 * then Google's consent page) and disconnect it while a password or passkey
 * remains. Hidden entirely when the deployment has no Google credentials
 * and nothing is linked.
 */
export function LinkedAccountsCard() {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const user = useCurrentUser();
  const { refreshUser } = useAuth();
  const { withReauth } = useReauth();
  const providers = useProviders();
  const [error, setError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [leaving, setLeaving] = useState(false);

  const query = useQuery({
    queryKey: identitiesQueryKey,
    queryFn: ({ signal }) => securityApi.listIdentities(signal),
  });
  // Google is the only provider today; the list is keyed by provider.
  const google = query.data?.[0];

  const connect = useMutation({
    ...sensitiveMutation,
    mutationFn: () => withReauth(securityApi.googleLinkStart),
  });
  const disconnect = useMutation({
    ...sensitiveMutation,
    mutationFn: () => withReauth(() => securityApi.unlinkIdentity('google')),
  });

  if (providers.data && !providers.data.google && query.data && !google) return null;

  const startConnect = async () => {
    if (connect.isPending || leaving) return;
    setError(null);
    try {
      const start = await connect.mutateAsync();
      setLeaving(true);
      window.location.assign(start.authorization_url);
    } catch (failure) {
      if (isReauthCancelled(failure)) return;
      setError(
        hasErrorCode(failure, 'NOT_FOUND')
          ? t('auth.google.unavailable')
          : describeError(failure, t),
      );
    }
  };

  const confirmDisconnect = () => {
    if (disconnect.isPending) return;
    setError(null);
    disconnect.mutate(undefined, {
      onSuccess: () => {
        setConfirming(false);
        toast.show({ tone: 'success', title: t('settings.linked.disconnected') });
        void queryClient.invalidateQueries({ queryKey: identitiesQueryKey });
        void refreshUser();
      },
      onError: (failure: unknown) => {
        if (isReauthCancelled(failure)) {
          setConfirming(false);
          return;
        }
        const detail = isApiError(failure) ? failure.details[0]?.code : undefined;
        setError(
          detail === 'last_sign_in_method'
            ? t('settings.linked.lastMethod')
            : describeError(failure, t),
        );
      },
    });
  };

  let content;
  if (query.isPending || providers.isPending) {
    content = <LoadingState label={t('settings.linked.loading')} />;
  } else if (query.isError) {
    content = hasErrorCode(query.error, 'FORBIDDEN') ? (
      <PermissionDenied />
    ) : (
      <ErrorState
        title={t('settings.linked.error')}
        error={query.error}
        retrying={query.isFetching}
        onRetry={() => {
          void query.refetch();
        }}
      />
    );
  } else {
    content = (
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="space-y-1">
          <p className="flex flex-wrap items-center gap-2 font-semibold text-fg">
            {t('settings.linked.google')}
            {google ? (
              <StatusBadge tone="success" icon="check-circle">
                {t('settings.linked.connected')}
              </StatusBadge>
            ) : (
              <StatusBadge tone="neutral">{t('settings.linked.notConnected')}</StatusBadge>
            )}
          </p>
          {google?.email ? (
            <p className="text-sm text-fg-muted">
              {t('settings.linked.connectedAs', { email: google.email })}
            </p>
          ) : null}
        </div>
        {google ? (
          <Button
            variant="secondary"
            size="sm"
            className="self-start"
            onClick={() => {
              setError(null);
              setConfirming(true);
            }}
          >
            {t('settings.linked.disconnect')}
          </Button>
        ) : providers.data?.google ? (
          <Button
            size="sm"
            className="self-start"
            loading={connect.isPending || leaving}
            onClick={() => void startConnect()}
          >
            {t('settings.linked.connect')}
          </Button>
        ) : null}
      </div>
    );
  }

  return (
    <Card title={t('settings.linked.title')} description={t('settings.linked.description')}>
      {error && !confirming ? (
        <Alert tone="danger" live="assertive" className="mb-4">
          {error}
        </Alert>
      ) : null}
      {!user.has_password ? (
        <Alert tone="info" className="mb-4">
          {t('settings.linked.noPassword')}
        </Alert>
      ) : null}
      {content}
      <ConfirmDialog
        open={confirming}
        onOpenChange={(open) => {
          if (!open) setConfirming(false);
        }}
        title={t('settings.linked.disconnect.title')}
        description={t('settings.linked.disconnect.body')}
        confirmLabel={t('settings.linked.disconnect.confirm')}
        onConfirm={confirmDisconnect}
        pending={disconnect.isPending}
        error={confirming ? error : null}
      />
    </Card>
  );
}
