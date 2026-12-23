import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { RenewalDocument } from '../types';

/**
 * Record a renewal: the new expiry date (after the current one) and,
 * optionally, the new issue date. The reminders start again for the new date.
 */
export function RenewDialog({
  document,
  open,
  onOpenChange,
  pending,
  error,
  onRenew,
}: {
  document: RenewalDocument;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  pending: boolean;
  error: string | null;
  onRenew: (expiresOn: string, issuedOn: string) => void;
}) {
  const { t, formatLocale } = useI18n();
  const [expiresOn, setExpiresOn] = useState('');
  const [issuedOn, setIssuedOn] = useState('');
  const [fieldError, setFieldError] = useState<string | undefined>();
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('renewals.renew.title')}
      description={t('renewals.renew.body', {
        date: formatLocalDate(document.expires_on, formatLocale),
      })}
      busy={pending}
    >
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          if (!expiresOn) {
            setFieldError(t('renewals.form.expiresRequired'));
            return;
          }
          if (expiresOn <= document.expires_on) {
            setFieldError(t('renewals.renew.mustBeLater'));
            return;
          }
          setFieldError(undefined);
          onRenew(expiresOn, issuedOn);
        }}
      >
        {error ? <FormAlert message={error} /> : null}
        <TextField
          type="date"
          label={t('renewals.renew.newExpiry')}
          value={expiresOn}
          min={document.expires_on}
          error={fieldError}
          onChange={(event) => {
            setExpiresOn(event.target.value);
            setFieldError(undefined);
          }}
        />
        <TextField
          type="date"
          label={t('renewals.renew.newIssued')}
          optional
          value={issuedOn}
          onChange={(event) => {
            setIssuedOn(event.target.value);
          }}
        />
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button
            variant="secondary"
            disabled={pending}
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={pending}>
            {t('renewals.renew.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
