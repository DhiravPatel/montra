import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { isApiError } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useAnnounce } from '@/shared/accessibility/AnnouncerContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { Spinner } from '@/shared/components/Spinner';
import { FileTooLargeError, filePolicies, uploadFile } from '@/shared/files/upload';
import { isAbortError, uploadErrorMessage } from '@/shared/files/uploadChecks';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { FileField } from '@/features/imports/components/FileField';
import { splitwiseApi } from '../api';
import { scanPendingWait, splitwiseCode, splitwiseErrorMessage } from '../errors';
import { refreshHistory, splitwiseKeys } from '../keys';
import type { SplitwiseBatch } from '../types';

const POLICY = filePolicies.splitwise_import;
const MAX_MB = Math.round(POLICY.maxBytes / (1024 * 1024));
/** Automatic re-checks while the malware scan runs (then the person retries). */
const MAX_AUTO_RETRIES = 6;

/** Checks before anything is sent (the server re-checks the content). */
function fileProblem(file: File, t: Translate): string | null {
  if (!file.name.toLowerCase().endsWith('.csv')) return t('splitwise.file.type');
  if (file.size === 0) return t('splitwise.file.empty');
  if (file.size > POLICY.maxBytes) return t('splitwise.file.tooLarge', { max: MAX_MB });
  return null;
}

type Phase = 'idle' | 'uploading' | 'reading' | 'waiting';

/**
 * Step 1: upload the Splitwise group export (CSV, private to you) and read
 * it into a draft. The file is checked for malware first; while that runs
 * the screen waits and checks again (Retry-After), without uploading twice.
 */
export function UploadStep({
  groupId,
  onCreated,
  onCancel,
}: {
  groupId: string;
  onCreated: (batch: SplitwiseBatch) => void;
  onCancel: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const announce = useAnnounce();
  const queryClient = useQueryClient();
  const [file, setFile] = useState<File | null>(null);
  const [fileError, setFileError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [phase, setPhase] = useState<Phase>('idle');
  const [uploadedId, setUploadedId] = useState<string | null>(null);
  const controller = useRef<AbortController | null>(null);
  const retryTimer = useRef<number | null>(null);
  const attempts = useRef(0);
  // One key per draft: a retry after a lost answer returns the same draft.
  const idempotency = useIdempotencyKey();

  const clearTimer = () => {
    if (retryTimer.current !== null) window.clearTimeout(retryTimer.current);
    retryTimer.current = null;
  };

  // Leaving the page stops an upload in progress and any pending re-check.
  useEffect(
    () => () => {
      controller.current?.abort();
      if (retryTimer.current !== null) window.clearTimeout(retryTimer.current);
    },
    [],
  );

  const read = async (fileId: string) => {
    setPhase('reading');
    try {
      const batch = await splitwiseApi.create(groupId, fileId, idempotency.key);
      idempotency.renew();
      queryClient.setQueryData(splitwiseKeys.batch(groupId, batch.id), batch);
      void refreshHistory(queryClient, groupId);
      announce(t('splitwise.file.read'));
      onCreated(batch);
    } catch (error) {
      const wait = scanPendingWait(error);
      if (wait !== null) {
        setPhase('waiting');
        if (attempts.current < MAX_AUTO_RETRIES) {
          attempts.current += 1;
          retryTimer.current = window.setTimeout(() => {
            retryTimer.current = null;
            void read(fileId);
          }, wait * 1000);
        }
        return;
      }
      setPhase('idle');
      const code = splitwiseCode(error);
      // A blocked or unreadable file can't be used again: the next try uploads afresh.
      if (
        code === 'file_infected' ||
        code === 'file_scan_failed' ||
        code === 'splitwise_file_invalid'
      ) {
        setUploadedId(null);
      }
      setFormError(splitwiseErrorMessage(error, t));
    }
  };

  const start = async () => {
    if (phase !== 'idle' && phase !== 'waiting') return;
    clearTimer();
    setFormError(null);
    if (uploadedId) {
      attempts.current = 0;
      await read(uploadedId);
      return;
    }
    if (!file) {
      setFileError(t('splitwise.file.required'));
      return;
    }
    const problem = fileProblem(file, t);
    if (problem) {
      setFileError(problem);
      return;
    }
    setFileError(null);
    const abort = new AbortController();
    controller.current = abort;
    setPhase('uploading');
    let record;
    try {
      record = await uploadFile(file, { purpose: 'splitwise_import', signal: abort.signal });
    } catch (error) {
      setPhase('idle');
      if (abort.signal.aborted || isAbortError(error)) {
        setFormError(null);
        announce(t('splitwise.file.cancelled'));
      } else if (isApiError(error) || error instanceof FileTooLargeError) {
        setFormError(uploadErrorMessage(error, t, formatLocale));
      } else {
        setFormError(t('splitwise.file.failed'));
      }
      return;
    } finally {
      controller.current = null;
    }
    setUploadedId(record.id);
    attempts.current = 0;
    await read(record.id);
  };

  const busy = phase === 'uploading' || phase === 'reading';
  const progress =
    phase === 'uploading'
      ? t('splitwise.file.uploading')
      : phase === 'reading'
        ? t('splitwise.file.reading')
        : null;

  return (
    <Card title={t('splitwise.file.title')} description={t('splitwise.file.description')}>
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          void start();
        }}
      >
        <FormAlert message={formError} />
        <ol className="list-decimal space-y-1 ps-5 text-sm text-fg">
          <li>{t('splitwise.file.how1')}</li>
          <li>{t('splitwise.file.how2')}</li>
          <li>{t('splitwise.file.how3')}</li>
        </ol>
        <FileField
          label={t('splitwise.file.label')}
          accept={POLICY.accept}
          help={t('splitwise.file.help', { max: MAX_MB })}
          error={fileError ?? undefined}
          disabled={busy || phase === 'waiting'}
          onChange={(event) => {
            setFile(event.target.files?.[0] ?? null);
            setUploadedId(null);
            setFileError(null);
            setFormError(null);
          }}
        />
        <p className="flex items-start gap-2 text-sm text-fg-muted">
          <Icon name="lock" className="mt-0.5 size-4 shrink-0" />
          <span>{t('splitwise.file.privacy')}</span>
        </p>
        <div role="status" aria-live="polite" className="empty:hidden">
          {progress ? (
            <p className="flex items-center gap-2 text-sm text-fg">
              <Spinner size="sm" />
              {progress}
            </p>
          ) : null}
          {phase === 'waiting' ? (
            <Alert tone="info" title={t('splitwise.file.scanPendingTitle')}>
              {t('splitwise.file.scanPendingBody')}
            </Alert>
          ) : null}
        </div>
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-between">
          {phase === 'uploading' ? (
            <Button
              variant="secondary"
              onClick={() => {
                controller.current?.abort();
              }}
            >
              <Icon name="x" className="size-4" />
              {t('splitwise.file.cancelUpload')}
            </Button>
          ) : (
            <Button
              variant="secondary"
              disabled={busy}
              onClick={() => {
                clearTimer();
                onCancel();
              }}
            >
              <Icon name="arrow-left" className="size-4" />
              {t('splitwise.backToHistory')}
            </Button>
          )}
          <Button type="submit" loading={busy}>
            <Icon name={phase === 'waiting' ? 'refresh' : 'upload'} className="size-4" />
            {phase === 'waiting' ? t('splitwise.file.checkAgain') : t('splitwise.file.submit')}
          </Button>
        </div>
      </form>
    </Card>
  );
}
