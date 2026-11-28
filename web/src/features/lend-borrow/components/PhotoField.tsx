import { useMutation } from '@tanstack/react-query';
import { type ChangeEvent, useId, useRef, useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { filePolicies, uploadFile } from '@/shared/files/upload';
import { fileProblem, fileProblemMessage, uploadErrorMessage } from '@/shared/files/uploadChecks';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { isLocationRefusal } from '../errors';
import { ItemPhoto } from './ItemPhoto';

interface PhotoFieldProps {
  /** The ready file's id, or '' for no photo. */
  value: string;
  onChange: (fileId: string) => void;
  /** The item's name so far (the preview's text alternative). */
  name: string;
  /** Reports an upload in progress (the form waits for it). */
  onBusyChange?: (busy: boolean) => void;
}

/**
 * Optional photo (purpose `item_loan_photo`). The other person of a shared
 * loan can see it, so the photo is scaled down and stripped of its metadata
 * (location included) in the browser before upload, and the server refuses
 * one that still carries a location.
 */
export function PhotoField({ value, onChange, name, onBusyChange }: PhotoFieldProps) {
  const { t, formatLocale } = useI18n();
  const inputId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const [error, setError] = useState<string | null>(null);
  const upload = useMutation({
    mutationFn: (file: File) => uploadFile(file, { purpose: 'item_loan_photo' }),
  });

  const onFile = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    // Let the same file be chosen again after a failure.
    event.target.value = '';
    if (!file || upload.isPending) return;
    setError(null);
    const problem = fileProblem(file, 'item_loan_photo');
    if (problem) {
      setError(
        problem === 'type'
          ? t('lendBorrow.photo.errorType')
          : fileProblemMessage(problem, 'item_loan_photo', t, formatLocale),
      );
      return;
    }
    onBusyChange?.(true);
    upload.mutate(file, {
      onSuccess: (record) => {
        onChange(record.id);
      },
      onError: (failure) => {
        setError(
          isLocationRefusal(failure)
            ? t('lendBorrow.errors.location_metadata')
            : uploadErrorMessage(failure, t, formatLocale),
        );
      },
      onSettled: () => {
        onBusyChange?.(false);
      },
    });
  };

  return (
    <fieldset className="space-y-3">
      <legend className="text-sm font-medium text-fg">
        {t('lendBorrow.photo.label')}{' '}
        <span className="font-normal text-fg-muted">{t('common.optional')}</span>
      </legend>
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center">
        {value ? <ItemPhoto fileId={value} name={name} className="size-24" /> : null}
        <div className="min-w-0 flex-1 space-y-3">
          <FormAlert message={error} />
          <p id={`${inputId}-help`} className="text-sm text-fg-muted">
            {t('lendBorrow.photo.help')}
          </p>
          <div className="flex flex-wrap items-center gap-3">
            {/* The visible button opens this file picker; the input stays out of the tab order. */}
            <input
              ref={inputRef}
              id={inputId}
              type="file"
              accept={filePolicies.item_loan_photo.accept}
              className="sr-only"
              tabIndex={-1}
              aria-label={t('lendBorrow.photo.choose')}
              aria-describedby={`${inputId}-help`}
              disabled={upload.isPending}
              onChange={onFile}
            />
            <Button
              variant="secondary"
              loading={upload.isPending}
              onClick={() => {
                inputRef.current?.click();
              }}
            >
              <Icon name="image" className="size-4" />
              {value ? t('lendBorrow.photo.change') : t('lendBorrow.photo.add')}
            </Button>
            {value ? (
              <Button
                variant="ghost"
                disabled={upload.isPending}
                onClick={() => {
                  setError(null);
                  onChange('');
                }}
              >
                <Icon name="trash" className="size-4" />
                {t('lendBorrow.photo.remove')}
              </Button>
            ) : null}
          </div>
          <p role="status" className="text-sm text-fg-muted">
            {upload.isPending ? t('lendBorrow.photo.uploading') : ''}
          </p>
        </div>
      </div>
    </fieldset>
  );
}
