import { Disclosure } from '@/shared/components/Disclosure';
import { MoneyText } from '@/shared/components/MoneyText';
import { formatLocalDate } from '@/shared/formatting/dates';
import { negateDecimal } from '@/shared/formatting/decimal';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { sourceKindLook } from '../labels';
import type { SafeToSpend, SafeToSpendItem } from '../types';
import { ItemLink } from './ItemLink';

/** The headline figure for one currency: an allowance, or "Short by X before <date>". */
export function SafeToSpendFigure({ safe, className }: { safe: SafeToSpend; className?: string }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  if (safe.short && safe.short_by) {
    return (
      <p className={className} data-testid={`safe-short-${safe.currency}`}>
        {t('forecast.safe.shortBy', {
          amount: formatMoney(safe.short_by),
          date: formatLocalDate(safe.before, formatLocale),
        })}
      </p>
    );
  }
  return <MoneyText money={safe.amount} className={cx('block', className)} />;
}

/** "Before your next income on …" or "No income is scheduled in the next N days, so …". */
export function SafeToSpendWindow({
  safe,
  horizonDays,
}: {
  safe: SafeToSpend;
  horizonDays: number;
}) {
  const { t, formatLocale } = useI18n();
  if (safe.no_income_in_horizon) {
    return (
      <>
        {t('forecast.safe.noIncome', {
          days: horizonDays,
          date: formatLocalDate(safe.window_to, formatLocale),
        })}
      </>
    );
  }
  return (
    <>
      {safe.next_income_on
        ? t('forecast.safe.untilIncome', {
            date: formatLocalDate(safe.next_income_on, formatLocale),
          })
        : t('forecast.safe.until', { date: formatLocalDate(safe.window_to, formatLocale) })}
    </>
  );
}

function ItemRows({ items }: { items: readonly SafeToSpendItem[] }) {
  const { t, formatLocale } = useI18n();
  return (
    <ul className="divide-y divide-line">
      {items.map((item) => (
        <li
          key={item.key}
          className="flex flex-wrap items-start justify-between gap-x-4 gap-y-1 py-2"
        >
          <span className="min-w-0">
            <ItemLink label={item.label} link={item.link} />
            <span className="block text-sm text-fg-muted">
              {t(sourceKindLook[item.source_kind].label)} ·{' '}
              <time dateTime={item.date}>{formatLocalDate(item.date, formatLocale)}</time>
            </span>
          </span>
          <MoneyText money={item.amount} className="tabular-nums" />
        </li>
      ))}
    </ul>
  );
}

/**
 * How safe to spend is worked out (R5), collapsed by default: the formula
 * with the actual figures, the window, the spending accounts with their
 * buffers, every counted outflow and the income that is not counted yet.
 */
export function SafeToSpendBreakdown({ safe }: { safe: SafeToSpend }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  return (
    <Disclosure
      summary={t('forecast.safe.showFormula', { currency: safe.currency })}
      className="mt-4"
    >
      <div className="space-y-4 text-sm">
        <p className="font-medium" data-testid={`safe-formula-${safe.currency}`}>
          {t('forecast.safe.formula', {
            balance: formatMoney(safe.balance),
            outflows: formatMoney(safe.outflows),
            buffers: formatMoney(safe.buffers),
            result:
              safe.short && safe.short_by
                ? formatMoney({
                    amount: negateDecimal(safe.short_by.amount),
                    currency: safe.currency,
                  })
                : formatMoney(safe.amount),
          })}
        </p>
        <p className="text-fg-muted">{t('forecast.safe.formulaWords')}</p>
        <p>
          {t('forecast.safe.window', {
            from: formatLocalDate(safe.window_from, formatLocale),
            to: formatLocalDate(safe.window_to, formatLocale),
          })}
        </p>
        <div>
          <h3 className="font-semibold">{t('forecast.safe.accounts')}</h3>
          {safe.accounts.length === 0 ? (
            <p className="text-fg-muted">{t('forecast.safe.noAccounts')}</p>
          ) : (
            <ul className="divide-y divide-line">
              {safe.accounts.map((account) => (
                <li
                  key={account.account_id}
                  className="flex flex-wrap items-start justify-between gap-x-4 gap-y-1 py-2"
                >
                  <span className="font-semibold break-words">{account.name}</span>
                  <span className="text-end">
                    <MoneyText money={account.balance} className="block tabular-nums" />
                    <span className="block text-fg-muted">
                      {t('forecast.safe.accountBuffer', { amount: formatMoney(account.buffer) })}
                    </span>
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>
        <div>
          <h3 className="font-semibold">
            {t('forecast.safe.itemsCounted', { count: safe.items.length })}
          </h3>
          {safe.items.length === 0 ? (
            <p className="text-fg-muted">{t('forecast.safe.noOutflows')}</p>
          ) : (
            <ItemRows items={safe.items} />
          )}
        </div>
        {safe.income_not_counted.length > 0 ? (
          <div>
            <h3 className="font-semibold">{t('forecast.safe.incomeNotCounted')}</h3>
            <p className="text-fg-muted">{t('forecast.safe.incomeNotCountedHelp')}</p>
            <ItemRows items={safe.income_not_counted} />
          </div>
        ) : null}
      </div>
    </Disclosure>
  );
}
