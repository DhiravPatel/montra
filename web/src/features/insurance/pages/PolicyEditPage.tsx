import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { paths, policyPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { insuranceApi, usePolicy } from '../api';
import { BackLink } from '../components/BackLink';
import { PolicyForm, type PolicyFormErrors, type PolicyFormValues } from '../components/PolicyForm';
import { insuranceErrorMessage, insuranceFieldErrors, isNotFound, isStalePolicy } from '../errors';
import { insuranceKeys } from '../keys';
import { patchBody, policyFormFrom } from '../policyBody';
import type { PolicyDetail } from '../types';

/**
 * `stale` lives in the page: a reload after a conflict remounts this body
 * (keyed by version), and the notice must survive that.
 */
function EditBody({
  detail,
  stale,
  onStale,
}: {
  detail: PolicyDetail;
  stale: boolean;
  onStale: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const id = detail.policy.id;
  const termsLocked = !detail.actions.edit_terms;
  const [initial] = useState(() => policyFormFrom(detail, formatLocale));
  const [formError, setFormError] = useState<string | null>(null);
  const [serverErrors, setServerErrors] = useState<PolicyFormErrors>({});
  const save = useMutation({
    mutationFn: (values: PolicyFormValues) =>
      insuranceApi.update(id, patchBody(initial, values, detail.policy.version, termsLocked)),
    onSuccess: (next) => {
      queryClient.setQueryData(insuranceKeys.policy(id), next);
      void queryClient.invalidateQueries({ queryKey: insuranceKeys.all });
      void navigate(policyPath(id));
    },
    onError: (error) => {
      if (isStalePolicy(error)) {
        onStale();
        void queryClient.invalidateQueries({ queryKey: insuranceKeys.policy(id) });
      }
      setServerErrors(insuranceFieldErrors(error, t));
      setFormError(insuranceErrorMessage(error, t, formatLocale));
    },
  });
  return (
    <>
      {stale ? (
        <Alert tone="warning" live="assertive" title={t('insurance.reloaded')} className="mb-4">
          {t('insurance.edit.staleBody')}
        </Alert>
      ) : null}
      <PolicyForm
        key={detail.policy.version}
        initial={initial}
        editing
        termsLocked={termsLocked}
        submitLabel={t('insurance.edit.save')}
        cancelTo={policyPath(id)}
        pending={save.isPending}
        formError={stale ? null : formError}
        serverErrors={serverErrors}
        onSubmit={(values) => {
          setFormError(null);
          setServerErrors({});
          save.mutate(values);
        }}
      />
    </>
  );
}

/** Edit a policy (versioned; only the changed fields are sent). */
export function PolicyEditPage() {
  const { t } = useI18n();
  const { policyId = '' } = useParams();
  const policy = usePolicy(policyId);
  const [stale, setStale] = useState(false);
  useDocumentTitle(t('insurance.edit.title'));
  let body;
  if (policy.isPending) body = <LoadingState label={t('insurance.loading')} />;
  else if (policy.isError) {
    body = isNotFound(policy.error) ? (
      <EmptyState
        titleAs="h2"
        icon="search"
        title={t('insurance.notFound.title')}
        description={t('insurance.notFound.body')}
      />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('insurance.error')}
        error={policy.error}
        retrying={policy.isFetching}
        onRetry={() => {
          void policy.refetch();
        }}
      />
    );
  } else {
    body = (
      <EditBody
        key={policy.data.policy.version}
        detail={policy.data}
        stale={stale}
        onStale={() => {
          setStale(true);
        }}
      />
    );
  }
  return (
    <>
      <BackLink
        to={policyId ? policyPath(policyId) : paths.insurance}
        label={t('insurance.backToPolicy')}
      />
      <PageHeader title={t('insurance.edit.title')} description={policy.data?.policy.label} />
      {body}
    </>
  );
}
