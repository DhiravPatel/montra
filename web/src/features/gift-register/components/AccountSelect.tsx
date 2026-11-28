import { useEffect } from 'react';
import { Select } from '@/shared/components/Select';
import { useAccounts, writableAccounts } from '@/shared/finance/reference';
import { useT } from '@/shared/i18n/I18nContext';

/** One of your active accounts in the gift's currency (optional unless required). */
export function AccountSelect({
  currency,
  value,
  onChange,
  label,
  help,
  error,
  optional = true,
}: {
  currency: string;
  value: string;
  onChange: (accountId: string) => void;
  label: string;
  help?: string;
  error?: string | undefined;
  optional?: boolean;
}) {
  const t = useT();
  const accounts = useAccounts();
  const options = writableAccounts(accounts.data)
    .filter((account) => account.currency === currency)
    .map((account) => ({ value: account.id, label: account.name }));
  const stale = !accounts.isPending && value !== '' && !options.some((o) => o.value === value);
  useEffect(() => {
    if (stale) onChange('');
  }, [stale, onChange]);
  return (
    <Select
      label={label}
      optional={optional}
      placeholder={
        accounts.isPending
          ? t('gifts.account.loading')
          : options.length === 0
            ? t('gifts.account.none', { currency })
            : t('gifts.account.choose')
      }
      options={options}
      value={value}
      onChange={(event) => {
        onChange(event.target.value);
      }}
      help={help}
      error={error}
      disabled={accounts.isPending || options.length === 0}
    />
  );
}
