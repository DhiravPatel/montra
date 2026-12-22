import { useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { MoneyText } from '@/shared/components/MoneyText';
import { Select } from '@/shared/components/Select';
import { EmptyState, LoadingState } from '@/shared/components/states';
import { usePreferences } from '@/shared/finance/reference';
import { formatLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { useSeriesReport } from '../api';
import { QueryError, RefreshFailed, StatTile } from '../components/Blocks';
import { SPENDING_TYPES, transactionsLink } from '../links';
import {
  type SpendingDay,
  calendarMonthRange,
  monthWeeks,
  parseCalendarMonth,
  seriesCurrencies,
  shiftCalendarMonth,
  spendingMonth,
  weekdayOrder,
} from '../spendingCalendar';

const NO_FILTERS = { accountId: '', categoryId: '', includePending: false } as const;
const LEVEL_BAR = ['', 'w-1/4', 'w-1/2', 'w-3/4', 'w-full'] as const;

function monthTitle(month: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, {
    month: 'long',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(new Date(`${month}-01T00:00:00Z`));
}

function weekdayName(day: number, locale: string, width: 'short' | 'long'): string {
  // 4 Jan 1970 was a Sunday.
  return new Intl.DateTimeFormat(locale, { weekday: width, timeZone: 'UTC' }).format(
    new Date(Date.UTC(1970, 0, 4 + day)),
  );
}

/**
 * Analytics → Calendar: one month of daily spending (net of refunds) with
 * no-spend days marked, from GET /analytics/expenses by day. Each day links
 * to its transactions. One currency at a time; amounts are never converted.
 */
export function SpendingCalendarView() {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const preferences = usePreferences();
  const [params, setParams] = useSearchParams();
  const today = todayInTimeZone(user.timezone);
  const currentMonth = today.slice(0, 7);
  const month = parseCalendarMonth(params.get('month')) ?? currentMonth;
  const { from, to } = calendarMonthRange(month);
  const report = useSeriesReport('expenses', { from, to, granularity: 'day' });
  const [chosenCurrency, setChosenCurrency] = useState('');
  const weekStart = preferences.data?.week_start ?? 1;
  const label = monthTitle(month, formatLocale);

  const goTo = (next: string) => {
    const updated = new URLSearchParams(params);
    if (next === currentMonth) updated.delete('month');
    else updated.set('month', next);
    setParams(updated, { replace: true });
  };

  let content;
  if (report.isPending) {
    content = <LoadingState label={t('analytics.spendingCalendar.loading')} />;
  } else if (report.isError && !report.data) {
    content = (
      <QueryError
        error={report.error}
        title={t('analytics.spendingCalendar.error')}
        retrying={report.isFetching}
        onRetry={() => {
          void report.refetch();
        }}
      />
    );
  } else {
    const series = report.data.window.from === from ? report.data.series : [];
    const currencies = seriesCurrencies(series, user.base_currency);
    const currency = currencies.includes(chosenCurrency)
      ? chosenCurrency
      : (currencies[0] ?? user.base_currency);
    const data = spendingMonth(series, currency, today);
    const nothing = data.elapsed > 0 && data.noSpendDays === data.elapsed && !report.isFetching;
    const dayLink = (date: string) =>
      transactionsLink({ from: date, to: date }, NO_FILTERS, { type: SPENDING_TYPES, currency });

    content = (
      <>
        {report.isError ? (
          <RefreshFailed
            message={t('analytics.spendingCalendar.error')}
            retrying={report.isFetching}
            onRetry={() => {
              void report.refetch();
            }}
          />
        ) : null}
        {currencies.length > 1 ? (
          <div className="mb-4 max-w-xs">
            <Select
              label={t('analytics.spendingCalendar.currency')}
              value={currency}
              options={currencies.map((code) => ({ value: code, label: code }))}
              onChange={(event) => {
                setChosenCurrency(event.target.value);
              }}
            />
          </div>
        ) : null}
        {data.elapsed > 0 ? (
          <dl className="mb-6 grid gap-3 sm:grid-cols-3">
            <StatTile
              label={t('analytics.spendingCalendar.noSpendDays')}
              note={t('analytics.spendingCalendar.ofDays', { count: data.elapsed })}
            >
              {data.noSpendDays}
            </StatTile>
            <StatTile label={t('analytics.spendingCalendar.longestRun')}>
              {t('analytics.spendingCalendar.days', { count: data.longestNoSpendRun })}
            </StatTile>
            <StatTile
              label={t('analytics.spendingCalendar.biggestDay')}
              note={data.biggest ? formatLocalDate(data.biggest.date, formatLocale) : undefined}
            >
              {data.biggest ? <MoneyText money={data.biggest.spent} /> : '—'}
            </StatTile>
          </dl>
        ) : null}
        {nothing ? (
          <EmptyState
            titleAs="p"
            icon="calendar"
            title={t('analytics.spendingCalendar.empty.title', { month: label })}
            description={t('analytics.spendingCalendar.empty.body')}
          />
        ) : null}
        <div className="overflow-x-auto">
          <table className="w-full min-w-[36rem] table-fixed border-separate border-spacing-1">
            <caption className="sr-only">
              {t('analytics.spendingCalendar.caption', { month: label, currency })}
            </caption>
            <thead>
              <tr>
                {weekdayOrder(weekStart).map((day) => (
                  <th
                    key={day}
                    scope="col"
                    abbr={weekdayName(day, formatLocale, 'long')}
                    className="pb-1 text-xs font-semibold text-fg-muted"
                  >
                    {weekdayName(day, formatLocale, 'short')}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {monthWeeks(month, weekStart).map((week) => (
                <tr key={week.find(Boolean) ?? 'empty'}>
                  {week.map((date, index) =>
                    date ? (
                      <DayCell
                        key={date}
                        date={date}
                        day={data.days.get(date)}
                        today={date === today}
                        href={dayLink(date)}
                      />
                    ) : (
                      <td key={`blank-${String(index)}`} aria-hidden="true" />
                    ),
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-fg-muted">
          <span className="inline-flex items-center gap-1.5">
            <Icon name="check" className="size-4 text-success" />
            {t('analytics.spendingCalendar.legendNoSpend')}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span aria-hidden="true" className="h-1.5 w-6 rounded-full bg-chart-1" />
            {t('analytics.spendingCalendar.legendBar')}
          </span>
        </p>
      </>
    );
  }

  return (
    <Card>
      <div className="mb-5 flex flex-wrap items-center gap-2">
        <IconButton
          icon="chevron-left"
          label={t('analytics.spendingCalendar.previous')}
          onClick={() => {
            goTo(shiftCalendarMonth(month, -1));
          }}
        />
        <h2 className="min-w-[min(10rem,100%)] text-center text-lg font-bold tracking-tight text-fg">
          {label}
        </h2>
        <IconButton
          icon="chevron-right"
          label={t('analytics.spendingCalendar.next')}
          onClick={() => {
            goTo(shiftCalendarMonth(month, 1));
          }}
        />
        {month === currentMonth ? null : (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              goTo(currentMonth);
            }}
          >
            {t('analytics.spendingCalendar.thisMonth')}
          </Button>
        )}
      </div>
      {content}
    </Card>
  );
}

function DayCell({
  date,
  day,
  today,
  href,
}: {
  date: string;
  day: SpendingDay | undefined;
  today: boolean;
  href: string;
}) {
  const { t, formatLocale, amountsHidden } = useI18n();
  const formatMoney = useFormatMoney();
  const number = Number(date.slice(8));
  const fullDate = formatLocalDate(date, formatLocale, 'long');
  const future = !day || day.future;
  const base = cx(
    'flex h-20 flex-col justify-between rounded-lg border p-2 text-start',
    today ? 'border-accent' : 'border-line',
    day?.noSpend ? 'bg-success-soft' : 'bg-surface',
  );
  const head = (
    <span className="flex items-center justify-between text-xs font-semibold text-fg-muted">
      <span aria-hidden="true">{number}</span>
      {day?.noSpend ? <Icon name="check" className="size-4 text-success" /> : null}
    </span>
  );
  if (future) {
    return (
      <td className="align-top">
        <div className={cx(base, 'opacity-60')}>
          {head}
          <span className="sr-only">{fullDate}</span>
        </div>
      </td>
    );
  }
  return (
    <td className="align-top">
      <Link
        to={href}
        className={cx(
          base,
          'hover:border-line-strong focus-visible:outline-2 focus-visible:outline-focus',
        )}
        aria-label={
          day.noSpend
            ? t('analytics.spendingCalendar.dayNoSpend', { date: fullDate })
            : t('analytics.spendingCalendar.daySpent', {
                date: fullDate,
                amount: amountsHidden ? t('amounts.hiddenValue') : formatMoney(day.spent),
              })
        }
      >
        {head}
        {day.noSpend ? null : (
          <span className="block min-w-0">
            <span aria-hidden="true">
              <MoneyText money={day.spent} className="block truncate text-sm font-semibold" />
            </span>
            <span aria-hidden="true" className="mt-1 block h-1.5 rounded-full bg-surface-muted">
              <span className={cx('block h-1.5 rounded-full bg-chart-1', LEVEL_BAR[day.level])} />
            </span>
          </span>
        )}
      </Link>
    </td>
  );
}
