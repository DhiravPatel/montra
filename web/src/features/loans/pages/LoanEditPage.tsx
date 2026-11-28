import { useQueryClient } from '@tanstack/react-query';
import { useNavigate, useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { PageHeader } from '@/shared/components/PageHeader';
import { useToast } from '@/shared/components/toast/ToastContext';
import { loanPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterLoanWrite, loansApi, useLoan } from '../api';
import { LoanForm } from '../components/LoanForm';
import { QueryState } from '../components/States';
import { isStaleLoanError } from '../errors';
import { loanFormFrom } from '../formValues';
import { loanKeys } from '../keys';
import { canLink } from '../rules';

/**
 * Change a loan's terms (PATCH with the version shown). The schedule is
 * recomputed with the loan's events. When the loan changed elsewhere
 * (409 VERSION_CONFLICT) it is reloaded and the person is told. A closed
 * or archived loan is history: it shows why, with no form to submit.
 */
export function LoanEditPage() {
  const { t, formatLocale } = useI18n();
  const { loanId = '' } = useParams();
  const loan = useLoan(loanId);
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  useDocumentTitle(t('loans.edit.title'));
  if (loan.isPending || loan.isError) {
    return (
      <>
        <PageHeader title={t('loans.edit.title')} />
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
  if (!canLink(data)) {
    return (
      <>
        <PageHeader title={t('loans.edit.title')} />
        <Alert tone="info" className="mb-6">
          {t('loans.edit.readOnly')}
        </Alert>
        <ButtonLink variant="secondary" to={loanPath(data.id)}>
          {t('loans.edit.backToLoan')}
        </ButtonLink>
      </>
    );
  }
  return (
    <>
      <PageHeader title={t('loans.edit.title')} description={t('loans.edit.description')} />
      <LoanForm
        initial={loanFormFrom(data, formatLocale)}
        lockedCurrency={data.currency}
        submitLabel={t('loans.edit.submit')}
        cancelTo={loanPath(data.id)}
        onSave={async (body) => {
          try {
            const next = await loansApi.update(data.id, { ...body, version: data.version });
            afterLoanWrite(queryClient, next);
            toast.show({ tone: 'success', title: t('loans.edit.done') });
            void navigate(loanPath(next.id));
          } catch (failure) {
            if (isStaleLoanError(failure) || hasErrorCode(failure, 'VERSION_CONFLICT')) {
              void queryClient.invalidateQueries({ queryKey: loanKeys.detail(data.id) });
            }
            throw failure;
          }
        }}
      />
    </>
  );
}
