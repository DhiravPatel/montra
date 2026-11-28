import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { formatLocalDate } from '@/shared/formatting/dates';
import { negateDecimal } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { accountSourceLabel, amountBasisLabel, sourceKindLook } from '../labels';
import type { ForecastItem } from '../types';
import { ItemLink } from './ItemLink';

/** Items in date order grouped by `week_of` (the person's week start, from the API). */
function byWeek(items: readonly ForecastItem[]): [string, ForecastItem[]][] {
  const weeks = new Map<string, ForecastItem[]>();
  for (const item of items) {
    const list = weeks.get(item.week_of);
    if (list) list.push(item);
    else weeks.set(item.week_of, [item]);
  }
  return [...weeks.entries()];
}

function ItemRow({
  item,
  onSwitchOff,
}: {
  item: ForecastItem;
  onSwitchOff: ((key: string) => void) | null;
}) {
  const { t, formatLocale } = useI18n();
  const look = sourceKindLook[item.source_kind];
  const basis = amountBasisLabel[item.amount_basis];
  const accountSource = accountSourceLabel[item.account_source];
  const direction =
    item.direction === 'in'
      ? t('forecast.items.in')
      : item.direction === 'out'
        ? t('forecast.items.out')
        : t('forecast.items.transfer');
  return (
    <li className="flex flex-wrap items-start gap-3 py-3.5" data-testid="forecast-item">
      <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-muted text-fg-muted">
        <Icon name={look.icon} className="size-4" />
      </span>
      <div className="min-w-0 flex-1 space-y-1">
        <ItemLink label={item.label} link={item.link} />
        <p className="text-sm text-fg-muted">
          {t(look.label)} · {direction} ·{' '}
          <time dateTime={item.date}>{formatLocalDate(item.date, formatLocale)}</time>
        </p>
        <p className="text-sm break-words text-fg-muted">
          {item.direction === 'transfer' && item.to_account_name
            ? t('forecast.items.transferAccounts', {
                from: item.account_name,
                to: item.to_account_name,
              })
            : item.account_name}
          {accountSource ? ` · ${t(accountSource)}` : ''}
        </p>
        <div className="flex flex-wrap gap-2">
          {item.overdue ? (
            <StatusBadge tone="warning" icon="clock">
              {t('forecast.items.overdue', {
                date: formatLocalDate(item.due_on, formatLocale),
              })}
            </StatusBadge>
          ) : null}
          {basis ? (
            <StatusBadge tone="info" icon="info">
              {t(basis)}
            </StatusBadge>
          ) : null}
        </div>
      </div>
      <div className="flex shrink-0 flex-col items-end gap-2">
        <MoneyText
          money={
            item.direction === 'out'
              ? { amount: negateDecimal(item.amount.amount), currency: item.amount.currency }
              : item.amount
          }
          signDisplay={item.direction === 'transfer' ? 'auto' : 'exceptZero'}
          className="font-semibold tabular-nums"
        />
        {onSwitchOff ? (
          <Button
            variant="secondary"
            onClick={() => {
              onSwitchOff(item.key);
            }}
          >
            {t('forecast.whatIf.switchOff')}
            <span className="sr-only">: {item.label}</span>
          </Button>
        ) : null}
      </div>
    </li>
  );
}

/** Every counted item once, grouped by week; each can be switched off (what-if). */
export function ItemsByWeek({
  items,
  onSwitchOff,
}: {
  items: readonly ForecastItem[];
  onSwitchOff: (key: string) => void;
}) {
  const { t, formatLocale } = useI18n();
  return (
    <div className="space-y-6">
      {byWeek(items).map(([week, list]) => (
        <section key={week} aria-labelledby={`week-${week}`}>
          <h3 id={`week-${week}`} className="text-sm font-bold text-fg">
            {t('forecast.items.weekOf', { date: formatLocalDate(week, formatLocale) })}
          </h3>
          <ul className="divide-y divide-line">
            {list.map((item) => (
              <ItemRow
                key={item.key}
                item={item}
                // A hypothetical item is removed from the what-if list instead.
                onSwitchOff={item.source_kind === 'what_if' ? null : onSwitchOff}
              />
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}
