import { Select } from '@/shared/components/Select';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { TaxYears } from '../types';

/** Picks a financial year that has a limits table (newest first). */
export function YearPicker({
  years,
  value,
  onChange,
}: {
  years: TaxYears;
  value: number;
  onChange: (year: number) => void;
}) {
  const { t } = useI18n();
  return (
    <Select
      label={t('taxSaver.year.picker')}
      value={String(value)}
      options={years.years.map((item) => ({
        value: String(item.limits.start_year),
        label: [
          t('taxSaver.fy', { fy: item.limits.fy }),
          item.current ? t('taxSaver.year.current') : null,
          item.locked ? t('taxSaver.year.locked') : null,
        ]
          .filter(Boolean)
          .join(' · '),
      }))}
      onChange={(event) => {
        const next = Number(event.target.value);
        if (Number.isInteger(next)) onChange(next);
      }}
    />
  );
}
