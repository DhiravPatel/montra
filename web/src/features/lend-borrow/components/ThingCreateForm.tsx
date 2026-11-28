import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button, ButtonLink } from '@/shared/components/Button';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { itemLoanPath, paths } from '@/shared/config/paths';
import { fieldIssueMessage } from '@/shared/finance/domainErrors';
import { FormAlert } from '@/shared/forms/FormAlert';
import { isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterItemWrite, lendBorrowApi, useOwnedItemChoices } from '../api';
import { lendBorrowErrorMessage } from '../errors';
import { CONDITIONS, conditionLabel } from '../labels';
import type { Direction, ItemCondition, ItemLoanInput } from '../types';
import { type PersonChoice, type PersonErrors, personErrors } from '../person';
import { PersonFields } from './PersonFields';
import { PhotoField } from './PhotoField';

const ITEM_NAME_MAX = 120;
const CONDITION_NOTE_MAX = 500;
const NOTE_MAX = 2000;

/**
 * Lending one of your Things I Own items (spec §9): it becomes `lent` and
 * comes back to `owned` when returned. Optional; shown only when lending.
 */
function OwnedItemPicker({
  value,
  onChange,
}: {
  value: string;
  onChange: (id: string, name: string) => void;
}) {
  const { t } = useI18n();
  const choices = useOwnedItemChoices(true);
  if (choices.isPending) {
    return <p className="text-sm text-fg-muted">{t('lendBorrow.form.ownedItemsLoading')}</p>;
  }
  if (choices.isError) {
    return (
      <div className="flex flex-wrap items-center gap-3 text-sm">
        <p className="text-fg-muted">{t('lendBorrow.form.ownedItemsError')}</p>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            void choices.refetch();
          }}
        >
          {t('common.retry')}
        </Button>
      </div>
    );
  }
  if (choices.data.length === 0) return null;
  return (
    <Select
      label={t('lendBorrow.form.ownedItem')}
      optional
      placeholder={t('lendBorrow.form.ownedItemNone')}
      help={t('lendBorrow.form.ownedItemHelp')}
      options={choices.data.map((item) => ({
        value: item.id,
        label: item.model ? `${item.name} (${item.model})` : item.name,
      }))}
      value={value}
      onChange={(event) => {
        const id = event.target.value;
        onChange(id, choices.data.find((item) => item.id === id)?.name ?? '');
      }}
    />
  );
}

interface FieldErrors {
  itemName?: string | undefined;
  lentOn?: string | undefined;
  dueBackOn?: string | undefined;
}

/** I lent something / I borrowed something (spec §2.4 G). */
export function ThingCreateForm({
  direction,
  initialPerson,
}: {
  direction: Direction;
  initialPerson: PersonChoice;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const today = todayInTimeZone(user.timezone);
  const [person, setPerson] = useState<PersonChoice>(initialPerson);
  const [personProblems, setPersonProblems] = useState<PersonErrors>({});
  const [itemName, setItemName] = useState('');
  const [ownedItemId, setOwnedItemId] = useState('');
  const [photo, setPhoto] = useState('');
  const [uploading, setUploading] = useState(false);
  const [condition, setCondition] = useState<ItemCondition>('good');
  const [conditionNote, setConditionNote] = useState('');
  const [lentOn, setLentOn] = useState(today);
  const [dueBackOn, setDueBackOn] = useState('');
  const [note, setNote] = useState('');
  const [errors, setErrors] = useState<FieldErrors>({});
  const [formError, setFormError] = useState<string | null>(null);

  const mutation = useMutation({
    mutationFn: (body: ItemLoanInput) => lendBorrowApi.createItem(body, idempotency.key),
    onSuccess: (item) => {
      idempotency.renew();
      afterItemWrite(queryClient, item);
    },
  });

  const validate = (): FieldErrors => {
    const next: FieldErrors = {};
    if (!itemName.trim()) next.itemName = t('lendBorrow.form.itemRequired');
    if (lentOn && !isLocalDate(lentOn)) next.lentOn = t('validation.dateInvalid');
    else if (lentOn > today) next.lentOn = t('lendBorrow.form.givenFuture');
    if (dueBackOn && !isLocalDate(dueBackOn)) next.dueBackOn = t('validation.dateInvalid');
    else if (dueBackOn && dueBackOn < (lentOn || today)) {
      next.dueBackOn = t('lendBorrow.form.dueBeforeLent');
    }
    return next;
  };

  const onSubmit = async () => {
    if (mutation.isPending || uploading) return;
    setFormError(null);
    const fieldProblems = validate();
    const problems = personErrors(person, t);
    setErrors(fieldProblems);
    setPersonProblems(problems);
    if (Object.values(fieldProblems).some(Boolean) || problems.friend || problems.name) return;
    const body: ItemLoanInput = {
      direction,
      item_name: itemName.trim(),
      condition,
      ...(direction === 'lent' && ownedItemId ? { owned_item_id: ownedItemId } : {}),
      ...(person.mode === 'friend'
        ? { counterpart_user_id: person.friendId }
        : { counterpart_name: person.name.trim() }),
      ...(person.mode === 'friend' && person.keepPrivate ? { keep_private: true } : {}),
      ...(photo ? { photo_file_id: photo } : {}),
      ...(conditionNote.trim() ? { condition_note: conditionNote.trim() } : {}),
      ...(lentOn ? { lent_on: lentOn } : {}),
      ...(dueBackOn ? { due_back_on: dueBackOn } : {}),
      ...(note.trim() ? { note: note.trim() } : {}),
    };
    try {
      const item = await mutation.mutateAsync(body);
      toast.show({ tone: 'success', title: t('lendBorrow.form.doneThing') });
      void navigate(itemLoanPath(item.id));
    } catch (error) {
      if (hasErrorCode(error, 'VALIDATION_ERROR') && isApiError(error)) {
        setFormError(error.details.map((detail) => fieldIssueMessage(detail, t)).join(' '));
        return;
      }
      setFormError(lendBorrowErrorMessage(error, t, formatLocale));
    }
  };

  const pending = mutation.isPending;
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void onSubmit();
      }}
      noValidate
      className="space-y-6"
    >
      <FormAlert message={formError} />
      <PersonFields
        value={person}
        onChange={(next) => {
          setPerson(next);
          setPersonProblems({});
        }}
        errors={personProblems}
        disabled={pending}
      />
      <fieldset className="space-y-4" disabled={pending}>
        <legend className="text-base font-bold tracking-tight text-fg">
          {t('lendBorrow.form.thing')}
        </legend>
        {direction === 'lent' ? (
          <OwnedItemPicker
            value={ownedItemId}
            onChange={(id, name) => {
              setOwnedItemId(id);
              // Fill in the name from the item (still editable).
              if (id && name) setItemName(name);
            }}
          />
        ) : null}
        <TextField
          label={t('lendBorrow.form.itemName')}
          value={itemName}
          maxLength={ITEM_NAME_MAX}
          autoComplete="off"
          error={errors.itemName}
          onChange={(event) => {
            setItemName(event.target.value);
          }}
        />
        <PhotoField
          value={photo}
          onChange={setPhoto}
          name={itemName.trim() || t('lendBorrow.form.itemName')}
          onBusyChange={setUploading}
        />
        <RadioGroup<ItemCondition>
          legend={t('lendBorrow.form.condition')}
          value={condition}
          onChange={setCondition}
          options={CONDITIONS.map((value) => ({ value, label: t(conditionLabel[value]) }))}
        />
        <TextArea
          label={t('lendBorrow.form.conditionNote')}
          optional
          maxLength={CONDITION_NOTE_MAX}
          value={conditionNote}
          onChange={(event) => {
            setConditionNote(event.target.value);
          }}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField
            label={
              direction === 'lent' ? t('lendBorrow.form.lentOn') : t('lendBorrow.form.borrowedOn')
            }
            type="date"
            max={today}
            value={lentOn}
            error={errors.lentOn}
            onChange={(event) => {
              setLentOn(event.target.value);
            }}
          />
          <TextField
            label={t('lendBorrow.form.dueBackOn')}
            type="date"
            optional
            value={dueBackOn}
            error={errors.dueBackOn}
            onChange={(event) => {
              setDueBackOn(event.target.value);
            }}
          />
        </div>
        <TextArea
          label={t('lendBorrow.form.note')}
          optional
          help={t('lendBorrow.note.onlyYou')}
          maxLength={NOTE_MAX}
          value={note}
          onChange={(event) => {
            setNote(event.target.value);
          }}
        />
      </fieldset>
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <ButtonLink to={paths.lendBorrow} variant="secondary">
          {t('common.cancel')}
        </ButtonLink>
        <Button type="submit" loading={pending} disabled={uploading}>
          {t('lendBorrow.form.saveThing')}
        </Button>
      </div>
    </form>
  );
}
