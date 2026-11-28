import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { PageHeader } from '@/shared/components/PageHeader';
import { paths, policyPath } from '@/shared/config/paths';
import { todayInTimeZone } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { insuranceApi } from '../api';
import { BackLink } from '../components/BackLink';
import { PolicyForm, type PolicyFormErrors, type PolicyFormValues } from '../components/PolicyForm';
import { insuranceErrorMessage, insuranceFieldErrors } from '../errors';
import { insuranceKeys } from '../keys';
import { createBody, emptyPolicyForm } from '../policyBody';

/** Add a policy (WAVE4 §2): its first term, premium schedule and labels. */
export function PolicyNewPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('insurance.new.title'));
  const user = useCurrentUser();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [formError, setFormError] = useState<string | null>(null);
  const [serverErrors, setServerErrors] = useState<PolicyFormErrors>({});
  const create = useMutation({
    mutationFn: (values: PolicyFormValues) =>
      insuranceApi.create(createBody(values), idempotency.key),
    onSuccess: (detail) => {
      idempotency.renew();
      void queryClient.invalidateQueries({ queryKey: insuranceKeys.all });
      void navigate(policyPath(detail.policy.id));
    },
    onError: (error) => {
      setServerErrors(insuranceFieldErrors(error, t));
      setFormError(insuranceErrorMessage(error, t, formatLocale));
    },
  });
  return (
    <>
      <BackLink to={paths.insurance} label={t('insurance.back')} />
      <PageHeader title={t('insurance.new.title')} description={t('insurance.new.description')} />
      <PolicyForm
        initial={emptyPolicyForm(user.base_currency, todayInTimeZone(user.timezone))}
        submitLabel={t('insurance.new.save')}
        cancelTo={paths.insurance}
        pending={create.isPending}
        formError={formError}
        serverErrors={serverErrors}
        onSubmit={(values) => {
          setFormError(null);
          setServerErrors({});
          create.mutate(values);
        }}
      />
    </>
  );
}
