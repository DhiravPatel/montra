import { type ReactNode, useId, useState } from 'react';
import type { Money } from '@/shared/api/types';
import { Checkbox } from '@/shared/components/Checkbox';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { isZeroDecimal } from '@/shared/formatting/decimal';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { installmentStatusLook, rowKindLabel } from '../labels';
import type { LoanInstallment, LoanRow } from '../types';
import { ScrollRegion } from './ScrollRegion';

type AnyRow = LoanRow | LoanInstallment;

function isInstallment(row: AnyRow): row is LoanInstallment {
  return 'status' in row;
}

function nonZero(money: Money | undefined): boolean {
  return money !== undefined && !isZeroDecimal(money.amount);
}

const cell = 'px-3 py-2 text-end tabular-nums whitespace-nowrap';
const head = 'px-3 py-2 text-end font-medium text-fg-muted whitespace-nowrap';

/** The status of one installment as a chip (icon + words, never color alone). */
export function InstallmentStatusChip({ status }: { status: LoanInstallment['status'] }) {
  const { t } = useI18n();
  const look = installmentStatusLook[status];
  return (
    <StatusBadge tone={look.tone} icon={look.icon}>
      {t(look.label)}
    </StatusBadge>
  );
}

interface ScheduleTableProps {
  rows: readonly AnyRow[];
  caption: string;
  /** Lender schedule: show Montra's formula and the difference per row. */
  lender?: boolean;
  /** Linked payments and actions of a stored installment (the loan page). */
  renderPayments?: (row: LoanInstallment) => ReactNode;
}

/**
 * The amortization schedule: opening balance, installment, interest,
 * principal, prepayment and closing balance per row, with each row's
 * status and payments on a saved loan. The rounded interest is shown; the
 * exact (unrounded) interest can be shown as a column too.
 */
export function ScheduleTable({
  rows,
  caption,
  lender = false,
  renderPayments,
}: ScheduleTableProps) {
  const { t, formatLocale } = useI18n();
  const [showExact, setShowExact] = useState(false);
  const exactId = useId();
  const withPrepayment = rows.some((row) => nonZero(row.prepayment));
  const withCapitalized = rows.some((row) => nonZero(row.capitalized));
  const withCharge = rows.some((row) => nonZero(row.charge));
  const withStatus = rows.some(isInstallment);
  const withLender = lender && rows.some((row) => isInstallment(row) && row.formula);

  return (
    <div className="space-y-2">
      <Checkbox
        id={exactId}
        label={t('loans.schedule.showExact')}
        checked={showExact}
        onChange={(event) => {
          setShowExact(event.target.checked);
        }}
      />
      <ScrollRegion label={caption} className="rounded-lg border border-line">
        <table className="w-full min-w-max border-collapse text-sm">
          <caption className="sr-only">{caption}</caption>
          <thead className="bg-surface-muted">
            <tr className="border-b border-line">
              <th scope="col" className="px-3 py-2 text-start font-medium text-fg-muted">
                {t('loans.schedule.number')}
              </th>
              <th scope="col" className="px-3 py-2 text-start font-medium text-fg-muted">
                {t('loans.schedule.dueOn')}
              </th>
              <th scope="col" className={head}>
                {t('loans.schedule.opening')}
              </th>
              <th scope="col" className={head}>
                {t('loans.schedule.installment')}
              </th>
              <th scope="col" className={head}>
                {t('loans.schedule.interest')}
              </th>
              {showExact ? (
                <th scope="col" className={head}>
                  {t('loans.schedule.interestExact')}
                </th>
              ) : null}
              <th scope="col" className={head}>
                {t('loans.schedule.principal')}
              </th>
              {withCapitalized ? (
                <th scope="col" className={head}>
                  {t('loans.schedule.capitalized')}
                </th>
              ) : null}
              {withPrepayment ? (
                <th scope="col" className={head}>
                  {t('loans.schedule.prepayment')}
                </th>
              ) : null}
              {withCharge ? (
                <th scope="col" className={head}>
                  {t('loans.schedule.charge')}
                </th>
              ) : null}
              <th scope="col" className={head}>
                {t('loans.schedule.closing')}
              </th>
              {withLender ? (
                <>
                  <th scope="col" className={head}>
                    {t('loans.schedule.formulaInstallment')}
                  </th>
                  <th scope="col" className={head}>
                    {t('loans.schedule.installmentDiff')}
                  </th>
                  <th scope="col" className={head}>
                    {t('loans.schedule.interestDiff')}
                  </th>
                </>
              ) : null}
              {withStatus ? (
                <th scope="col" className="px-3 py-2 text-start font-medium text-fg-muted">
                  {t('loans.schedule.status')}
                </th>
              ) : null}
              {renderPayments ? (
                <th scope="col" className="px-3 py-2 text-start font-medium text-fg-muted">
                  {t('loans.schedule.payments')}
                </th>
              ) : null}
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr
                key={`${row.number}-${row.kind}-${row.due_on}`}
                className="border-b border-line align-top last:border-b-0"
              >
                <th scope="row" className="px-3 py-2 text-start font-medium text-fg">
                  {row.number}
                  {row.kind !== 'installment' ? (
                    <span className="block text-xs font-normal text-fg-muted">
                      {t(rowKindLabel[row.kind])}
                    </span>
                  ) : null}
                </th>
                <td className="px-3 py-2 whitespace-nowrap text-fg">
                  {formatLocalDate(row.due_on, formatLocale)}
                </td>
                <td className={cell}>
                  <MoneyText money={row.opening} />
                </td>
                <td className={cell}>
                  <MoneyText money={row.installment} />
                </td>
                <td className={cell}>
                  <MoneyText money={row.interest} />
                </td>
                {showExact ? <td className={cell}>{row.interest_exact}</td> : null}
                <td className={cell}>
                  <MoneyText money={row.principal} />
                </td>
                {withCapitalized ? (
                  <td className={cell}>
                    <MoneyText money={row.capitalized} />
                  </td>
                ) : null}
                {withPrepayment ? (
                  <td className={cell}>
                    <MoneyText money={row.prepayment} />
                  </td>
                ) : null}
                {withCharge ? (
                  <td className={cell}>
                    <MoneyText money={row.charge} />
                  </td>
                ) : null}
                <td className={cell}>
                  <MoneyText money={row.closing} />
                </td>
                {withLender ? <LenderCells row={isInstallment(row) ? row : undefined} /> : null}
                {withStatus ? (
                  <td className="px-3 py-2">
                    {isInstallment(row) ? <InstallmentStatusChip status={row.status} /> : null}
                    {isInstallment(row) && row.paid_before_tracking ? (
                      <span className="mt-1 block text-xs text-fg-muted">
                        {t('loans.schedule.paidBeforeTracking')}
                      </span>
                    ) : null}
                  </td>
                ) : null}
                {renderPayments ? (
                  <td className="px-3 py-2">{isInstallment(row) ? renderPayments(row) : null}</td>
                ) : null}
              </tr>
            ))}
          </tbody>
        </table>
      </ScrollRegion>
    </div>
  );
}

function LenderCells({ row }: { row: LoanInstallment | undefined }) {
  const { t } = useI18n();
  const formula = row?.formula;
  if (!formula) {
    return (
      <>
        <td className={cell} />
        <td className={cell} />
        <td className={cell} />
      </>
    );
  }
  if (formula.missing) {
    return (
      <td className="px-3 py-2 text-fg-muted" colSpan={3}>
        {t('loans.schedule.formulaMissing')}
      </td>
    );
  }
  return (
    <>
      <td className={cell}>
        {formula.installment ? <MoneyText money={formula.installment} /> : null}
      </td>
      <td className={cell}>
        <MoneyText money={formula.installment_diff} signDisplay="exceptZero" />
      </td>
      <td className={cell}>
        <MoneyText money={formula.interest_diff} signDisplay="exceptZero" />
      </td>
    </>
  );
}
