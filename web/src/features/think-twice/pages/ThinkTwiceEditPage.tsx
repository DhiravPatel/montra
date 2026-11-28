import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { thinkTwiceItemPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterItemWrite, thinkTwiceApi, useItem } from '../api';
import { isStaleItemError } from '../errors';
import { ItemForm } from '../components/ItemForm';
import { BackLink, ItemLoadProblem } from '../components/ItemLoadProblem';
import { itemToValues, toItemPatch } from '../formValues';
import { isOpen, statusLook } from '../labels';
import type { WishlistItemPatch } from '../types';

/** Edit an item that is waiting or ready to decide (the wait is changed on the item page). */
export function ThinkTwiceEditPage() {
  const { t, formatLocale } = useI18n();
  const { itemId = '' } = useParams();
  // The title never carries the item's name (personal data).
  useDocumentTitle(t('thinkTwice.edit.title'));
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const query = useItem(itemId);
  const [conflict, setConflict] = useState(false);
  const update = useMutation({
    mutationFn: (patch: WishlistItemPatch) => thinkTwiceApi.update(itemId, patch),
    onSuccess: (item) => {
      afterItemWrite(queryClient, item);
    },
  });

  if (query.isPending || query.isError) {
    return (
      <>
        <BackLink />
        <PageHeader title={t('thinkTwice.edit.title')} />
        {query.isPending ? (
          <LoadingState label={t('thinkTwice.detail.loading')} />
        ) : (
          <ItemLoadProblem
            error={query.error}
            retrying={query.isFetching}
            onRetry={() => {
              void query.refetch();
            }}
          />
        )}
      </>
    );
  }

  const item = query.data;
  const back = <BackLink to={thinkTwiceItemPath(item.id)} label={item.name} />;
  if (!isOpen(item.status)) {
    return (
      <>
        {back}
        <PageHeader title={t('thinkTwice.edit.title')} />
        <Alert tone="info" title={t('thinkTwice.edit.closedTitle')}>
          <p>{t('thinkTwice.edit.closedBody', { status: t(statusLook[item.status].label) })}</p>
          <ButtonLink to={thinkTwiceItemPath(item.id)} size="sm" variant="secondary">
            {t('thinkTwice.edit.backToItem')}
          </ButtonLink>
        </Alert>
      </>
    );
  }

  return (
    <>
      {back}
      <PageHeader
        title={t('thinkTwice.edit.title')}
        description={t('thinkTwice.edit.description')}
      />
      {conflict ? (
        <Alert tone="warning" live="assertive" className="mb-6" title={t('finance.conflict.title')}>
          {t('thinkTwice.edit.conflict')}
        </Alert>
      ) : null}
      <Card>
        <ItemForm
          // Remount with the latest values after a reload.
          key={item.version}
          mode="edit"
          initialValues={itemToValues(item, formatLocale)}
          categoryName={item.category_name}
          submitLabel={t('thinkTwice.edit.submit')}
          secondaryAction={
            <ButtonLink to={thinkTwiceItemPath(item.id)} variant="ghost">
              {t('common.cancel')}
            </ButtonLink>
          }
          onError={(error) => {
            if (!isStaleItemError(error) && !hasErrorCode(error, 'VERSION_CONFLICT')) return false;
            setConflict(true);
            void query.refetch();
            return true;
          }}
          onSubmit={async (result) => {
            if (update.isPending) return;
            setConflict(false);
            const patch = toItemPatch(result, item);
            if (Object.keys(patch).length === 1) {
              toast.show({ tone: 'info', title: t('thinkTwice.edit.noChanges') });
              void navigate(thinkTwiceItemPath(item.id));
              return;
            }
            await update.mutateAsync(patch);
            toast.show({ tone: 'success', title: t('thinkTwice.edit.done') });
            void navigate(thinkTwiceItemPath(item.id));
          }}
        />
      </Card>
    </>
  );
}
