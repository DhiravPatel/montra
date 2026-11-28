import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { accountPath, transactionPath } from '@/shared/config/paths';
import { invalidateFinance } from '@/shared/finance/keys';
import { useAccounts } from '@/shared/finance/reference';
import type { Transaction } from '@/shared/finance/types';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { transactionsApi, useTransfer } from '../api';
import { conversionErrorMessage } from '../transferConversion';

/** Both legs of a transfer, its fee and exchange rate (spec §18 "Transfer"). */
export function TransferSection({ transaction }: { transaction: Transaction }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const transfer = useTransfer(transaction.transfer_id);
  const [confirmUndo, setConfirmUndo] = useState(false);
  const [undoError, setUndoError] = useState<string | null>(null);
  const undo = useMutation({
    mutationFn: (id: string) => transactionsApi.undoConversion(id),
  });
  const runUndo = () => {
    const id = transfer.data?.id;
    if (!id || undo.isPending) return;
    setUndoError(null);
    undo.mutate(id, {
      onSuccess: () => {
        toast.show({ tone: 'success', title: t('transactions.transfer.undoDone') });
        setConfirmUndo(false);
        void invalidateFinance(queryClient);
      },
      onError: (error) => {
        setUndoError(conversionErrorMessage(error, t));
      },
    });
  };
  const accounts = useAccounts(true);
  const name = (id: string) =>
    accounts.data?.find((account) => account.id === id)?.name ??
    t('transactions.transfer.unknownAccount');

  let content;
  if (transfer.isPending) {
    content = <LoadingState label={t('transactions.transfer.loading')} />;
  } else if (transfer.isError) {
    content = (
      <ErrorState
        title={t('transactions.transfer.error')}
        error={transfer.error}
        onRetry={() => {
          void transfer.refetch();
        }}
      />
    );
  } else {
    const data = transfer.data;
    const isFeeLeg = data.fee_transaction_id === transaction.id;
    content = (
      <>
        {isFeeLeg ? (
          <p className="mb-4 text-sm text-fg-muted">{t('transactions.transfer.feeLeg')}</p>
        ) : null}
        <Facts>
          <Fact label={t('transactions.transfer.from')}>
            <TextLink to={accountPath(data.from_account_id)}>{name(data.from_account_id)}</TextLink>
            {' · '}
            <MoneyText money={data.from_amount} />
          </Fact>
          <Fact label={t('transactions.transfer.to')}>
            <TextLink to={accountPath(data.to_account_id)}>{name(data.to_account_id)}</TextLink>
            {' · '}
            <MoneyText money={data.to_amount} />
          </Fact>
          {data.fx_rate ? (
            <Fact label={t('transactions.transfer.rate')}>
              {t('transactions.transfer.rateValue', {
                from: data.from_amount.currency,
                rate: data.fx_rate,
                to: data.to_amount.currency,
              })}
            </Fact>
          ) : null}
          {data.fee ? (
            <Fact label={t('transactions.transfer.fee')}>
              <MoneyText money={data.fee} />
              {data.fee_transaction_id && data.fee_transaction_id !== transaction.id ? (
                <>
                  {' · '}
                  <TextLink to={transactionPath(data.fee_transaction_id)}>
                    {t('transactions.transfer.viewFee')}
                  </TextLink>
                </>
              ) : null}
            </Fact>
          ) : null}
          <Fact label={t('transactions.form.date')}>
            {formatLocalDate(data.local_date, formatLocale, 'long')}
          </Fact>
          {data.description ? (
            <Fact label={t('transactions.form.description')}>{data.description}</Fact>
          ) : null}
          {data.notes ? (
            <Fact label={t('transactions.form.notes')}>
              <span className="whitespace-pre-line">{data.notes}</span>
            </Fact>
          ) : null}
          <Fact label={t('transactions.detail.status')}>
            {data.status === 'voided' ? (
              <StatusBadge tone="neutral" icon="ban">
                {t('finance.txStatus.voided')}
              </StatusBadge>
            ) : data.status === 'unconverted' ? (
              <StatusBadge tone="neutral" icon="undo">
                {t('transactions.transfer.statusUnconverted')}
              </StatusBadge>
            ) : (
              <StatusBadge tone="success" icon="check-circle">
                {t('finance.txStatus.posted')}
              </StatusBadge>
            )}
          </Fact>
          <Fact label={t('transactions.transfer.legs')}>
            <span className="flex flex-wrap gap-x-4 gap-y-1">
              {data.from_transaction_id !== transaction.id ? (
                <TextLink to={transactionPath(data.from_transaction_id)}>
                  {t('transactions.transfer.viewOut')}
                </TextLink>
              ) : null}
              {data.to_transaction_id !== transaction.id ? (
                <TextLink to={transactionPath(data.to_transaction_id)}>
                  {t('transactions.transfer.viewIn')}
                </TextLink>
              ) : null}
            </span>
          </Fact>
        </Facts>
        <p className="mt-4 text-sm text-fg-muted">{t('transactions.transfer.excluded')}</p>
        {data.conversion_id ? (
          <p className="mt-2 text-sm text-fg-muted">
            {data.status === 'unconverted'
              ? t('transactions.transfer.unconvertedBody')
              : t('transactions.transfer.converted')}
          </p>
        ) : null}
        {data.conversion_id && data.status === 'posted' && transaction.owned ? (
          <div className="mt-4">
            <Button
              variant="secondary"
              onClick={() => {
                setUndoError(null);
                setConfirmUndo(true);
              }}
            >
              <Icon name="undo" className="size-4" />
              {t('transactions.transfer.undo')}
            </Button>
          </div>
        ) : null}
      </>
    );
  }
  return (
    <Card title={t('transactions.transfer.title')}>
      {content}
      <ConfirmDialog
        open={confirmUndo}
        onOpenChange={setConfirmUndo}
        tone="primary"
        title={t('transactions.transfer.undoTitle')}
        description={t('transactions.transfer.undoBody')}
        confirmLabel={t('transactions.transfer.undo')}
        onConfirm={runUndo}
        pending={undo.isPending}
        error={undoError}
      />
    </Card>
  );
}
