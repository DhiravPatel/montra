import { useState } from 'react';
import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useLoanSchedule } from '../api';
import type { LoanDetail, LoanInstallment, LoanLenderSummary } from '../types';
import { ExplanationList } from './Explanation';
import { LinkPaymentDialog, PaymentsCell } from './Payments';
import { ScheduleTable } from './ScheduleTable';
import { QueryState } from './States';

function LenderSummary({ lender }: { lender: LoanLenderSummary }) {
  const { t } = useI18n();
  return (
    <dl className="grid gap-4 rounded-lg bg-surface-muted p-4 text-sm sm:grid-cols-2 lg:grid-cols-4">
      <div>
        <dt className="text-fg-muted">{t('loans.lender.lenderInterest')}</dt>
        <dd className="font-medium">
          <MoneyText money={lender.lender_interest} />
        </dd>
      </div>
      <div>
        <dt className="text-fg-muted">{t('loans.lender.formulaInterest')}</dt>
        <dd className="font-medium">
          <MoneyText money={lender.formula_interest} />
        </dd>
      </div>
      <div>
        <dt className="text-fg-muted">{t('loans.lender.difference')}</dt>
        <dd className="font-medium">
          <MoneyText money={lender.difference} signDisplay="exceptZero" />
        </dd>
      </div>
      <div>
        <dt className="text-fg-muted">{t('loans.lender.rowsDiffering')}</dt>
        <dd className="font-medium">{lender.rows_differing}</dd>
      </div>
      <div>
        <dt className="text-fg-muted">{t('loans.lender.tablePrincipal')}</dt>
        <dd className="font-medium">
          <MoneyText money={lender.table_principal} />
        </dd>
      </div>
      <div>
        <dt className="text-fg-muted">{t('loans.lender.principalDifference')}</dt>
        <dd className="font-medium">
          <MoneyText money={lender.principal_difference} signDisplay="exceptZero" />
        </dd>
      </div>
      <div>
        <dt className="text-fg-muted">{t('loans.lender.revision')}</dt>
        <dd className="font-medium">{lender.revision}</dd>
      </div>
    </dl>
  );
}

/**
 * The amortization schedule with each installment's status, paid amount
 * and linked payments; on a lender schedule, Montra's formula and the
 * difference per row.
 */
export function ScheduleCard({ loan }: { loan: LoanDetail }) {
  const { t } = useI18n();
  const schedule = useLoanSchedule(loan.id);
  const [linking, setLinking] = useState<LoanInstallment | null>(null);
  let content;
  if (schedule.isPending || schedule.isError) {
    content = (
      <QueryState
        isPending={schedule.isPending}
        error={schedule.error}
        retrying={schedule.isFetching}
        onRetry={() => {
          void schedule.refetch();
        }}
        loadingLabel={t('loans.schedule.loading')}
        errorTitle={t('loans.schedule.error')}
        titleAs="h3"
      />
    );
  } else {
    const data = schedule.data;
    content = (
      <div className="space-y-4">
        {data.lender ? <LenderSummary lender={data.lender} /> : null}
        <ExplanationList explanations={data.explanations} />
        <ScheduleTable
          rows={data.rows}
          caption={t('loans.schedule.caption')}
          lender={data.method === 'lender_schedule'}
          renderPayments={(row) => <PaymentsCell loan={loan} row={row} onLink={setLinking} />}
        />
      </div>
    );
  }
  return (
    <Card title={t('loans.schedule.title')} description={t('loans.schedule.description')}>
      {content}
      <LinkPaymentDialog
        loan={loan}
        row={linking}
        onClose={() => {
          setLinking(null);
        }}
      />
    </Card>
  );
}
