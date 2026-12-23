import { IconButton } from '@/shared/components/IconButton';
import { MoneyText } from '@/shared/components/MoneyText';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { entryLabel } from '../labels';
import type { HisaabEntry } from '../types';

/** The month's money entries, by date, each removable. */
export function EntryList({
  entries,
  readOnly,
  onRemove,
}: {
  entries: readonly HisaabEntry[];
  readOnly: boolean;
  onRemove: (entry: HisaabEntry) => void;
}) {
  const { t, formatLocale } = useI18n();
  if (entries.length === 0)
    return <p className="text-sm text-fg-muted">{t('hisaab.money.none')}</p>;
  return (
    <ul className="divide-y divide-line">
      {entries.map((entry) => (
        <li key={entry.id} className="flex items-start justify-between gap-3 py-3">
          <div className="min-w-0">
            <p className="font-medium text-fg">
              {t(entryLabel[entry.kind])}
              {entry.transaction_id ? (
                <span className="ms-2 text-sm font-normal text-fg-muted">
                  {t('hisaab.money.linked')}
                </span>
              ) : null}
            </p>
            <p className="text-sm text-fg-muted">
              {formatLocalDate(entry.on_date, formatLocale)}
              {entry.note ? ` · ${entry.note}` : ''}
            </p>
            {entry.advance_recovered.amount_minor > 0 ? (
              <p className="text-sm text-fg-muted">
                {t('hisaab.money.recovered')} <MoneyText money={entry.advance_recovered} />
              </p>
            ) : null}
          </div>
          <div className="flex shrink-0 items-center gap-1">
            <span className="tabular-nums font-semibold text-fg">
              <MoneyText money={entry.amount} />
            </span>
            {readOnly ? null : (
              <IconButton
                icon="trash"
                label={t('hisaab.money.remove', { kind: t(entryLabel[entry.kind]) })}
                onClick={() => {
                  onRemove(entry);
                }}
              />
            )}
          </div>
        </li>
      ))}
    </ul>
  );
}
