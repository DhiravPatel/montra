import { Alert } from '@/shared/components/Alert';
import { MoneyText } from '@/shared/components/MoneyText';
import { Spinner } from '@/shared/components/Spinner';
import { isZeroDecimal } from '@/shared/formatting/decimal';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { loanErrorMessage } from '../errors';
import type { LoanPreview } from '../types';
import { ExplanationList, FigureExplanation } from './Explanation';
import { findExplanation } from '../explain';
import { NoCostCard } from './NoCostCard';
import { ScheduleTable } from './ScheduleTable';

/**
 * The live schedule preview of the add/edit form: EMI, total interest and
 * end date with how each is calculated, then every row. Computed by the
 * API from the terms as typed; nothing is saved.
 */
export function PreviewPanel({
  preview,
  error,
  waiting,
  updating,
}: {
  preview: LoanPreview | undefined;
  error: unknown;
  /** The terms are not complete yet. */
  waiting: boolean;
  updating: boolean;
}) {
  const { t, formatLocale } = useI18n();
  return (
    <section
      aria-labelledby="loan-preview-title"
      aria-busy={updating}
      className="space-y-4 self-start rounded-2xl border border-line bg-surface p-5 shadow-card sm:p-6"
    >
      <div className="flex flex-wrap items-center gap-3">
        <h2 id="loan-preview-title" className="text-lg font-bold tracking-tight text-fg">
          {t('loans.preview.title')}
        </h2>
        {updating ? (
          <span className="inline-flex items-center gap-2 text-sm text-fg-muted" role="status">
            <Spinner size="sm" />
            {t('loans.preview.updating')}
          </span>
        ) : null}
      </div>
      <p className="text-sm text-fg-muted">{t('loans.preview.notSaved')}</p>
      {error ? (
        <Alert tone="warning" live="polite">
          {loanErrorMessage(error, t)}
        </Alert>
      ) : null}
      {waiting && !preview ? (
        <p className="rounded-lg bg-surface-muted p-4 text-sm text-fg-muted">
          {t('loans.preview.waiting')}
        </p>
      ) : null}
      {preview ? (
        <div className="space-y-4">
          <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div className="rounded-lg bg-surface-muted p-4">
              <dt className="text-sm text-fg-muted">{t('loans.preview.emi')}</dt>
              <dd className="mt-1 text-xl font-bold tracking-tight text-fg">
                <MoneyText money={preview.emi} />
              </dd>
              <dd>
                <FigureExplanation
                  explanation={
                    findExplanation(preview.explanations, 'emi') ??
                    findExplanation(preview.explanations, 'tenure_from_emi')
                  }
                />
              </dd>
            </div>
            <div className="rounded-lg bg-surface-muted p-4">
              <dt className="text-sm text-fg-muted">{t('loans.preview.totalInterest')}</dt>
              <dd className="mt-1 text-xl font-bold tracking-tight text-fg">
                <MoneyText money={preview.totals.interest} />
              </dd>
              <dd>
                <FigureExplanation
                  explanation={findExplanation(preview.explanations, 'total_interest')}
                />
              </dd>
            </div>
            <div className="rounded-lg bg-surface-muted p-4">
              <dt className="text-sm text-fg-muted">{t('loans.preview.endOn')}</dt>
              <dd className="mt-1 text-xl font-bold tracking-tight text-fg">
                {formatLocalDate(preview.end_on, formatLocale)}
              </dd>
              <dd>
                <FigureExplanation
                  explanation={findExplanation(preview.explanations, 'end_date')}
                />
              </dd>
            </div>
            <div className="rounded-lg bg-surface-muted p-4">
              <dt className="text-sm text-fg-muted">{t('loans.preview.tenure')}</dt>
              <dd className="mt-1 text-xl font-bold tracking-tight text-fg">
                {t('loans.months', { count: preview.tenure_months })}
              </dd>
              <dd className="text-sm text-fg-muted">
                {t('loans.preview.firstDue', {
                  date: formatLocalDate(preview.first_due_on, formatLocale),
                })}
              </dd>
            </div>
          </dl>
          <dl className="grid gap-2 text-sm sm:grid-cols-2">
            <div className="flex flex-wrap justify-between gap-2">
              <dt className="text-fg-muted">{t('loans.totals.paid')}</dt>
              <dd>
                <MoneyText money={preview.totals.paid} />
              </dd>
            </div>
            <div className="flex flex-wrap justify-between gap-2">
              <dt className="text-fg-muted">{t('loans.totals.principal')}</dt>
              <dd>
                <MoneyText money={preview.totals.principal} />
              </dd>
            </div>
            {!isZeroDecimal(preview.totals.rounding_difference.amount) ? (
              <div className="flex flex-wrap justify-between gap-2">
                <dt className="text-fg-muted">{t('loans.totals.roundingDifference')}</dt>
                <dd>
                  <MoneyText money={preview.totals.rounding_difference} signDisplay="exceptZero" />
                </dd>
              </div>
            ) : null}
          </dl>
          {preview.no_cost ? (
            <NoCostCard noCost={preview.no_cost} explanations={preview.explanations} />
          ) : null}
          <ExplanationList
            explanations={preview.explanations}
            exclude={['emi', 'tenure_from_emi', 'total_interest', 'end_date']}
          />
          <ScheduleTable rows={preview.rows} caption={t('loans.preview.scheduleCaption')} />
        </div>
      ) : null}
    </section>
  );
}
