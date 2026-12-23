import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { PageHeader } from '@/shared/components/PageHeader';
import { paths, renewalPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { renewalsApi } from '../api';
import { BackLink } from '../components/BackLink';
import { RenewalForm, type RenewalFormErrors } from '../components/RenewalForm';
import { renewalErrorMessage, renewalFieldErrors } from '../errors';
import { type RenewalFormValues, createBody, emptyRenewalForm } from '../form';
import { renewalKeys } from '../keys';

/** Track a document's expiry date. */
export function RenewalNewPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('renewals.new.title'));
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [formError, setFormError] = useState<string | null>(null);
  const [serverErrors, setServerErrors] = useState<RenewalFormErrors>({});
  const create = useMutation({
    mutationFn: (values: RenewalFormValues) =>
      renewalsApi.create(createBody(values), idempotency.key),
    onSuccess: (document) => {
      idempotency.renew();
      void queryClient.invalidateQueries({ queryKey: renewalKeys.all });
      void queryClient.invalidateQueries({ queryKey: ['finance', 'calendar'] });
      void navigate(renewalPath(document.id));
    },
    onError: (error) => {
      setServerErrors(renewalFieldErrors(error, t));
      setFormError(renewalErrorMessage(error, t, formatLocale));
    },
  });
  return (
    <>
      <BackLink to={paths.renewals} label={t('renewals.back')} />
      <PageHeader title={t('renewals.new.title')} description={t('renewals.new.description')} />
      <RenewalForm
        initial={emptyRenewalForm()}
        submitLabel={t('renewals.new.save')}
        cancelTo={paths.renewals}
        pending={create.isPending}
        formError={formError}
        serverErrors={serverErrors}
        onSubmit={(values) => {
          if (create.isPending) return;
          setFormError(null);
          setServerErrors({});
          create.mutate(values);
        }}
      />
    </>
  );
}
