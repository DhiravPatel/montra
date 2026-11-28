import { useState } from 'react';
import { useCreateAccount } from '@/features/accounts/useCreateAccount';
import { Button } from '@/shared/components/Button';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { useAccounts, writableAccounts } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { negateDecimal, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { financeErrorMessage } from '@/shared/finance/domainErrors';
import { useI18n } from '@/shared/i18n/I18nContext';

/**
 * The liability account (a loan or credit-card account) the loan belongs
 * to. The loan never changes its balance: the account's ledger stays the
 * truth. "Create one" adds a loan account through the accounts flow, with
 * what is owed today entered as a positive amount (stored as a negative
 * opening balance, as for every liability). When the loan's currency is
 * fixed (editing: a loan keeps its currency), only accounts in that
 * currency are offered and a new account takes it.
 */
export function LiabilityAccountField({
  value,
  onChange,
  error,
  disabled,
  currency,
}: {
  value: string;
  onChange: (accountId: string) => void;
  error?: string | undefined;
  disabled?: boolean;
  /** The loan's fixed currency (editing). */
  currency?: string | undefined;
}) {
  const { t } = useI18n();
  const accounts = useAccounts();
  const [creating, setCreating] = useState(false);
  const options = writableAccounts(accounts.data)
    .filter((account) => account.is_liability && (!currency || account.currency === currency))
    .map((account) => ({ value: account.id, label: `${account.name} (${account.currency})` }));

  return (
    <div className="space-y-3">
      <Select
        label={t('loans.form.account')}
        placeholder={
          accounts.isPending
            ? t('loans.form.accountLoading')
            : options.length === 0
              ? t('loans.form.accountNone')
              : t('loans.form.accountChoose')
        }
        options={options}
        value={value}
        help={t('loans.form.accountHelp')}
        error={error}
        disabled={disabled}
        onChange={(event) => {
          onChange(event.target.value);
        }}
      />
      {creating ? (
        <NewLoanAccount
          fixedCurrency={currency}
          onCancel={() => {
            setCreating(false);
          }}
          onCreated={(id) => {
            setCreating(false);
            onChange(id);
          }}
        />
      ) : (
        <Button
          variant="secondary"
          size="sm"
          disabled={disabled}
          onClick={() => {
            setCreating(true);
          }}
        >
          {t('loans.form.createAccount')}
        </Button>
      )}
    </div>
  );
}

function NewLoanAccount({
  fixedCurrency,
  onCancel,
  onCreated,
}: {
  fixedCurrency: string | undefined;
  onCancel: () => void;
  onCreated: (id: string) => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const create = useCreateAccount();
  const [name, setName] = useState('');
  const [currency, setCurrency] = useState(fixedCurrency ?? user.base_currency);
  const [owed, setOwed] = useState('');
  const [errors, setErrors] = useState<{ name?: string; owed?: string }>({});
  const [formError, setFormError] = useState<string | null>(null);
  const exponent = exponentFor(currencies.data, currency);

  const submit = async () => {
    const next: { name?: string; owed?: string } = {};
    if (name.trim() === '') next.name = t('loans.form.accountNameRequired');
    let opening: string | null = null;
    if (owed.trim() !== '') {
      const parsed = normalizeDecimalInput(owed, formatLocale, { exponent, allowZero: true });
      if (parsed.ok) opening = negateDecimal(parsed.value);
      else next.owed = decimalIssueMessage(parsed.issue, t, currency, exponent);
    }
    setErrors(next);
    if (next.name ?? next.owed) return;
    setFormError(null);
    try {
      const account = await create.mutateAsync({
        name: name.trim(),
        account_type: 'loan',
        currency,
        include_in_overview: true,
        ...(opening ? { opening_balance: opening } : {}),
      });
      onCreated(account.id);
    } catch (failure) {
      setFormError(financeErrorMessage(failure, t, formatLocale));
    }
  };

  return (
    <fieldset className="space-y-4 rounded-lg bg-surface-muted p-4">
      <legend className="float-start w-full text-sm font-bold text-fg [&+*]:clear-both">
        {t('loans.form.newAccount')}
      </legend>
      <p className="text-sm text-fg-muted">{t('loans.form.newAccountHelp')}</p>
      <FormAlert message={formError} />
      <TextField
        label={t('loans.form.accountName')}
        value={name}
        maxLength={100}
        error={errors.name}
        onChange={(event) => {
          setName(event.target.value);
        }}
      />
      <Select
        label={t('loans.form.currency')}
        options={currencyOptions(currencies.data, formatLocale, currency)}
        value={currency}
        disabled={fixedCurrency !== undefined}
        onChange={(event) => {
          setCurrency(event.target.value);
        }}
      />
      <MoneyField
        label={t('loans.form.owedToday')}
        currency={currency}
        optional
        help={t('loans.form.owedTodayHelp')}
        value={owed}
        error={errors.owed}
        onChange={(event) => {
          setOwed(event.target.value);
        }}
      />
      <div className="flex flex-wrap gap-3">
        <Button
          size="sm"
          loading={create.isPending}
          onClick={() => {
            void submit();
          }}
        >
          {t('loans.form.createAccountSubmit')}
        </Button>
        <Button variant="ghost" size="sm" disabled={create.isPending} onClick={onCancel}>
          {t('common.cancel')}
        </Button>
      </div>
    </fieldset>
  );
}
