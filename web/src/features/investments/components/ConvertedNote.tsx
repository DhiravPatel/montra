import { MoneyText } from '@/shared/components/MoneyText';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import type { ConvertedTotal } from '../types';

const sourceLabel: Readonly<Record<ConvertedTotal['rates'][number]['source'], MessageKey>> = {
  manual: 'investments.converted.source.manual',
  ecb: 'investments.converted.source.ecb',
  provider: 'investments.converted.source.provider',
};

/** A converted total with every rate it used disclosed (never a silent conversion). */
export function ConvertedNote({ converted, label }: { converted: ConvertedTotal; label: string }) {
  const { t, formatLocale } = useI18n();
  return (
    <div className="space-y-1 text-sm">
      <p className="text-fg">
        {label}: <MoneyText money={converted.total} className="font-semibold" />
      </p>
      <ul className="text-fg-muted">
        {converted.rates.map((rate) => (
          <li key={`${rate.base}-${rate.quote}`}>
            {t('investments.converted.rate', {
              base: rate.base,
              quote: rate.quote,
              rate: rate.rate,
              source: t(sourceLabel[rate.source]),
              date: formatLocalDate(rate.as_of.slice(0, 10), formatLocale),
            })}
          </li>
        ))}
      </ul>
      {converted.unconverted.length > 0 ? (
        <p className="text-fg-muted">
          {t('investments.converted.unconverted', { currencies: converted.unconverted.join(', ') })}
        </p>
      ) : null}
      <p className="text-fg-muted">
        {t('investments.converted.policy', {
          date: formatLocalDate(converted.rate_policy_params.date ?? '', formatLocale),
        })}
      </p>
    </div>
  );
}
