import { Button } from '@/shared/components/Button';
import { MoneyText } from '@/shared/components/MoneyText';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { excludedReasonLabel, sourceKindLook } from '../labels';
import type { ExcludedCounts, ExcludedItem } from '../types';
import { ItemLink } from './ItemLink';

/**
 * Items left out of the totals, with the reason and how many (switched-off
 * what-if items are listed with a way to count them again, but are not in
 * the excluded count).
 */
export function ExcludedList({
  items,
  counts,
  onCountAgain,
}: {
  items: readonly ExcludedItem[];
  counts: ExcludedCounts;
  onCountAgain: (key: string) => void;
}) {
  const { t, formatLocale } = useI18n();
  return (
    <div className="space-y-3">
      <p className="text-sm" data-testid="excluded-count">
        {counts.total === 0
          ? t('forecast.excluded.none')
          : t('forecast.excluded.count', { count: counts.total })}
      </p>
      {items.length > 0 ? (
        <ul className="divide-y divide-line">
          {items.map((item) => (
            <li
              key={item.key}
              className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2 py-3.5"
            >
              <div className="min-w-0 flex-1 space-y-1">
                <ItemLink label={item.label} link={item.link} />
                <p className="text-sm text-fg-muted">
                  {t(sourceKindLook[item.source_kind].label)} ·{' '}
                  {t('forecast.excluded.due', {
                    date: formatLocalDate(item.due_on, formatLocale),
                  })}
                  {item.account_name ? ` · ${item.account_name}` : ''}
                </p>
                <p className="text-sm font-medium text-fg">{t(excludedReasonLabel[item.reason])}</p>
                {item.reason === 'no_account' ? (
                  <TextLink to={paths.forecastSettings} className="text-sm">
                    {t('forecast.excluded.chooseDefault')}
                  </TextLink>
                ) : null}
              </div>
              <div className="flex shrink-0 flex-col items-end gap-2">
                {item.amount ? (
                  <MoneyText money={item.amount} className="tabular-nums" />
                ) : (
                  <span className="text-sm text-fg-muted">{t('forecast.excluded.noAmount')}</span>
                )}
                {item.reason === 'switched_off' ? (
                  <Button
                    variant="secondary"
                    onClick={() => {
                      onCountAgain(item.key);
                    }}
                  >
                    {t('forecast.whatIf.countAgain')}
                    <span className="sr-only">: {item.label}</span>
                  </Button>
                ) : null}
              </div>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
