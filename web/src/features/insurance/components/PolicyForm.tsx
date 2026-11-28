import { useState } from 'react';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useVehicles } from '../api';
import { last4Input } from '../form';
import { FREQUENCIES, POLICY_KINDS, frequencyLabel, policyKindLabel } from '../labels';
import type { Frequency, PolicyKind } from '../types';

/** Everything the form edits, as typed text. */
export interface PolicyFormValues {
  kind: PolicyKind;
  label: string;
  insurer: string;
  ref: string;
  currency: string;
  covered: string;
  nominees: string;
  agentLabel: string;
  agentPhone: string;
  notes: string;
  topUp: string;
  roomRent: string;
  vehicleId: string;
  startOn: string;
  endOn: string;
  cover: string;
  premium: string;
  frequency: Frequency | '';
  dueOn: string;
  graceDays: string;
}

export type PolicyFormErrors = Partial<Record<string, string>>;

interface PolicyFormProps {
  initial: PolicyFormValues;
  /** Editing: the kind and the currency are fixed; the date field is the next premium. */
  editing?: boolean;
  /** An ended policy keeps its terms: only labels and notes change. */
  termsLocked?: boolean;
  submitLabel: string;
  cancelTo: string;
  pending: boolean;
  formError: string | null;
  serverErrors: PolicyFormErrors;
  onSubmit: (values: PolicyFormValues) => void;
}

/**
 * The policy form (one column, labels above fields). Labels only: Montra
 * never stores a full policy number, so the reference keeps at most its last
 * 4 characters; nominees and who is covered are names, the agent's phone
 * the only contact detail.
 */
export function PolicyForm({
  initial,
  editing = false,
  termsLocked = false,
  submitLabel,
  cancelTo,
  pending,
  formError,
  serverErrors,
  onSubmit,
}: PolicyFormProps) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<PolicyFormErrors>({});
  const vehicles = useVehicles(values.kind === 'motor');
  const shown: PolicyFormErrors = { ...serverErrors, ...errors };
  const set = <K extends keyof PolicyFormValues>(key: K, value: PolicyFormValues[K]) => {
    setValues((current) => ({ ...current, [key]: value }));
    setErrors((current) => ({ ...current, [key]: undefined }));
  };
  const submit = (event: { preventDefault: () => void }) => {
    event.preventDefault();
    const next: PolicyFormErrors = {};
    if (!values.label.trim()) next.label = t('insurance.form.labelRequired');
    if (!values.startOn) next.start_on = t('insurance.form.startRequired');
    if (values.endOn && values.startOn && values.endOn < values.startOn) {
      next.end_on = t('insurance.form.endBeforeStart');
    }
    if (values.premium.trim() && !values.frequency) {
      next.frequency = t('insurance.form.frequencyRequired');
    }
    if (!values.premium.trim() && values.frequency && !termsLocked) {
      next.premium = t('insurance.form.premiumRequired');
    }
    const grace = values.graceDays.trim();
    if (grace && (!/^\d+$/.test(grace) || Number(grace) > 365)) {
      next.grace_days = t('insurance.form.graceRange');
    }
    setErrors(next);
    if (Object.values(next).some(Boolean)) return;
    onSubmit(values);
  };
  return (
    <form noValidate onSubmit={submit} className="space-y-6">
      <FormAlert message={formError} />
      <Card title={t('insurance.form.policy')}>
        <div className="grid gap-4 sm:grid-cols-2">
          <Select
            label={t('insurance.field.kind')}
            value={values.kind}
            disabled={editing}
            help={editing ? t('insurance.form.kindFixed') : undefined}
            onChange={(event) => {
              set('kind', event.target.value as PolicyKind);
            }}
            options={POLICY_KINDS.map((kind) => ({ value: kind, label: t(policyKindLabel[kind]) }))}
          />
          <TextField
            label={t('insurance.field.label')}
            help={t('insurance.field.labelHelp')}
            value={values.label}
            maxLength={120}
            error={shown.label}
            onChange={(event) => {
              set('label', event.target.value);
            }}
          />
          <TextField
            label={t('insurance.field.insurer')}
            optional
            value={values.insurer}
            maxLength={120}
            error={shown.insurer_label}
            onChange={(event) => {
              set('insurer', event.target.value);
            }}
          />
          <TextField
            label={t('insurance.field.ref')}
            help={t('insurance.field.refHelp')}
            optional
            inputMode="text"
            autoComplete="off"
            value={values.ref}
            maxLength={4}
            error={shown.ref_last4}
            onChange={(event) => {
              set('ref', last4Input(event.target.value));
            }}
          />
          <Select
            label={t('insurance.field.currency')}
            value={values.currency}
            disabled={editing}
            onChange={(event) => {
              set('currency', event.target.value);
            }}
            options={currencyOptions(currencies.data, formatLocale)}
          />
        </div>
      </Card>

      {termsLocked ? (
        <Card>
          <p className="text-sm text-fg-muted">{t('insurance.form.termsLocked')}</p>
        </Card>
      ) : (
        <Card title={t('insurance.form.term')} description={t('insurance.form.termHelp')}>
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField
              type="date"
              label={t('insurance.field.startOn')}
              value={values.startOn}
              error={shown.start_on}
              onChange={(event) => {
                set('startOn', event.target.value);
              }}
            />
            <TextField
              type="date"
              label={t('insurance.field.endOn')}
              help={t('insurance.field.endOnHelp')}
              optional
              value={values.endOn}
              error={shown.end_on}
              onChange={(event) => {
                set('endOn', event.target.value);
              }}
            />
            <MoneyField
              label={t('insurance.field.cover')}
              help={t('insurance.field.coverHelp')}
              optional
              currency={values.currency}
              value={values.cover}
              error={shown.cover}
              onChange={(event) => {
                set('cover', event.target.value);
              }}
            />
            <MoneyField
              label={t('insurance.field.premium')}
              help={t('insurance.field.premiumHelp')}
              optional
              currency={values.currency}
              value={values.premium}
              error={shown.premium}
              onChange={(event) => {
                set('premium', event.target.value);
              }}
            />
            <Select
              label={t('insurance.field.frequency')}
              optional
              value={values.frequency}
              error={shown.frequency}
              onChange={(event) => {
                set('frequency', event.target.value as Frequency | '');
              }}
              options={[
                { value: '', label: t('insurance.field.noFrequency') },
                ...FREQUENCIES.map((value) => ({ value, label: t(frequencyLabel[value]) })),
              ]}
            />
            <TextField
              type="date"
              label={editing ? t('insurance.field.nextDueOn') : t('insurance.field.firstDueOn')}
              help={
                editing ? t('insurance.field.nextDueOnHelp') : t('insurance.field.firstDueOnHelp')
              }
              optional
              value={values.dueOn}
              error={editing ? shown.next_due_on : shown.first_due_on}
              onChange={(event) => {
                set('dueOn', event.target.value);
              }}
            />
            <TextField
              label={t('insurance.field.graceDays')}
              help={t('insurance.field.graceDaysHelp')}
              inputMode="numeric"
              value={values.graceDays}
              error={shown.grace_days}
              onChange={(event) => {
                set('graceDays', event.target.value);
              }}
            />
          </div>
        </Card>
      )}

      <Card title={t('insurance.form.people')} description={t('insurance.form.peopleHelp')}>
        <div className="grid gap-4 sm:grid-cols-2">
          <TextArea
            label={t('insurance.field.covered')}
            help={t('insurance.field.listHelp')}
            optional
            rows={3}
            value={values.covered}
            error={shown.covered_people}
            onChange={(event) => {
              set('covered', event.target.value);
            }}
          />
          <TextArea
            label={t('insurance.field.nominees')}
            help={t('insurance.field.listHelp')}
            optional
            rows={3}
            value={values.nominees}
            error={shown.nominees}
            onChange={(event) => {
              set('nominees', event.target.value);
            }}
          />
          <TextField
            label={t('insurance.field.agentLabel')}
            help={t('insurance.field.agentLabelHelp')}
            optional
            value={values.agentLabel}
            maxLength={120}
            error={shown.agent_label}
            onChange={(event) => {
              set('agentLabel', event.target.value);
            }}
          />
          <TextField
            type="tel"
            label={t('insurance.field.agentPhone')}
            help={t('insurance.field.agentPhoneHelp')}
            optional
            autoComplete="off"
            value={values.agentPhone}
            maxLength={20}
            error={shown.agent_phone}
            onChange={(event) => {
              set('agentPhone', event.target.value);
            }}
          />
        </div>
      </Card>

      {values.kind === 'health' ? (
        <Card title={t('insurance.form.health')}>
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField
              label={t('insurance.field.topUp')}
              optional
              value={values.topUp}
              maxLength={300}
              error={shown.top_up_note}
              onChange={(event) => {
                set('topUp', event.target.value);
              }}
            />
            <TextField
              label={t('insurance.field.roomRent')}
              optional
              value={values.roomRent}
              maxLength={300}
              error={shown.room_rent_note}
              onChange={(event) => {
                set('roomRent', event.target.value);
              }}
            />
          </div>
        </Card>
      ) : null}

      {values.kind === 'motor' ? (
        <Card title={t('insurance.form.vehicle')}>
          <Select
            label={t('insurance.field.vehicle')}
            help={t('insurance.field.vehicleHelp')}
            optional
            value={values.vehicleId}
            error={shown.owned_item_id}
            onChange={(event) => {
              set('vehicleId', event.target.value);
            }}
            options={[
              { value: '', label: t('insurance.field.noVehicle') },
              ...(vehicles.data ?? []).map((item) => ({ value: item.id, label: item.name })),
              ...(values.vehicleId &&
              !(vehicles.data ?? []).some((item) => item.id === values.vehicleId)
                ? [{ value: values.vehicleId, label: t('insurance.field.vehicleLinked') }]
                : []),
            ]}
          />
        </Card>
      ) : null}

      <Card>
        <TextArea
          label={t('insurance.field.notes')}
          help={t('insurance.field.notesHelp')}
          optional
          rows={3}
          value={values.notes}
          maxLength={1000}
          error={shown.notes}
          onChange={(event) => {
            set('notes', event.target.value);
          }}
        />
      </Card>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" loading={pending}>
          {submitLabel}
        </Button>
        <ButtonLink to={cancelTo} variant="secondary">
          {t('insurance.cancel')}
        </ButtonLink>
      </div>
    </form>
  );
}
