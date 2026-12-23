import { useState } from 'react';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { type RenewalFormValues, checkForm, last4Input } from '../form';
import { DOCUMENT_KINDS, REMIND_CHOICES, kindLabel } from '../labels';
import type { DocumentKind, RemindDays } from '../types';

export type RenewalFormErrors = Partial<Record<string, string>>;

/** Server field names → the form's own. */
const serverField: Readonly<Record<string, keyof RenewalFormValues>> = {
  kind: 'kind',
  label: 'label',
  holder_label: 'holder',
  ref_last4: 'ref',
  issued_on: 'issuedOn',
  expires_on: 'expiresOn',
  remind_days_before: 'remindDays',
  renewal_note: 'renewalNote',
  notes: 'notes',
};

/**
 * The document form (one column, labels above fields). Labels only: Montra
 * never stores a document number or a file, so the number field keeps at
 * most its last 4 characters.
 */
export function RenewalForm({
  initial,
  submitLabel,
  cancelTo,
  pending,
  formError,
  serverErrors,
  onSubmit,
}: {
  initial: RenewalFormValues;
  submitLabel: string;
  cancelTo: string;
  pending: boolean;
  formError: string | null;
  serverErrors: RenewalFormErrors;
  onSubmit: (values: RenewalFormValues) => void;
}) {
  const { t } = useI18n();
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<RenewalFormErrors>({});
  const fromServer: RenewalFormErrors = {};
  for (const [field, message] of Object.entries(serverErrors)) {
    fromServer[serverField[field] ?? field] = message;
  }
  const shown: RenewalFormErrors = { ...fromServer, ...errors };
  const set = <K extends keyof RenewalFormValues>(key: K, value: RenewalFormValues[K]) => {
    setValues((current) => ({ ...current, [key]: value }));
    setErrors((current) => ({ ...current, [key]: undefined }));
  };

  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        const problems = checkForm(values);
        const next: RenewalFormErrors = {};
        if (problems.label) next.label = t('renewals.form.labelRequired');
        if (problems.expiresOn) next.expiresOn = t('renewals.form.expiresRequired');
        if (problems.issuedOn) next.issuedOn = t('renewals.form.issuedAfter');
        setErrors(next);
        if (Object.keys(next).length > 0) return;
        onSubmit(values);
      }}
    >
      <Card className="space-y-5">
        {formError ? <FormAlert message={formError} /> : null}
        <Select
          label={t('renewals.form.kind')}
          value={values.kind}
          options={DOCUMENT_KINDS.map((kind) => ({ value: kind, label: t(kindLabel[kind]) }))}
          error={shown.kind}
          onChange={(event) => {
            set('kind', event.target.value as DocumentKind);
          }}
        />
        <TextField
          label={t('renewals.form.label')}
          help={t('renewals.form.labelHelp')}
          value={values.label}
          maxLength={120}
          error={shown.label}
          onChange={(event) => {
            set('label', event.target.value);
          }}
        />
        <TextField
          label={t('renewals.form.holder')}
          help={t('renewals.form.holderHelp')}
          optional
          value={values.holder}
          maxLength={80}
          error={shown.holder}
          onChange={(event) => {
            set('holder', event.target.value);
          }}
        />
        <TextField
          label={t('renewals.form.ref')}
          help={t('renewals.form.refHelp')}
          optional
          value={values.ref}
          autoComplete="off"
          inputMode="text"
          error={shown.ref}
          onChange={(event) => {
            set('ref', last4Input(event.target.value));
          }}
        />
        <div className="grid gap-5 sm:grid-cols-2">
          <TextField
            type="date"
            label={t('renewals.form.issuedOn')}
            optional
            value={values.issuedOn}
            error={shown.issuedOn}
            onChange={(event) => {
              set('issuedOn', event.target.value);
            }}
          />
          <TextField
            type="date"
            label={t('renewals.form.expiresOn')}
            value={values.expiresOn}
            error={shown.expiresOn}
            onChange={(event) => {
              set('expiresOn', event.target.value);
            }}
          />
        </div>
        <Select
          label={t('renewals.form.remindDays')}
          help={t('renewals.form.remindDaysHelp')}
          value={String(values.remindDays)}
          options={REMIND_CHOICES.map((days) => ({
            value: String(days),
            label: t('renewals.form.daysBefore', { count: days }),
          }))}
          error={shown.remindDays}
          onChange={(event) => {
            set('remindDays', Number(event.target.value) as RemindDays);
          }}
        />
        <Checkbox
          label={t('renewals.form.remindersOn')}
          description={t('renewals.form.remindersOnHelp')}
          checked={values.remindersOn}
          onChange={(event) => {
            set('remindersOn', event.target.checked);
          }}
        />
        <TextArea
          label={t('renewals.form.renewalNote')}
          help={t('renewals.form.renewalNoteHelp')}
          optional
          value={values.renewalNote}
          maxLength={500}
          rows={2}
          error={shown.renewalNote}
          onChange={(event) => {
            set('renewalNote', event.target.value);
          }}
        />
        <TextArea
          label={t('renewals.form.notes')}
          optional
          value={values.notes}
          maxLength={1000}
          rows={3}
          error={shown.notes}
          onChange={(event) => {
            set('notes', event.target.value);
          }}
        />
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <ButtonLink to={cancelTo} variant="secondary">
            {t('common.cancel')}
          </ButtonLink>
          <Button type="submit" loading={pending}>
            {submitLabel}
          </Button>
        </div>
      </Card>
    </form>
  );
}
