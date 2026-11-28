import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { ownedItemPath, paths } from '@/shared/config/paths';
import { todayInTimeZone } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterItemWrite, ownedApi, usePrefill } from '../api';
import { ItemForm } from '../components/ItemForm';
import { BackLink } from '../components/ItemLoadProblem';
import { emptyItemValues, prefillValues, toItemInput } from '../formValues';
import { statusLook } from '../labels';
import type { OwnedItemInput, OwnedItemPrefill, OwnedSourceRef } from '../types';

const OPAQUE_ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** The one source in the URL (IDs only), or null for an item typed by hand. */
function readSource(params: URLSearchParams): OwnedSourceRef | null {
  const pick = (key: string) => {
    const value = params.get(key);
    return value && OPAQUE_ID.test(value) ? value : null;
  };
  const transaction = pick('transaction_id');
  if (transaction) return { kind: 'transaction', id: transaction };
  const receipt = pick('receipt_id');
  if (receipt) return { kind: 'receipt', id: receipt };
  const wishlist = pick('wishlist_item_id');
  if (wishlist) return { kind: 'wishlist', id: wishlist };
  return null;
}

/** What the purchase filled in: the invoice pages and the items it already backs. */
function PrefillNote({ prefill }: { prefill: OwnedItemPrefill }) {
  const { t } = useI18n();
  return (
    <Alert tone="info" title={t('thingsIOwn.new.prefilledTitle')}>
      <p>{t('thingsIOwn.new.prefilledBody')}</p>
      {prefill.invoice_file_ids.length > 0 ? (
        <p>{t('thingsIOwn.new.invoicePages', { count: prefill.invoice_file_ids.length })}</p>
      ) : null}
      {prefill.transaction_amount && prefill.shares_used && prefill.existing_items.length > 0 ? (
        <div className="space-y-1">
          <p>{t('thingsIOwn.new.sharedPurchase')}</p>
          <ul className="list-disc space-y-1 ps-5">
            {prefill.existing_items.map((existing) => (
              <li key={existing.id}>
                <Link to={ownedItemPath(existing.id)} className="underline underline-offset-4">
                  {existing.name}
                </Link>{' '}
                <MoneyText money={existing.price} /> · {t(statusLook[existing.status].label)}
              </li>
            ))}
          </ul>
          {prefill.price ? (
            <p>
              {t('thingsIOwn.new.remainingLabel')} <MoneyText money={prefill.price} />{' '}
              {t('thingsIOwn.new.ofTotal')} <MoneyText money={prefill.transaction_amount} />
            </p>
          ) : null}
        </div>
      ) : null}
    </Alert>
  );
}

/**
 * Track an item (spec §5.4 A): by hand, or from an expense
 * (`?transaction_id=`), a receipt (`?receipt_id=`, its pages become the
 * invoice) or a bought Think Twice item (`?wishlist_item_id=`).
 */
export function OwnedItemNewPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('thingsIOwn.new.title'));
  const user = useCurrentUser();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [searchParams] = useSearchParams();
  const source = readSource(searchParams);
  const prefill = usePrefill(source);
  const mutation = useMutation({
    mutationFn: (body: OwnedItemInput) => ownedApi.create(body, idempotency.key),
    onSuccess: (item) => {
      idempotency.renew();
      afterItemWrite(queryClient, item);
    },
  });

  const header = (
    <>
      <BackLink />
      <PageHeader title={t('thingsIOwn.new.title')} description={t('thingsIOwn.new.description')} />
    </>
  );

  if (source && prefill.isPending) {
    return (
      <>
        {header}
        <LoadingState label={t('thingsIOwn.new.prefillLoading')} />
      </>
    );
  }
  if (source && prefill.isError) {
    const unusable =
      hasErrorCode(prefill.error, 'NOT_FOUND') || hasErrorCode(prefill.error, 'VALIDATION_ERROR');
    return (
      <>
        {header}
        {unusable ? (
          <EmptyState
            titleAs="h2"
            icon="package"
            title={t('thingsIOwn.new.sourceUnusable')}
            description={t('thingsIOwn.new.sourceUnusableBody')}
            action={<ButtonLink to={paths.thingsIOwnNew}>{t('thingsIOwn.new.byHand')}</ButtonLink>}
          />
        ) : (
          <ErrorState
            titleAs="h2"
            title={t('thingsIOwn.new.prefillError')}
            error={prefill.error}
            retrying={prefill.isFetching}
            onRetry={() => {
              void prefill.refetch();
            }}
          />
        )}
      </>
    );
  }

  const today = todayInTimeZone(user.timezone);
  const base = emptyItemValues(user.base_currency, today);
  const initial = prefill.data ? prefillValues(prefill.data, base, formatLocale) : base;

  return (
    <>
      {header}
      <Card>
        <ItemForm
          key={source ? `${source.kind}:${source.id}` : 'hand'}
          mode="create"
          initialValues={initial}
          currencyLocked={Boolean(source && prefill.data?.price)}
          intro={prefill.data ? <PrefillNote prefill={prefill.data} /> : undefined}
          submitLabel={t('thingsIOwn.new.save')}
          secondaryAction={
            <ButtonLink to={paths.thingsIOwn} variant="secondary">
              {t('common.cancel')}
            </ButtonLink>
          }
          onSubmit={async (result) => {
            const item = await mutation.mutateAsync(toItemInput(result, source));
            toast.show({ tone: 'success', title: t('thingsIOwn.new.done') });
            void navigate(ownedItemPath(item.id));
          }}
        />
      </Card>
    </>
  );
}
