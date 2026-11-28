import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { readAmount } from '../amount';
import { kittyApi } from '../api';
import { CONTRIBUTION_METHODS, methodLabel } from '../labels';
import { usePersonName } from '../person';
import type { ContributionInput, ContributionMethod, KittyDetail } from '../types';
import { useKittyAction } from '../useKittyAction';
import { DialogButtons, KittyAccountField } from './Dialogs';

type Errors = Partial<
  Record<'amount' | 'original' | 'rate' | 'currency' | 'contributor' | 'date', string>
>;

function todayLocal(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

/**
 * "I've paid" (a member reports; it waits for the holder) or "Record a
 * payment" (the holder records money they received; confirmed at once).
 * Part payments and more than the pledge are fine. A payment in another
 * currency keeps the amount actually paid and the rate used (disclosed);
 * the server converts it exactly. The optional account records a kitty
 * transfer, never income or spending.
 */
export function ContributeDialog({
  kitty,
  mode,
  open,
  onOpenChange,
}: {
  kitty: KittyDetail;
  mode: 'self' | 'forMember';
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const name = usePersonName();
  const currencies = useCurrencies();
  const idempotency = useIdempotencyKey();
  const [contributor, setContributor] = useState('');
  const [amount, setAmount] = useState('');
  const [foreign, setForeign] = useState(false);
  const [originalCurrency, setOriginalCurrency] = useState('');
  const [originalAmount, setOriginalAmount] = useState('');
  const [rate, setRate] = useState('');
  const [method, setMethod] = useState<ContributionMethod>('cash');
  const [paidOn, setPaidOn] = useState(todayLocal);
  const [accountId, setAccountId] = useState('');
  const [errors, setErrors] = useState<Errors>({});

  const reset = () => {
    setContributor('');
    setAmount('');
    setForeign(false);
    setOriginalCurrency('');
    setOriginalAmount('');
    setRate('');
    setMethod('cash');
    setPaidOn(todayLocal());
    setAccountId('');
    setErrors({});
  };
  const action = useKittyAction(
    kitty.id,
    (body: ContributionInput) => kittyApi.contribute(kitty.id, body, idempotency.key),
    mode === 'self' ? 'kitty.contribute.doneReported' : 'kitty.contribute.doneRecorded',
    {
      onDone: () => {
        idempotency.renew();
        reset();
        onOpenChange(false);
      },
    },
  );
  // Someone else may be recorded only by the holder, from the kitty's members.
  const others = kitty.members.filter(
    (member) => member.in_kitty && member.member_status === 'active' && !member.holder,
  );
  const paidCurrency = foreign ? originalCurrency : kitty.currency;

  const submit = () => {
    const next: Errors = {};
    const body: ContributionInput = { method, paid_on: paidOn };
    if (mode === 'forMember') {
      if (!contributor) next.contributor = t('kitty.contribute.chooseMember');
      else body.contributor_user_id = contributor;
    }
    if (!/^\d{4}-\d{2}-\d{2}$/.test(paidOn)) next.date = t('kitty.contribute.dateInvalid');
    const kittyAmount = readAmount(amount, kitty.currency, formatLocale, t, {
      optional: foreign,
    });
    if (!kittyAmount.ok) next.amount = kittyAmount.error;
    else if (kittyAmount.value) body.amount = kittyAmount.value;
    if (foreign) {
      if (!originalCurrency || originalCurrency === kitty.currency) {
        next.currency = t('kitty.contribute.chooseCurrency');
      } else {
        body.original_currency = originalCurrency;
        const original = readAmount(originalAmount, originalCurrency, formatLocale, t);
        if (!original.ok) next.original = original.error;
        else body.original_amount = original.value;
        const parsedRate = normalizeDecimalInput(rate, formatLocale, { exponent: 8 });
        if (!parsedRate.ok) next.rate = t('kitty.contribute.rateInvalid');
        else body.fx_rate = parsedRate.value.replace(/\.?0+$/, '');
      }
    }
    if (accountId) body.account_id = accountId;
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    action.run(body);
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          reset();
          action.clearError();
        }
        onOpenChange(next);
      }}
      title={mode === 'self' ? t('kitty.contribute.title') : t('kitty.contribute.recordTitle')}
      description={mode === 'self' ? t('kitty.contribute.body') : t('kitty.contribute.recordBody')}
      busy={action.pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={action.error} />
        {mode === 'forMember' ? (
          <Select
            label={t('kitty.contribute.member')}
            placeholder={t('kitty.contribute.chooseMember')}
            options={others.map((member) => ({
              value: member.person.user_id,
              label: name(member.person),
            }))}
            value={contributor}
            error={errors.contributor}
            onChange={(event) => {
              setContributor(event.target.value);
            }}
          />
        ) : null}
        <MoneyField
          label={t('kitty.contribute.amount')}
          currency={kitty.currency}
          optional={foreign}
          help={
            foreign ? t('kitty.contribute.amountForeignHelp') : t('kitty.contribute.amountHelp')
          }
          value={amount}
          error={errors.amount}
          onChange={(event) => {
            setAmount(event.target.value);
          }}
        />
        <Checkbox
          label={t('kitty.contribute.foreign')}
          description={t('kitty.contribute.foreignHelp', { currency: kitty.currency })}
          checked={foreign}
          onChange={(event) => {
            setForeign(event.target.checked);
          }}
        />
        {foreign ? (
          <div className="space-y-4 rounded-lg bg-surface-muted p-4">
            <Select
              label={t('kitty.contribute.originalCurrency')}
              placeholder={t('kitty.contribute.chooseCurrency')}
              options={currencyOptions(currencies.data, formatLocale).filter(
                (option) => option.value !== kitty.currency,
              )}
              value={originalCurrency}
              error={errors.currency}
              onChange={(event) => {
                setOriginalCurrency(event.target.value);
              }}
            />
            <MoneyField
              label={t('kitty.contribute.originalAmount')}
              currency={originalCurrency || null}
              value={originalAmount}
              error={errors.original}
              onChange={(event) => {
                setOriginalAmount(event.target.value);
              }}
            />
            <TextField
              label={t('kitty.contribute.rate', {
                currency: kitty.currency,
                original: originalCurrency || '—',
              })}
              help={t('kitty.contribute.rateHelp')}
              inputMode="decimal"
              autoComplete="off"
              value={rate}
              error={errors.rate}
              onChange={(event) => {
                setRate(event.target.value);
              }}
            />
          </div>
        ) : null}
        <div className="grid gap-4 sm:grid-cols-2">
          <Select
            label={t('kitty.contribute.method')}
            help={t('kitty.contribute.methodHelp')}
            options={CONTRIBUTION_METHODS.map((value) => ({
              value,
              label: t(methodLabel[value]),
            }))}
            value={method}
            onChange={(event) => {
              setMethod(event.target.value as ContributionMethod);
            }}
          />
          <TextField
            label={t('kitty.contribute.paidOn')}
            type="date"
            max={todayLocal()}
            value={paidOn}
            error={errors.date}
            onChange={(event) => {
              setPaidOn(event.target.value);
            }}
          />
        </div>
        {paidCurrency ? (
          <KittyAccountField
            currency={paidCurrency}
            value={accountId}
            label={
              mode === 'self' ? t('kitty.contribute.accountFrom') : t('kitty.contribute.accountTo')
            }
            onChange={setAccountId}
          />
        ) : null}
        <DialogButtons
          pending={action.pending}
          submitLabel={
            mode === 'self' ? t('kitty.contribute.submit') : t('kitty.contribute.record')
          }
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}
