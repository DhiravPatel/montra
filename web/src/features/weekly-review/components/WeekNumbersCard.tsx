import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { TextLink } from '@/shared/components/TextLink';
import { formatLocalDate, formatLocalDateRange } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { numbersNote } from '../labels';
import type { WeekCurrencyNumbers, WeekNumbers } from '../types';

function Row({ label, money }: { label: string; money: WeekCurrencyNumbers['spending'] }) {
  return (
    <div className="flex flex-wrap items-baseline justify-between gap-x-3">
      <dt className="text-sm text-fg-muted">{label}</dt>
      <dd className="font-semibold">
        <MoneyText money={money} />
      </dd>
    </div>
  );
}

function CurrencyNumbers({ numbers }: { numbers: WeekCurrencyNumbers }) {
  const { t, formatLocale } = useI18n();
  const largest = numbers.largest_transaction;
  return (
    <li
      className="rounded-lg bg-surface-muted p-4"
      data-testid={`week-numbers-${numbers.currency}`}
    >
      <h3 className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
        {numbers.currency}
      </h3>
      <dl className="mt-2 space-y-1">
        <Row label={t('weeklyReview.numbers.spending')} money={numbers.spending} />
        <Row label={t('weeklyReview.numbers.previousSpending')} money={numbers.previous_spending} />
        <div className="flex flex-wrap items-baseline justify-between gap-x-3">
          <dt className="text-sm text-fg-muted">{t('weeklyReview.numbers.change')}</dt>
          <dd className="font-semibold">
            <MoneyText money={numbers.spending_change} signDisplay="exceptZero" />
          </dd>
        </div>
        <Row label={t('weeklyReview.numbers.income')} money={numbers.income} />
        <Row label={t('weeklyReview.numbers.previousIncome')} money={numbers.previous_income} />
        <div className="flex flex-wrap items-baseline justify-between gap-x-3">
          <dt className="text-sm text-fg-muted">{t('weeklyReview.numbers.change')}</dt>
          <dd className="font-semibold">
            <MoneyText money={numbers.income_change} signDisplay="exceptZero" />
          </dd>
        </div>
      </dl>
      <h4 className="mt-4 text-sm font-semibold">{t('weeklyReview.numbers.topCategories')}</h4>
      {numbers.top_categories.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('weeklyReview.numbers.noSpending')}</p>
      ) : (
        <ol className="mt-1 space-y-1 text-sm">
          {numbers.top_categories.map((category) => (
            <li
              key={category.category_id ?? 'uncategorized'}
              className="flex flex-wrap justify-between gap-x-3"
            >
              <TextLink to={category.link}>
                {category.category_id ? category.name : t('weeklyReview.numbers.uncategorized')}
              </TextLink>
              <MoneyText money={category.amount} />
            </li>
          ))}
        </ol>
      )}
      {largest ? (
        <>
          <h4 className="mt-4 text-sm font-semibold">{t('weeklyReview.numbers.largest')}</h4>
          <p className="mt-1 flex flex-wrap justify-between gap-x-3 text-sm">
            <TextLink to={largest.link}>
              {largest.merchant_name ??
                largest.description ??
                largest.category_name ??
                t('weeklyReview.numbers.aTransaction')}
            </TextLink>
            <span>
              <MoneyText money={largest.amount} /> ·{' '}
              <time dateTime={largest.local_date}>
                {formatLocalDate(largest.local_date, formatLocale)}
              </time>
            </span>
          </p>
        </>
      ) : null}
    </li>
  );
}

/** The week in numbers: shown in the app only, never in a notification. */
export function WeekNumbersCard({ numbers }: { numbers: WeekNumbers }) {
  const { t, formatLocale } = useI18n();
  return (
    <Card
      title={t('weeklyReview.numbers.title')}
      description={t('weeklyReview.numbers.description', {
        week: formatLocalDateRange(numbers.from, numbers.to, formatLocale),
        previous: formatLocalDateRange(numbers.previous_from, numbers.previous_to, formatLocale),
      })}
    >
      {numbers.currencies.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('weeklyReview.numbers.empty')}</p>
      ) : (
        <ul className="grid gap-3 md:grid-cols-2">
          {numbers.currencies.map((currency) => (
            <CurrencyNumbers key={currency.currency} numbers={currency} />
          ))}
        </ul>
      )}
      <ul className="mt-3 list-disc space-y-1 ps-5 text-xs text-fg-muted">
        {numbers.note_codes.map((code) => (
          <li key={code}>{t(numbersNote[code])}</li>
        ))}
      </ul>
    </Card>
  );
}
