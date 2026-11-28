import { useMutation } from '@tanstack/react-query';
import { type ChangeEvent, useId, useRef, useState } from 'react';
import { isApiError } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { type FileRecord, filePolicies, uploadFile } from '@/shared/files/upload';
import { fileProblem, fileProblemMessage, uploadErrorMessage } from '@/shared/files/uploadChecks';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';

const PURPOSE = 'tax_proof';

function isLocationRefusal(error: unknown): boolean {
  return isApiError(error) && error.details.some((detail) => detail.code === 'location_metadata');
}

/**
 * Uploads a proof (purpose `tax_proof`: a picture or a PDF, stored
 * privately and counted in the storage allowance). Pictures are scaled down
 * and stripped of their metadata (location included) in the browser first,
 * and the server refuses one that still records where it was taken.
 */
export function ProofUpload({
  label,
  onUploaded,
  onBusyChange,
  disabled = false,
  error: outerError = null,
}: {
  /** Visible button text (also the file input's name). */
  label: string;
  onUploaded: (file: FileRecord) => void | Promise<void>;
  onBusyChange?: (busy: boolean) => void;
  disabled?: boolean;
  /** A failure after the upload (attaching), shown in the same place. */
  error?: string | null;
}) {
  const { t, formatLocale } = useI18n();
  const inputId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const [error, setError] = useState<string | null>(null);
  const upload = useMutation({
    mutationFn: async (file: File) => {
      const record = await uploadFile(file, { purpose: PURPOSE });
      await onUploaded(record);
      return record;
    },
  });

  const onFile = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    // Let the same file be chosen again after a failure.
    event.target.value = '';
    if (!file || upload.isPending) return;
    setError(null);
    const problem = fileProblem(file, PURPOSE);
    if (problem) {
      setError(
        problem === 'type'
          ? t('taxSaver.proof.type')
          : fileProblemMessage(problem, PURPOSE, t, formatLocale),
      );
      return;
    }
    onBusyChange?.(true);
    upload.mutate(file, {
      onError: (failure) => {
        setError(
          isLocationRefusal(failure)
            ? t('taxSaver.errors.location')
            : uploadErrorMessage(failure, t, formatLocale),
        );
      },
      onSettled: () => {
        onBusyChange?.(false);
      },
    });
  };

  return (
    <div className="space-y-2">
      <FormAlert message={error ?? outerError} />
      <div className="flex flex-wrap items-center gap-3">
        {/* The visible button opens this file picker; the input stays out of the tab order. */}
        <input
          ref={inputRef}
          id={inputId}
          type="file"
          accept={filePolicies[PURPOSE].accept}
          className="sr-only"
          tabIndex={-1}
          aria-label={label}
          aria-describedby={`${inputId}-help`}
          disabled={upload.isPending || disabled}
          onChange={onFile}
        />
        <Button
          variant="secondary"
          size="sm"
          loading={upload.isPending}
          disabled={disabled}
          onClick={() => {
            inputRef.current?.click();
          }}
        >
          <Icon name="paperclip" className="size-4" />
          {label}
        </Button>
        <span role="status" className="text-sm text-fg-muted">
          {upload.isPending ? t('taxSaver.proof.uploading') : ''}
        </span>
      </div>
      <p id={`${inputId}-help`} className="text-sm text-fg-muted">
        {t('taxSaver.proof.help')}
      </p>
    </div>
  );
}
