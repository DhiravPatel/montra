import { useMutation } from '@tanstack/react-query';
import { type ChangeEvent, useId, useRef, useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { type FileRecord, filePolicies, uploadFile } from '@/shared/files/upload';
import { fileProblem, fileProblemMessage, uploadErrorMessage } from '@/shared/files/uploadChecks';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { isLocationRefusal } from '../errors';

export type OwnedUploadPurpose = 'owned_item_photo' | 'owned_item_document';

interface UploadButtonProps {
  purpose: OwnedUploadPurpose;
  /** Visible button text (also the file input's name). */
  label: string;
  help: string;
  onUploaded: (file: FileRecord) => void | Promise<void>;
  /** Reports an upload in progress (forms wait for it). */
  onBusyChange?: (busy: boolean) => void;
  disabled?: boolean;
}

/**
 * Uploads a photo (`owned_item_photo`) or a paper (`owned_item_document`:
 * invoice, warranty card, job card; image or PDF). Pictures are scaled down
 * and stripped of their metadata (location included) in the browser first,
 * and the server refuses one that still carries a location.
 */
export function UploadButton({
  purpose,
  label,
  help,
  onUploaded,
  onBusyChange,
  disabled = false,
}: UploadButtonProps) {
  const { t, formatLocale } = useI18n();
  const inputId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const [error, setError] = useState<string | null>(null);
  const upload = useMutation({
    mutationFn: async (file: File) => {
      const record = await uploadFile(file, { purpose });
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
    const problem = fileProblem(file, purpose);
    if (problem) {
      setError(
        problem === 'type'
          ? t(
              purpose === 'owned_item_photo'
                ? 'thingsIOwn.upload.photoType'
                : 'thingsIOwn.upload.documentType',
            )
          : fileProblemMessage(problem, purpose, t, formatLocale),
      );
      return;
    }
    onBusyChange?.(true);
    upload.mutate(file, {
      onError: (failure) => {
        setError(
          isLocationRefusal(failure)
            ? t('thingsIOwn.errors.location')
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
      <FormAlert message={error} />
      <div className="flex flex-wrap items-center gap-3">
        {/* The visible button opens this file picker; the input stays out of the tab order. */}
        <input
          ref={inputRef}
          id={inputId}
          type="file"
          accept={filePolicies[purpose].accept}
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
          <Icon name={purpose === 'owned_item_photo' ? 'image' : 'paperclip'} className="size-4" />
          {label}
        </Button>
        <span role="status" className="text-sm text-fg-muted">
          {upload.isPending ? t('thingsIOwn.upload.uploading') : ''}
        </span>
      </div>
      <p id={`${inputId}-help`} className="text-sm text-fg-muted">
        {help}
      </p>
    </div>
  );
}
