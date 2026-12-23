import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { PageHeader } from '@/shared/components/PageHeader';
import { hisaabItemPath, paths } from '@/shared/config/paths';
import { todayInTimeZone } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { hisaabApi } from '../api';
import { BackLink } from '../components/BackLink';
import { HisaabForm, type HisaabFormErrors } from '../components/HisaabForm';
import { hisaabErrorMessage, hisaabFieldErrors } from '../errors';
import { type HisaabFormValues, createBody, emptyHisaabForm } from '../form';
import { hisaabKeys } from '../keys';

/** Add a helper or a daily supply. */
export function HisaabNewPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('hisaab.new.title'));
  const user = useCurrentUser();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [formError, setFormError] = useState<string | null>(null);
  const [serverErrors, setServerErrors] = useState<HisaabFormErrors>({});
  const [initial] = useState(() =>
    emptyHisaabForm(
      params.get('kind') === 'supply' ? 'supply' : 'helper',
      user.base_currency,
      todayInTimeZone(user.timezone),
    ),
  );
  const create = useMutation({
    mutationFn: (values: HisaabFormValues) => hisaabApi.create(createBody(values), idempotency.key),
    onSuccess: (item) => {
      idempotency.renew();
      void queryClient.invalidateQueries({ queryKey: hisaabKeys.all });
      void navigate(hisaabItemPath(item.id));
    },
    onError: (error) => {
      setServerErrors(hisaabFieldErrors(error, t));
      setFormError(hisaabErrorMessage(error, t, formatLocale));
    },
  });
  return (
    <>
      <BackLink to={paths.hisaab} label={t('hisaab.back')} />
      <PageHeader title={t('hisaab.new.title')} description={t('hisaab.new.description')} />
      <HisaabForm
        initial={initial}
        editing={false}
        submitLabel={t('hisaab.new.save')}
        cancelTo={paths.hisaab}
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
