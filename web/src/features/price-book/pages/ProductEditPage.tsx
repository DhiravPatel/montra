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
import { priceBookProductPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { afterProductWrite, priceBookApi, useProduct } from '../api';
import { BackLink, LoadProblem } from '../components/LoadProblem';
import { ProductForm } from '../components/ProductForm';
import { productValues } from '../formValues';
import type { TrackedProductInput } from '../types';

/**
 * Change a tracked product: the fields and the auto-capture rules are
 * replaced together. The unit is locked once the product has prices, and
 * a fuel product with fill-ups stays in fuel mode. A stale version reloads
 * the product and says so.
 */
export function ProductEditPage() {
  const t = useT();
  useDocumentTitle(t('priceBook.edit.title'));
  const { productId = '' } = useParams();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const query = useProduct(productId);
  const [conflict, setConflict] = useState(false);
  const mutation = useMutation({
    mutationFn: ({ input, version }: { input: TrackedProductInput; version: number }) =>
      priceBookApi.update(productId, { ...input, version }),
    onSuccess: (product) => {
      afterProductWrite(queryClient, product);
    },
  });

  const back = (
    <BackLink to={priceBookProductPath(productId)} label={t('priceBook.backToProduct')} />
  );
  if (query.isPending) {
    return (
      <>
        {back}
        <LoadingState label={t('priceBook.detail.loading')} />
      </>
    );
  }
  if (query.isError) {
    return (
      <>
        {back}
        <PageHeader title={t('priceBook.edit.title')} />
        <LoadProblem
          error={query.error}
          title={t('priceBook.detail.error')}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }
  const product = query.data;
  const hasFills = product.points.some((point) => point.source === 'fuel');
  return (
    <>
      {back}
      <PageHeader title={t('priceBook.edit.title')} description={product.name} />
      {conflict ? (
        <Alert tone="warning" live="assertive" className="mb-5" title={t('finance.conflict.title')}>
          {t('priceBook.errors.changedElsewhere')}
        </Alert>
      ) : null}
      <Card>
        <ProductForm
          key={product.version}
          initialValues={productValues(product)}
          unitLocked={product.unit_locked}
          pointCount={product.point_count}
          fuelLocked={product.is_fuel && hasFills}
          submitLabel={t('priceBook.edit.save')}
          secondaryAction={
            <ButtonLink to={priceBookProductPath(product.id)} variant="secondary">
              {t('common.cancel')}
            </ButtonLink>
          }
          onError={(error) => {
            if (!hasErrorCode(error, 'VERSION_CONFLICT')) return false;
            setConflict(true);
            void query.refetch();
            return true;
          }}
          onSubmit={async (input) => {
            await mutation.mutateAsync({ input, version: product.version });
            toast.show({ tone: 'success', title: t('priceBook.edit.done') });
            void navigate(priceBookProductPath(product.id));
          }}
        />
      </Card>
    </>
  );
}
