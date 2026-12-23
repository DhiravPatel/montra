import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths, renewalEditPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { renewalsApi, useRenewal } from '../api';
import { BackLink } from '../components/BackLink';
import { RenewDialog } from '../components/RenewDialog';
import { renewalErrorMessage } from '../errors';
import { renewalKeys } from '../keys';
import { daysLeftText, kindLabel, stateLook } from '../labels';
import type { RenewalDocument } from '../types';

type Action = 'renew' | 'archive' | 'restore' | 'delete';

/** One document: its dates, reminders and notes, with renew, archive and delete. */
export function RenewalPage() {
  const { documentId = '' } = useParams();
  const { t } = useI18n();
  const query = useRenewal(documentId);
  useDocumentTitle(query.data?.label ?? t('renewals.title'));
  if (query.isPending) return <LoadingState label={t('renewals.loadingOne')} />;
  if (query.isError) {
    return (
      <>
        <BackLink to={paths.renewals} label={t('renewals.back')} />
        <ErrorState
          title={
            hasErrorCode(query.error, 'NOT_FOUND')
              ? t('renewals.errors.notFound')
              : t('renewals.error')
          }
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }
  return <DocumentDetail document={query.data} />;
}

function DocumentDetail({ document }: { document: RenewalDocument }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [open, setOpen] = useState<Action | null>(null);
  const [error, setError] = useState<string | null>(null);
  const look = stateLook[document.state];

  const done = (saved: RenewalDocument | null, message: string) => {
    if (saved) queryClient.setQueryData(renewalKeys.document(saved.id), saved);
    void queryClient.invalidateQueries({ queryKey: renewalKeys.all });
    // Its date moved on the planning calendar too.
    void queryClient.invalidateQueries({ queryKey: ['finance', 'calendar'] });
    toast.show({ tone: 'success', title: message });
    setOpen(null);
  };
  const failed = (failure: unknown) => {
    setError(renewalErrorMessage(failure, t, formatLocale));
    void queryClient.invalidateQueries({ queryKey: renewalKeys.document(document.id) });
  };
  const action = useMutation({
    mutationFn: async (input: { kind: Action; expiresOn?: string; issuedOn?: string }) => {
      switch (input.kind) {
        case 'renew':
          return renewalsApi.renew(document.id, {
            expires_on: input.expiresOn ?? '',
            ...(input.issuedOn ? { issued_on: input.issuedOn } : {}),
            version: document.version,
          });
        case 'archive':
          return renewalsApi.archive(document.id, document.version);
        case 'restore':
          return renewalsApi.restore(document.id, document.version);
        case 'delete':
          await renewalsApi.remove(document.id, document.version);
          return null;
      }
    },
    onSuccess: (saved, input) => {
      if (input.kind === 'delete') {
        done(null, t('renewals.deleted'));
        void navigate(paths.renewals);
        return;
      }
      done(saved, t(`renewals.done.${input.kind}`));
    },
    onError: failed,
  });
  const openAction = (kind: Action) => {
    setError(null);
    setOpen(kind);
  };
  const close = (next: boolean) => {
    if (!next) setOpen(null);
  };

  return (
    <>
      <BackLink to={paths.renewals} label={t('renewals.back')} />
      <PageHeader
        title={document.label}
        description={t(kindLabel[document.kind])}
        actions={
          <>
            {document.archived ? null : (
              <Button
                onClick={() => {
                  openAction('renew');
                }}
              >
                <Icon name="refresh" className="size-4" />
                {t('renewals.renew.open')}
              </Button>
            )}
            <ButtonLink to={renewalEditPath(document.id)} variant="secondary">
              <Icon name="pencil" className="size-4" />
              {t('renewals.edit')}
            </ButtonLink>
          </>
        }
      />
      {document.state === 'expired' ? (
        <Alert tone="danger" className="mb-6" title={t('renewals.expiredAlert')}>
          {t('renewals.expiredAlertBody')}
        </Alert>
      ) : null}
      <Card>
        <div className="mb-5 flex flex-wrap items-center gap-3">
          <StatusBadge tone={look.tone}>{t(look.label)}</StatusBadge>
          {document.archived ? null : (
            <span className="text-sm font-medium text-fg">
              {daysLeftText(document.days_left, t)}
            </span>
          )}
        </div>
        <Facts>
          <Fact label={t('renewals.fact.expiresOn')}>
            {formatLocalDate(document.expires_on, formatLocale, 'long')}
          </Fact>
          {document.issued_on ? (
            <Fact label={t('renewals.fact.issuedOn')}>
              {formatLocalDate(document.issued_on, formatLocale, 'long')}
            </Fact>
          ) : null}
          {document.holder_label ? (
            <Fact label={t('renewals.fact.holder')}>{document.holder_label}</Fact>
          ) : null}
          {document.ref_last4 ? (
            <Fact label={t('renewals.fact.ref')}>
              {t('renewals.endingIn', { last4: document.ref_last4 })}
            </Fact>
          ) : null}
          <Fact label={t('renewals.fact.reminders')}>
            {document.reminders_on
              ? t('renewals.fact.remindersOn', { count: document.remind_days_before })
              : t('renewals.fact.remindersOff')}
          </Fact>
          {document.last_renewed_on ? (
            <Fact label={t('renewals.fact.lastRenewed')}>
              {formatLocalDate(document.last_renewed_on, formatLocale, 'long')}
            </Fact>
          ) : null}
          {document.renewal_note ? (
            <Fact label={t('renewals.fact.renewalNote')}>{document.renewal_note}</Fact>
          ) : null}
          {document.notes ? <Fact label={t('renewals.fact.notes')}>{document.notes}</Fact> : null}
        </Facts>
      </Card>
      <div className="mt-6 flex flex-wrap gap-3">
        <Button
          variant="secondary"
          onClick={() => {
            openAction(document.archived ? 'restore' : 'archive');
          }}
        >
          <Icon name={document.archived ? 'archive-restore' : 'archive'} className="size-4" />
          {document.archived ? t('renewals.restore.open') : t('renewals.archive.open')}
        </Button>
        <Button
          variant="danger"
          onClick={() => {
            openAction('delete');
          }}
        >
          <Icon name="trash" className="size-4" />
          {t('renewals.delete.open')}
        </Button>
      </div>

      {open === 'renew' ? (
        <RenewDialog
          document={document}
          open
          onOpenChange={close}
          pending={action.isPending}
          error={error}
          onRenew={(expiresOn, issuedOn) => {
            action.mutate({ kind: 'renew', expiresOn, issuedOn });
          }}
        />
      ) : null}
      {(['archive', 'restore', 'delete'] as const).map((kind) => (
        <ConfirmDialog
          key={kind}
          open={open === kind}
          onOpenChange={close}
          tone={kind === 'delete' ? 'danger' : 'primary'}
          title={t(`renewals.${kind}.title`)}
          description={t(`renewals.${kind}.body`)}
          confirmLabel={t(`renewals.${kind}.confirm`)}
          pending={action.isPending}
          error={error}
          onConfirm={() => {
            if (!action.isPending) action.mutate({ kind });
          }}
        />
      ))}
    </>
  );
}
