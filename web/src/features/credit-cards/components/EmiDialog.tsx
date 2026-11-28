import { type SyntheticEvent, useState } from 'react';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { LoadingState } from '@/shared/components/states';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, isLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cardsApi } from '../api';
import { oneYearAfter, parseAmount, parsePercent } from '../formUtils';
import type { CardDetail, CardEMIInput, CardEMIKind } from '../types';
import { useCardAction } from '../useCardAction';
import { usePurchases } from '../usePurchases';

/**
 * Turn a purchase into a card EMI: one loan in Loans & EMIs linked to that
 * purchase. No balance changes. Shown only when card EMIs are available on
 * this server.
 */
export function EmiDialog({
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
      title={t('creditCards.emi.title')}
      description={t('creditCards.emi.description')}
      size="lg"
    >
      {open ? <EmiForm card={card} onClose={onClose} /> : null}
    </Dialog>
  );
}

/** The longest EMI per kind, in months (the API refuses longer ones). */
const MAX_TENURE: Readonly<Record<CardEMIKind, number>> = { no_cost: 60, standard: 120 };

/**
 * The first EMI date the card's cycle gives a purchase: the due date of
 * the statement that includes it (the open cycle's or the last closed
 * one's), or empty when neither covers it (the API then works it out).
 */
function defaultFirstDue(card: CardDetail, purchaseOn: string): string {
  const current = card.current_cycle;
  if (current && purchaseOn >= current.start && purchaseOn <= current.end) {
    return current.due_date;
  }
  const last = card.last_statement;
  if (last && purchaseOn >= last.cycle_start && purchaseOn <= last.statement_date) {
    return last.due_date;
  }
  return '';
}

function EmiForm({ card, onClose }: { card: CardDetail; onClose: () => void }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const currencies = useCurrencies();
  const exponent = exponentFor(currencies.data, card.currency);
  const purchases = usePurchases(card);
  const linked = new Set(card.emis.map((emi) => emi.transaction_id));
  const eligible = purchases.spends.filter(
    (txn) => txn.type === 'expense' && txn.status === 'posted' && !linked.has(txn.id),
  );
  const [transactionId, setTransactionId] = useState('');
  const [kind, setKind] = useState<CardEMIKind>('no_cost');
  const [tenure, setTenure] = useState('');
  const [rate, setRate] = useState('');
  const [fee, setFee] = useState('');
  const [gst, setGst] = useState('');
  // null: not edited, so it follows the chosen purchase's cycle.
  const [firstDue, setFirstDue] = useState<string | null>(null);
  const [errors, setErrors] = useState<
    Partial<Record<'tenure' | 'rate' | 'fee' | 'gst' | 'firstDue', string>>
  >({});
  const [key] = useState(newIdempotencyKey);
  const action = useCardAction(
    card.id,
    (body: CardEMIInput) => cardsApi.createEmi(card.id, body, key),
    'creditCards.emi.done',
    onClose,
  );
  const chosen = transactionId || eligible[0]?.id || '';
  const purchase = eligible.find((txn) => txn.id === chosen);
  const purchaseOn = purchase?.local_date ?? '';
  const firstDueValue = firstDue ?? (purchaseOn ? defaultFirstDue(card, purchaseOn) : '');
  const maxTenure = MAX_TENURE[kind];

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const next: typeof errors = {};
    const months = /^\d{1,3}$/.test(tenure.trim()) ? Number(tenure.trim()) : 0;
    if (months < 1 || months > maxTenure) {
      next.tenure = t('creditCards.emi.tenureInvalid', { max: maxTenure });
    }
    const due = firstDueValue.trim();
    const latest = oneYearAfter(purchaseOn);
    if (due && (!isLocalDate(due) || due <= purchaseOn || (latest !== null && due > latest))) {
      next.firstDue = t('creditCards.emi.firstDueInvalid', {
        date: formatLocalDate(purchaseOn, formatLocale),
      });
    }
    const annualRate = kind === 'standard' ? parsePercent(rate, 4, formatLocale) : null;
    if (kind === 'standard' && annualRate === null) next.rate = t('creditCards.emi.rateInvalid');
    const money = { locale: formatLocale, exponent, currency: card.currency, t, optional: true };
    const parsedFee = parseAmount(fee, { ...money, allowZero: true });
    if (!parsedFee.ok) next.fee = parsedFee.error;
    const parsedGst = kind === 'no_cost' ? parseAmount(gst, { ...money, allowZero: true }) : null;
    if (parsedGst && !parsedGst.ok) next.gst = parsedGst.error;
    setErrors(next);
    if (Object.keys(next).length > 0 || !chosen) return;
    action.run({
      transaction_id: chosen,
      kind,
      tenure_months: months,
      ...(due ? { first_due_on: due } : {}),
      ...(annualRate ? { annual_rate: annualRate } : {}),
      ...(parsedFee.ok && parsedFee.value ? { processing_fee: parsedFee.value } : {}),
      ...(parsedGst?.ok && parsedGst.value ? { gst: parsedGst.value } : {}),
    });
  };

  if (purchases.loading) return <LoadingState label={t('creditCards.emi.loading')} />;
  if (eligible.length === 0) {
    return (
      <div className="space-y-4">
        <p className="text-fg">{t('creditCards.emi.noPurchases')}</p>
        <div className="flex justify-end">
          <Button variant="secondary" onClick={onClose}>
            {t('common.close')}
          </Button>
        </div>
      </div>
    );
  }
  return (
    <form noValidate onSubmit={submit} className="space-y-4">
      <FormAlert message={action.error} />
      <Select
        label={t('creditCards.emi.purchase')}
        value={chosen}
        options={eligible.map((txn) => ({
          value: txn.id,
          label: [
            formatLocalDate(txn.local_date, formatLocale),
            txn.merchant ?? txn.description ?? t('creditCards.txn.untitled'),
            formatMoney(txn.amount),
          ].join(' · '),
        }))}
        onChange={(event) => {
          setTransactionId(event.target.value);
          setFirstDue(null);
        }}
      />
      <RadioGroup<CardEMIKind>
        legend={t('creditCards.emi.kindLabel')}
        value={kind}
        onChange={setKind}
        options={[
          { value: 'no_cost', label: t('creditCards.emi.kind.no_cost') },
          { value: 'standard', label: t('creditCards.emi.kind.standard') },
        ]}
      />
      <TextField
        label={t('creditCards.emi.tenure')}
        help={t('creditCards.emi.tenureHelp', { max: maxTenure })}
        inputMode="numeric"
        value={tenure}
        error={errors.tenure}
        aria-required
        onChange={(event) => {
          setTenure(event.target.value);
        }}
      />
      <TextField
        label={t('creditCards.emi.firstDue')}
        help={t('creditCards.emi.firstDueHelp')}
        type="date"
        optional
        value={firstDueValue}
        error={errors.firstDue}
        onChange={(event) => {
          setFirstDue(event.target.value);
        }}
      />
      {kind === 'standard' ? (
        <TextField
          label={t('creditCards.emi.rate')}
          inputMode="decimal"
          value={rate}
          error={errors.rate}
          aria-required
          onChange={(event) => {
            setRate(event.target.value);
          }}
        />
      ) : null}
      <MoneyField
        label={t('creditCards.emi.processingFee')}
        currency={card.currency}
        optional
        value={fee}
        error={errors.fee}
        onChange={(event) => {
          setFee(event.target.value);
        }}
      />
      {kind === 'no_cost' ? (
        <MoneyField
          label={t('creditCards.emi.gst')}
          help={t('creditCards.emi.gstHelp')}
          currency={card.currency}
          optional
          value={gst}
          error={errors.gst}
          onChange={(event) => {
            setGst(event.target.value);
          }}
        />
      ) : null}
      <p className="text-sm text-fg-muted">{t('creditCards.emi.noBalanceChange')}</p>
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button type="button" variant="secondary" disabled={action.pending} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={action.pending}>
          {t('creditCards.emi.submit')}
        </Button>
      </div>
    </form>
  );
}
