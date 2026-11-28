import { Select } from '@/shared/components/Select';
import { currencyOptions, useCurrencies } from '@/shared/currency/api';
import { useI18n } from '@/shared/i18n/I18nContext';

/** The currency of an amount (one currency per gift; never converted). */
export function CurrencySelect({
  value,
  onChange,
  label,
}: {
  value: string;
  onChange: (code: string) => void;
  label?: string;
}) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const options = currencyOptions(currencies.data, formatLocale, value);
  return (
    <Select
      label={label ?? t('common.currency')}
      value={value}
      options={options.length > 0 ? options : [{ value, label: value }]}
      onChange={(event) => {
        onChange(event.target.value);
      }}
    />
  );
}
