import { useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { Button, ButtonLink } from '@/shared/components/Button';
import { IconButton } from '@/shared/components/IconButton';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { TransactionPickerDialog } from '@/shared/finance/components/TransactionPickerDialog';
import { financeKeys } from '@/shared/finance/keys';
import { transactionTitle } from '@/shared/finance/transactionDisplay';
import type { FileRecord } from '@/shared/files/upload';
import { FormAlert } from '@/shared/forms/FormAlert';
import { absDecimal, decimalToInput } from '@/shared/formatting/decimal';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { taxApi, useTaxTransaction } from '../api';
import {
  type EntryFormErrors,
  type EntryFormField,
  type EntryFormValues,
  type EntryMode,
  entryServerFields,
} from '../entryForm';
import { mapTaxFieldErrors } from '../errors';
import { categoryLabel, checkupForLabel, eligibilityLabel, TAX_CATEGORIES } from '../labels';
import type { CheckupFor, TaxLimitsInfo } from '../types';
import { MAX_PROOFS } from './EntryProofs';
import { ProofUpload } from './ProofUpload';

/** The transaction an entry comes from: what it was, when and how much. */
function ChosenTransaction({ id }: { id: string }) {
  const { t, formatLocale } = useI18n();
  const transaction = useTaxTransaction(id);
  if (!transaction.data) {
    return (
      <p className="text-sm text-fg-muted" role="status">
        {transaction.isError
          ? t('taxSaver.form.transactionUnavailable')
          : t('taxSaver.form.transactionLoading')}
      </p>
    );
  }
  const data = transaction.data;
  return (
    <p className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 rounded-lg bg-surface-muted p-4 text-sm text-fg">
      <span>
        <span className="font-semibold">{transactionTitle(data, t)}</span>
        <span className="block text-fg-muted">
          {[formatLocalDate(data.local_date, formatLocale), data.account_name].join(' · ')}
        </span>
      </span>
      <MoneyText money={data.amount} className="font-semibold" />
    </p>
  );
}

interface EntryFormProps {
  initial: EntryFormValues;
  limits: TaxLimitsInfo;
  /** Editing: the mode and the transaction are fixed; proofs are managed on the entry. */
  editing?: boolean;
  submitLabel: string;
  cancelTo: string;
  /** Throws the API's error when the save fails. */
  onSave: (values: EntryFormValues, proofIds: readonly string[]) => Promise<EntryFormErrors | null>;
}

/**
 * Add or edit a Tax Saver entry: by hand (category, description, amount,
 * date in the year) or from one of your transactions (amount and date
 * default from it). Never asks for a PAN, Aadhaar or a full policy or
 * account number: references keep only their last 4 characters.
 */
export function EntryForm({
  initial,
  limits,
  editing = false,
  submitLabel,
  cancelTo,
  onSave,
}: EntryFormProps) {
  const { t, formatLocale } = useI18n();
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<EntryFormErrors>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [picking, setPicking] = useState(false);
  const [proofs, setProofs] = useState<FileRecord[]>([]);
  const [uploading, setUploading] = useState(false);
  const fromTransaction = values.mode === 'transaction';
  const queryClient = useQueryClient();

  const set = <K extends keyof EntryFormValues>(field: K, value: EntryFormValues[K]) => {
    setValues((current) => ({ ...current, [field]: value }));
    setErrors((current) => (current[field] ? { ...current, [field]: undefined } : current));
  };

  const submit = async (event: SyntheticEvent) => {
    event.preventDefault();
    if (saving || uploading) return;
    setFormError(null);
    setSaving(true);
    try {
      const found = await onSave(
        values,
        proofs.map((file) => file.id),
      );
      if (found) {
        setErrors(found);
        setFormError(t('taxSaver.form.fixErrors'));
      }
    } catch (failure) {
      const mapped = mapTaxFieldErrors<EntryFormField>(failure, entryServerFields, t, formatLocale);
      setErrors(mapped.fields);
      setFormError(mapped.rest.length > 0 ? mapped.rest.join(' ') : t('taxSaver.form.fixErrors'));
    } finally {
      setSaving(false);
    }
  };

  const categoryOptions = TAX_CATEGORIES.map((category) => ({
    value: category,
    label: t(categoryLabel[category]),
  }));
  const direction = values.category === 'savings_interest' ? 'inflow' : 'outflow';

  return (
    <form onSubmit={(event) => void submit(event)} noValidate className="max-w-2xl space-y-5">
      <FormAlert message={formError} />
      {!editing ? (
        <RadioGroup<EntryMode>
          legend={t('taxSaver.form.mode')}
          value={values.mode}
          onChange={(mode) => {
            setValues((current) => ({ ...current, mode }));
            setErrors({});
          }}
          options={[
            { value: 'manual', label: t('taxSaver.form.manual') },
            { value: 'transaction', label: t('taxSaver.form.fromTransaction') },
          ]}
        />
      ) : null}
      <Select
        label={t('taxSaver.form.category')}
        placeholder={t('taxSaver.form.categoryChoose')}
        options={categoryOptions}
        value={values.category}
        error={errors.category}
        onChange={(event) => {
          set('category', event.target.value);
        }}
      />
      {fromTransaction ? (
        <div className="space-y-2">
          <p className="text-sm font-medium text-fg">{t('taxSaver.form.transaction')}</p>
          {values.transactionId ? (
            <ChosenTransaction id={values.transactionId} />
          ) : (
            <p className="text-sm text-fg-muted">{t('taxSaver.form.transactionNone')}</p>
          )}
          {errors.transactionId ? (
            <p className="text-sm font-medium text-danger">{errors.transactionId}</p>
          ) : null}
          {!editing ? (
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setPicking(true);
              }}
            >
              {values.transactionId
                ? t('taxSaver.form.changeTransaction')
                : t('taxSaver.form.chooseTransaction')}
            </Button>
          ) : null}
          <p className="text-sm text-fg-muted">{t('taxSaver.form.transactionHelp')}</p>
        </div>
      ) : null}
      <TextField
        label={t('taxSaver.form.description')}
        help={
          fromTransaction
            ? t('taxSaver.form.descriptionFromTx')
            : t('taxSaver.form.descriptionHelp')
        }
        optional={fromTransaction && !editing}
        value={values.description}
        maxLength={200}
        error={errors.description}
        onChange={(event) => {
          set('description', event.target.value);
        }}
      />
      <MoneyField
        label={t('taxSaver.form.amount')}
        help={fromTransaction ? t('taxSaver.form.amountFromTx') : undefined}
        currency="INR"
        optional={fromTransaction && !editing}
        value={values.amount}
        error={errors.amount}
        onChange={(event) => {
          set('amount', event.target.value);
        }}
      />
      {fromTransaction ? (
        <p className="text-sm text-fg-muted">{t('taxSaver.form.dateFromTx')}</p>
      ) : (
        <TextField
          label={t('taxSaver.form.date')}
          help={t('taxSaver.form.dateHelp', {
            from: formatLocalDate(limits.from, formatLocale),
            to: formatLocalDate(limits.to, formatLocale),
          })}
          type="date"
          min={limits.from}
          max={limits.to}
          value={values.date}
          error={errors.date}
          onChange={(event) => {
            set('date', event.target.value);
          }}
        />
      )}
      {values.category === 'preventive_health_checkup' ? (
        <RadioGroup<CheckupFor | ''>
          legend={t('taxSaver.form.checkupFor')}
          value={values.checkupFor}
          error={errors.checkupFor}
          onChange={(value) => {
            set('checkupFor', value);
          }}
          options={[
            { value: 'self_family', label: t(checkupForLabel.self_family) },
            { value: 'parents', label: t(checkupForLabel.parents) },
          ]}
        />
      ) : null}
      {values.category === 'donations' ? (
        <RadioGroup<'50' | '100' | ''>
          legend={t('taxSaver.form.eligibility')}
          help={t('taxSaver.form.eligibilityHelp')}
          value={values.eligibility}
          error={errors.eligibility}
          onChange={(value) => {
            set('eligibility', value);
          }}
          options={[
            { value: '50', label: t(eligibilityLabel[50]) },
            { value: '100', label: t(eligibilityLabel[100]) },
          ]}
        />
      ) : null}
      <TextField
        label={t('taxSaver.form.reference')}
        help={t('taxSaver.form.referenceHelp')}
        optional
        value={values.reference}
        maxLength={4}
        autoComplete="off"
        error={errors.reference}
        onChange={(event) => {
          set('reference', event.target.value);
        }}
      />
      <TextArea
        label={t('taxSaver.form.notes')}
        help={t('taxSaver.form.notesHelp')}
        optional
        rows={2}
        maxLength={1000}
        value={values.notes}
        error={errors.notes}
        onChange={(event) => {
          set('notes', event.target.value);
        }}
      />
      {!editing ? (
        <fieldset className="space-y-3">
          <legend className="text-sm font-medium text-fg">{t('taxSaver.form.proofs')}</legend>
          {proofs.length > 0 ? (
            <ul className="space-y-1 text-sm">
              {proofs.map((file) => (
                <li key={file.id} className="flex items-center gap-2">
                  <span className="min-w-0 break-words">{file.original_filename || file.id}</span>
                  <IconButton
                    icon="x"
                    size="sm"
                    label={t('taxSaver.form.proofRemove', {
                      name: file.original_filename || file.id,
                    })}
                    onClick={() => {
                      setProofs((current) => current.filter((item) => item.id !== file.id));
                    }}
                  />
                </li>
              ))}
            </ul>
          ) : null}
          {errors.proofs ? (
            <p className="text-sm font-medium text-danger">{errors.proofs}</p>
          ) : null}
          {proofs.length < MAX_PROOFS ? (
            <ProofUpload
              label={t('taxSaver.form.proofAdd')}
              onBusyChange={setUploading}
              onUploaded={(file) => {
                setProofs((current) => [...current, file]);
              }}
            />
          ) : null}
        </fieldset>
      ) : null}
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <ButtonLink variant="secondary" to={cancelTo}>
          {t('common.cancel')}
        </ButtonLink>
        <Button type="submit" loading={saving} disabled={uploading}>
          {submitLabel}
        </Button>
      </div>
      <TransactionPickerDialog
        open={picking}
        onOpenChange={setPicking}
        title={t('taxSaver.form.pickTitle')}
        description={t('taxSaver.form.pickBody', { fy: limits.fy })}
        search={{
          types: [],
          direction,
          currency: 'INR',
          from: limits.from,
          to: limits.to,
        }}
        confirmLabel={t('taxSaver.form.pickConfirm')}
        onConfirm={(id) => {
          setValues((current) => ({ ...current, transactionId: id, amount: '' }));
          setErrors((current) => ({ ...current, transactionId: undefined, amount: undefined }));
          setPicking(false);
          // Amount and description default from the transaction (the person may change them).
          void queryClient
            .query({
              queryKey: financeKeys.transaction(id),
              queryFn: ({ signal }) => taxApi.transaction(id, signal),
            })
            .then((transaction) => {
              setValues((current) =>
                current.transactionId === id
                  ? {
                      ...current,
                      amount:
                        current.amount === ''
                          ? decimalToInput(absDecimal(transaction.amount.amount), formatLocale)
                          : current.amount,
                      description:
                        current.description === ''
                          ? transactionTitle(transaction, t)
                          : current.description,
                    }
                  : current,
              );
            })
            .catch(() => undefined);
        }}
      />
    </form>
  );
}
