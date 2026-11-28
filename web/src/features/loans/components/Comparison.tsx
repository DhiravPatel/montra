import type { ReactNode } from 'react';
import { Disclosure } from '@/shared/components/Disclosure';
import { MoneyText } from '@/shared/components/MoneyText';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { LoanComparison } from '../types';
import { EstimateNote, ExplanationList, FigureExplanation } from './Explanation';
import { findExplanation } from '../explain';
import { ScheduleTable } from './ScheduleTable';
import { ScrollRegion } from './ScrollRegion';

/**
 * Old and new schedules side by side (WAVE3 §1.5 C, D): interest saved
 * (exactly the difference of the two schedules), months saved, the EMI
 * change and the new end date, each with how it is calculated.
 */
export function ComparisonView({ comparison }: { comparison: LoanComparison }) {
  const { t, formatLocale } = useI18n();
  const { before, after } = comparison;
  const rows: { key: string; label: string; before: ReactNode; after: ReactNode }[] = [
    {
      key: 'emi',
      label: t('loans.compare.emi'),
      before: <MoneyText money={before.emi} />,
      after: <MoneyText money={after.emi} />,
    },
    {
      key: 'end',
      label: t('loans.compare.endOn'),
      before: formatLocalDate(before.end_on, formatLocale),
      after: formatLocalDate(after.end_on, formatLocale),
    },
    {
      key: 'installments',
      label: t('loans.compare.installments'),
      before: before.installments,
      after: after.installments,
    },
    {
      key: 'interest',
      label: t('loans.compare.totalInterest'),
      before: <MoneyText money={before.total_interest} />,
      after: <MoneyText money={after.total_interest} />,
    },
    {
      key: 'remaining',
      label: t('loans.compare.remainingInterest'),
      before: <MoneyText money={before.remaining_interest} />,
      after: <MoneyText money={after.remaining_interest} />,
    },
    {
      key: 'paid',
      label: t('loans.compare.totalPaid'),
      before: <MoneyText money={before.total_paid} />,
      after: <MoneyText money={after.total_paid} />,
    },
  ];
  return (
    <div className="space-y-4">
      {comparison.estimate ? <EstimateNote estimate={comparison.estimate} /> : null}
      <dl className="grid gap-3 sm:grid-cols-3">
        <div className="rounded-lg bg-surface-muted p-4">
          <dt className="text-sm text-fg-muted">{t('loans.compare.interestSaved')}</dt>
          <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
            <MoneyText money={comparison.interest_saved} />
          </dd>
          <dd>
            <FigureExplanation
              explanation={findExplanation(comparison.explanations, 'interest_saved')}
            />
          </dd>
        </div>
        <div className="rounded-lg bg-surface-muted p-4">
          <dt className="text-sm text-fg-muted">{t('loans.compare.monthsSaved')}</dt>
          <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
            {t('loans.months', { count: comparison.months_saved })}
          </dd>
          <dd>
            <FigureExplanation
              explanation={findExplanation(comparison.explanations, 'months_saved')}
            />
          </dd>
        </div>
        <div className="rounded-lg bg-surface-muted p-4">
          <dt className="text-sm text-fg-muted">{t('loans.compare.emiChange')}</dt>
          <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
            <MoneyText money={comparison.emi_change} signDisplay="exceptZero" />
          </dd>
          <dd>
            <FigureExplanation
              explanation={findExplanation(comparison.explanations, 'emi_change')}
            />
          </dd>
        </div>
      </dl>
      <ScrollRegion label={t('loans.compare.caption')}>
        <table className="w-full min-w-max border-collapse text-sm">
          <caption className="sr-only">{t('loans.compare.caption')}</caption>
          <thead>
            <tr className="border-b border-line">
              <th scope="col" className="py-2 pe-4 text-start font-medium text-fg-muted">
                {t('loans.compare.figure')}
              </th>
              <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                {t('loans.compare.before')}
              </th>
              <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                {t('loans.compare.after')}
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.key} className="border-b border-line last:border-b-0">
                <th scope="row" className="py-2 pe-4 text-start font-normal text-fg">
                  {row.label}
                </th>
                <td className="py-2 pe-4 text-end tabular-nums">{row.before}</td>
                <td className="py-2 pe-4 text-end font-medium tabular-nums">{row.after}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </ScrollRegion>
      <p className="text-sm text-fg-muted">
        {t('loans.compare.fromInstallment', { number: comparison.from_installment })}
      </p>
      <ExplanationList
        explanations={comparison.explanations}
        exclude={['interest_saved', 'months_saved', 'emi_change']}
      />
      <Disclosure summary={t('loans.compare.showCurrentSchedule')}>
        <ScheduleTable rows={before.rows} caption={t('loans.compare.currentSchedule')} />
      </Disclosure>
      <Disclosure summary={t('loans.compare.showSchedule')}>
        <ScheduleTable rows={after.rows} caption={t('loans.compare.newSchedule')} />
      </Disclosure>
    </div>
  );
}
