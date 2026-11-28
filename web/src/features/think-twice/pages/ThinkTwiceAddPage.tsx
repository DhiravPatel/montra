import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths, thinkTwiceItemPath } from '@/shared/config/paths';
import { parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterItemWrite, thinkTwiceApi } from '../api';
import { ItemForm } from '../components/ItemForm';
import { BackLink } from '../components/ItemLoadProblem';
import { emptyItemValues, toItemInput } from '../formValues';
import type { WishlistItemInput } from '../types';
import { formatDecideAt } from '../wait';

/** Add an item: the wait comes from the person's rules, shown live (spec §4.5 A). */
export function ThinkTwiceAddPage() {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const user = useCurrentUser();
  const queryClient = useQueryClient();
  useDocumentTitle(t('thinkTwice.create.title'));
  const [initialValues] = useState(() => emptyItemValues(user.base_currency));
  // One key per draft: a retry after a lost response replays the first result.
  const idempotency = useIdempotencyKey();
  const create = useMutation({
    mutationFn: (input: WishlistItemInput) => thinkTwiceApi.create(input, idempotency.key),
    onSuccess: (item) => {
      idempotency.renew();
      afterItemWrite(queryClient, item);
    },
  });

  return (
    <>
      <BackLink />
      <PageHeader
        title={t('thinkTwice.create.title')}
        description={t('thinkTwice.create.description')}
      />
      <Card>
        <ItemForm
          mode="create"
          initialValues={initialValues}
          submitLabel={t('thinkTwice.create.submit')}
          secondaryAction={
            <ButtonLink to={paths.thinkTwice} variant="ghost">
              {t('common.cancel')}
            </ButtonLink>
          }
          onSubmit={async (result) => {
            if (create.isPending) return;
            const item = await create.mutateAsync(toItemInput(result));
            const end = parseTimestamp(item.wait_ends_at);
            toast.show({
              tone: 'success',
              title: t('thinkTwice.create.done'),
              ...(end
                ? {
                    description: t('thinkTwice.preview.decideOn', {
                      date: formatDecideAt(end, formatLocale, user.timezone),
                    }),
                  }
                : {}),
            });
            void navigate(thinkTwiceItemPath(item.id));
          }}
        />
      </Card>
    </>
  );
}
