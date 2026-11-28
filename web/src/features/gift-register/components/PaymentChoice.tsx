import { useQueryClient } from '@tanstack/react-query';
import { useId, useState } from 'react';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { Button } from '@/shared/components/Button';
import { FieldError } from '@/shared/components/FieldParts';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup, type RadioOption } from '@/shared/components/RadioGroup';
import { LoadingState } from '@/shared/components/states';
import { TransactionPickerDialog } from '@/shared/finance/components/TransactionPickerDialog';
import { financeKeys } from '@/shared/finance/keys';
import { transactionTitle } from '@/shared/finance/transactionDisplay';
import type { Transaction } from '@/shared/finance/types';
import { formatLocalDate } from '@/shared/formatting/dates';
import { describeError } from '@/shared/i18n/describeError';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useLinkedTransactions } from '../api';
import { linkType, type PaymentMode } from '../payment';
import type { GiftDirection } from '../types';
import { AccountSelect } from './AccountSelect';

interface PaymentChoiceProps {
  direction: GiftDirection;
  /** The gift's currency: only transactions and accounts in it are offered. */
  currency: string;
  /** The open register ('' for your own): its links are never offered again. */
  register: string;
  mode: PaymentMode;
  onModeChange: (mode: PaymentMode) => void;
  account: string;
  onAccountChange: (accountId: string) => void;
  linked: Transaction | null;
  onLinkedChange: (transaction: Transaction | null) => void;
  /** True while the linked transaction is being read (editing a gift). */
  linkedLoading?: boolean;
  accountError?: string | undefined;
  linkError?: string | undefined;
  /** Editing: link, change or remove a transaction; a new one is recorded only when adding. */
  allowRecord?: boolean;
  /** The transaction this gift links already (editing): offered again. */
  currentLinkId?: string;
}

/**
 * The gift's money (spec §3.4 A, step 2): not recorded, one of your
 * existing transactions linked (an expense for a gift given, an income for
 * one received, in the gift's currency, not voided and not linked to
 * another gift), or a new transaction recorded from one of your accounts.
 */
export function PaymentChoice({
  direction,
  currency,
  register,
  mode,
  onModeChange,
  account,
  onAccountChange,
  linked,
  onLinkedChange,
  linkedLoading = false,
  accountError,
  linkError,
  allowRecord = true,
  currentLinkId,
}: PaymentChoiceProps) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const errorId = useId();
  const [pickerOpen, setPickerOpen] = useState(false);
  const [pickerPending, setPickerPending] = useState(false);
  const [pickerError, setPickerError] = useState<string | null>(null);
  const given = direction === 'given';
  const linkedIds = useLinkedTransactions(register, direction, mode === 'link');
  const exclude = (linkedIds.data ?? []).filter((id) => id !== currentLinkId);

  const choose = async (transactionId: string) => {
    setPickerError(null);
    setPickerPending(true);
    try {
      const transaction = await queryClient.query({
        queryKey: financeKeys.transaction(transactionId),
        queryFn: ({ signal }) =>
          apiData(
            api.GET('/transactions/{id}', { params: { path: { id: transactionId } }, signal }),
          ),
      });
      onLinkedChange(transaction);
      setPickerOpen(false);
    } catch (error) {
      setPickerError(describeError(error, t));
    } finally {
      setPickerPending(false);
    }
  };

  const options: RadioOption<PaymentMode>[] = [
    allowRecord
      ? { value: 'none', label: t('gifts.payment.none'), description: t('gifts.payment.noneHelp') }
      : { value: 'none', label: t('gifts.payment.noneLinked') },
    {
      value: 'link',
      label: given ? t('gifts.payment.linkGiven') : t('gifts.payment.linkReceived'),
      description: given ? t('gifts.payment.linkGivenHelp') : t('gifts.payment.linkReceivedHelp'),
    },
  ];
  if (allowRecord) {
    options.push({
      value: 'record',
      label: given ? t('gifts.payment.recordGiven') : t('gifts.payment.recordReceived'),
      description: given
        ? t('gifts.payment.recordGivenHelp')
        : t('gifts.payment.recordReceivedHelp'),
    });
  }

  return (
    <div className="space-y-3">
      <RadioGroup<PaymentMode>
        legend={given ? t('gifts.payment.legendGiven') : t('gifts.payment.legendReceived')}
        variant="cards"
        value={mode}
        onChange={onModeChange}
        options={options}
      />
      {mode === 'link' ? (
        <div className="space-y-2">
          {linkedLoading ? (
            <LoadingState label={t('gifts.payment.loadingTransaction')} className="py-3" />
          ) : linked ? (
            <div className="flex flex-wrap items-start gap-3 rounded-lg bg-surface-muted p-4 text-sm">
              <Icon name="link" className="mt-0.5 size-4 text-fg-muted" />
              <div className="min-w-0 flex-1">
                <p className="text-fg-muted">{t('gifts.payment.linked')}</p>
                <p className="font-semibold break-words text-fg">{transactionTitle(linked, t)}</p>
                <p className="text-fg-muted">
                  {[formatLocalDate(linked.local_date, formatLocale), linked.account_name].join(
                    ' · ',
                  )}
                </p>
              </div>
              <MoneyText money={linked.amount} className="font-medium" />
            </div>
          ) : null}
          <Button
            variant="secondary"
            size="sm"
            aria-describedby={linkError ? errorId : undefined}
            onClick={() => {
              setPickerError(null);
              setPickerOpen(true);
            }}
          >
            <Icon name="link" className="size-4" />
            {linked ? t('gifts.payment.change') : t('gifts.payment.choose')}
          </Button>
          {linkError ? <FieldError id={errorId}>{linkError}</FieldError> : null}
          <TransactionPickerDialog
            open={pickerOpen}
            onOpenChange={setPickerOpen}
            title={
              given ? t('gifts.payment.pickerTitleGiven') : t('gifts.payment.pickerTitleReceived')
            }
            description={
              given
                ? t('gifts.payment.pickerHelpGiven', { currency })
                : t('gifts.payment.pickerHelpReceived', { currency })
            }
            search={{ types: [linkType(direction)], currency }}
            excludeIds={exclude}
            confirmLabel={t('gifts.payment.pickerConfirm')}
            pending={pickerPending}
            error={pickerError}
            onConfirm={(transactionId) => {
              void choose(transactionId);
            }}
          />
        </div>
      ) : null}
      {mode === 'record' ? (
        <AccountSelect
          currency={currency}
          value={account}
          onChange={onAccountChange}
          label={t('gifts.payment.account')}
          optional={false}
          error={accountError}
        />
      ) : null}
    </div>
  );
}
