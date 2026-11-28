import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { haptic } from '@/shared/utils/haptics';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyText } from '@/shared/components/MoneyText';
import { Select } from '@/shared/components/Select';
import { Skeleton } from '@/shared/components/Skeleton';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { invalidateFinance } from '@/shared/finance/keys';
import { descriptionCodeLabel } from '@/shared/finance/labels';
import { useI18n } from '@/shared/i18n/I18nContext';
import {
  cashDrawerApi,
  type EnvelopeAssignChoice,
  useEnvelopeBoard,
  useEnvelopeTransactions,
} from '../api';
import { cashDrawerErrorMessage, negativeWarning } from '../errors';
import type { EnvelopeBoard } from '../types';

const UNASSIGNED = '';

/** An expense the chosen envelope cannot pay: what it holds and what is missing. */
interface Shortfall {
  transactionId: string;
  /** The envelope it was moved to; null is Unassigned. */
  envelopeId: string | null;
  available: string;
  shortfall: string;
}

/**
 * Latest cash transactions and the envelope each is paid from; change it
 * here. Moving an expense into an envelope that does not hold enough asks
 * first (§7.3 C.4): take the rest from another envelope, or let it go below zero.
 */
export function EnvelopeTransactionsCard({
  accountId,
  active,
}: {
  accountId: string;
  active: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const formatMoney = useFormatMoney();
  const queryClient = useQueryClient();
  const list = useEnvelopeTransactions(accountId);
  const board = useEnvelopeBoard(accountId);
  const [warning, setWarning] = useState<Shortfall | null>(null);
  const [warningError, setWarningError] = useState<string | null>(null);
  const assign = useMutation({
    mutationFn: ({
      transactionId,
      choice,
    }: {
      transactionId: string;
      choice: EnvelopeAssignChoice;
    }) => cashDrawerApi.assignEnvelope(transactionId, choice),
    onSuccess: () => {
      setWarning(null);
      setWarningError(null);
      void invalidateFinance(queryClient);
      toast.show({ tone: 'success', title: t('cashDrawer.transactions.moved') });
    },
    onError: (e, { transactionId, choice }) => {
      const answered = choice.cover !== undefined || choice.allowNegative === true;
      const short = answered ? null : negativeWarning(e);
      if (short) {
        setWarningError(null);
        setWarning({ transactionId, envelopeId: choice.envelopeId, ...short });
        haptic([20, 40, 20]);
        return;
      }
      const message = cashDrawerErrorMessage(e, t, formatLocale);
      if (answered) setWarningError(message);
      else toast.show({ tone: 'danger', title: message });
    },
  });
  const envelopes = board.data?.envelopes ?? [];
  if (envelopes.length === 0 && board.isSuccess) return null;
  const closeWarning = () => {
    setWarning(null);
    setWarningError(null);
  };
  const targetName = warning?.envelopeId
    ? (envelopes.find((e) => e.id === warning.envelopeId)?.name ?? '')
    : t('cashDrawer.envelopes.unassigned');
  const currency = board.data?.currency ?? '';
  return (
    <Card
      title={t('cashDrawer.transactions.title')}
      description={t('cashDrawer.transactions.description')}
    >
      {list.isPending ? (
        <Skeleton className="h-24 w-full" />
      ) : list.isError ? (
        <Alert tone="danger" title={t('cashDrawer.transactions.error')}>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => {
              void list.refetch();
            }}
          >
            {t('common.retry')}
          </Button>
        </Alert>
      ) : list.data.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('cashDrawer.transactions.empty')}</p>
      ) : (
        <ul className="divide-y divide-line">
          {list.data.map((x) => {
            const label =
              x.description ??
              (x.description_code ? t(descriptionCodeLabel[x.description_code]) : undefined) ??
              x.category_name ??
              t(
                `cashDrawer.transactions.type.${x.type === 'income' ? 'income' : x.type === 'expense' ? 'expense' : 'other'}`,
              );
            return (
              <li
                key={x.transaction_id}
                className="flex flex-wrap items-center gap-3 py-3.5 first:pt-0 last:pb-0"
              >
                <div className="min-w-0 flex-1">
                  <p className="font-semibold text-fg">{label}</p>
                  <p className="text-sm text-fg-muted">
                    {formatLocalDate(x.local_date, formatLocale)} ·{' '}
                    <MoneyText
                      money={
                        x.direction === 'outflow'
                          ? { ...x.amount, amount: `-${x.amount.amount}` }
                          : x.amount
                      }
                      emphasis="signed"
                    />
                  </p>
                </div>
                {active && (x.type === 'expense' || x.type === 'income') ? (
                  <div className="w-48">
                    <Select
                      label={t('cashDrawer.transactions.envelopeFor', { name: label })}
                      hideLabel
                      value={x.envelope_id ?? UNASSIGNED}
                      disabled={assign.isPending}
                      onChange={(event) => {
                        // First without cover: the API says when the envelope cannot pay it.
                        assign.mutate({
                          transactionId: x.transaction_id,
                          choice: { envelopeId: event.target.value || null },
                        });
                      }}
                      options={[
                        { value: UNASSIGNED, label: t('cashDrawer.envelopes.unassigned') },
                        ...envelopes.map((e) => ({ value: e.id, label: e.name })),
                      ]}
                    />
                  </div>
                ) : (
                  <p className="text-sm text-fg-muted">
                    {x.envelope_name ?? t('cashDrawer.envelopes.unassigned')}
                  </p>
                )}
              </li>
            );
          })}
        </ul>
      )}
      <Dialog
        open={warning !== null}
        onOpenChange={(open) => {
          if (!open) closeWarning();
        }}
        busy={assign.isPending}
        title={t('cashDrawer.transactions.warningTitle', { name: targetName })}
        description={
          warning
            ? t('cashDrawer.expense.warningBody', {
                available: formatMoney({ amount: warning.available, currency }),
                shortfall: formatMoney({ amount: warning.shortfall, currency }),
              })
            : undefined
        }
      >
        {warning && board.data ? (
          <CoverChoice
            board={board.data}
            target={warning.envelopeId}
            pending={assign.isPending}
            error={warningError}
            onCancel={closeWarning}
            onCover={(cover) => {
              setWarningError(null);
              assign.mutate({
                transactionId: warning.transactionId,
                choice: { envelopeId: warning.envelopeId, cover },
              });
            }}
            onAllowNegative={() => {
              setWarningError(null);
              assign.mutate({
                transactionId: warning.transactionId,
                choice: { envelopeId: warning.envelopeId, allowNegative: true },
              });
            }}
          />
        ) : null}
      </Dialog>
    </Card>
  );
}

/**
 * Where the missing amount comes from: another envelope or Unassigned,
 * never the envelope that pays (and not Unassigned when Unassigned pays).
 */
function CoverChoice({
  board,
  target,
  pending,
  error,
  onCancel,
  onCover,
  onAllowNegative,
}: {
  board: EnvelopeBoard;
  target: string | null;
  pending: boolean;
  error: string | null;
  onCancel: () => void;
  /** The envelope to take it from; null is Unassigned. */
  onCover: (cover: string | null) => void;
  onAllowNegative: () => void;
}) {
  const { t } = useI18n();
  const formatMoney = useFormatMoney();
  const options = [
    ...(target
      ? [
          {
            value: UNASSIGNED,
            label: t('cashDrawer.envelopes.option', {
              name: t('cashDrawer.envelopes.unassigned'),
              balance: formatMoney(board.unassigned),
            }),
          },
        ]
      : []),
    ...board.envelopes
      .filter((e) => e.status === 'active' && e.id !== target)
      .map((e) => ({
        value: e.id,
        label: t('cashDrawer.envelopes.option', { name: e.name, balance: formatMoney(e.balance) }),
      })),
  ];
  const [cover, setCover] = useState(options[0]?.value ?? UNASSIGNED);
  return (
    <div className="space-y-4">
      <FormAlert message={error} />
      {options.length > 0 ? (
        <Select
          label={t('cashDrawer.expense.coverFrom')}
          value={cover}
          onChange={(event) => {
            setCover(event.target.value);
          }}
          options={options}
        />
      ) : null}
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:flex-wrap sm:justify-end">
        <Button variant="secondary" disabled={pending} onClick={onCancel}>
          {t('common.cancel')}
        </Button>
        <Button variant="secondary" loading={pending} onClick={onAllowNegative}>
          {t('cashDrawer.transactions.allowNegative')}
        </Button>
        {options.length > 0 ? (
          <Button
            loading={pending}
            onClick={() => {
              onCover(cover || null);
            }}
          >
            {t('cashDrawer.transactions.cover')}
          </Button>
        ) : null}
      </div>
    </div>
  );
}
