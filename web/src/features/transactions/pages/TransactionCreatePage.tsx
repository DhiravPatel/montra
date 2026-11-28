import { useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { PageHeader } from '@/shared/components/PageHeader';
import { LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths, shoppingFinishPath, transactionPath } from '@/shared/config/paths';
import {
  useAccounts,
  usePaymentMethods,
  usePreferences,
  writableAccounts,
} from '@/shared/finance/reference';
import type { CreateResult, DuplicateHint } from '@/shared/finance/types';
import { todayInTimeZone } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { decimalToInput } from '@/shared/formatting/decimal';
import { Alert } from '@/shared/components/Alert';
import { FavouritesRow } from '@/features/quick-add/components/FavouritesRow';
import { useTemplatePrefill } from '@/features/quick-add/prefill';
import { DuplicateHints } from '../components/DuplicateHints';
import { TransactionForm } from '../components/TransactionForm';
import type { CreatedState } from '../duplicates';
import { emptyTransactionValues, toTransactionInput } from '../formValues';
import { useCreateTransaction } from '../useCreateTransaction';

const SHOPPING_ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Add an expense or income (`/transactions/new?type=income&account_id=…`).
 * "Record the purchase" of a shopping list opens it with
 * `?shopping_list=<id>&merchant=<store>&category_id=<id>` (the amount is
 * typed from the bill) and returns to that list's finish step with the
 * recorded ID, which links it once.
 */
export function TransactionCreatePage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('transactions.create.title'));
  const toast = useToast();
  const navigate = useNavigate();
  const user = useCurrentUser();
  const [params] = useSearchParams();
  // "Open in the full form" from a Quick Add template (?template=<id>).
  const templateId = params.get('template');
  const fromTemplate = useTemplatePrefill(templateId);
  const accounts = useAccounts();
  const preferences = usePreferences();
  const methods = usePaymentMethods();
  const create = useCreateTransaction();
  const formatMoney = useFormatMoney();
  const [today] = useState(() => todayInTimeZone(user.timezone));
  const [recentDuplicates, setRecentDuplicates] = useState<DuplicateHint[]>([]);
  /** Which Cash Drawer envelope paid a new cash expense (when one was chosen). */
  const paidFrom = (paid: CreateResult['cash_envelope']) => {
    if (!paid) return {};
    const name = paid.envelope_name ?? t('transactions.form.envelopeUnassignedName');
    const balance = formatMoney(paid.envelope_balance);
    return {
      description: paid.covered
        ? t('transactions.create.paidFromCovered', {
            covered: formatMoney(paid.covered),
            name,
            balance,
          })
        : t('transactions.create.paidFrom', { name, balance }),
    };
  };

  const ready =
    accounts.isSuccess &&
    methods.isSuccess &&
    !preferences.isPending &&
    fromTemplate.status !== 'loading';
  const header = (
    <PageHeader
      title={t('transactions.create.title')}
      description={t('transactions.create.description')}
    />
  );
  if (!ready && !accounts.isError && !methods.isError) {
    return (
      <>
        {header}
        <LoadingState label={t('transactions.form.loading')} />
      </>
    );
  }

  const writable = writableAccounts(accounts.data);
  const wanted = params.get('account_id') ?? preferences.data?.default_account_id ?? '';
  const accountId = writable.some((account) => account.id === wanted)
    ? wanted
    : writable.length === 1
      ? (writable[0]?.id ?? '')
      : '';
  const type = params.get('type') === 'income' ? 'income' : 'expense';
  const defaultMethod =
    type === 'expense'
      ? (methods.data?.find((method) => method.is_default && !method.archived_at)?.id ?? '')
      : '';
  const initialValues = emptyTransactionValues(type, accountId, today, defaultMethod);
  const prefill = fromTemplate.status === 'ready' ? fromTemplate.prefill : null;
  const shoppingList =
    type === 'expense' && SHOPPING_ID.test(params.get('shopping_list') ?? '')
      ? (params.get('shopping_list') ?? '')
      : '';
  if (shoppingList && !prefill) {
    const categoryId = params.get('category_id') ?? '';
    Object.assign(initialValues, {
      merchant: (params.get('merchant') ?? '').slice(0, 120),
      categoryId: SHOPPING_ID.test(categoryId) ? categoryId : '',
    });
  }
  if (prefill && prefill.type !== 'transfer') {
    Object.assign(initialValues, {
      type: prefill.type,
      accountId: writable.some((account) => account.id === prefill.accountId)
        ? prefill.accountId
        : '',
      amount: prefill.amount ? decimalToInput(prefill.amount, formatLocale) : '',
      categoryId: prefill.categoryId,
      merchant: prefill.merchant,
      paymentMethodId: prefill.paymentMethodId,
      tags: { tagIds: prefill.tagIds, newNames: [] },
      description: prefill.description,
      notes: prefill.notes,
    });
  }

  return (
    <>
      {header}
      <FavouritesRow />
      {prefill ? (
        <Alert
          tone="info"
          className="mb-6"
          title={t('quickAdd.prefill.from', { name: prefill.name })}
        />
      ) : fromTemplate.status === 'unavailable' ? (
        <Alert tone="warning" className="mb-6" title={t('quickAdd.prefill.unavailable')} />
      ) : null}
      {recentDuplicates.length > 0 ? (
        <div className="mb-6">
          <DuplicateHints hints={recentDuplicates} />
        </div>
      ) : null}
      <Card>
        <TransactionForm
          key={templateId ?? 'blank'}
          mode="create"
          initialValues={initialValues}
          submitLabel={t('transactions.create.submit')}
          secondaryAction={
            <ButtonLink to={paths.transactions} variant="ghost">
              {t('common.cancel')}
            </ButtonLink>
          }
          onSubmit={async (result, intent) => {
            if (create.isPending) return;
            const created = await create.mutateAsync(toTransactionInput(result));
            const duplicates = created.possible_duplicates;
            const done = {
              tone: 'success' as const,
              title: t('transactions.create.done'),
              ...paidFrom(created.cash_envelope),
            };
            if (intent === 'another') {
              setRecentDuplicates(duplicates);
              toast.show(done);
              return;
            }
            toast.show(done);
            if (shoppingList) {
              void navigate(
                shoppingFinishPath(shoppingList, { transaction_id: created.transaction.id }),
              );
              return;
            }
            const state: CreatedState = { duplicates };
            void navigate(transactionPath(created.transaction.id), { state });
          }}
        />
      </Card>
    </>
  );
}
