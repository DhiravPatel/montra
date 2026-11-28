import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState, type SyntheticEvent } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { invalidateFinance } from '@/shared/finance/keys';
import { accountOptionLabel } from '@/shared/finance/options';
import { useAccounts } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { todayInTimeZone } from '@/shared/formatting/dates';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cashDrawerApi } from '../api';
import { cashDrawerErrorMessage } from '../errors';
import type { Drawer } from '../types';

export type AtmMode = 'withdraw' | 'deposit';

/**
 * ATM and deposit shortcuts (§7.3 B): a transfer between a bank account and
 * this cash account. Neither is spending; only the optional ATM fee is.
 */
export function AtmDialog({
  drawer,
  mode,
  open,
  onOpenChange,
  onSaved,
}: {
  drawer: Drawer;
  mode: AtmMode;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** After a withdrawal or deposit was saved (e.g. to offer filling envelopes). */
  onSaved?: (mode: AtmMode) => void;
}) {
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      title={
        mode === 'withdraw' ? t('cashDrawer.atm.withdrawTitle') : t('cashDrawer.atm.depositTitle')
      }
      description={
        mode === 'withdraw' ? t('cashDrawer.atm.withdrawBody') : t('cashDrawer.atm.depositBody')
      }
    >
      {open ? (
        <AtmForm
          drawer={drawer}
          mode={mode}
          onBusy={setBusy}
          onDone={() => {
            onOpenChange(false);
            onSaved?.(mode);
          }}
        />
      ) : null}
    </Dialog>
  );
}

function AtmForm({
  drawer,
  mode,
  onBusy,
  onDone,
}: {
  drawer: Drawer;
  mode: AtmMode;
  onBusy: (busy: boolean) => void;
  onDone: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const accounts = useAccounts();
  const banks = (accounts.data ?? []).filter(
    (a) =>
      a.owned &&
      a.status === 'active' &&
      a.account_type !== 'cash' &&
      a.currency === drawer.currency,
  );
  const [bank, setBank] = useState('');
  const [amount, setAmount] = useState('');
  const [fee, setFee] = useState('');
  const [date, setDate] = useState(todayInTimeZone(user.timezone));
  const [note, setNote] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const exponent = (drawer.balance.amount.split('.')[1] ?? '').length;

  const mutation = useMutation({
    mutationFn: async (body: { amount: string; fee: string }) => {
      const common = {
        bank_account_id: bank,
        amount: body.amount,
        local_date: date,
        ...(note.trim() ? { note: note.trim() } : {}),
      };
      return mode === 'withdraw'
        ? cashDrawerApi.withdraw(
            drawer.account_id,
            { ...common, ...(body.fee ? { fee: body.fee } : {}) },
            idempotency.key,
          )
        : cashDrawerApi.deposit(drawer.account_id, common, idempotency.key);
    },
    onMutate: () => {
      onBusy(true);
    },
    onSettled: () => {
      onBusy(false);
    },
    onSuccess: () => {
      idempotency.renew();
      void invalidateFinance(queryClient);
      toast.show({
        tone: 'success',
        title: mode === 'withdraw' ? t('cashDrawer.atm.withdrawn') : t('cashDrawer.atm.deposited'),
      });
      onDone();
    },
    onError: (e) => {
      setFormError(cashDrawerErrorMessage(e, t, formatLocale));
    },
  });

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    const next: Record<string, string> = {};
    if (!bank) next.bank = t('cashDrawer.atm.bankRequired');
    const a = normalizeDecimalInput(amount, formatLocale, { exponent });
    if (!a.ok) next.amount = t('cashDrawer.atm.amountInvalid');
    let f = '';
    if (mode === 'withdraw' && fee.trim()) {
      const parsed = normalizeDecimalInput(fee, formatLocale, { exponent, allowZero: true });
      if (parsed.ok) f = parsed.value;
      else next.fee = t('cashDrawer.atm.amountInvalid');
    }
    setErrors(next);
    if (Object.keys(next).length > 0 || !a.ok) return;
    setFormError(null);
    mutation.mutate({ amount: a.value, fee: f });
  };

  return (
    <form onSubmit={submit} noValidate className="space-y-4">
      <FormAlert message={formError} />
      {accounts.isSuccess && banks.length === 0 ? (
        <p className="text-sm text-fg-muted">
          {t('cashDrawer.atm.noBanks', { currency: drawer.currency })}
        </p>
      ) : null}
      <Select
        label={mode === 'withdraw' ? t('cashDrawer.atm.from') : t('cashDrawer.atm.to')}
        value={bank}
        error={errors.bank}
        placeholder={t('cashDrawer.atm.chooseBank')}
        onChange={(event) => {
          setBank(event.target.value);
        }}
        options={banks.map((a) => ({ value: a.id, label: accountOptionLabel(a) }))}
      />
      <MoneyField
        label={t('cashDrawer.atm.amount')}
        currency={drawer.currency}
        value={amount}
        error={errors.amount}
        onChange={(event) => {
          setAmount(event.target.value);
        }}
      />
      {mode === 'withdraw' ? (
        <MoneyField
          label={t('cashDrawer.atm.fee')}
          optional
          help={t('cashDrawer.atm.feeHelp')}
          currency={drawer.currency}
          value={fee}
          error={errors.fee}
          onChange={(event) => {
            setFee(event.target.value);
          }}
        />
      ) : null}
      <TextField
        label={t('cashDrawer.atm.date')}
        type="date"
        value={date}
        onChange={(event) => {
          setDate(event.target.value);
        }}
      />
      <TextField
        label={t('cashDrawer.atm.note')}
        optional
        maxLength={500}
        value={note}
        onChange={(event) => {
          setNote(event.target.value);
        }}
      />
      <div className="flex justify-end gap-3">
        <Button type="submit" loading={mutation.isPending} className="min-h-12">
          {mode === 'withdraw' ? t('cashDrawer.atm.saveWithdraw') : t('cashDrawer.atm.saveDeposit')}
        </Button>
      </div>
    </form>
  );
}
