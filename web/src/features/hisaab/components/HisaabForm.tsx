import { useState } from 'react';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { type HisaabFormValues, HELPER_DAYS, SUPPLY_DAYS, checkHisaabForm } from '../form';
import {
  HELPER_ROLES,
  SUPPLY_ROLES,
  UNITS,
  WEEKDAYS,
  roleLabel,
  unitLabel,
  weekdayShort,
} from '../labels';
import type { HisaabKind, HisaabRole, HisaabUnit } from '../types';

export type HisaabFormErrors = Partial<Record<string, string>>;

/** Server field names → the form's own. */
const serverField: Readonly<Record<string, keyof HisaabFormValues>> = {
  kind: 'kind',
  role: 'role',
  label: 'label',
  currency: 'currency',
  pay_basis: 'payBasis',
  rate: 'rate',
  unit: 'unit',
  default_quantity: 'defaultQuantity',
  work_days: 'workDays',
  paid_leaves_per_month: 'paidLeaves',
  deduct_absences: 'deductAbsences',
  start_on: 'startOn',
  end_on: 'endOn',
  notes: 'notes',
};

/**
 * The helper or supply form (one column, labels above fields). When
 * editing, the kind, currency, pay basis and rate are fixed: a raise or a
 * new price is set from a date on the item's page, so earlier months keep
 * the rate they had.
 */
export function HisaabForm({
  initial,
  editing,
  submitLabel,
  cancelTo,
  pending,
  formError,
  serverErrors,
  onSubmit,
}: {
  initial: HisaabFormValues;
  editing: boolean;
  submitLabel: string;
  cancelTo: string;
  pending: boolean;
  formError: string | null;
  serverErrors: HisaabFormErrors;
  onSubmit: (values: HisaabFormValues) => void;
}) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<HisaabFormErrors>({});
  const fromServer: HisaabFormErrors = {};
  for (const [field, message] of Object.entries(serverErrors)) {
    fromServer[serverField[field] ?? field] = message;
  }
  const shown: HisaabFormErrors = { ...fromServer, ...errors };
  const set = <K extends keyof HisaabFormValues>(key: K, value: HisaabFormValues[K]) => {
    setValues((current) => ({ ...current, [key]: value }));
    setErrors((current) => ({ ...current, [key]: undefined }));
  };
  const helper = values.kind === 'helper';
  const monthly = helper && values.payBasis === 'monthly';
  const roles = helper ? HELPER_ROLES : SUPPLY_ROLES;
  const rateLabel = !helper
    ? t('hisaab.form.ratePerUnit', { unit: t(unitLabel[values.unit]) })
    : monthly
      ? t('hisaab.form.rateMonthly')
      : t('hisaab.form.rateDaily');

  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        const problems = checkHisaabForm(values, editing);
        const next: HisaabFormErrors = {};
        if (problems.has('label')) next.label = t('hisaab.form.labelRequired');
        if (problems.has('rate')) next.rate = t('hisaab.form.rateRequired');
        if (problems.has('defaultQuantity'))
          next.defaultQuantity = t('hisaab.errors.invalid_quantity');
        if (problems.has('workDays')) next.workDays = t('hisaab.form.workDaysRequired');
        if (problems.has('paidLeaves')) next.paidLeaves = t('hisaab.form.paidLeavesInvalid');
        if (problems.has('startOn')) next.startOn = t('hisaab.form.startRequired');
        if (problems.has('endOn')) next.endOn = t('hisaab.form.endBeforeStart');
        setErrors(next);
        if (Object.keys(next).length > 0) return;
        onSubmit(values);
      }}
    >
      <Card className="space-y-5">
        {formError ? <FormAlert message={formError} /> : null}
        {editing ? null : (
          <RadioGroup
            legend={t('hisaab.form.kind')}
            variant="cards"
            value={values.kind}
            onChange={(kind: HisaabKind) => {
              setValues((current) => ({
                ...current,
                kind,
                role: kind === 'helper' ? 'maid' : 'milk',
                workDays: kind === 'helper' ? HELPER_DAYS : SUPPLY_DAYS,
              }));
            }}
            options={[
              {
                value: 'helper',
                label: t('hisaab.kind.helper'),
                description: t('hisaab.kind.helperHelp'),
              },
              {
                value: 'supply',
                label: t('hisaab.kind.supply'),
                description: t('hisaab.kind.supplyHelp'),
              },
            ]}
          />
        )}
        <Select
          label={helper ? t('hisaab.form.roleHelper') : t('hisaab.form.roleSupply')}
          value={values.role}
          options={roles.map((role) => ({ value: role, label: t(roleLabel[role]) }))}
          error={shown.role}
          onChange={(event) => {
            set('role', event.target.value as HisaabRole);
          }}
        />
        <TextField
          label={t('hisaab.form.label')}
          help={helper ? t('hisaab.form.labelHelpHelper') : t('hisaab.form.labelHelpSupply')}
          value={values.label}
          maxLength={80}
          error={shown.label}
          onChange={(event) => {
            set('label', event.target.value);
          }}
        />
        {helper && !editing ? (
          <RadioGroup
            legend={t('hisaab.form.payBasis')}
            value={values.payBasis}
            onChange={(basis: 'monthly' | 'per_day') => {
              set('payBasis', basis);
            }}
            options={[
              { value: 'monthly', label: t('hisaab.basis.monthly') },
              { value: 'per_day', label: t('hisaab.basis.per_day') },
            ]}
          />
        ) : null}
        {helper ? null : (
          <div className="grid gap-5 sm:grid-cols-2">
            <Select
              label={t('hisaab.form.unit')}
              value={values.unit}
              options={UNITS.map((unit) => ({ value: unit, label: t(unitLabel[unit]) }))}
              error={shown.unit}
              onChange={(event) => {
                set('unit', event.target.value as HisaabUnit);
              }}
            />
            <TextField
              label={t('hisaab.form.defaultQuantity')}
              help={t('hisaab.form.defaultQuantityHelp')}
              inputMode="decimal"
              value={values.defaultQuantity}
              error={shown.defaultQuantity}
              onChange={(event) => {
                set('defaultQuantity', event.target.value);
              }}
            />
          </div>
        )}
        <div className="grid gap-5 sm:grid-cols-2">
          <Select
            label={t('hisaab.form.currency')}
            value={values.currency}
            disabled={editing}
            options={currencyOptions(currencies.data, formatLocale)}
            error={shown.currency}
            onChange={(event) => {
              set('currency', event.target.value);
            }}
          />
          {editing ? null : (
            <MoneyField
              label={rateLabel}
              currency={values.currency}
              value={values.rate}
              error={shown.rate}
              onChange={(event) => {
                set('rate', event.target.value);
              }}
            />
          )}
        </div>
        {editing ? (
          <p className="text-sm text-fg-muted">{t('hisaab.form.rateOnItemPage')}</p>
        ) : null}
        <fieldset>
          <legend className="mb-2 text-sm font-medium text-fg">
            {helper ? t('hisaab.form.workDays') : t('hisaab.form.deliveryDays')}
          </legend>
          <div className="flex flex-wrap gap-x-4 gap-y-2">
            {WEEKDAYS.map((day) => (
              <Checkbox
                key={day}
                label={t(weekdayShort[day] ?? 'hisaab.weekday.1')}
                checked={values.workDays.includes(day)}
                onChange={(event) => {
                  set(
                    'workDays',
                    event.target.checked
                      ? [...values.workDays, day]
                      : values.workDays.filter((d) => d !== day),
                  );
                }}
              />
            ))}
          </div>
          {shown.workDays ? (
            <p role="alert" className="mt-1 text-sm font-medium text-danger">
              {shown.workDays}
            </p>
          ) : null}
        </fieldset>
        {monthly ? (
          <>
            <Checkbox
              label={t('hisaab.form.deductAbsences')}
              description={t('hisaab.form.deductAbsencesHelp')}
              checked={values.deductAbsences}
              onChange={(event) => {
                set('deductAbsences', event.target.checked);
              }}
            />
            {values.deductAbsences ? (
              <TextField
                label={t('hisaab.form.paidLeaves')}
                help={t('hisaab.form.paidLeavesHelp')}
                inputMode="numeric"
                value={values.paidLeaves}
                error={shown.paidLeaves}
                onChange={(event) => {
                  set('paidLeaves', event.target.value);
                }}
              />
            ) : null}
          </>
        ) : null}
        <div className="grid gap-5 sm:grid-cols-2">
          <TextField
            type="date"
            label={t('hisaab.form.startOn')}
            value={values.startOn}
            error={shown.startOn}
            onChange={(event) => {
              set('startOn', event.target.value);
            }}
          />
          <TextField
            type="date"
            label={t('hisaab.form.endOn')}
            help={t('hisaab.form.endOnHelp')}
            optional
            value={values.endOn}
            error={shown.endOn}
            onChange={(event) => {
              set('endOn', event.target.value);
            }}
          />
        </div>
        <TextArea
          label={t('hisaab.form.notes')}
          optional
          value={values.notes}
          maxLength={500}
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
