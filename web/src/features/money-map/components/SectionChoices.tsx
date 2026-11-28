import { Checkbox } from '@/shared/components/Checkbox';
import { useT } from '@/shared/i18n/I18nContext';
import { SECTIONS, sectionLabel } from '../labels';
import type { MoneyMapSectionKey } from '../types';

/** Which sections a contact may see (at least one). */
export function SectionChoices({
  value,
  onChange,
  error,
}: {
  value: ReadonlySet<MoneyMapSectionKey>;
  onChange: (next: Set<MoneyMapSectionKey>) => void;
  error?: string | undefined;
}) {
  const t = useT();
  return (
    <fieldset className="space-y-2">
      <legend className="text-sm font-medium text-fg">{t('moneyMap.contacts.sections')}</legend>
      <div className="grid gap-1 sm:grid-cols-2">
        {SECTIONS.map((key) => (
          <Checkbox
            key={key}
            label={t(sectionLabel[key])}
            checked={value.has(key)}
            onChange={(event) => {
              const next = new Set(value);
              if (event.target.checked) next.add(key);
              else next.delete(key);
              onChange(next);
            }}
          />
        ))}
      </div>
      {error ? (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      ) : null}
    </fieldset>
  );
}
