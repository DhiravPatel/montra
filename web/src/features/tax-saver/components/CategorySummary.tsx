import { useId } from 'react';
import { Link } from 'react-router';
import type { Money } from '@/shared/api/types';
import { Icon } from '@/shared/components/Icon';
import { ProgressMeter } from '@/shared/components/ProgressMeter';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { taxCategoryPath } from '@/shared/config/paths';
import { formatMoney } from '@/shared/formatting/money';
import { useI18n } from '@/shared/i18n/I18nContext';
import { isPositive, shareOfLimitBp } from '../format';
import { categoryIcon, categoryLabel, withinLabel } from '../labels';
import type { TaxCategoryRow } from '../types';
import { CategoryExplanation } from './Explanation';

/** The section reference from the year's table, with "formerly 80C" when the table gives one. */
export function SectionText({
  row,
}: {
  row: Pick<TaxCategoryRow, 'section_label' | 'former_section'>;
}) {
  const { t } = useI18n();
  return (
    <span className="text-sm text-fg-muted">
      <span lang="en">{row.section_label}</span>
      {row.former_section ? (
        <>
          {' · '}
          {t('taxSaver.formerly', { section: row.former_section })}
        </>
      ) : null}
    </span>
  );
}

/**
 * One category of a year: its total against the limit. The bar draws
 * `counted` (capped at the limit by the API), the excess is said
 * separately, and the remaining room is never negative. Categories without
 * a limit are tracked; categories counted inside another limit say so.
 */
export function CategorySummary({
  row,
  year,
  link = true,
  headingLevel = 'h3',
}: {
  row: TaxCategoryRow;
  year: number;
  /** Link the name to the category's entries (the overview). */
  link?: boolean;
  headingLevel?: 'h2' | 'h3';
}) {
  const { t, formatLocale } = useI18n();
  const headingId = useId();
  const money = (value: Money) => formatMoney(value.amount, value.currency, formatLocale);
  const name = t(categoryLabel[row.category]);
  const Heading = headingLevel;
  const limit = row.limit;
  const full = limit !== undefined && row.remaining !== undefined && !isPositive(row.remaining);
  return (
    <article aria-labelledby={headingId} className="space-y-3">
      <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-1">
        <Heading
          id={headingId}
          className="flex items-center gap-2 text-base font-bold tracking-tight text-fg"
        >
          <Icon name={categoryIcon[row.category]} className="size-4 shrink-0 text-fg-muted" />
          {link ? (
            <Link
              to={taxCategoryPath(year, row.category)}
              className="underline-offset-4 hover:underline"
            >
              {name}
            </Link>
          ) : (
            name
          )}
        </Heading>
        <SectionText row={row} />
      </div>
      {limit ? (
        <div className="space-y-1.5">
          <ProgressMeter
            percentBp={shareOfLimitBp(row.counted, limit)}
            label={t('taxSaver.bar.label', { category: name })}
            valueText={t('taxSaver.bar.countedOf', {
              counted: money(row.counted),
              limit: money(limit),
            })}
            tone={full ? 'success' : 'accent'}
          />
          <p className="flex flex-wrap justify-between gap-x-4 gap-y-1 text-sm text-fg">
            <span className="font-semibold">
              {t('taxSaver.bar.countedOf', { counted: money(row.counted), limit: money(limit) })}
            </span>
            {row.remaining ? (
              <span>
                {isPositive(row.remaining)
                  ? t('taxSaver.bar.remaining', { amount: money(row.remaining) })
                  : t('taxSaver.bar.full')}
              </span>
            ) : null}
          </p>
          {isPositive(row.excess) ? (
            <p className="flex items-start gap-2 text-sm text-fg">
              <Icon name="alert-triangle" className="mt-0.5 size-4 shrink-0 text-warning" />
              {t('taxSaver.bar.excess', { amount: money(row.excess) })}
            </p>
          ) : null}
        </div>
      ) : (
        <p className="text-sm text-fg">
          {row.within ? (
            <span className="font-medium">
              {t('taxSaver.bar.total', { amount: money(row.total) })}
            </span>
          ) : (
            <span className="font-medium">
              {t('taxSaver.bar.tracked', { amount: money(row.total) })}
            </span>
          )}
        </p>
      )}
      {row.within ? (
        <p className="text-sm text-fg-muted">
          {t('taxSaver.bar.within', { other: t(withinLabel[row.within]) })}
        </p>
      ) : null}
      <dl className="flex flex-wrap gap-x-6 gap-y-1 text-sm">
        <div className="flex gap-1.5">
          <dt className="text-fg-muted">{t('taxSaver.breakdown.entered')}</dt>
          <dd className="tabular-nums">{money(row.entered)}</dd>
        </div>
        <div className="flex gap-1.5">
          <dt className="text-fg-muted">{t('taxSaver.breakdown.pulled')}</dt>
          <dd className="tabular-nums">{money(row.pulled)}</dd>
        </div>
        {isPositive(row.included) ? (
          <div className="flex gap-1.5">
            <dt className="text-fg-muted">{t('taxSaver.breakdown.included')}</dt>
            <dd className="tabular-nums">{money(row.included)}</dd>
          </div>
        ) : null}
        {row.donation_50 ? (
          <div className="flex gap-1.5">
            <dt className="text-fg-muted">{t('taxSaver.breakdown.donation50')}</dt>
            <dd className="tabular-nums">{money(row.donation_50)}</dd>
          </div>
        ) : null}
        {row.donation_100 ? (
          <div className="flex gap-1.5">
            <dt className="text-fg-muted">{t('taxSaver.breakdown.donation100')}</dt>
            <dd className="tabular-nums">{money(row.donation_100)}</dd>
          </div>
        ) : null}
        {row.checkup_self_family ? (
          <div className="flex gap-1.5">
            <dt className="text-fg-muted">{t('taxSaver.breakdown.checkupSelf')}</dt>
            <dd className="tabular-nums">{money(row.checkup_self_family)}</dd>
          </div>
        ) : null}
        {row.checkup_parents ? (
          <div className="flex gap-1.5">
            <dt className="text-fg-muted">{t('taxSaver.breakdown.checkupParents')}</dt>
            <dd className="tabular-nums">{money(row.checkup_parents)}</dd>
          </div>
        ) : null}
        <div className="flex gap-1.5">
          <dt className="text-fg-muted">{t('taxSaver.breakdown.entries')}</dt>
          <dd className="tabular-nums">{row.entry_count}</dd>
        </div>
      </dl>
      {row.senior_variant ? (
        <p>
          <StatusBadge tone="info" icon="user">
            {t('taxSaver.bar.senior')}
          </StatusBadge>
        </p>
      ) : null}
      {row.note ? (
        <p lang="en" className="text-sm text-fg-muted">
          {row.note}
        </p>
      ) : null}
      <CategoryExplanation explanation={row.explanation} figure={name} />
    </article>
  );
}
