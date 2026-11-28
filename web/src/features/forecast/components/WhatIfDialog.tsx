import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { dateWithin, readAmount } from '../form';
import type { ForecastAccount, WhatIfItem } from '../types';

interface WhatIfDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  accounts: readonly ForecastAccount[];
  today: string;
  lastDay: string;
  onAdd: (item: WhatIfItem) => void;
}

/** A hypothetical item for the what-if. It is kept on this screen only; nothing is saved. */
export function WhatIfDialog({
  open,
  onOpenChange,
  accounts,
  today,
  lastDay,
  onAdd,
}: WhatIfDialogProps) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const [label, setLabel] = useState('');
  const [date, setDate] = useState(today);
  const [direction, setDirection] = useState<WhatIfItem['direction']>('out');
  const [amount, setAmount] = useState('');
  const [accountId, setAccountId] = useState(accounts[0]?.account_id ?? '');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const account = accounts.find((item) => item.account_id === accountId);

  function submit(event: { preventDefault: () => void }) {
    event.preventDefault();
    const next: Record<string, string> = {};
    const trimmed = label.trim();
    if (!trimmed) next.label = t('forecast.whatIf.labelRequired');
    else if (Array.from(trimmed).length > 80) next.label = t('forecast.whatIf.labelTooLong');
    if (!dateWithin(date, today, lastDay)) {
      next.date = t('forecast.whatIf.dateRange', {
        min: formatLocalDate(today, formatLocale),
        max: formatLocalDate(lastDay, formatLocale),
      });
    }
    if (!account) next.account_id = t('forecast.whatIf.accountRequired');
    const currency = account?.currency ?? '';
    const parsed = readAmount(
      amount,
      formatLocale,
      currency,
      exponentFor(currencies.data, currency),
      t,
    );
    if (!parsed.ok) next.amount = parsed.message;
    setErrors(next);
    if (Object.keys(next).length > 0 || !parsed.ok || !account) return;
    onAdd({
      label: trimmed,
      date,
      direction,
      amount: parsed.value,
      account_id: account.account_id,
    });
    setLabel('');
    setAmount('');
    onOpenChange(false);
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('forecast.whatIf.addTitle')}
      description={t('forecast.whatIf.addHelp')}
    >
      <form noValidate onSubmit={submit} className="space-y-4">
        <TextField
          label={t('forecast.field.label')}
          value={label}
          maxLength={80}
          error={errors.label}
          onChange={(event) => {
            setLabel(event.target.value);
          }}
        />
        <RadioGroup
          legend={t('forecast.whatIf.direction')}
          value={direction}
          onChange={setDirection}
          options={[
            { value: 'out', label: t('forecast.items.out') },
            { value: 'in', label: t('forecast.items.in') },
          ]}
        />
        <Select
          label={t('forecast.field.account')}
          value={accountId}
          error={errors.account_id}
          onChange={(event) => {
            setAccountId(event.target.value);
          }}
          options={accounts.map((item) => ({
            value: item.account_id,
            label: `${item.name} (${item.currency})`,
          }))}
        />
        <MoneyField
          label={t('forecast.field.amount')}
          currency={account?.currency ?? null}
          value={amount}
          error={errors.amount}
          onChange={(event) => {
            setAmount(event.target.value);
          }}
        />
        <TextField
          type="date"
          label={t('forecast.field.date')}
          min={today}
          max={lastDay}
          value={date}
          error={errors.date}
          onChange={(event) => {
            setDate(event.target.value);
          }}
        />
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            variant="secondary"
            type="button"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('forecast.cancel')}
          </Button>
          <Button type="submit">{t('forecast.whatIf.addSubmit')}</Button>
        </div>
      </form>
    </Dialog>
  );
}
