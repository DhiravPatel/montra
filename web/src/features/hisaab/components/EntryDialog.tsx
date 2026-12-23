import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useAccounts } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { hisaabApi, usePaymentCandidates } from '../api';
import { hisaabErrorMessage, hisaabFieldErrors } from '../errors';
import { cleanDecimal, validAmount } from '../form';
import { hisaabKeys } from '../keys';
import type { EntryKind, HisaabEntryInput, HisaabItem } from '../types';

type Way = 'none' | 'record' | 'link';

const titles = {
  advance: 'hisaab.entryDialog.advanceTitle',
  bonus: 'hisaab.entryDialog.bonusTitle',
  deduction: 'hisaab.entryDialog.deductionTitle',
  payment: 'hisaab.entryDialog.paymentTitle',
} as const;

/**
 * Add a payment, an advance, a bonus or a deduction. A payment or an
 * advance can stay a note only, be recorded as an expense now, or link a
 * transaction you already have (one entry per transaction). A payment can
 * also adjust part of the outstanding advance against the month.
 */
export function EntryDialog({
  item,
  kind,
  month,
  today,
  onOpenChange,
}: {
  item: HisaabItem;
  kind: EntryKind;
  month: string;
  today: string;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const accounts = useAccounts();
  const moves = kind === 'payment' || kind === 'advance';
  const [way, setWay] = useState<Way>('none');
  const [amount, setAmount] = useState('');
  const [entryMonth, setEntryMonth] = useState(month);
  const [onDate, setOnDate] = useState(today);
  const [recovered, setRecovered] = useState('');
  const [note, setNote] = useState('');
  const [accountId, setAccountId] = useState('');
  const [transactionId, setTransactionId] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const outstanding = item.advance_outstanding.amount_minor > 0;
  const candidates = usePaymentCandidates(
    item.id,
    onDate,
    validAmount(amount) ? cleanDecimal(amount) : '',
    moves && way === 'link',
  );
  const eligible = (accounts.data ?? []).filter(
    (account) => account.status !== 'closed' && account.currency === item.currency,
  );
  const chosenAccount = accountId || eligible[0]?.id || '';
  const add = useMutation({
    mutationFn: (body: HisaabEntryInput) => hisaabApi.addEntry(item.id, body, idempotency.key),
    onSuccess: () => {
      idempotency.renew();
      void queryClient.invalidateQueries({ queryKey: hisaabKeys.all });
      if (way !== 'none') void queryClient.invalidateQueries({ queryKey: ['finance'] });
      onOpenChange(false);
    },
    onError: (error) => {
      setErrors(hisaabFieldErrors(error, t));
      setFormError(hisaabErrorMessage(error, t, formatLocale));
    },
  });
  const submit = (event: { preventDefault: () => void }) => {
    event.preventDefault();
    setFormError(null);
    const next: Record<string, string> = {};
    const linking = moves && way === 'link';
    const hasRecovered = kind === 'payment' && recovered.trim() !== '';
    if (amount.trim() !== '' ? !validAmount(amount) : !linking && !hasRecovered)
      next.amount = t('hisaab.entryDialog.amountRequired');
    if (hasRecovered && !validAmount(recovered))
      next.advance_recovered = t('hisaab.entryDialog.amountRequired');
    if (linking && !transactionId) next.transaction_id = t('hisaab.entryDialog.chooseTransaction');
    if (moves && way === 'record' && !chosenAccount)
      next['expense.account_id'] = t('hisaab.entryDialog.chooseAccount');
    if (onDate > today) next.on_date = t('hisaab.entryDialog.noFuture');
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    const body: HisaabEntryInput = {
      kind,
      on_date: onDate,
      ...(kind === 'advance' ? {} : { month: entryMonth }),
      ...(amount.trim() ? { amount: cleanDecimal(amount) } : {}),
      ...(hasRecovered ? { advance_recovered: cleanDecimal(recovered) } : {}),
      ...(note.trim() ? { note: note.trim() } : {}),
      ...(linking ? { transaction_id: transactionId } : {}),
      ...(moves && way === 'record' ? { expense: { account_id: chosenAccount } } : {}),
    };
    add.mutate(body);
  };
  return (
    <Dialog open onOpenChange={onOpenChange} title={t(titles[kind])} busy={add.isPending}>
      <form noValidate onSubmit={submit} className="space-y-4">
        <FormAlert message={formError} />
        <MoneyField
          label={t('hisaab.entryDialog.amount')}
          help={moves && way === 'link' ? t('hisaab.entryDialog.amountLinkHelp') : undefined}
          currency={item.currency}
          value={amount}
          error={errors.amount}
          onChange={(event) => {
            setAmount(event.target.value);
          }}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField
            type="date"
            label={t('hisaab.entryDialog.onDate')}
            value={onDate}
            max={today}
            error={errors.on_date}
            onChange={(event) => {
              setOnDate(event.target.value);
            }}
          />
          {kind === 'advance' ? null : (
            <TextField
              type="month"
              label={t('hisaab.entryDialog.month')}
              help={t('hisaab.entryDialog.monthHelp')}
              value={entryMonth}
              error={errors.month}
              onChange={(event) => {
                setEntryMonth(event.target.value);
              }}
            />
          )}
        </div>
        {kind === 'payment' && outstanding ? (
          <MoneyField
            label={t('hisaab.entryDialog.recovered')}
            help={
              <>
                {t('hisaab.entryDialog.recoveredHelp')}{' '}
                <MoneyText money={item.advance_outstanding} />
              </>
            }
            currency={item.currency}
            value={recovered}
            error={errors.advance_recovered}
            onChange={(event) => {
              setRecovered(event.target.value);
            }}
          />
        ) : null}
        {moves ? (
          <RadioGroup
            legend={t('hisaab.entryDialog.how')}
            value={way}
            onChange={setWay}
            options={[
              { value: 'none', label: t('hisaab.entryDialog.wayNone') },
              { value: 'record', label: t('hisaab.entryDialog.wayRecord') },
              { value: 'link', label: t('hisaab.entryDialog.wayLink') },
            ]}
          />
        ) : null}
        {moves && way === 'record' ? (
          <Select
            label={t('hisaab.entryDialog.account')}
            value={chosenAccount}
            error={errors['expense.account_id']}
            onChange={(event) => {
              setAccountId(event.target.value);
            }}
            options={
              eligible.length === 0
                ? [
                    {
                      value: '',
                      label: t('hisaab.entryDialog.noAccount', { currency: item.currency }),
                    },
                  ]
                : eligible.map((account) => ({ value: account.id, label: account.name }))
            }
          />
        ) : null}
        {moves && way === 'link' ? (
          candidates.isPending ? (
            <p className="text-sm text-fg-muted">{t('hisaab.entryDialog.loadingCandidates')}</p>
          ) : (candidates.data ?? []).length === 0 ? (
            <p className="text-sm text-fg-muted">{t('hisaab.entryDialog.noCandidates')}</p>
          ) : (
            <RadioGroup
              legend={t('hisaab.entryDialog.candidates')}
              variant="cards"
              value={transactionId}
              error={errors.transaction_id}
              onChange={setTransactionId}
              options={(candidates.data ?? []).map((c) => ({
                value: c.transaction_id,
                label: `${formatLocalDate(c.local_date, formatLocale)} · ${c.account_name}`,
                description: (
                  <>
                    <MoneyText money={c.amount} />
                    {c.description || c.merchant_name
                      ? ` · ${c.description ?? c.merchant_name ?? ''}`
                      : ''}
                    {c.exact_amount ? ` · ${t('hisaab.entryDialog.exact')}` : ''}
                  </>
                ),
              }))}
            />
          )
        ) : null}
        <TextField
          label={t('hisaab.entryDialog.note')}
          optional
          maxLength={200}
          value={note}
          error={errors.note}
          onChange={(event) => {
            setNote(event.target.value);
          }}
        />
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            type="button"
            variant="secondary"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={add.isPending}>
            {t('hisaab.entryDialog.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
