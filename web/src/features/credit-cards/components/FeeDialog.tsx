import { type SyntheticEvent, useState } from 'react';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { LoadingState } from '@/shared/components/states';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cardsApi } from '../api';
import { parseAmount } from '../formUtils';
import { FEE_KINDS, feeKindLabel } from '../labels';
import type { CardDetail, CardFeeInput, CardFeeKind } from '../types';
import { useCardAction } from '../useCardAction';
import { usePurchases } from '../usePurchases';

type FeeMode = 'tag' | 'new';

/**
 * Record a fee or interest charge: tag a charge already on the card, or
 * record a new one as an expense on the card. Fees are then shown per
 * cycle by kind.
 */
export function FeeDialog({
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
      title={t('creditCards.fee.title')}
      description={t('creditCards.fee.description')}
      size="lg"
    >
      {open ? <FeeForm card={card} onClose={onClose} /> : null}
    </Dialog>
  );
}

function FeeForm({ card, onClose }: { card: CardDetail; onClose: () => void }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const formatMoney = useFormatMoney();
  const currencies = useCurrencies();
  const exponent = exponentFor(currencies.data, card.currency);
  const purchases = usePurchases(card);
  const untagged = purchases.spends.filter((txn) => !txn.fee_kind);
  const [mode, setMode] = useState<FeeMode>('tag');
  const [kind, setKind] = useState<CardFeeKind>('finance_charge');
  const [transactionId, setTransactionId] = useState('');
  const [amount, setAmount] = useState('');
  const [date, setDate] = useState(() => todayInTimeZone(user.timezone));
  const [description, setDescription] = useState('');
  const [errors, setErrors] = useState<{ txn?: string; amount?: string; date?: string }>({});
  const [key] = useState(newIdempotencyKey);
  const action = useCardAction(
    card.id,
    (body: CardFeeInput) => cardsApi.recordFee(card.id, body, key),
    'creditCards.fee.done',
    onClose,
  );
  const chosen = transactionId || untagged[0]?.id || '';

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (mode === 'tag') {
      if (!chosen) {
        setErrors({ txn: t('creditCards.fee.pickRequired') });
        return;
      }
      setErrors({});
      action.run({ kind, transaction_id: chosen });
      return;
    }
    const parsed = parseAmount(amount, {
      locale: formatLocale,
      exponent,
      currency: card.currency,
      t,
    });
    const next: typeof errors = {};
    if (!parsed.ok) next.amount = parsed.error;
    if (!isLocalDate(date)) next.date = t('creditCards.fee.dateRequired');
    setErrors(next);
    if (Object.keys(next).length > 0 || !parsed.ok || parsed.value === null) return;
    action.run({
      kind,
      amount: parsed.value,
      local_date: date,
      ...(description.trim() ? { description: description.trim() } : {}),
    });
  };

  return (
    <form noValidate onSubmit={submit} className="space-y-4">
      <FormAlert message={action.error} />
      <Select
        label={t('creditCards.fee.kind')}
        value={kind}
        options={FEE_KINDS.map((value) => ({ value, label: t(feeKindLabel[value]) }))}
        onChange={(event) => {
          const value = FEE_KINDS.find((item) => item === event.target.value);
          if (value) setKind(value);
        }}
      />
      <RadioGroup<FeeMode>
        legend={t('creditCards.fee.mode')}
        value={mode}
        onChange={setMode}
        options={[
          { value: 'tag', label: t('creditCards.fee.modeTag') },
          { value: 'new', label: t('creditCards.fee.modeNew') },
        ]}
      />
      {mode === 'tag' ? (
        purchases.loading ? (
          <LoadingState label={t('creditCards.fee.loading')} />
        ) : untagged.length === 0 ? (
          <FormAlert tone="info" message={t('creditCards.fee.noCharges')} />
        ) : (
          <Select
            label={t('creditCards.fee.charge')}
            help={t('creditCards.fee.chargeHelp')}
            value={chosen}
            error={errors.txn}
            options={untagged.map((txn) => ({
              value: txn.id,
              label: [
                formatLocalDate(txn.local_date, formatLocale),
                txn.merchant ?? txn.description ?? t('creditCards.txn.untitled'),
                formatMoney(txn.amount),
              ].join(' · '),
            }))}
            onChange={(event) => {
              setTransactionId(event.target.value);
            }}
          />
        )
      ) : (
        <>
          <MoneyField
            label={t('creditCards.fee.amount')}
            currency={card.currency}
            value={amount}
            error={errors.amount}
            onChange={(event) => {
              setAmount(event.target.value);
            }}
          />
          <TextField
            label={t('creditCards.fee.date')}
            type="date"
            value={date}
            error={errors.date}
            aria-required
            onChange={(event) => {
              setDate(event.target.value);
            }}
          />
          <TextField
            label={t('creditCards.fee.note')}
            help={t('creditCards.fee.noteHelp')}
            optional
            maxLength={200}
            value={description}
            onChange={(event) => {
              setDescription(event.target.value);
            }}
          />
        </>
      )}
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button type="button" variant="secondary" disabled={action.pending} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={action.pending}>
          {t('creditCards.fee.submit')}
        </Button>
      </div>
    </form>
  );
}
