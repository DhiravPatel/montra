import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { PageHeader } from '@/shared/components/PageHeader';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { hisaabItemPath, paths } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { hisaabApi, useHisaabItem } from '../api';
import { BackLink } from '../components/BackLink';
import { HisaabForm, type HisaabFormErrors } from '../components/HisaabForm';
import { hisaabErrorMessage, hisaabFieldErrors } from '../errors';
import { type HisaabFormValues, formFromItem, patchBody } from '../form';
import { hisaabKeys } from '../keys';
import type { HisaabItem } from '../types';

/** Change a helper or supply (its rate is changed from a date on its page). */
export function HisaabEditPage() {
  const { itemId = '' } = useParams();
  const { t } = useI18n();
  const query = useHisaabItem(itemId);
  useDocumentTitle(t('hisaab.edit.title'));
  if (query.isPending) return <LoadingState label={t('hisaab.loadingOne')} />;
  if (query.isError) {
    return (
      <>
        <BackLink to={paths.hisaab} label={t('hisaab.back')} />
        <ErrorState
          title={
            hasErrorCode(query.error, 'NOT_FOUND') ? t('hisaab.errors.notFound') : t('hisaab.error')
          }
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }
  // Keyed by version: a reload after a conflict starts the form from the saved item.
  return <EditForm key={query.data.version} item={query.data} />;
}

function EditForm({ item }: { item: HisaabItem }) {
  const { t, formatLocale } = useI18n();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [formError, setFormError] = useState<string | null>(null);
  const [serverErrors, setServerErrors] = useState<HisaabFormErrors>({});
  const save = useMutation({
    mutationFn: (values: HisaabFormValues) => hisaabApi.update(item.id, patchBody(values, item)),
    onSuccess: (saved) => {
      queryClient.setQueryData(hisaabKeys.item(saved.id), saved);
      void queryClient.invalidateQueries({ queryKey: hisaabKeys.all });
      void navigate(hisaabItemPath(saved.id));
    },
    onError: (error) => {
      setServerErrors(hisaabFieldErrors(error, t));
      setFormError(hisaabErrorMessage(error, t, formatLocale));
      void queryClient.invalidateQueries({ queryKey: hisaabKeys.item(item.id) });
    },
  });
  return (
    <>
      <BackLink to={hisaabItemPath(item.id)} label={item.label} />
      <PageHeader title={t('hisaab.edit.title')} />
      <HisaabForm
        initial={formFromItem(item)}
        editing
        submitLabel={t('hisaab.edit.save')}
        cancelTo={hisaabItemPath(item.id)}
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
