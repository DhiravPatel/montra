import { useEffect } from 'react';
import { Select } from '@/shared/components/Select';
import { useAccounts, writableAccounts } from '@/shared/finance/reference';
import { useT } from '@/shared/i18n/I18nContext';

/**
 * Optional account to record a lending transfer in (the balance changes;
 * it is never income or spending). Only your active accounts in the
 * record's currency can take it; a repayment paid in another currency can
 * also go to an account in that currency (the API records the amount
 * actually paid there).
 */
export function AccountField({
  currency,
  otherCurrency,
  value,
  onChange,
  label,
  help,
  error,
  disabled,
  optional = true,
}: {
  currency: string;
  /** A second accepted currency (the currency a repayment was actually paid in). */
  otherCurrency?: string | undefined;
  value: string;
  onChange: (accountId: string) => void;
  label: string;
  help?: string;
  error?: string | undefined;
  disabled?: boolean;
  optional?: boolean;
}) {
  const t = useT();
  const accounts = useAccounts();
  const accepted =
    otherCurrency && otherCurrency !== currency ? [currency, otherCurrency] : [currency];
  const options = writableAccounts(accounts.data)
    .filter((account) => accepted.includes(account.currency))
    .map((account) => ({
      value: account.id,
      label: accepted.length > 1 ? `${account.name} (${account.currency})` : account.name,
    }));
  const stale =
    !accounts.isPending && value !== '' && !options.some((option) => option.value === value);
  useEffect(() => {
    // A currency change can leave a chosen account that no longer fits.
    if (stale) onChange('');
  }, [stale, onChange]);
  return (
    <Select
      label={label}
      optional={optional}
      placeholder={
        accounts.isPending
          ? t('lendBorrow.account.loading')
          : options.length === 0
            ? t('lendBorrow.account.none', { currency: accepted.join(', ') })
            : t('lendBorrow.account.noAccount')
      }
      options={options}
      value={value}
      help={help ?? t('lendBorrow.account.help')}
      error={error}
      disabled={disabled}
      onChange={(event) => {
        onChange(event.target.value);
      }}
    />
  );
}
