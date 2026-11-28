import { useMemo } from 'react';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useWhatIf } from './api';
import { type EventValues, parseEvent } from './eventForm';
import type { LoanDetail } from './types';

/**
 * The what-if of one event as typed (debounced), and whether it matches the
 * fields right now: only then may the person confirm or apply it.
 */
export function useEventPreview(loan: LoanDetail, values: EventValues) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const exponent = exponentFor(currencies.data, loan.currency);
  const parsed = useMemo(
    () => parseEvent(values, { locale: formatLocale, currency: loan.currency, exponent, t }),
    [values, formatLocale, loan.currency, exponent, t],
  );
  const debounced = useDebouncedValue(parsed.event, 400);
  const whatIf = useWhatIf(loan.id, debounced ? [debounced] : null);
  const current =
    parsed.event !== null &&
    JSON.stringify(parsed.event) === JSON.stringify(debounced) &&
    !whatIf.isFetching &&
    !whatIf.isError &&
    whatIf.data !== undefined;
  return { parsed, whatIf, current, waiting: parsed.event === null };
}
