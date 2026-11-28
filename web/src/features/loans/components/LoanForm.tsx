import { type SyntheticEvent, useMemo, useState } from 'react';
import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { fieldIssueMessage } from '@/shared/finance/domainErrors';
import { useAccounts } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useLoanPreview } from '../api';
import { loanErrorMessage } from '../errors';
import {
  type LoanFormErrors,
  type LoanFormField,
  type LoanFormValues,
  parseLoanForm,
  serverFieldMap,
  type TenureMode,
} from '../formValues';
import { LOAN_TYPES, loanTypeLabel } from '../labels';
import type { LoanInput, LoanType } from '../types';
import { LiabilityAccountField } from './LiabilityAccountField';
import { PreviewPanel } from './PreviewPanel';

const PREVIEW_DELAY_MS = 400;

interface LoanFormProps {
  initial: LoanFormValues;
  /** Fixed when editing (a loan's currency cannot change). */
  lockedCurrency?: string;
  submitLabel: string;
  cancelTo: string;
  onSave: (body: LoanInput) => Promise<void>;
}

/**
 * Add or edit a loan's terms, with the schedule previewed live beside the
 * form (debounced POST /loans/preview). When the start is in the past,
 * the preview says how many EMIs are already due and the form offers to
 * mark them as paid before tracking.
 */
export function LoanForm({
  initial,
  lockedCurrency,
  submitLabel,
  cancelTo,
  onSave,
}: LoanFormProps) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const accounts = useAccounts();
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<LoanFormErrors>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const account = accounts.data?.find((item) => item.id === values.accountId);
  const currency = account?.currency ?? lockedCurrency ?? user.base_currency;
  const exponent = exponentFor(currencies.data, currency);

  const set = <K extends LoanFormField>(field: K, value: LoanFormValues[K]) => {
    setValues((current) => ({ ...current, [field]: value }));
    setErrors((current) => (current[field] ? { ...current, [field]: undefined } : current));
  };

  // The preview reads the terms as typed; incomplete terms wait quietly.
  const previewBody = useMemo(() => {
    const { body } = parseLoanForm(
      { ...values, markPaid: false },
      { locale: formatLocale, currency, exponent, t, requireAccount: false },
    );
    if (!body) return null;
    const label = body.lender_label || t(loanTypeLabel[body.loan_type]);
    return { ...body, lender_label: label };
  }, [values, formatLocale, currency, exponent, t]);
  const debounced = useDebouncedValue(previewBody, PREVIEW_DELAY_MS);
  const preview = useLoanPreview(debounced);
  const pastDue = previewBody ? (preview.data?.past_due ?? 0) : 0;

  const submit = async (event: SyntheticEvent) => {
    event.preventDefault();
    if (saving) return;
    setFormError(null);
    const { body, errors: found } = parseLoanForm(values, {
      locale: formatLocale,
      currency,
      exponent,
      t,
      requireAccount: true,
    });
    setErrors(found);
    if (!body) {
      setFormError(t('loans.form.fixErrors'));
      return;
    }
    setSaving(true);
    try {
      await onSave(body);
    } catch (failure) {
      if (hasErrorCode(failure, 'VALIDATION_ERROR') && isApiError(failure)) {
        const next: LoanFormErrors = {};
        const rest: string[] = [];
        for (const detail of failure.details) {
          const field = detail.field
            ? serverFieldMap[detail.field.replace(/^body\./, '')]
            : undefined;
          // A longer reference answers masked_only: say it in the interface language.
          const message =
            detail.code === 'masked_only'
              ? t('loans.errors.masked_only')
              : fieldIssueMessage(detail, t);
          if (field) next[field] = message;
          else rest.push(message);
        }
        setErrors(next);
        setFormError(rest.length > 0 ? rest.join(' ') : t('loans.form.fixErrors'));
      } else {
        setFormError(loanErrorMessage(failure, t));
      }
    } finally {
      setSaving(false);
    }
  };

  const typeOptions = LOAN_TYPES.map((type: LoanType) => ({
    value: type,
    label: t(loanTypeLabel[type]),
  }));

  return (
    <div className="grid gap-6 xl:grid-cols-[minmax(0,min(26rem,50%))_minmax(0,1fr)]">
      <form
        onSubmit={(event) => void submit(event)}
        noValidate
        className="space-y-5 self-start rounded-2xl border border-line bg-surface p-5 shadow-card sm:p-6"
      >
        <FormAlert message={formError} />
        <Select
          label={t('loans.form.type')}
          placeholder={t('loans.form.typeChoose')}
          options={typeOptions}
          value={values.loanType}
          error={errors.loanType}
          onChange={(event) => {
            set('loanType', event.target.value);
          }}
        />
        <TextField
          label={t('loans.form.lender')}
          help={t('loans.form.lenderHelp')}
          value={values.lenderLabel}
          maxLength={80}
          error={errors.lenderLabel}
          onChange={(event) => {
            set('lenderLabel', event.target.value);
          }}
        />
        <TextField
          label={t('loans.form.lenderRef')}
          help={t('loans.form.lenderRefHelp')}
          optional
          value={values.lenderRef}
          maxLength={4}
          autoComplete="off"
          error={errors.lenderRef}
          onChange={(event) => {
            set('lenderRef', event.target.value);
          }}
        />
        <LiabilityAccountField
          value={values.accountId}
          currency={lockedCurrency}
          error={errors.accountId}
          onChange={(id) => {
            set('accountId', id);
          }}
        />
        <MoneyField
          label={
            values.loanType === 'no_cost_emi' ? t('loans.form.price') : t('loans.form.principal')
          }
          currency={currency}
          value={values.principal}
          error={errors.principal}
          onChange={(event) => {
            set('principal', event.target.value);
          }}
        />
        <TextField
          label={t('loans.form.rate')}
          help={t('loans.form.rateHelp')}
          inputMode="decimal"
          autoComplete="off"
          value={values.annualRate}
          error={errors.annualRate}
          onChange={(event) => {
            set('annualRate', event.target.value);
          }}
        />
        <TextField
          label={t('loans.form.startOn')}
          help={t('loans.form.startOnHelp')}
          type="date"
          value={values.startOn}
          error={errors.startOn}
          onChange={(event) => {
            set('startOn', event.target.value);
          }}
        />
        <TextField
          label={t('loans.form.emiDay')}
          help={t('loans.form.emiDayHelp')}
          inputMode="numeric"
          value={values.emiDay}
          error={errors.emiDay}
          onChange={(event) => {
            set('emiDay', event.target.value);
          }}
        />
        <TextField
          label={t('loans.form.firstDueOn')}
          help={t('loans.form.firstDueOnHelp')}
          type="date"
          optional
          value={values.firstDueOn}
          error={errors.firstDueOn}
          onChange={(event) => {
            set('firstDueOn', event.target.value);
          }}
        />
        <RadioGroup<TenureMode>
          legend={t('loans.form.tenureMode')}
          value={values.tenureMode}
          onChange={(mode) => {
            set('tenureMode', mode);
          }}
          options={[
            { value: 'tenure', label: t('loans.form.byTenure') },
            {
              value: 'emi',
              label: t('loans.form.byEmi'),
              disabled: values.loanType === 'no_cost_emi',
            },
          ]}
        />
        {values.tenureMode === 'tenure' || values.loanType === 'no_cost_emi' ? (
          <TextField
            label={t('loans.form.tenureMonths')}
            inputMode="numeric"
            value={values.tenureMonths}
            error={errors.tenureMonths}
            onChange={(event) => {
              set('tenureMonths', event.target.value);
            }}
          />
        ) : (
          <MoneyField
            label={t('loans.form.emi')}
            help={t('loans.form.emiHelp')}
            currency={currency}
            value={values.emi}
            error={errors.emi}
            onChange={(event) => {
              set('emi', event.target.value);
            }}
          />
        )}
        <MoneyField
          label={t('loans.form.processingFee')}
          help={t('loans.form.processingFeeHelp')}
          currency={currency}
          optional
          value={values.processingFee}
          error={errors.processingFee}
          onChange={(event) => {
            set('processingFee', event.target.value);
          }}
        />
        {values.loanType === 'no_cost_emi' ? (
          <MoneyField
            label={t('loans.form.gst')}
            help={t('loans.form.gstHelp')}
            currency={currency}
            optional
            value={values.gst}
            error={errors.gst}
            onChange={(event) => {
              set('gst', event.target.value);
            }}
          />
        ) : null}
        {pastDue > 0 || values.markPaid ? (
          <fieldset className="space-y-3 rounded-lg bg-surface-muted p-4">
            <legend className="float-start w-full text-sm font-bold text-fg [&+*]:clear-both">
              {t('loans.form.alreadyPaid')}
            </legend>
            {pastDue > 0 ? (
              <p className="text-sm text-fg">{t('loans.form.pastDue', { count: pastDue })}</p>
            ) : null}
            <Checkbox
              label={t('loans.form.markPaid')}
              description={t('loans.form.markPaidHelp')}
              checked={values.markPaid}
              onChange={(event) => {
                const checked = event.target.checked;
                setValues((current) => ({
                  ...current,
                  markPaid: checked,
                  paidThrough:
                    checked && current.paidThrough === '' && pastDue > 0
                      ? String(pastDue)
                      : current.paidThrough,
                }));
              }}
            />
            {values.markPaid ? (
              <TextField
                label={t('loans.form.paidThrough')}
                help={t('loans.form.paidThroughHelp')}
                inputMode="numeric"
                value={values.paidThrough}
                error={errors.paidThrough}
                onChange={(event) => {
                  set('paidThrough', event.target.value);
                }}
              />
            ) : null}
          </fieldset>
        ) : null}
        <TextArea
          label={t('loans.form.notes')}
          help={t('loans.form.notesHelp')}
          optional
          maxLength={1000}
          rows={2}
          value={values.notes}
          error={errors.notes}
          onChange={(event) => {
            set('notes', event.target.value);
          }}
        />
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <ButtonLink variant="secondary" to={cancelTo}>
            {t('common.cancel')}
          </ButtonLink>
          <Button type="submit" loading={saving}>
            {submitLabel}
          </Button>
        </div>
      </form>
      <PreviewPanel
        preview={previewBody ? preview.data : undefined}
        error={previewBody && preview.isError ? preview.error : null}
        waiting={previewBody === null}
        updating={previewBody !== null && preview.isFetching}
      />
    </div>
  );
}
