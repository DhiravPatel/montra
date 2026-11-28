import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { ownedItemPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ownedApi, useOwnedItem } from '../api';
import { ItemForm } from '../components/ItemForm';
import { BackLink, ItemLoadProblem } from '../components/ItemLoadProblem';
import { itemToValues, toItemPatch } from '../formValues';
import { useItemMutation } from '../hooks';
import { isEnded } from '../labels';
import type { OwnedItemPatch } from '../types';

/** Edit an item's details (coverages, files and schedules are managed on the item page). */
export function OwnedItemEditPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('thingsIOwn.edit.title'));
  const { itemId = '' } = useParams();
  const navigate = useNavigate();
  const toast = useToast();
  const query = useOwnedItem(itemId);
  const [conflict, setConflict] = useState(false);
  const mutation = useItemMutation(itemId, (patch: OwnedItemPatch) =>
    ownedApi.update(itemId, patch),
  );

  if (query.isPending) {
    return (
      <>
        <BackLink />
        <LoadingState label={t('thingsIOwn.detail.loading')} />
      </>
    );
  }
  if (query.isError) {
    return (
      <>
        <BackLink />
        <PageHeader title={t('thingsIOwn.edit.title')} />
        <ItemLoadProblem
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }
  const item = query.data;
  const back = <BackLink to={ownedItemPath(item.id)} label={t('thingsIOwn.backToItem')} />;
  if (isEnded(item.status)) {
    return (
      <>
        {back}
        <PageHeader title={t('thingsIOwn.edit.title')} />
        <Alert tone="info">{t('thingsIOwn.errors.item_ended')}</Alert>
      </>
    );
  }
  return (
    <>
      {back}
      <PageHeader title={t('thingsIOwn.edit.title')} description={item.name} />
      {conflict ? (
        <Alert tone="warning" live="assertive" className="mb-6" title={t('finance.conflict.title')}>
          {t('thingsIOwn.errors.changedElsewhere')}
        </Alert>
      ) : null}
      <Card>
        <ItemForm
          key={item.version}
          mode="edit"
          initialValues={itemToValues(item, formatLocale)}
          currencyLocked
          categoryName={item.category_name}
          carriedOver={item.warranty?.starts === 'carried_over'}
          accessory={{
            itemId: item.id,
            parent: item.parent,
            accessoryCount: item.accessories.length,
          }}
          submitLabel={t('common.save')}
          secondaryAction={
            <ButtonLink to={ownedItemPath(item.id)} variant="secondary">
              {t('common.cancel')}
            </ButtonLink>
          }
          onError={(error) => {
            if (hasErrorCode(error, 'VERSION_CONFLICT')) {
              setConflict(true);
              return true;
            }
            return false;
          }}
          onSubmit={async (result) => {
            const patch = toItemPatch(result, item);
            if (Object.keys(patch).length > 1) await mutation.mutateAsync(patch);
            setConflict(false);
            toast.show({ tone: 'success', title: t('thingsIOwn.edit.done') });
            void navigate(ownedItemPath(item.id));
          }}
        />
      </Card>
    </>
  );
}
