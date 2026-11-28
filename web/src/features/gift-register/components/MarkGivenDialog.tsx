import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import type { Transaction } from '@/shared/finance/types';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi } from '../api';
import { readAmount } from '../amount';
import { giftErrorMessage } from '../errors';
import { giftKeys } from '../keys';
import { fittingLink, type PaymentMode } from '../payment';
import type { GiftEventDetail } from '../types';
import { PaymentChoice } from './PaymentChoice';

/**
 * Mark given: the gift given at their event, pre-filled with the planned
 * amount (changeable). Optionally links one of your expenses, or records
 * the payment from one of your accounts in the category "Gifts given".
 */
export function MarkGivenDialog({
  event,
  defaultCurrency,
  open,
  onOpenChange,
}: {
  event: GiftEventDetail;
  defaultCurrency: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const currency = event.planned?.currency ?? defaultCurrency;
  const [amount, setAmount] = useState(
    event.planned ? decimalToInput(event.planned.amount, formatLocale) : '',
  );
  const [note, setNote] = useState('');
  const [payment, setPayment] = useState<PaymentMode>('none');
  const [account, setAccount] = useState('');
  const [picked, setPicked] = useState<Transaction | null>(null);
  const linked = fittingLink(picked, 'given', currency);
  const [errors, setErrors] = useState<{ amount?: string; account?: string; link?: string }>({});
  const mark = useMutation({
    mutationFn: (value: string) =>
      giftApi.markGiven(
        event.id,
        {
          version: event.version,
          amount: value,
          currency,
          ...(note.trim() ? { note: note.trim() } : {}),
          ...(payment === 'record' && account ? { payment: { account_id: account } } : {}),
          ...(payment === 'link' && linked ? { link_transaction_id: linked.id } : {}),
        },
        idempotency.key,
      ),
    onSuccess: (detail) => {
      idempotency.renew();
      queryClient.setQueryData(giftKeys.event(event.id), detail);
      afterGiftWrite(queryClient);
      onOpenChange(false);
    },
  });
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    const r = readAmount(amount, formatLocale, currency, exponentFor(currencies.data, currency), t);
    const next: typeof errors = {};
    if (!r.ok) next.amount = r.message;
    if (payment === 'record' && !account) next.account = t('gifts.payment.accountRequired');
    if (payment === 'link' && !linked) next.link = t('gifts.payment.linkRequired');
    setErrors(next);
    if (!r.ok || next.account || next.link) return;
    mark.mutate(r.value);
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('gifts.markGiven.title')}
      busy={mark.isPending}
      size="lg"
    >
      <form onSubmit={submit} className="space-y-4" noValidate>
        <FormAlert message={mark.isError ? giftErrorMessage(mark.error, t) : null} />
        <p className="text-sm text-fg-muted">
          {event.planned ? t('gifts.markGiven.prefilled') : t('gifts.markGiven.noPlan')}
        </p>
        <MoneyField
          label={t('gifts.markGiven.amount')}
          currency={currency}
          value={amount}
          error={errors.amount}
          onChange={(e) => {
            setAmount(e.target.value);
          }}
        />
        <TextField
          label={t('gifts.gift.note')}
          optional
          maxLength={500}
          value={note}
          onChange={(e) => {
            setNote(e.target.value);
          }}
        />
        <PaymentChoice
          direction="given"
          currency={currency}
          register={event.register_id}
          mode={payment}
          onModeChange={setPayment}
          account={account}
          onAccountChange={setAccount}
          linked={linked}
          onLinkedChange={setPicked}
          accountError={errors.account}
          linkError={errors.link}
        />
        <div className="flex flex-wrap gap-2">
          <Button type="submit" loading={mark.isPending}>
            {t('gifts.markGiven.save')}
          </Button>
          <Button
            variant="secondary"
            onClick={() => {
              onOpenChange(false);
            }}
            disabled={mark.isPending}
          >
            {t('common.cancel')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
