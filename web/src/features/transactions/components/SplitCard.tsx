import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { useToast } from '@/shared/components/toast/ToastContext';
import { categoriesById, categoryRefName } from '@/shared/finance/categories';
import { domainRuleMessage } from '@/shared/finance/domainErrors';
import { invalidateFinance } from '@/shared/finance/keys';
import { useCategories } from '@/shared/finance/reference';
import type { Transaction } from '@/shared/finance/types';
import { describeError } from '@/shared/i18n/describeError';
import { useI18n } from '@/shared/i18n/I18nContext';
import { transactionsApi } from '../api';
import { canSplit } from '../split';
import { SplitDialog } from './SplitDialog';

/**
 * The categories a transaction is split across, with editing for its
 * owner; for an unsplit expense or income, the way to split it.
 */
export function SplitCard({ transaction }: { transaction: Transaction }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const categories = useCategories(true);
  const byId = categoriesById(categories.data);
  const [editing, setEditing] = useState(false);
  const [confirmClear, setConfirmClear] = useState(false);
  const [clearError, setClearError] = useState<string | null>(null);
  const editable = canSplit(transaction);
  const lines = transaction.splits ?? [];

  const clear = useMutation({
    mutationFn: () => transactionsApi.clearSplits(transaction.id, transaction.version),
    onSuccess: () => invalidateFinance(queryClient),
  });

  if (!transaction.is_split && !editable) return null;

  const runClear = () => {
    if (clear.isPending) return;
    setClearError(null);
    clear.mutate(undefined, {
      onSuccess: () => {
        toast.show({ tone: 'success', title: t('transactions.split.cleared') });
        setConfirmClear(false);
      },
      onError: (error) => {
        if (hasErrorCode(error, 'VERSION_CONFLICT')) {
          setClearError(t('transactions.split.conflict'));
          void invalidateFinance(queryClient);
        } else if (hasErrorCode(error, 'DOMAIN_RULE_VIOLATION')) {
          setClearError(
            domainRuleMessage(error, t, formatLocale) ?? t('transactions.split.notAllowed'),
          );
        } else {
          setClearError(describeError(error, t));
        }
      },
    });
  };

  return (
    <Card title={t('transactions.split.cardTitle')}>
      {transaction.is_split ? (
        <>
          <ul className="divide-y divide-border">
            {lines.map((line) => (
              <li key={line.id} className="flex items-start justify-between gap-4 py-2.5">
                <span className="min-w-0">
                  <span className="block font-medium [overflow-wrap:anywhere]">
                    {categoryRefName(line.category, byId, t)}
                  </span>
                  {line.note ? (
                    <span className="block text-sm text-fg-muted [overflow-wrap:anywhere]">
                      {line.note}
                    </span>
                  ) : null}
                </span>
                <MoneyText money={line.amount} className="shrink-0 font-semibold" />
              </li>
            ))}
          </ul>
          <p className="mt-3 text-sm text-fg-muted">{t('transactions.split.primaryHelp')}</p>
          {editable ? (
            <div className="mt-4 flex flex-wrap gap-2">
              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  setEditing(true);
                }}
              >
                <Icon name="pencil" className="size-4" />
                {t('transactions.split.edit')}
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  setClearError(null);
                  setConfirmClear(true);
                }}
              >
                <Icon name="x" className="size-4" />
                {t('transactions.split.clear')}
              </Button>
            </div>
          ) : null}
        </>
      ) : (
        <>
          <p className="text-sm text-fg-muted">{t('transactions.split.emptyBody')}</p>
          <Button
            className="mt-3"
            variant="secondary"
            size="sm"
            onClick={() => {
              setEditing(true);
            }}
          >
            <Icon name="pie-chart" className="size-4" />
            {t('transactions.split.action')}
          </Button>
        </>
      )}
      {editable ? (
        <SplitDialog transaction={transaction} open={editing} onOpenChange={setEditing} />
      ) : null}
      <ConfirmDialog
        open={confirmClear}
        onOpenChange={setConfirmClear}
        title={t('transactions.split.clearTitle')}
        description={t('transactions.split.clearBody')}
        confirmLabel={t('transactions.split.clear')}
        onConfirm={runClear}
        pending={clear.isPending}
        error={clearError}
      />
    </Card>
  );
}
