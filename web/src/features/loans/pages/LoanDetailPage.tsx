import { useState } from 'react';
import { useParams } from 'react-router';
import { Button, ButtonLink } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { TextLink } from '@/shared/components/TextLink';
import { loanEditPath, paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { loansApi, useLoan } from '../api';
import { EventsCard } from '../components/Events';
import { FinancialYearsCard, LenderScheduleCard, TimelineCard } from '../components/MoreCards';
import { MatchPanel } from '../components/Payments';
import { canLink } from '../rules';
import { ScheduleCard } from '../components/ScheduleCard';
import { LoanStateBadge, QueryState } from '../components/States';
import {
  AccountCheckCard,
  CardPurchaseCard,
  LoanSummaryCard,
  WarningBanners,
} from '../components/SummaryCards';
import { WhatIfPanel } from '../components/WhatIf';
import { loanTypeLabel } from '../labels';
import type { LoanDetail } from '../types';
import { useLoanAction } from '../useLoanAction';

function ArchiveAction({ loan }: { loan: LoanDetail }) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const archived = loan.state === 'archived';
  const action = useLoanAction(
    loan.id,
    () =>
      archived
        ? loansApi.unarchive(loan.id, loan.version)
        : loansApi.archive(loan.id, loan.version),
    archived ? 'loans.detail.unarchived' : 'loans.detail.archived',
    () => {
      setOpen(false);
    },
  );
  return (
    <>
      <Button
        variant="secondary"
        onClick={() => {
          setOpen(true);
        }}
      >
        <Icon name={archived ? 'archive-restore' : 'archive'} className="size-4" />
        {archived ? t('loans.detail.unarchive') : t('loans.detail.archive')}
      </Button>
      <ConfirmDialog
        open={open}
        onOpenChange={(next) => {
          if (!next) {
            setOpen(false);
            action.clearError();
          }
        }}
        tone="primary"
        title={archived ? t('loans.detail.unarchiveTitle') : t('loans.detail.archiveTitle')}
        description={archived ? t('loans.detail.unarchiveBody') : t('loans.detail.archiveBody')}
        confirmLabel={archived ? t('loans.detail.unarchive') : t('loans.detail.archive')}
        pending={action.pending}
        error={action.error}
        onConfirm={() => {
          action.run(undefined);
        }}
      />
    </>
  );
}

/**
 * One loan (WAVE3 §1.5, §1.8): summary and the schedule-versus-account
 * check, warnings, matching past EMIs, the schedule with its payments,
 * events with their previews, what-ifs, the lender's table, per financial
 * year figures and the timeline.
 */
export function LoanDetailPage() {
  const { t } = useI18n();
  const { loanId = '' } = useParams();
  const loan = useLoan(loanId);
  useDocumentTitle(t('loans.detail.title'));

  if (loan.isPending || loan.isError) {
    return (
      <>
        <PageHeader title={t('loans.detail.title')} />
        <QueryState
          isPending={loan.isPending}
          error={loan.error}
          retrying={loan.isFetching}
          onRetry={() => {
            void loan.refetch();
          }}
          loadingLabel={t('loans.detail.loading')}
          errorTitle={t('loans.detail.error')}
          notFound
        />
      </>
    );
  }
  const data = loan.data;
  const open = canLink(data);
  return (
    <>
      <p className="mb-2">
        <TextLink to={paths.loans}>{t('loans.backToList')}</TextLink>
      </p>
      <PageHeader
        title={data.lender_label}
        description={
          <span className="flex flex-wrap items-center gap-2">
            <span>{[t(loanTypeLabel[data.loan_type]), data.currency].join(' · ')}</span>
            <LoanStateBadge state={data.state} />
          </span>
        }
        actions={
          <div className="flex flex-wrap gap-3">
            {open ? (
              <ButtonLink variant="secondary" to={loanEditPath(data.id)}>
                <Icon name="pencil" className="size-4" />
                {t('loans.detail.edit')}
              </ButtonLink>
            ) : null}
            <ArchiveAction loan={data} />
          </div>
        }
      />
      <div className="space-y-6">
        <WarningBanners warnings={data.warnings} skip={['account_differs']} />
        <LoanSummaryCard loan={data} />
        <CardPurchaseCard loan={data} />
        <AccountCheckCard loan={data} />
        <MatchPanel loan={data} />
        <ScheduleCard loan={data} />
        <WhatIfPanel loan={data} />
        <EventsCard loan={data} />
        <LenderScheduleCard loan={data} />
        <FinancialYearsCard loan={data} />
        <TimelineCard loan={data} />
      </div>
    </>
  );
}
