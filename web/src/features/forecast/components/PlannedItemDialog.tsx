import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { useAccounts } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { forecastApi } from '../api';
import { forecastErrorMessage, forecastFieldErrors, isStalePlanned } from '../errors';
import { readAmount } from '../form';
import type { PlannedDirection, PlannedItem, PlannedItemInput, PlannedItemPatch } from '../types';
import { usePlannedAction } from '../usePlannedAction';

interface PlannedItemDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The item to edit; absent to add one. */
  item?: PlannedItem;
  today: string;
  onSaved: (item: PlannedItem, created: boolean) => void;
  /** The item changed somewhere else: the list was reloaded. */
  onStale: (message: string) => void;
}

/**
 * Add or edit a planned item: a one-off expected income or expense. It is
 * not a transaction and never changes a balance. An edit sends only the
 * fields that changed, with the version shown.
 */
export function PlannedItemDialog({
  open,
  onOpenChange,
  item,
  today,
  onSaved,
  onStale,
}: PlannedItemDialogProps) {
  const { t, formatLocale } = useI18n();
  const idempotency = useIdempotencyKey();
  const currencies = useCurrencies();
  const accounts = useAccounts();
  const active = (accounts.data ?? []).filter((account) => account.status === 'active');
  const initialAmount = item ? decimalToInput(item.amount.amount, formatLocale) : '';
  const [label, setLabel] = useState(item?.label ?? '');
  const [direction, setDirection] = useState<PlannedDirection>(item?.direction ?? 'expense');
  const [amount, setAmount] = useState(initialAmount);
  const [plannedOn, setPlannedOn] = useState(item?.planned_on ?? today);
  const [accountId, setAccountId] = useState(item?.account_id ?? '');
  const [notes, setNotes] = useState(item?.notes ?? '');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const chosenAccount = accountId || active[0]?.id || '';
  const account = (accounts.data ?? []).find((candidate) => candidate.id === chosenAccount);
  const currency = account?.currency ?? item?.amount.currency ?? '';

  const save = usePlannedAction(
    (vars: { create: PlannedItemInput } | { id: string; patch: PlannedItemPatch }) =>
      'create' in vars
        ? forecastApi.createPlanned(vars.create, idempotency.key)
        : forecastApi.updatePlanned(vars.id, vars.patch),
  );

  function submit(event: { preventDefault: () => void }) {
    event.preventDefault();
    setErrors({});
    setFormError(null);
    const next: Record<string, string> = {};
    const trimmed = label.trim();
    if (!trimmed) next.label = t('forecast.planned.labelRequired');
    if (!chosenAccount) next.account_id = t('forecast.planned.accountRequired');
    if (!plannedOn) next.planned_on = t('forecast.planned.dateRequired');
    const parsed = readAmount(
      amount,
      formatLocale,
      currency,
      exponentFor(currencies.data, currency),
      t,
    );
    if (!parsed.ok) next.amount = parsed.message;
    if (Object.keys(next).length > 0 || !parsed.ok) {
      setErrors(next);
      return;
    }
    const handlers = {
      onSuccess: (saved: PlannedItem) => {
        if (!item) idempotency.renew();
        onSaved(saved, !item);
        onOpenChange(false);
      },
      onError: (error: unknown) => {
        const message = forecastErrorMessage(error, t, formatLocale);
        if (item && isStalePlanned(error)) {
          onOpenChange(false);
          onStale(message);
          return;
        }
        setErrors(forecastFieldErrors(error, t, formatLocale));
        setFormError(message);
      },
    };
    if (!item) {
      save.mutate(
        {
          create: {
            label: trimmed,
            direction,
            amount: parsed.value,
            planned_on: plannedOn,
            account_id: chosenAccount,
            ...(notes.trim() ? { notes: notes.trim() } : {}),
          },
        },
        handlers,
      );
      return;
    }
    // Only the fields that changed, with the version the screen showed.
    const patch: PlannedItemPatch = { version: item.version };
    if (trimmed !== item.label) patch.label = trimmed;
    if (direction !== item.direction) patch.direction = direction;
    if (amount !== initialAmount) patch.amount = parsed.value;
    if (plannedOn !== item.planned_on) patch.planned_on = plannedOn;
    if (chosenAccount !== item.account_id) patch.account_id = chosenAccount;
    if (notes.trim() !== (item.notes ?? '')) patch.notes = notes.trim();
    if (Object.keys(patch).length === 1) {
      onOpenChange(false);
      return;
    }
    save.mutate({ id: item.id, patch }, handlers);
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={item ? t('forecast.planned.editTitle') : t('forecast.planned.addTitle')}
      description={t('forecast.planned.formHelp')}
      busy={save.isPending}
    >
      <form noValidate onSubmit={submit} className="space-y-4">
        <FormAlert message={formError} />
        <TextField
          label={t('forecast.field.label')}
          help={t('forecast.planned.labelHelp')}
          value={label}
          maxLength={80}
          error={errors.label}
          onChange={(event) => {
            setLabel(event.target.value);
          }}
        />
        <RadioGroup
          legend={t('forecast.planned.direction')}
          value={direction}
          onChange={setDirection}
          options={[
            { value: 'expense', label: t('forecast.planned.expense') },
            { value: 'income', label: t('forecast.planned.income') },
          ]}
        />
        <Select
          label={t('forecast.field.account')}
          value={chosenAccount}
          error={errors.account_id}
          onChange={(event) => {
            setAccountId(event.target.value);
          }}
          options={[
            ...active.map((candidate) => ({
              value: candidate.id,
              label: `${candidate.name} (${candidate.currency})`,
            })),
            // An item whose account was archived keeps showing it until another is chosen.
            ...(item && !active.some((candidate) => candidate.id === item.account_id)
              ? [{ value: item.account_id, label: item.account_name, disabled: true }]
              : []),
          ]}
        />
        <MoneyField
          label={t('forecast.field.amount')}
          currency={currency || null}
          value={amount}
          error={errors.amount}
          onChange={(event) => {
            setAmount(event.target.value);
          }}
        />
        <TextField
          type="date"
          label={t('forecast.field.plannedOn')}
          help={t('forecast.planned.dateHelp')}
          min={today}
          value={plannedOn}
          error={errors.planned_on}
          onChange={(event) => {
            setPlannedOn(event.target.value);
          }}
        />
        <TextArea
          label={t('forecast.field.notes')}
          optional
          maxLength={500}
          value={notes}
          error={errors.notes}
          onChange={(event) => {
            setNotes(event.target.value);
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
          <Button type="submit" loading={save.isPending}>
            {item ? t('forecast.planned.saveChanges') : t('forecast.planned.addSubmit')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
