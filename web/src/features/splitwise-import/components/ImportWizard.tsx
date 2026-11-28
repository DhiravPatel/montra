import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { useAnnounce } from '@/shared/accessibility/AnnouncerContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useT } from '@/shared/i18n/I18nContext';
import { useSplitwiseImport } from '../api';
import { isStaleError, splitwiseErrorMessage } from '../errors';
import type { GroupDetail, SplitwiseBatch, SplitwiseUpdate } from '../types';
import { useImportAction, useUpdateImport } from '../useImportAction';
import { BatchResult } from './BatchResult';
import { MappingStep } from './MappingStep';
import { PreviewStep } from './PreviewStep';
import { RatesStep } from './RatesStep';
import { StepIndicator, type WizardStep } from './StepIndicator';

type Step = 'members' | 'rates' | 'preview';

/** Mapping, rates (when needed) and preview of a draft, then confirm. */
function DraftWizard({
  group,
  batch,
  myId,
  onDiscarded,
}: {
  group: GroupDetail;
  batch: SplitwiseBatch;
  myId: string;
  onDiscarded: () => void;
}) {
  const t = useT();
  const toast = useToast();
  const announce = useAnnounce();
  const [step, setStep] = useState<Step>('members');
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [discarding, setDiscarding] = useState(false);
  const [discardError, setDiscardError] = useState<string | null>(null);
  const update = useUpdateImport(group.id, batch.id);
  const action = useImportAction(group.id);
  const needsRates = batch.rates.length > 0;
  const steps: WizardStep[] = [
    { id: 'upload', label: t('splitwise.steps.upload') },
    { id: 'members', label: t('splitwise.steps.members') },
    ...(needsRates ? [{ id: 'rates', label: t('splitwise.steps.rates') }] : []),
    { id: 'preview', label: t('splitwise.steps.preview') },
  ];

  const go = (next: Step) => {
    setError(null);
    setNotice(null);
    setStep(next);
  };

  const failed = (failure: unknown) => {
    const message = splitwiseErrorMessage(failure, t);
    if (isStaleError(failure)) {
      // The import is reloaded; the form starts again from what the server has now.
      setError(null);
      setNotice(message);
    } else {
      setError(message);
    }
    announce(message, 'assertive');
  };

  const save = (body: Omit<SplitwiseUpdate, 'version'>, next: Step | null) => {
    const empty =
      Object.keys(body.members ?? {}).length === 0 && Object.keys(body.rates ?? {}).length === 0;
    if (empty) {
      if (next) go(next);
      return;
    }
    setError(null);
    setNotice(null);
    update.mutate(
      { ...body, version: batch.version },
      {
        onSuccess: () => {
          if (next) go(next);
        },
        onError: failed,
      },
    );
  };

  const confirm = () => {
    if (action.isPending || batch.blockers.length > 0) return;
    setError(null);
    setNotice(null);
    action.mutate(
      { batchId: batch.id, action: 'confirm', version: batch.version },
      {
        onSuccess: (done) => {
          const message = t('splitwise.confirm.done', { count: done.imported_count });
          toast.show({ tone: 'success', title: message });
          announce(message);
        },
        onError: failed,
      },
    );
  };

  let body;
  if (step === 'members') {
    body = (
      <MappingStep
        // A reloaded import (another admin changed it) starts the form again.
        key={batch.version}
        group={group}
        batch={batch}
        saving={update.isPending}
        error={error}
        onSave={(changes, allMapped) => {
          if (!allMapped) {
            save({ members: changes }, null);
            setError(t('splitwise.members.mapAll'));
            return;
          }
          save({ members: changes }, needsRates ? 'rates' : 'preview');
        }}
      />
    );
  } else if (step === 'rates' && needsRates) {
    body = (
      <RatesStep
        key={batch.version}
        batch={batch}
        saving={update.isPending}
        error={error}
        onBack={() => {
          go('members');
        }}
        onSave={(changes) => {
          save({ rates: changes }, 'preview');
        }}
      />
    );
  } else {
    body = (
      <PreviewStep
        group={group}
        batch={batch}
        myId={myId}
        confirming={action.isPending}
        error={error}
        onBack={() => {
          go(needsRates ? 'rates' : 'members');
        }}
        onConfirm={confirm}
      />
    );
  }

  return (
    <div>
      <div className="mb-4 flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <p className="min-w-0 text-sm text-fg-muted">
          {t('splitwise.wizard.file', { name: batch.file_name || t('splitwise.history.unnamed') })}
        </p>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            setDiscardError(null);
            setDiscarding(true);
          }}
          disabled={action.isPending}
        >
          <Icon name="trash" className="size-4" />
          {t('splitwise.discard.button')}
        </Button>
      </div>
      <StepIndicator steps={steps} current={step === 'rates' && !needsRates ? 'preview' : step} />
      {notice ? (
        <Alert tone="warning" live="polite" className="mb-6" title={t('splitwise.wizard.reloaded')}>
          {notice}
        </Alert>
      ) : null}
      {body}
      <ConfirmDialog
        open={discarding}
        onOpenChange={(next) => {
          if (!action.isPending) setDiscarding(next);
        }}
        title={t('splitwise.discard.title')}
        description={t('splitwise.discard.body')}
        confirmLabel={t('splitwise.discard.confirm')}
        pending={action.isPending}
        error={discardError}
        onConfirm={() => {
          if (action.isPending) return;
          action.mutate(
            { batchId: batch.id, action: 'discard', version: batch.version },
            {
              onSuccess: () => {
                setDiscarding(false);
                toast.show({ tone: 'success', title: t('splitwise.discard.done') });
                onDiscarded();
              },
              onError: (failure) => {
                setDiscardError(splitwiseErrorMessage(failure, t));
              },
            },
          );
        }}
      />
    </div>
  );
}

/**
 * One import: loading, not-found, permission and error states, then the
 * wizard for a draft an admin can continue, or what happened to it.
 */
export function ImportWizard({
  group,
  batchId,
  myId,
  isAdmin,
  onBack,
}: {
  group: GroupDetail;
  batchId: string;
  myId: string;
  isAdmin: boolean;
  onBack: () => void;
}) {
  const t = useT();
  const query = useSplitwiseImport(group.id, batchId);

  if (query.isPending) {
    return (
      <LoadingState label={t('splitwise.wizard.loading')}>
        <div className="space-y-4" aria-hidden="true">
          <Skeleton className="h-10 w-2/3" />
          <Skeleton className="h-64 w-full" />
        </div>
      </LoadingState>
    );
  }
  if (query.isError || query.data.group_id !== group.id) {
    if (query.isError && hasErrorCode(query.error, 'FORBIDDEN')) {
      return <PermissionDenied titleAs="h2" />;
    }
    if (!query.isError || hasErrorCode(query.error, 'NOT_FOUND')) {
      return (
        <EmptyState
          titleAs="h2"
          icon="file"
          title={t('splitwise.wizard.notFound')}
          description={t('splitwise.wizard.notFoundBody')}
          action={<Button onClick={onBack}>{t('splitwise.backToHistory')}</Button>}
        />
      );
    }
    return (
      <ErrorState
        titleAs="h2"
        title={t('splitwise.wizard.error')}
        error={query.error}
        retrying={query.isFetching}
        onRetry={() => {
          void query.refetch();
        }}
      />
    );
  }

  const batch = query.data;
  if (batch.status === 'draft' && isAdmin && group.status === 'active') {
    return <DraftWizard group={group} batch={batch} myId={myId} onDiscarded={onBack} />;
  }
  return <BatchResult group={group} batch={batch} myId={myId} isAdmin={isAdmin} />;
}
