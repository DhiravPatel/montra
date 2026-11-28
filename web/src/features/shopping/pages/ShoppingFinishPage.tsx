import { type SyntheticEvent, useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { groupExpenseNewPath, paths, shoppingListPath, withQuery } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { useAmountParser } from '../amount';
import { shoppingApi, useListMutation, useShoppingList } from '../api';
import { isListGone, shoppingErrorMessage } from '../errors';
import { quantityLabel } from '../labels';
import type { ShoppingFinishInput, ShoppingListDetail } from '../types';

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * "Record the purchase" (WAVE4 §4). The purchase is recorded with the
 * existing add-expense (or group add-expense) form, prefilled with the
 * store and the list's category; that form comes back here with the ID it
 * recorded. Marking the list done links that ID: it is idempotent, so
 * "Try again" after a failure resends the same ID and never records a
 * second expense. Prices entered for items linked to your own Price Book
 * products become price points there.
 */
export function ShoppingFinishPage() {
  const t = useT();
  useDocumentTitle(t('shopping.finish.title'));
  const { listId = '' } = useParams();
  const query = useShoppingList(listId, { poll: false });
  const back = (
    <p className="mb-2">
      <TextLink to={shoppingListPath(listId)}>
        <Icon name="arrow-left" className="me-1 inline size-4" />
        {query.data?.list.name ?? t('shopping.back')}
      </TextLink>
    </p>
  );
  if (query.isPending) {
    return (
      <>
        {back}
        <LoadingState label={t('shopping.listLoading')} />
      </>
    );
  }
  if (query.isError) {
    return (
      <>
        {back}
        {isListGone(query.error) ? (
          <EmptyState
            titleAs="h2"
            icon="list"
            title={t('shopping.notFound.title')}
            description={t('shopping.notFound.body')}
          />
        ) : (
          <ErrorState
            titleAs="h2"
            title={t('shopping.listError')}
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
  return (
    <>
      {back}
      <PageHeader
        title={t('shopping.finish.title')}
        description={t('shopping.finish.description')}
      />
      <Finish detail={query.data} />
    </>
  );
}

function Finish({ detail }: { detail: ShoppingListDetail }) {
  const t = useT();
  const { formatLocale } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const { list, items } = detail;
  const parseAmount = useAmountParser(list.currency);
  const txParam = params.get('transaction_id') ?? '';
  const geParam = params.get('group_expense_id') ?? '';
  const transactionId = UUID.test(txParam) ? txParam : '';
  const groupExpenseId = UUID.test(geParam) ? geParam : '';
  const recorded = Boolean(transactionId || groupExpenseId);
  const priced = items.filter((item) => item.product?.mine && !item.price_point_id);
  const [prices, setPrices] = useState<Record<string, string>>({});
  const [priceErrors, setPriceErrors] = useState<Record<string, string>>({});
  const finish = useListMutation((body: ShoppingFinishInput) => shoppingApi.finish(list.id, body));

  if (list.status === 'done' || list.status === 'archived') {
    return (
      <Card>
        <p>{t('shopping.finish.notOpen')}</p>
        <div className="mt-4">
          <ButtonLink to={shoppingListPath(list.id)}>{t('shopping.back')}</ButtonLink>
        </div>
      </Card>
    );
  }

  const send = (body: ShoppingFinishInput) => {
    finish.mutate(body, {
      onSuccess: () => {
        toast.show({ tone: 'success', title: t('shopping.finish.doneTitle') });
        void navigate(shoppingListPath(list.id), { replace: true });
      },
    });
  };

  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (finish.isPending) return;
    const errors: Record<string, string> = {};
    const paid: NonNullable<ShoppingFinishInput['prices']> = [];
    for (const item of priced) {
      const parsed = parseAmount(prices[item.id] ?? '');
      if (parsed.invalid) errors[item.id] = t('shopping.errors.amountInvalid');
      else if (parsed.value) paid.push({ item_id: item.id, paid: parsed.value });
    }
    setPriceErrors(errors);
    if (Object.keys(errors).length > 0) return;
    send({
      ...(transactionId ? { transaction_id: transactionId } : {}),
      ...(groupExpenseId ? { group_expense_id: groupExpenseId } : {}),
      ...(paid.length ? { prices: paid } : {}),
    });
  };

  if (!recorded) {
    const expense = withQuery(paths.transactionNew, {
      type: 'expense',
      shopping_list: list.id,
      merchant: list.store ?? undefined,
      category_id: list.category_id ?? undefined,
    });
    return (
      <div className="space-y-6">
        <Card>
          <div className="flex flex-wrap gap-3">
            <ButtonLink to={expense}>{t('shopping.finish.personal')}</ButtonLink>
            {list.group?.name ? (
              <ButtonLink
                variant="secondary"
                to={withQuery(groupExpenseNewPath(list.group.id), {
                  shopping_list: list.id,
                  description: list.store ?? list.name,
                })}
              >
                {t('shopping.finish.group')}
              </ButtonLink>
            ) : null}
          </div>
          {list.group?.name ? (
            <p className="mt-3 text-sm text-fg-muted">
              {t('shopping.finish.groupHelp', { name: list.group.name })}
            </p>
          ) : null}
        </Card>
        <Card>
          <Button
            variant="secondary"
            loading={finish.isPending}
            onClick={() => {
              send({});
            }}
          >
            {t('shopping.finish.doneWithout')}
          </Button>
          {finish.isError ? (
            <Alert tone="danger" className="mt-4">
              {shoppingErrorMessage(finish.error, t, formatLocale)}
            </Alert>
          ) : null}
        </Card>
      </div>
    );
  }

  return (
    <form onSubmit={onSubmit} noValidate className="space-y-6">
      <Alert tone="success">
        {groupExpenseId ? t('shopping.finish.recordedGroup') : t('shopping.finish.recorded')}
      </Alert>
      <Card title={t('shopping.finish.prices')} description={t('shopping.finish.pricesHelp')}>
        {priced.length === 0 ? (
          <p className="text-sm text-fg-muted">{t('shopping.finish.noPrices')}</p>
        ) : (
          <div className="grid gap-4 sm:grid-cols-2">
            {priced.map((item) => (
              <MoneyField
                key={item.id}
                label={t('shopping.finish.priceFor', {
                  name: item.name,
                  quantity: quantityLabel(t, item) || item.quantity,
                })}
                currency={list.currency}
                value={prices[item.id] ?? ''}
                optional
                error={priceErrors[item.id]}
                onChange={(event) => {
                  const value = event.target.value;
                  setPrices((current) => ({ ...current, [item.id]: value }));
                }}
              />
            ))}
          </div>
        )}
      </Card>
      {finish.isError ? (
        <Alert tone="danger">
          <p>{shoppingErrorMessage(finish.error, t, formatLocale)}</p>
          <p className="mt-1">{t('shopping.finish.failed')}</p>
        </Alert>
      ) : null}
      <Button type="submit" loading={finish.isPending}>
        {finish.isError ? t('shopping.finish.retry') : t('shopping.finish.done')}
      </Button>
    </form>
  );
}
