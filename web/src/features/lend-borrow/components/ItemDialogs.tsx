import { useState } from 'react';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { lendBorrowApi } from '../api';
import { CONDITIONS, closeOutcomeLabel, conditionLabel } from '../labels';
import type { ItemCondition, ItemLoan, ItemLoanCloseInput, ItemLoanPatch } from '../types';
import { useItemAction } from '../useRecordAction';
import { PERSON_NAME_MAX } from '../person';
import { PhotoField } from './PhotoField';

interface DialogProps {
  item: ItemLoan;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

function Actions({
  pending,
  onCancel,
  submitLabel,
  tone = 'primary',
}: {
  pending: boolean;
  onCancel: () => void;
  submitLabel: string;
  tone?: 'primary' | 'danger';
}) {
  const { t } = useI18n();
  return (
    <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
      <Button variant="secondary" disabled={pending} onClick={onCancel}>
        {t('common.cancel')}
      </Button>
      <Button type="submit" variant={tone} loading={pending}>
        {submitLabel}
      </Button>
    </div>
  );
}

/** Mark returned (the lender confirms it is back) with the condition it came back in. */
export function ReturnDialog({ item, open, onOpenChange }: DialogProps) {
  const { t } = useI18n();
  const user = useCurrentUser();
  const today = todayInTimeZone(user.timezone);
  const [condition, setCondition] = useState<ItemCondition>(item.condition_lent);
  const [note, setNote] = useState('');
  const [returnedOn, setReturnedOn] = useState(today);
  const [dateError, setDateError] = useState<string | undefined>();
  const close = () => {
    onOpenChange(false);
  };
  const action = useItemAction(
    item.id,
    () =>
      lendBorrowApi.markReturned(item.id, {
        version: item.version,
        condition,
        returned_on: returnedOn,
        ...(note.trim() ? { condition_note: note.trim() } : {}),
      }),
    'lendBorrow.item.doneReturned',
    close,
  );
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('lendBorrow.item.returnTitle')}
      description={t('lendBorrow.item.returnBody')}
      busy={action.pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!isLocalDate(returnedOn) || returnedOn > today) {
            setDateError(t('validation.dateInvalid'));
            return;
          }
          if (returnedOn < item.lent_on) {
            setDateError(t('lendBorrow.form.dueBeforeLent'));
            return;
          }
          setDateError(undefined);
          action.run(undefined);
        }}
      >
        <FormAlert message={action.error} />
        <RadioGroup<ItemCondition>
          legend={t('lendBorrow.item.returnedCondition')}
          value={condition}
          onChange={setCondition}
          options={CONDITIONS.map((value) => ({ value, label: t(conditionLabel[value]) }))}
        />
        <TextArea
          label={t('lendBorrow.form.conditionNote')}
          optional
          maxLength={500}
          value={note}
          onChange={(event) => {
            setNote(event.target.value);
          }}
        />
        <TextField
          label={t('lendBorrow.item.returnedOn')}
          type="date"
          min={item.lent_on}
          max={today}
          value={returnedOn}
          error={dateError}
          onChange={(event) => {
            setReturnedOn(event.target.value);
          }}
        />
        <Actions
          pending={action.pending}
          onCancel={close}
          submitLabel={t('lendBorrow.item.markReturned')}
        />
      </form>
    </Dialog>
  );
}

type Outcome = ItemLoanCloseInput['outcome'];

/** Lost or damaged, with an optional money IOU for compensation (the borrower confirms it). */
export function CloseDialog({ item, open, onOpenChange }: DialogProps) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const [outcome, setOutcome] = useState<Outcome>('lost');
  const [note, setNote] = useState('');
  const [compensate, setCompensate] = useState(false);
  const [amount, setAmount] = useState('');
  const [currency, setCurrency] = useState(user.base_currency);
  const [amountError, setAmountError] = useState<string | undefined>();
  const close = () => {
    onOpenChange(false);
  };
  const action = useItemAction(
    item.id,
    (body: ItemLoanCloseInput) => lendBorrowApi.closeItem(item.id, body),
    (result) =>
      result.compensation_iou_id
        ? 'lendBorrow.item.doneClosedCompensation'
        : 'lendBorrow.item.doneClosed',
    close,
  );
  const exponent = exponentFor(currencies.data, currency);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('lendBorrow.item.closeTitle')}
      description={t('lendBorrow.item.closeBody')}
      busy={action.pending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          let compensation: string | null = null;
          if (compensate) {
            const exact = normalizeDecimalInput(amount, formatLocale, { exponent });
            if (!exact.ok) {
              setAmountError(decimalIssueMessage(exact.issue, t, currency, exponent));
              return;
            }
            compensation = exact.value;
          }
          setAmountError(undefined);
          action.run({
            version: item.version,
            outcome,
            ...(note.trim() ? { note: note.trim() } : {}),
            ...(compensation
              ? { compensation_amount: compensation, compensation_currency: currency }
              : {}),
          });
        }}
      >
        <FormAlert message={action.error} />
        <RadioGroup<Outcome>
          legend={t('lendBorrow.item.outcome')}
          value={outcome}
          onChange={setOutcome}
          options={(['lost', 'damaged'] as const).map((value) => ({
            value,
            label: t(closeOutcomeLabel[value]),
          }))}
        />
        <TextArea
          label={t('lendBorrow.item.closeNote')}
          optional
          help={t('lendBorrow.item.closeNoteHelp')}
          maxLength={500}
          value={note}
          onChange={(event) => {
            setNote(event.target.value);
          }}
        />
        {item.visibility === 'shared' ? (
          <>
            <Checkbox
              label={t('lendBorrow.item.compensate')}
              description={t('lendBorrow.item.compensateHelp')}
              checked={compensate}
              onChange={(event) => {
                setCompensate(event.target.checked);
              }}
            />
            {compensate ? (
              <div className="grid gap-4 sm:grid-cols-2">
                <MoneyField
                  label={t('lendBorrow.item.compensationAmount')}
                  currency={currency}
                  value={amount}
                  error={amountError}
                  onChange={(event) => {
                    setAmount(event.target.value);
                  }}
                />
                <Select
                  label={t('lendBorrow.form.currency')}
                  options={currencyOptions(currencies.data, formatLocale, currency)}
                  value={currency}
                  onChange={(event) => {
                    setCurrency(event.target.value);
                  }}
                />
              </div>
            ) : null}
          </>
        ) : null}
        <Actions
          pending={action.pending}
          onCancel={close}
          submitLabel={t('lendBorrow.item.closeAction')}
          tone="danger"
        />
      </form>
    </Dialog>
  );
}

/** Edit an item loan's details (the lender; versioned). */
export function EditItemDialog({ item, open, onOpenChange }: DialogProps) {
  const { t } = useI18n();
  const [name, setName] = useState(item.item_name);
  const [photo, setPhoto] = useState(item.photo_file_id ?? '');
  const [uploading, setUploading] = useState(false);
  const [conditionNote, setConditionNote] = useState(item.condition_lent_note ?? '');
  const [dueBackOn, setDueBackOn] = useState(item.due_back_on ?? '');
  const [person, setPerson] = useState(item.person.name ?? '');
  const [errors, setErrors] = useState<{ name?: string; due?: string; form?: string }>({});
  const editPerson = !item.person.user_id && !item.person.on_montra && !item.person.deleted;
  const close = () => {
    onOpenChange(false);
  };
  const action = useItemAction(
    item.id,
    (body: ItemLoanPatch) => lendBorrowApi.updateItem(item.id, body),
    'lendBorrow.item.doneEdited',
    close,
  );
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('lendBorrow.item.editTitle')}
      busy={action.pending}
      size="lg"
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (uploading) return;
          const next: { name?: string; due?: string; form?: string } = {};
          if (!name.trim()) next.name = t('lendBorrow.form.itemRequired');
          if (dueBackOn && (!isLocalDate(dueBackOn) || dueBackOn < item.lent_on)) {
            next.due = t('lendBorrow.form.dueBeforeLent');
          }
          const body: Omit<ItemLoanPatch, 'version'> = {
            ...(name.trim() !== item.item_name ? { item_name: name.trim() } : {}),
            ...(photo && photo !== item.photo_file_id ? { photo_file_id: photo } : {}),
            ...(!photo && item.photo_file_id ? { remove_photo: true } : {}),
            ...(conditionNote.trim() !== (item.condition_lent_note ?? '')
              ? { condition_note: conditionNote.trim() }
              : {}),
            ...(dueBackOn && dueBackOn !== item.due_back_on ? { due_back_on: dueBackOn } : {}),
            ...(!dueBackOn && item.due_back_on ? { clear_due_back_on: true } : {}),
            ...(editPerson && person.trim() && person.trim() !== item.person.name
              ? { counterpart_name: person.trim() }
              : {}),
          };
          if (!next.name && !next.due && Object.keys(body).length === 0) {
            next.form = t('lendBorrow.terms.nothingChanged');
          }
          setErrors(next);
          if (next.name ?? next.due ?? next.form) return;
          action.run({ version: item.version, ...body });
        }}
      >
        <FormAlert message={errors.form ?? action.error} />
        {editPerson ? (
          <TextField
            label={t('lendBorrow.form.name')}
            maxLength={PERSON_NAME_MAX}
            value={person}
            onChange={(event) => {
              setPerson(event.target.value);
            }}
          />
        ) : null}
        <TextField
          label={t('lendBorrow.form.itemName')}
          maxLength={120}
          value={name}
          error={errors.name}
          onChange={(event) => {
            setName(event.target.value);
          }}
        />
        <PhotoField value={photo} onChange={setPhoto} name={name} onBusyChange={setUploading} />
        <TextArea
          label={t('lendBorrow.form.conditionNote')}
          optional
          maxLength={500}
          value={conditionNote}
          onChange={(event) => {
            setConditionNote(event.target.value);
          }}
        />
        <TextField
          label={t('lendBorrow.form.dueBackOn')}
          type="date"
          optional
          help={t('lendBorrow.terms.clearHelp')}
          value={dueBackOn}
          error={errors.due}
          onChange={(event) => {
            setDueBackOn(event.target.value);
          }}
        />
        <Actions
          pending={action.pending}
          onCancel={close}
          submitLabel={t('lendBorrow.terms.save')}
        />
      </form>
    </Dialog>
  );
}
