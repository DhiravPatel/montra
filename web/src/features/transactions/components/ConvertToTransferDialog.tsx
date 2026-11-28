import { useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import type { Transaction, TransferPairSuggestion } from '@/shared/finance/types';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useTransferCounterparts } from '../api';
import { formatConfidence, ineligibleReason, pairReasons } from '../transferConversion';

interface ConvertToTransferDialogProps {
  transaction: Transaction;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Called with the chosen pair; the caller asks for confirmation. */
  onPick: (pair: TransferPairSuggestion) => void;
}

/**
 * Step one of a conversion from a transaction: pick the other side among
 * the server's eligible counterparts (same amount and currency, another of
 * your accounts, at most 7 days apart), best first, with the reasons each
 * matched. An ineligible transaction shows why instead.
 */
export function ConvertToTransferDialog({
  transaction,
  open,
  onOpenChange,
  onPick,
}: ConvertToTransferDialogProps) {
  const { t } = useI18n();
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('transactions.convert.title')}
      description={t('transactions.convert.description')}
      size="lg"
    >
      {open ? (
        <Picker
          transaction={transaction}
          onCancel={() => {
            onOpenChange(false);
          }}
          onPick={onPick}
        />
      ) : null}
    </Dialog>
  );
}

function Picker({
  transaction,
  onCancel,
  onPick,
}: {
  transaction: Transaction;
  onCancel: () => void;
  onPick: (pair: TransferPairSuggestion) => void;
}) {
  const { t, formatLocale } = useI18n();
  const counterparts = useTransferCounterparts(transaction.id, true);
  const [chosen, setChosen] = useState('');
  const outflow = transaction.direction === 'outflow';
  const other = (pair: TransferPairSuggestion) => (outflow ? pair.to : pair.from);

  if (counterparts.isPending) return <LoadingState label={t('transactions.convert.loading')} />;
  if (counterparts.isError) {
    const reason = ineligibleReason(counterparts.error, t);
    if (reason) {
      return (
        <Alert tone="warning" title={t('transactions.convert.ineligibleTitle')}>
          {reason}
        </Alert>
      );
    }
    return (
      <ErrorState
        title={t('transactions.convert.error')}
        error={counterparts.error}
        onRetry={() => {
          void counterparts.refetch();
        }}
      />
    );
  }
  const pairs = counterparts.data;
  const first = pairs[0];
  if (!first) {
    return (
      <EmptyState
        icon="arrow-left-right"
        title={t('transactions.convert.noneTitle')}
        description={t('transactions.convert.noneBody')}
      />
    );
  }
  const selected = chosen || other(first).transaction_id;
  const pick = pairs.find((pair) => other(pair).transaction_id === selected);
  return (
    <>
      <RadioGroup
        legend={t('transactions.convert.pickLegend')}
        variant="cards"
        className="mb-6"
        value={selected}
        onChange={setChosen}
        options={pairs.map((pair) => {
          const leg = other(pair);
          return {
            value: leg.transaction_id,
            label: t('transactions.convert.option', {
              account: leg.account_name,
              date: formatLocalDate(leg.local_date, formatLocale, 'medium'),
              description: leg.description ?? t('transactions.suggestions.noDescription'),
            }),
            description: (
              <>
                <span className="block">
                  {t('transactions.convert.confidence', {
                    percent: formatConfidence(pair.confidence, formatLocale),
                  })}
                </span>
                <span className="block">
                  {pairReasons(pair.reason_codes, pair.reasons, t).join(' · ')}
                </span>
              </>
            ),
          };
        })}
      />
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" onClick={onCancel}>
          {t('common.cancel')}
        </Button>
        <Button
          disabled={!pick}
          onClick={() => {
            if (pick) onPick(pick);
          }}
        >
          {t('transactions.convert.review')}
        </Button>
      </div>
    </>
  );
}
