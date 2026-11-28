import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate, useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths, priceBookProductPath, receiptPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { afterProductWrite, priceBookApi, useReceiptSuggestions } from '../api';
import { BackLink } from '../components/LoadProblem';
import { ProductForm } from '../components/ProductForm';
import { emptyProductValues, prefillValues } from '../formValues';
import type { TrackedProductInput } from '../types';

const OPAQUE_ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** The receipt line in the URL (IDs only), or null for a product typed by hand. */
function readSource(params: URLSearchParams): { receiptId: string; lineId: string } | null {
  const receiptId = params.get('receipt_id') ?? '';
  const lineId = params.get('line_item_id') ?? '';
  return OPAQUE_ID.test(receiptId) && OPAQUE_ID.test(lineId) ? { receiptId, lineId } : null;
}

/**
 * Track a product (spec §6.3 A): by hand, or from an unmatched line of a
 * reviewed receipt (`?receipt_id=&line_item_id=`: "Track this product"
 * fills in the line's name and an "equals" capture rule at that store).
 */
export function ProductNewPage() {
  const t = useT();
  useDocumentTitle(t('priceBook.new.title'));
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [searchParams] = useSearchParams();
  const source = readSource(searchParams);
  const suggestions = useReceiptSuggestions(source?.receiptId ?? '');
  const mutation = useMutation({
    mutationFn: (body: TrackedProductInput) => priceBookApi.create(body, idempotency.key),
    onSuccess: (product) => {
      idempotency.renew();
      afterProductWrite(queryClient, product);
    },
  });

  const back = source ? receiptPath(source.receiptId) : paths.priceBook;
  const header = (
    <>
      <BackLink
        to={back}
        label={source ? t('priceBook.new.backToReceipt') : t('priceBook.backToList')}
      />
      <PageHeader title={t('priceBook.new.title')} description={t('priceBook.new.description')} />
    </>
  );

  if (source && suggestions.isPending) {
    return (
      <>
        {header}
        <LoadingState label={t('priceBook.new.prefillLoading')} />
      </>
    );
  }
  if (source && suggestions.isError) {
    const unusable =
      hasErrorCode(suggestions.error, 'NOT_FOUND') ||
      hasErrorCode(suggestions.error, 'DOMAIN_RULE_VIOLATION');
    return (
      <>
        {header}
        {unusable ? (
          <EmptyState
            titleAs="h2"
            icon="receipt"
            title={t('priceBook.new.sourceUnusable')}
            description={t('priceBook.new.sourceUnusableBody')}
            action={<ButtonLink to={paths.priceBookNew}>{t('priceBook.new.byHand')}</ButtonLink>}
          />
        ) : (
          <ErrorState
            titleAs="h2"
            title={t('priceBook.new.prefillError')}
            error={suggestions.error}
            retrying={suggestions.isFetching}
            onRetry={() => {
              void suggestions.refetch();
            }}
          />
        )}
      </>
    );
  }

  const line = source
    ? suggestions.data?.lines.find((item) => item.line_item_id === source.lineId)
    : undefined;
  const prefill = line?.track;
  const initial = prefill ? prefillValues(prefill) : emptyProductValues();

  return (
    <>
      {header}
      <Card>
        <ProductForm
          key={prefill ? `line:${source?.lineId ?? ''}` : 'hand'}
          initialValues={initial}
          intro={
            source && !prefill ? (
              <Alert tone="info">{t('priceBook.new.lineUnavailable')}</Alert>
            ) : prefill ? (
              <Alert tone="info" title={t('priceBook.new.prefilledTitle')}>
                {t('priceBook.new.prefilledBody')}
              </Alert>
            ) : undefined
          }
          submitLabel={t('priceBook.new.save')}
          secondaryAction={
            <ButtonLink to={back} variant="secondary">
              {t('common.cancel')}
            </ButtonLink>
          }
          onSubmit={async (input) => {
            const product = await mutation.mutateAsync(input);
            toast.show({ tone: 'success', title: t('priceBook.new.done') });
            void navigate(source ? back : priceBookProductPath(product.id));
          }}
        />
      </Card>
    </>
  );
}
