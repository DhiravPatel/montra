import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { useToast } from '@/shared/components/toast/ToastContext';
import { invalidateFinance } from '@/shared/finance/keys';
import type { TransferConversion, TransferPairSuggestion } from '@/shared/finance/types';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { transactionsApi } from '../api';
import { conversionErrorMessage } from '../transferConversion';

interface ConvertConfirmDialogProps {
  /** The pair to convert; the dialog is open while it is set. */
  pair: TransferPairSuggestion | null;
  origin: 'suggestion' | 'manual';
  onClose: () => void;
  onConverted?: (conversion: TransferConversion) => void;
}

/**
 * The explicit confirmation before an expense and an income become one
 * transfer: what changes (bookkeeping only, balances unchanged, undoable)
 * and both legs. One Idempotency-Key per pair, kept across retries.
 */
export function ConvertConfirmDialog({
  pair,
  origin,
  onClose,
  onConverted,
}: ConvertConfirmDialogProps) {
  const { t, formatLocale } = useI18n();
  const format = useFormatMoney();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [error, setError] = useState<string | null>(null);
  const convert = useMutation({
    mutationFn: (target: TransferPairSuggestion) =>
      transactionsApi.convertToTransfer(
        {
          from_transaction_id: target.from.transaction_id,
          from_version: target.from.version,
          to_transaction_id: target.to.transaction_id,
          to_version: target.to.version,
          origin,
        },
        idempotency.key,
      ),
  });

  const close = () => {
    setError(null);
    onClose();
  };
  const run = () => {
    if (!pair || convert.isPending) return;
    setError(null);
    convert.mutate(pair, {
      onSuccess: (conversion) => {
        idempotency.renew();
        toast.show({ tone: 'success', title: t('transactions.convert.done') });
        void invalidateFinance(queryClient);
        close();
        onConverted?.(conversion);
      },
      onError: (failure) => {
        setError(conversionErrorMessage(failure, t));
        // A stale version or a pair that is no longer eligible: show the current state.
        void invalidateFinance(queryClient);
      },
    });
  };

  return (
    <Dialog
      open={pair !== null}
      onOpenChange={(open) => {
        if (!open) close();
      }}
      title={t('transactions.convert.confirmTitle')}
      description={
        pair
          ? t('transactions.convert.confirmBody', {
              from: pair.from.account_name,
              to: pair.to.account_name,
              amount: format(pair.amount),
            })
          : undefined
      }
      busy={convert.isPending}
    >
      {pair ? (
        <>
          <Alert tone="info" className="mb-4">
            {t('transactions.convert.confirmSafety')}
          </Alert>
          <Facts className="mb-4">
            {[
              { label: t('transactions.convert.moneyOut'), leg: pair.from },
              { label: t('transactions.convert.moneyIn'), leg: pair.to },
            ].map(({ label, leg }) => (
              <Fact key={leg.transaction_id} label={label}>
                {leg.account_name}
                {' · '}
                <MoneyText money={leg.amount} />
                <span className="block text-sm text-fg-muted">
                  {formatLocalDate(leg.local_date, formatLocale, 'medium')}
                  {leg.description ? ` · ${leg.description}` : ''}
                </span>
              </Fact>
            ))}
          </Facts>
          {error ? (
            <Alert tone="danger" live="assertive" className="mb-4">
              {error}
            </Alert>
          ) : null}
          <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
            <Button variant="secondary" disabled={convert.isPending} onClick={close}>
              {t('common.cancel')}
            </Button>
            <Button loading={convert.isPending} onClick={run}>
              {t('transactions.convert.confirm')}
            </Button>
          </div>
        </>
      ) : null}
    </Dialog>
  );
}
