import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { financeErrorMessage } from '@/shared/finance/domainErrors';
import { invalidateFinance } from '@/shared/finance/keys';
import { LIABILITY_ACCOUNT_TYPES } from '@/shared/finance/labels';
import { useAccounts, writableAccounts } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cardsApi } from '../api';
import { parseAmount } from '../formUtils';
import type { CardDetail } from '../types';

/**
 * Record a card payment the person already made: the existing transfer
 * from one of their bank accounts to the card. Montra moves no money; the
 * status then follows from payments between the statement date and the
 * due date.
 */
export function PaymentDialog({
  card,
  open,
  onClose,
}: {
  card: CardDetail;
  open: boolean;
  onClose: () => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={t('creditCards.payment.title')}
      description={t('creditCards.payment.description')}
      size="lg"
    >
      {open ? <PaymentForm card={card} onClose={onClose} /> : null}
    </Dialog>
  );
}

function PaymentForm({ card, onClose }: { card: CardDetail; onClose: () => void }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const accounts = useAccounts();
  const exponent = exponentFor(currencies.data, card.currency);
  const sources = writableAccounts(accounts.data).filter(
    (account) =>
      account.id !== card.id &&
      account.currency === card.currency &&
      !LIABILITY_ACCOUNT_TYPES.has(account.account_type),
  );
  const [from, setFrom] = useState('');
  const [amount, setAmount] = useState('');
  const [date, setDate] = useState(() => todayInTimeZone(user.timezone));
  const [errors, setErrors] = useState<{ from?: string; amount?: string; date?: string }>({});
  const idempotency = useIdempotencyKey();
  const mutation = useMutation({
    mutationFn: (body: Parameters<typeof cardsApi.recordPayment>[0]) =>
      cardsApi.recordPayment(body, idempotency.key),
    onSuccess: () => {
      idempotency.renew();
      void invalidateFinance(queryClient);
      toast.show({ tone: 'success', title: t('creditCards.payment.done') });
      onClose();
    },
  });
  const statement = card.last_statement;
  const chosen = from || sources[0]?.id || '';

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const next: typeof errors = {};
    if (!chosen) next.from = t('creditCards.payment.fromRequired');
    const parsed = parseAmount(amount, {
      locale: formatLocale,
      exponent,
      currency: card.currency,
      t,
    });
    if (!parsed.ok) next.amount = parsed.error;
    if (!isLocalDate(date)) next.date = t('creditCards.payment.dateRequired');
    setErrors(next);
    if (Object.keys(next).length > 0 || !parsed.ok || parsed.value === null) return;
    mutation.mutate({
      from_account_id: chosen,
      to_account_id: card.id,
      amount: parsed.value,
      local_date: date,
      description: t('creditCards.payment.transferDescription', { name: card.name }),
    });
  };

  return (
    <form noValidate onSubmit={submit} className="space-y-4">
      <FormAlert
        message={mutation.error ? financeErrorMessage(mutation.error, t, formatLocale) : null}
      />
      {statement?.recorded ? (
        <dl className="grid gap-3 rounded-lg bg-surface-muted p-4 text-sm sm:grid-cols-3">
          {statement.statement_amount ? (
            <div>
              <dt className="text-fg-muted">{t('creditCards.statement.amount')}</dt>
              <dd className="font-medium">
                <MoneyText money={statement.statement_amount} />
              </dd>
            </div>
          ) : null}
          {statement.minimum_due ? (
            <div>
              <dt className="text-fg-muted">{t('creditCards.statement.minimum')}</dt>
              <dd className="font-medium">
                <MoneyText money={statement.minimum_due} />
              </dd>
            </div>
          ) : null}
          {statement.remaining ? (
            <div>
              <dt className="text-fg-muted">{t('creditCards.billed.remaining')}</dt>
              <dd className="font-medium">
                <MoneyText money={statement.remaining} />
              </dd>
            </div>
          ) : null}
        </dl>
      ) : null}
      {accounts.isPending ? null : sources.length === 0 ? (
        <FormAlert tone="info" message={t('creditCards.payment.noSources')} />
      ) : (
        <Select
          label={t('creditCards.payment.from')}
          help={t('creditCards.payment.fromHelp')}
          value={chosen}
          error={errors.from}
          options={sources.map((account) => ({ value: account.id, label: account.name }))}
          onChange={(event) => {
            setFrom(event.target.value);
          }}
        />
      )}
      <MoneyField
        label={t('creditCards.payment.amount')}
        currency={card.currency}
        value={amount}
        error={errors.amount}
        onChange={(event) => {
          setAmount(event.target.value);
        }}
      />
      <TextField
        label={t('creditCards.payment.date')}
        type="date"
        value={date}
        error={errors.date}
        aria-required
        onChange={(event) => {
          setDate(event.target.value);
        }}
      />
      <p className="text-sm text-fg-muted">{t('creditCards.payment.noMoneyMoves')}</p>
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button type="button" variant="secondary" disabled={mutation.isPending} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={mutation.isPending} disabled={sources.length === 0}>
          {t('creditCards.payment.submit')}
        </Button>
      </div>
    </form>
  );
}
