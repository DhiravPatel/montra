import { useMutation } from '@tanstack/react-query';
import { type ChangeEvent, useId, useRef, useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { filePolicies, uploadFile } from '@/shared/files/upload';
import { fileProblem, fileProblemMessage, uploadErrorMessage } from '@/shared/files/uploadChecks';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { isLocationRefusal } from '../errors';
import { GiftPhoto } from './GiftPhoto';

/**
 * Optional photo of a gift (purpose `gift_photo`). The register's co-editor
 * can see it, so it is scaled down and stripped of its metadata (location
 * included) before upload, and the server refuses one that still carries a
 * location.
 */
export function PhotoField({
  value,
  onChange,
  name,
  onBusyChange,
}: {
  value: string;
  onChange: (fileId: string) => void;
  name: string;
  onBusyChange?: (busy: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const inputId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const [error, setError] = useState<string | null>(null);
  const upload = useMutation({
    mutationFn: (file: File) => uploadFile(file, { purpose: 'gift_photo' }),
  });
  const onFile = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file || upload.isPending) return;
    setError(null);
    const problem = fileProblem(file, 'gift_photo');
    if (problem) {
      setError(
        problem === 'type'
          ? t('gifts.photo.errorType')
          : fileProblemMessage(problem, 'gift_photo', t, formatLocale),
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
            ? t('gifts.errors.location_metadata')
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
        {t('gifts.photo.label')}{' '}
        <span className="font-normal text-fg-muted">{t('common.optional')}</span>
      </legend>
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center">
        {value ? <GiftPhoto fileId={value} name={name} className="size-20" /> : null}
        <div className="min-w-0 flex-1 space-y-3">
          <FormAlert message={error} />
          <p id={`${inputId}-help`} className="text-sm text-fg-muted">
            {t('gifts.photo.help')}
          </p>
          <div className="flex flex-wrap items-center gap-3">
            <input
              ref={inputRef}
              id={inputId}
              type="file"
              accept={filePolicies.gift_photo.accept}
              className="sr-only"
              tabIndex={-1}
              aria-label={t('gifts.photo.choose')}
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
              {value ? t('gifts.photo.change') : t('gifts.photo.add')}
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
                {t('gifts.photo.remove')}
              </Button>
            ) : null}
          </div>
        </div>
      </div>
    </fieldset>
  );
}
