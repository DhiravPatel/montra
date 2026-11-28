import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { PageHeader } from '@/shared/components/PageHeader';
import { useToast } from '@/shared/components/toast/ToastContext';
import { loanPath, paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { afterLoanWrite, loansApi } from '../api';
import { LoanForm } from '../components/LoanForm';
import { emptyLoanForm } from '../formValues';

/**
 * Add a loan (WAVE3 §1.5 A). One Idempotency-Key for the whole form
 * session: a retry after a lost response returns the loan already added
 * instead of adding it twice.
 */
export function LoanNewPage() {
  const t = useT();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [key] = useState(newIdempotencyKey);
  useDocumentTitle(t('loans.new.title'));
  return (
    <>
      <PageHeader title={t('loans.new.title')} description={t('loans.new.description')} />
      <LoanForm
        initial={emptyLoanForm()}
        submitLabel={t('loans.new.submit')}
        cancelTo={paths.loans}
        onSave={async (body) => {
          const loan = await loansApi.create(body, key);
          afterLoanWrite(queryClient, loan);
          toast.show({ tone: 'success', title: t('loans.new.done') });
          void navigate(loanPath(loan.id));
        }}
      />
    </>
  );
}
