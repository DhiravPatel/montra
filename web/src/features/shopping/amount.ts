import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';

/**
 * Reads a typed amount in a currency's precision as the API's exact
 * decimal string ("45.5" → "45.50"). Never a float.
 */
export function useAmountParser(currency: string) {
  const { formatLocale } = useI18n();
  const currencies = useCurrencies();
  const exponent = exponentFor(currencies.data, currency);
  return (raw: string): { value: string | null; invalid: boolean } => {
    if (raw.trim() === '') return { value: null, invalid: false };
    const parsed = normalizeDecimalInput(raw, formatLocale, { exponent });
    return parsed.ok ? { value: parsed.value, invalid: false } : { value: null, invalid: true };
  };
}
