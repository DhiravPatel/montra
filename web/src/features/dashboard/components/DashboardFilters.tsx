import { Select } from '@/shared/components/Select';
import { DateRangeFields } from '@/shared/finance/components/DateRangeFields';
import { accountGroups, categoryOptions } from '@/shared/finance/options';
import { useAccounts, useCategories } from '@/shared/finance/reference';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import type { DashboardFilters as Filters } from '../filters';

interface DashboardFiltersProps {
  value: Filters;
  onChange: (next: Filters) => void;
  rangeError?: string | undefined;
}

/** One filter row above every widget; all widgets use the same slice (spec §4.2 filters). */
export function DashboardFilters({ value, onChange, rangeError }: DashboardFiltersProps) {
  const { t, formatLocale } = useI18n();
  const accounts = useAccounts();
  const categories = useCategories();
  const currencies = [...new Set((accounts.data ?? []).map((account) => account.currency))].sort();
  return (
    <section
      aria-label={t('dashboard.filters.label')}
      className="mb-5 rounded-2xl border border-line bg-surface p-3 shadow-card sm:mb-6 sm:p-5"
    >
      {/* Phones: two fields share a row (the bases are in rem, so at large
          text sizes each field takes a row of its own again); a custom range
          keeps a full row for its dates. A long choice ends in an ellipsis. */}
      <div
        className={cx(
          'flex flex-wrap items-end gap-x-3 gap-y-2.5 sm:gap-3',
          'max-sm:[&_select]:text-ellipsis max-sm:[&>div]:flex-1 max-sm:[&>div]:basis-[8.5rem]',
          'max-sm:[&>div:first-child>div]:min-w-[min(8.5rem,100%)]',
          value.range === 'custom' && 'max-sm:[&>div:first-child]:basis-full',
        )}
      >
        <DateRangeFields
          value={{ range: value.range, from: value.from, to: value.to }}
          error={rangeError}
          onChange={(next) => {
            if (next.range === 'all') return;
            onChange({ ...value, range: next.range, from: next.from, to: next.to });
          }}
        />
        <Select
          label={t('transactions.filters.account')}
          optional
          placeholder={t('dashboard.filters.allAccounts')}
          value={value.accountId}
          groups={accountGroups(accounts.data ?? [], t)}
          className="min-w-[min(8.5rem,100%)] sm:min-w-[min(12rem,100%)]"
          onChange={(event) => {
            onChange({ ...value, accountId: event.target.value });
          }}
        />
        <Select
          label={t('transactions.filters.category')}
          optional
          placeholder={t('transactions.filters.anyCategory')}
          value={value.categoryId}
          options={categoryOptions(categories.data ?? [], t, formatLocale)}
          className="min-w-[min(8.5rem,100%)] sm:min-w-[min(12rem,100%)]"
          onChange={(event) => {
            onChange({ ...value, categoryId: event.target.value });
          }}
        />
        {currencies.length > 1 ? (
          <Select
            label={t('common.currency')}
            optional
            placeholder={t('dashboard.filters.allCurrencies')}
            value={value.currency}
            options={currencies.map((code) => ({ value: code, label: code }))}
            className="min-w-[min(8.5rem,100%)] sm:min-w-[min(9rem,100%)]"
            onChange={(event) => {
              onChange({ ...value, currency: event.target.value });
            }}
          />
        ) : null}
        <label className="inline-flex min-h-11 cursor-pointer items-center gap-2 text-sm text-fg">
          <input
            type="checkbox"
            checked={value.includePending}
            onChange={(event) => {
              onChange({ ...value, includePending: event.target.checked });
            }}
            className="size-5 accent-accent"
          />
          {t('dashboard.filters.includePending')}
        </label>
      </div>
    </section>
  );
}
