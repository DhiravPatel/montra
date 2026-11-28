import { useMutation } from '@tanstack/react-query';
import { type ChangeEvent, useId, useRef, useState } from 'react';
import { isApiError } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { type FileRecord, filePolicies, uploadFile } from '@/shared/files/upload';
import { fileProblem, fileProblemMessage, uploadErrorMessage } from '@/shared/files/uploadChecks';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';

const PURPOSE = 'insurance_document';

function isLocationRefusal(error: unknown): boolean {
  return isApiError(error) && error.details.some((detail) => detail.code === 'location_metadata');
}

/**
 * Uploads an insurance document (purpose `insurance_document`: a picture or
 * a PDF, private, counted in the storage allowance). Pictures are scaled
 * down and stripped of their metadata in the browser first.
 */
export function DocumentUpload({
  label,
  onUploaded,
  disabled = false,
  error: outerError = null,
}: {
  label: string;
  onUploaded: (file: FileRecord) => void | Promise<void>;
  disabled?: boolean;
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
    event.target.value = '';
    if (!file || upload.isPending) return;
    setError(null);
    const problem = fileProblem(file, PURPOSE);
    if (problem) {
      setError(
        problem === 'type'
          ? t('insurance.document.type')
          : fileProblemMessage(problem, PURPOSE, t, formatLocale),
      );
      return;
    }
    upload.mutate(file, {
      onError: (failure) => {
        setError(
          isLocationRefusal(failure)
            ? t('insurance.document.location')
            : uploadErrorMessage(failure, t, formatLocale),
        );
      },
    });
  };
  return (
    <div className="space-y-2">
      <FormAlert message={error ?? outerError} />
      <div className="flex flex-wrap items-center gap-3">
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
          {upload.isPending ? t('insurance.document.uploading') : ''}
        </span>
      </div>
      <p id={`${inputId}-help`} className="text-sm text-fg-muted">
        {t('insurance.document.help')}
      </p>
    </div>
  );
}
