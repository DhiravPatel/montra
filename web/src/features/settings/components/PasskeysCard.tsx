import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo, useState } from 'react';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import {
  createPasskey,
  isPasskeyError,
  isPasskeySupported,
  type PasskeyCredentialJSON,
} from '@/shared/auth/webauthn';
import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { sensitiveMutation } from '@/shared/api/mutationOptions';
import { useAuth } from '@/shared/auth/AuthContext';
import { isReauthCancelled, useReauth } from '@/shared/auth/reauth/ReauthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { applyServerErrors } from '@/shared/forms/applyServerErrors';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDate, formatRelativeTime, parseTimestamp } from '@/shared/formatting/dates';
import { useNow } from '@/shared/hooks/useNow';
import { describeError } from '@/shared/i18n/describeError';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { type Passkey, passkeysQueryKey, securityApi } from '../api';

function nicknameSchema(t: Translate) {
  return z.object({
    nickname: z
      .string()
      .trim()
      .min(1, { error: t('settings.passkeys.nickname.required') })
      .max(60, { error: t('settings.passkeys.nickname.tooLong') }),
  });
}

interface NicknameValues {
  nickname: string;
}

interface NicknameFormProps {
  initial: string;
  submitLabel: string;
  pendingLabel?: string;
  description?: string;
  onSubmit: (nickname: string) => Promise<void>;
  onCancel: () => void;
  onPendingChange: (pending: boolean) => void;
  /** Maps a failure to a field error (true when handled). */
  onError: (error: unknown, setFieldError: (message: string) => void) => string | null;
}

function NicknameForm({
  initial,
  submitLabel,
  pendingLabel,
  description,
  onSubmit,
  onCancel,
  onPendingChange,
  onError,
}: NicknameFormProps) {
  const t = useT();
  const [formError, setFormError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const schema = useMemo(() => nicknameSchema(t), [t]);
  const form = useForm<NicknameValues, unknown, NicknameValues>({
    resolver: zodResolver(schema),
    defaultValues: { nickname: initial },
  });

  const submit = form.handleSubmit(async (values) => {
    if (pending) return;
    setFormError(null);
    setPending(true);
    onPendingChange(true);
    try {
      await onSubmit(values.nickname);
    } catch (error) {
      if (isReauthCancelled(error)) return;
      const rest = onError(error, (message) => {
        form.setError('nickname', { type: 'server', message }, { shouldFocus: true });
      });
      if (rest) setFormError(rest);
    } finally {
      setPending(false);
      onPendingChange(false);
    }
  });

  return (
    <form onSubmit={submit} noValidate className="space-y-4">
      <FormAlert message={formError} />
      {description ? <p className="text-sm text-fg-muted">{description}</p> : null}
      <TextField
        label={t('settings.passkeys.nickname.label')}
        help={t('settings.passkeys.nickname.help')}
        autoComplete="off"
        maxLength={60}
        error={form.formState.errors.nickname?.message}
        {...form.register('nickname')}
      />
      <div className="flex flex-col-reverse gap-3 pt-2 sm:flex-row sm:justify-end">
        <Button variant="secondary" disabled={pending} onClick={onCancel}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={pending}>
          {pending && pendingLabel ? pendingLabel : submitLabel}
        </Button>
      </div>
    </form>
  );
}

function defaultNickname(): string {
  const ua = navigator.userAgent;
  if (ua.includes('iPhone') || ua.includes('iPad')) return 'iPhone';
  if (ua.includes('Android')) return 'Android phone';
  if (ua.includes('Mac OS')) return 'Mac';
  if (ua.includes('Windows')) return 'Windows PC';
  if (ua.includes('Linux')) return 'Linux computer';
  return 'This device';
}

function PasskeyItem({
  passkey,
  now,
  onRename,
  onRemove,
}: {
  passkey: Passkey;
  now: number;
  onRename: (passkey: Passkey) => void;
  onRemove: (passkey: Passkey) => void;
}) {
  const { t, rich, formatLocale } = useI18n();
  const created = parseTimestamp(passkey.created_at);
  const used = parseTimestamp(passkey.last_used_at);
  return (
    <li className="flex flex-col gap-3 py-4 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:justify-between">
      <div className="flex min-w-0 gap-3">
        <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-muted text-fg-muted">
          <Icon name="shield-check" />
        </span>
        <div className="min-w-0 space-y-0.5">
          <p className="flex flex-wrap items-center gap-2 font-semibold text-fg">
            <span className="break-words">{passkey.nickname}</span>
            <StatusBadge tone={passkey.backup_eligible ? 'info' : 'neutral'}>
              {passkey.backup_eligible
                ? t('settings.passkeys.synced')
                : t('settings.passkeys.deviceBound')}
            </StatusBadge>
          </p>
          <p className="text-sm text-fg-muted">
            {created
              ? rich(
                  'settings.passkeys.added',
                  { time: (text) => <time dateTime={passkey.created_at}>{text}</time> },
                  { when: formatDate(created, formatLocale) },
                )
              : null}
            {' · '}
            {used && passkey.last_used_at
              ? rich(
                  'settings.passkeys.lastUsed',
                  { time: (text) => <time dateTime={passkey.last_used_at}>{text}</time> },
                  { when: formatRelativeTime(used, formatLocale, now) },
                )
              : t('settings.passkeys.neverUsed')}
          </p>
        </div>
      </div>
      <div className="flex flex-wrap gap-2 self-start sm:self-center">
        <Button
          variant="secondary"
          size="sm"
          aria-label={`${t('settings.passkeys.rename')}: ${passkey.nickname}`}
          onClick={() => {
            onRename(passkey);
          }}
        >
          {t('settings.passkeys.rename')}
        </Button>
        <Button
          variant="danger"
          size="sm"
          aria-label={`${t('settings.passkeys.remove')}: ${passkey.nickname}`}
          onClick={() => {
            onRemove(passkey);
          }}
        >
          {t('settings.passkeys.remove')}
        </Button>
      </div>
    </li>
  );
}

/** Passkeys (AUTH-014): add with a nickname, rename, remove, see last use. */
export function PasskeysCard() {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const { refreshUser } = useAuth();
  const { withReauth } = useReauth();
  const now = useNow();
  const [supported] = useState(isPasskeySupported);
  const [adding, setAdding] = useState(false);
  const [renaming, setRenaming] = useState<Passkey | null>(null);
  const [removing, setRemoving] = useState<Passkey | null>(null);
  const [removeError, setRemoveError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const query = useQuery({
    queryKey: passkeysQueryKey,
    queryFn: ({ signal }) => securityApi.listPasskeys(signal),
  });

  const invalidate = async () => {
    await queryClient.invalidateQueries({ queryKey: passkeysQueryKey });
    await refreshUser(); // passkey_count
  };

  const register = useMutation({
    ...sensitiveMutation,
    mutationFn: async (nickname: string) => {
      // Options need recent re-authentication; the browser ceremony runs in
      // between, and the finish call is covered by the same window.
      const { challenge_id, options } = await withReauth(securityApi.passkeyRegistrationOptions);
      const credential: PasskeyCredentialJSON = await createPasskey(options);
      return withReauth(() => securityApi.registerPasskey(challenge_id, credential, nickname));
    },
  });

  const rename = useMutation({
    ...sensitiveMutation,
    mutationFn: ({ id, nickname }: { id: string; nickname: string }) =>
      securityApi.renamePasskey(id, nickname),
  });

  const remove = useMutation({
    ...sensitiveMutation,
    mutationFn: (id: string) => withReauth(() => securityApi.deletePasskey(id)),
  });

  const confirmRemove = () => {
    if (!removing || remove.isPending) return;
    const target = removing;
    setRemoveError(null);
    remove.mutate(target.id, {
      onSuccess: () => {
        setRemoving(null);
        toast.show({
          tone: 'success',
          title: t('settings.passkeys.removed', { name: target.nickname }),
        });
        void invalidate();
      },
      onError: (error: unknown) => {
        if (isReauthCancelled(error)) {
          setRemoving(null);
          return;
        }
        if (hasErrorCode(error, 'NOT_FOUND')) {
          setRemoving(null);
          void invalidate();
          return;
        }
        const detail = isApiError(error) ? error.details[0]?.code : undefined;
        setRemoveError(
          detail === 'last_sign_in_method'
            ? t('settings.passkeys.remove.last')
            : describeError(error, t),
        );
      },
    });
  };

  useEffect(() => {
    if (!adding) register.reset();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [adding]);

  let content;
  if (query.isPending) {
    content = <LoadingState label={t('settings.passkeys.loading')} />;
  } else if (query.isError) {
    content = hasErrorCode(query.error, 'FORBIDDEN') ? (
      <PermissionDenied />
    ) : (
      <ErrorState
        title={t('settings.passkeys.error')}
        error={query.error}
        retrying={query.isFetching}
        onRetry={() => {
          void query.refetch();
        }}
      />
    );
  } else if (query.data.length === 0) {
    content = (
      <EmptyState
        icon="shield-check"
        title={t('settings.passkeys.empty.title')}
        description={t('settings.passkeys.empty.body')}
      />
    );
  } else {
    content = (
      <ul className="divide-y divide-line">
        {query.data.map((passkey) => (
          <PasskeyItem
            key={passkey.id}
            passkey={passkey}
            now={now}
            onRename={setRenaming}
            onRemove={(target) => {
              setRemoveError(null);
              setRemoving(target);
            }}
          />
        ))}
      </ul>
    );
  }

  return (
    <Card
      title={t('settings.passkeys.title')}
      description={t('settings.passkeys.description')}
      actions={
        supported ? (
          <Button
            size="sm"
            onClick={() => {
              setAdding(true);
            }}
          >
            {t('settings.passkeys.add')}
          </Button>
        ) : null
      }
    >
      {supported ? null : (
        <Alert tone="info" className="mb-4">
          {t('settings.passkeys.unsupported')}
        </Alert>
      )}
      {content}

      <Dialog
        open={adding}
        onOpenChange={(open) => {
          if (!open) setAdding(false);
        }}
        busy={busy}
        title={t('settings.passkeys.create.title')}
        description={t('settings.passkeys.create.body')}
      >
        {adding ? (
          <NicknameForm
            initial={defaultNickname()}
            submitLabel={t('settings.passkeys.create.submit')}
            pendingLabel={t('settings.passkeys.create.pending')}
            onPendingChange={setBusy}
            onCancel={() => {
              setAdding(false);
            }}
            onSubmit={async (nickname) => {
              const created = await register.mutateAsync(nickname);
              setAdding(false);
              toast.show({
                tone: 'success',
                title: t('settings.passkeys.created', { name: created.nickname }),
              });
              await invalidate();
            }}
            onError={(error, setFieldError) => {
              if (isPasskeyError(error)) {
                if (error.reason === 'cancelled') return t('settings.passkeys.create.cancelled');
                if (error.reason === 'exists') return t('settings.passkeys.create.exists');
                if (error.reason === 'unsupported') return t('settings.passkeys.unsupported');
                return t('settings.passkeys.create.failed');
              }
              const detail = isApiError(error) ? error.details[0]?.code : undefined;
              if (detail === 'passkey_limit') return t('settings.passkeys.create.limit');
              if (detail === 'passkey_exists') return t('settings.passkeys.create.exists');
              if (hasErrorCode(error, 'MFA_CHALLENGE_EXPIRED'))
                return t('settings.passkeys.create.failed');
              if (hasErrorCode(error, 'VALIDATION_ERROR')) {
                const rest = applyServerErrors(
                  error,
                  (_name, fieldError) => {
                    setFieldError(fieldError.message ?? t('settings.passkeys.nickname.required'));
                  },
                  { nickname: 'nickname' },
                );
                return rest.length > 0 ? rest.join(' ') : null;
              }
              return describeError(error, t);
            }}
          />
        ) : null}
      </Dialog>

      <Dialog
        open={renaming !== null}
        onOpenChange={(open) => {
          if (!open) setRenaming(null);
        }}
        busy={busy}
        title={t('settings.passkeys.rename.title')}
      >
        {renaming ? (
          <NicknameForm
            initial={renaming.nickname}
            submitLabel={t('settings.passkeys.rename.submit')}
            onPendingChange={setBusy}
            onCancel={() => {
              setRenaming(null);
            }}
            onSubmit={async (nickname) => {
              await rename.mutateAsync({ id: renaming.id, nickname });
              setRenaming(null);
              toast.show({ tone: 'success', title: t('settings.passkeys.renamed') });
              await queryClient.invalidateQueries({ queryKey: passkeysQueryKey });
            }}
            onError={(error) => {
              if (hasErrorCode(error, 'NOT_FOUND')) {
                setRenaming(null);
                void invalidate();
                return null;
              }
              return describeError(error, t);
            }}
          />
        ) : null}
      </Dialog>

      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={t('settings.passkeys.remove.title')}
        description={t('settings.passkeys.remove.body', { name: removing?.nickname ?? '' })}
        confirmLabel={t('settings.passkeys.remove.confirm')}
        onConfirm={confirmRemove}
        pending={remove.isPending}
        error={removeError}
      />
    </Card>
  );
}
