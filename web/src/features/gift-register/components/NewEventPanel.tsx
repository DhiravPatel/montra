import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type KeyboardEvent, useEffect, useRef, useState } from 'react';
import { useAnnounce } from '@/shared/accessibility/AnnouncerContext';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi } from '../api';
import { giftErrorMessage } from '../errors';
import type { FamilyChoice } from '../familyChoice';
import { EVENT_TYPES, eventTypeLabel } from '../labels';
import type { GiftEventDetail, GiftEventType } from '../types';
import { FamilyCombobox } from './FamilyCombobox';

type Side = 'theirs' | 'ours';

function isSide(value: string): value is Side {
  return value === 'theirs' || value === 'ours';
}

/**
 * A new event without leaving "Record a gift": name, type, date, whose
 * event it is and, for theirs, the host family (picked or typed). Saved
 * with an Idempotency-Key, then picked for the gift. It sits inside the
 * gift's form, so Enter in its fields creates the event, not the gift.
 */
export function NewEventPanel({
  id,
  register,
  defaultSide,
  defaultHost,
  defaultDate,
  onCreated,
  onCancel,
}: {
  id: string;
  register: string;
  defaultSide: Side;
  defaultHost: FamilyChoice;
  defaultDate: string;
  onCreated: (event: GiftEventDetail) => void;
  onCancel: () => void;
}) {
  const { t } = useI18n();
  const announce = useAnnounce();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const titleRef = useRef<HTMLInputElement>(null);
  const [side, setSide] = useState<Side>(defaultSide);
  const [title, setTitle] = useState('');
  const [type, setType] = useState<GiftEventType>('wedding');
  const [date, setDate] = useState(defaultDate);
  const [host, setHost] = useState<FamilyChoice>(defaultHost);
  const [errors, setErrors] = useState<{ title?: string; date?: string }>({});
  useEffect(() => {
    titleRef.current?.focus();
  }, []);
  const create = useMutation({
    mutationFn: () =>
      giftApi.createEvent(
        {
          ...(register ? { register_id: register } : {}),
          title: title.trim(),
          event_type: type,
          event_date: date,
          side,
          ...(side === 'theirs' && host.id ? { host_family_id: host.id } : {}),
          ...(side === 'theirs' && !host.id && host.name.trim()
            ? { host_family_name: host.name.trim() }
            : {}),
        },
        idempotency.key,
      ),
    onSuccess: (event) => {
      idempotency.renew();
      afterGiftWrite(queryClient);
      announce(t('gifts.newEvent.created', { title: event.title }));
      onCreated(event);
    },
  });
  const submit = () => {
    if (create.isPending) return;
    const next: typeof errors = {};
    if (!title.trim()) next.title = t('gifts.event.titleRequired');
    if (!date) next.date = t('gifts.event.dateRequired');
    setErrors(next);
    if (next.title) titleRef.current?.focus();
    if (Object.keys(next).length > 0) return;
    create.mutate();
  };
  const onEnter = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key !== 'Enter') return;
    event.preventDefault();
    submit();
  };
  return (
    <fieldset id={id} className="space-y-4 rounded-lg bg-surface-muted p-4">
      <legend className="float-start w-full text-sm font-bold text-fg [&+*]:clear-both">
        {t('gifts.newEvent.legend')}
      </legend>
      <p className="text-sm text-fg-muted">{t('gifts.newEvent.help')}</p>
      <FormAlert message={create.isError ? giftErrorMessage(create.error, t) : null} />
      <Select
        label={t('gifts.event.side')}
        value={side}
        options={[
          { value: 'theirs', label: t('gifts.event.theirs') },
          { value: 'ours', label: t('gifts.event.oursLong') },
        ]}
        onChange={(e) => {
          if (isSide(e.target.value)) setSide(e.target.value);
        }}
      />
      <TextField
        ref={titleRef}
        label={t('gifts.event.title')}
        value={title}
        maxLength={120}
        error={errors.title}
        onKeyDown={onEnter}
        onChange={(e) => {
          setTitle(e.target.value);
        }}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <Select
          label={t('gifts.newEvent.type')}
          value={type}
          options={EVENT_TYPES.map((x) => ({ value: x, label: t(eventTypeLabel[x]) }))}
          onChange={(e) => {
            const found = EVENT_TYPES.find((x) => x === e.target.value);
            if (found) setType(found);
          }}
        />
        <TextField
          label={t('gifts.newEvent.date')}
          type="date"
          value={date}
          error={errors.date}
          onKeyDown={onEnter}
          onChange={(e) => {
            setDate(e.target.value);
          }}
        />
      </div>
      {side === 'theirs' ? (
        <FamilyCombobox
          register={register}
          label={t('gifts.event.host')}
          help={t('gifts.event.hostHelp')}
          optional
          value={host}
          onChange={setHost}
        />
      ) : null}
      <div className="flex flex-wrap gap-2">
        <Button loading={create.isPending} onClick={submit}>
          {t('gifts.newEvent.create')}
        </Button>
        <Button variant="secondary" disabled={create.isPending} onClick={onCancel}>
          {t('common.cancel')}
        </Button>
      </div>
    </fieldset>
  );
}
