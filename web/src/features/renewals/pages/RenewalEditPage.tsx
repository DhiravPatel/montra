import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { PageHeader } from '@/shared/components/PageHeader';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { paths, renewalPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { renewalsApi, useRenewal } from '../api';
import { BackLink } from '../components/BackLink';
import { RenewalForm, type RenewalFormErrors } from '../components/RenewalForm';
import { renewalErrorMessage, renewalFieldErrors } from '../errors';
import { type RenewalFormValues, formFromDocument, patchBody } from '../form';
import { renewalKeys } from '../keys';
import type { RenewalDocument } from '../types';

/** Change a document's details (versioned; a conflict reloads it). */
export function RenewalEditPage() {
  const { documentId = '' } = useParams();
  const { t } = useI18n();
  useDocumentTitle(t('renewals.editTitle'));
  const query = useRenewal(documentId);
  if (query.isPending) return <LoadingState label={t('renewals.loadingOne')} />;
  if (query.isError) {
    return (
      <>
        <BackLink to={paths.renewals} label={t('renewals.back')} />
        <ErrorState
          title={t('renewals.error')}
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }
  // Keyed by version: a reload after a conflict starts the form again from the saved document.
  return <EditForm key={query.data.version} document={query.data} />;
}

function EditForm({ document }: { document: RenewalDocument }) {
  const { t, formatLocale } = useI18n();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const initial = formFromDocument(document);
  const [formError, setFormError] = useState<string | null>(null);
  const [serverErrors, setServerErrors] = useState<RenewalFormErrors>({});
  const save = useMutation({
    mutationFn: (values: RenewalFormValues) =>
      renewalsApi.update(document.id, patchBody(initial, values, document.version)),
    onSuccess: (saved) => {
      queryClient.setQueryData(renewalKeys.document(saved.id), saved);
      void queryClient.invalidateQueries({ queryKey: renewalKeys.all });
      void queryClient.invalidateQueries({ queryKey: ['finance', 'calendar'] });
      void navigate(renewalPath(saved.id));
    },
    onError: (error) => {
      setServerErrors(renewalFieldErrors(error, t));
      setFormError(renewalErrorMessage(error, t, formatLocale));
      void queryClient.invalidateQueries({ queryKey: renewalKeys.document(document.id) });
    },
  });
  return (
    <>
      <BackLink to={renewalPath(document.id)} label={document.label} />
      <PageHeader title={t('renewals.editTitle')} />
      <RenewalForm
        initial={initial}
        submitLabel={t('renewals.saveChanges')}
        cancelTo={renewalPath(document.id)}
        pending={save.isPending}
        formError={formError}
        serverErrors={serverErrors}
        onSubmit={(values) => {
          if (save.isPending) return;
          setFormError(null);
          setServerErrors({});
          save.mutate(values);
        }}
      />
    </>
  );
}
