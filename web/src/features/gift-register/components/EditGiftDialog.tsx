import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useState } from 'react';
import { api } from '@/shared/api/client';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { apiData } from '@/shared/api/request';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { errorDetailCode } from '@/shared/finance/domainErrors';
import { financeKeys } from '@/shared/finance/keys';
import type { Transaction } from '@/shared/finance/types';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi, useEvents } from '../api';
import { readAmount } from '../amount';
import { giftErrorMessage } from '../errors';
import type { FamilyChoice } from '../familyChoice';
import { fittingLink, type PaymentMode } from '../payment';
import type { Gift, GiftPatch } from '../types';
import { CurrencySelect } from './CurrencySelect';
import { FamilyCombobox } from './FamilyCombobox';
import { PaymentChoice } from './PaymentChoice';
import { PhotoField } from './PhotoField';

type Kind = 'cash' | 'item';

interface SaveInput {
  patch: GiftPatch;
  /** A typed family name: its card is created first (once, idempotently). */
  newFamily: string | null;
}

/** Whether a failed edit means the gift moved on elsewhere (reload it and say so). */
function isStale(error: unknown): boolean {
  return hasErrorCode(error, 'VERSION_CONFLICT') || errorDetailCode(error) === 'gift_voided';
}

/**
 * The edit form for one version of the gift: only what changed is sent,
 * with the version it shows. Remounted (with the latest values) after a
 * stale edit is reloaded.
 */
function EditGiftForm({
  gift,
  pending,
  error,
  onSave,
  onCancel,
}: {
  gift: Gift;
  pending: boolean;
  error: string | null;
  onSave: (input: SaveInput) => void;
  onCancel: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const currencies = useCurrencies();
  const register = gift.register_id;
  const events = useEvents(register, 'all');
  const currentLink = gift.linked_transaction_id ?? '';
  const [family, setFamily] = useState<FamilyChoice>({
    id: gift.family.id,
    name: gift.family.name,
  });
  const [eventId, setEventId] = useState(gift.event?.id ?? '');
  const [kind, setKind] = useState<Kind>(gift.kind);
  const [itemName, setItemName] = useState(gift.item_name ?? '');
  const [amount, setAmount] = useState(decimalToInput(gift.amount.amount, formatLocale));
  const [currency, setCurrency] = useState(gift.amount.currency);
  const [date, setDate] = useState(gift.gift_date);
  const [envelope, setEnvelope] = useState(
    gift.envelope_number ? String(gift.envelope_number) : '',
  );
  const [note, setNote] = useState(gift.note ?? '');
  const [photo, setPhoto] = useState(gift.photo_file_id ?? '');
  const [photoBusy, setPhotoBusy] = useState(false);
  const [mode, setMode] = useState<PaymentMode>(currentLink ? 'link' : 'none');
  const [picked, setPicked] = useState<Transaction | null>(null);
  const [errors, setErrors] = useState<Record<string, string | undefined>>({});
  // The transaction linked now (shown only to the person whose transaction it is).
  const current = useQuery({
    queryKey: financeKeys.transaction(currentLink),
    queryFn: ({ signal }) =>
      apiData(api.GET('/transactions/{id}', { params: { path: { id: currentLink } }, signal })),
    enabled: Boolean(currentLink) && mode === 'link' && !picked,
  });
  const keepCurrent = mode === 'link' && !picked && Boolean(currentLink);
  const shown = fittingLink(picked ?? current.data ?? null, gift.direction, currency);

  const eventOptions = (events.data?.items ?? []).map((e) => ({
    value: e.id,
    label: `${e.title} (${e.event_date})`,
  }));
  if (gift.event && !eventOptions.some((o) => o.value === gift.event?.id)) {
    eventOptions.unshift({
      value: gift.event.id,
      label: `${gift.event.title} (${gift.event.event_date})`,
    });
  }

  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    if (pending) return;
    const next: Record<string, string | undefined> = {};
    if (!family.name.trim()) next.family = t('gifts.gift.familyRequired');
    if (kind === 'item' && !itemName.trim()) next.item = t('gifts.gift.itemRequired');
    const r = readAmount(amount, formatLocale, currency, exponentFor(currencies.data, currency), t);
    if (!r.ok) next.amount = r.message;
    if (!date) next.date = t('gifts.event.dateRequired');
    const env = envelope.trim();
    if (env && (!/^\d{1,6}$/.test(env) || Number(env) < 1 || Number(env) > 100000)) {
      next.envelope = t('gifts.envelopes.numberInvalid');
    }
    if (mode === 'link' && !shown && !(keepCurrent && !current.data)) {
      next.link = t('gifts.payment.linkRequired');
    }
    setErrors(next);
    if (Object.values(next).some(Boolean) || !r.ok) return;

    const patch: GiftPatch = { version: gift.version };
    const clear: NonNullable<GiftPatch['clear']> = [];
    let newFamily: string | null = null;
    if (family.id === null) {
      // Retyping the same name keeps the card; another name is looked up, else created.
      const typed = family.name.trim();
      if (typed.toLowerCase() !== gift.family.name.toLowerCase()) newFamily = typed;
    } else if (family.id !== gift.family.id) {
      patch.family_id = family.id;
    }
    const event = eventId || null;
    if (event !== (gift.event?.id ?? null)) {
      if (event) patch.event_id = event;
      else clear.push('event_id');
    }
    if (kind !== gift.kind) patch.kind = kind;
    if (kind === 'item' && (kind !== gift.kind || itemName.trim() !== (gift.item_name ?? ''))) {
      patch.item_name = itemName.trim();
    }
    if (r.value !== gift.amount.amount || currency !== gift.amount.currency) {
      patch.amount = r.value;
      patch.currency = currency;
    }
    if (date !== gift.gift_date) patch.gift_date = date;
    // Envelope numbers belong to an event (clearing the event clears it too).
    const number = event && env ? Number(env) : null;
    if (event && number !== (gift.envelope_number ?? null)) {
      if (number) patch.envelope_number = number;
      else clear.push('envelope_number');
    }
    if (note.trim() !== (gift.note ?? '')) {
      if (note.trim()) patch.note = note.trim();
      else clear.push('note');
    }
    if (photo !== (gift.photo_file_id ?? '')) {
      if (photo) patch.photo_file_id = photo;
      else clear.push('photo_file_id');
    }
    const link = keepCurrent ? currentLink : mode === 'link' ? (shown?.id ?? '') : '';
    if (link !== currentLink) {
      if (link) patch.link_transaction_id = link;
      else clear.push('link_transaction_id');
    }
    if (clear.length > 0) patch.clear = clear;
    if (Object.keys(patch).length === 1 && !newFamily) {
      toast.show({ tone: 'info', title: t('gifts.editGift.noChanges') });
      onCancel();
      return;
    }
    onSave({ patch, newFamily });
  };

  return (
    <form onSubmit={submit} className="space-y-5" noValidate>
      <FormAlert message={error} />
      <p className="text-sm text-fg-muted">
        {gift.direction === 'given'
          ? t('gifts.editGift.directionGiven')
          : t('gifts.editGift.directionReceived')}
      </p>
      <FamilyCombobox
        register={register}
        label={
          gift.direction === 'given' ? t('gifts.gift.familyGiven') : t('gifts.gift.familyReceived')
        }
        value={family}
        onChange={setFamily}
        error={errors.family}
      />
      <Select
        label={t('gifts.gift.event')}
        optional
        placeholder={t('gifts.gift.noEvent')}
        options={eventOptions}
        value={eventId}
        onChange={(e) => {
          setEventId(e.target.value);
        }}
      />
      <RadioGroup<Kind>
        legend={t('gifts.gift.kind')}
        variant="segmented"
        value={kind}
        onChange={setKind}
        options={[
          { value: 'cash', label: t('gifts.gift.cash') },
          { value: 'item', label: t('gifts.gift.item') },
        ]}
      />
      {kind === 'item' ? (
        <TextField
          label={t('gifts.gift.itemName')}
          value={itemName}
          maxLength={120}
          error={errors.item}
          onChange={(e) => {
            setItemName(e.target.value);
          }}
        />
      ) : null}
      <div className="grid gap-4 sm:grid-cols-2">
        <MoneyField
          label={kind === 'item' ? t('gifts.gift.estimatedValue') : t('gifts.gift.amount')}
          help={kind === 'item' ? t('gifts.gift.estimatedHelp') : undefined}
          currency={currency}
          value={amount}
          error={errors.amount}
          onChange={(e) => {
            setAmount(e.target.value);
          }}
        />
        <CurrencySelect value={currency} onChange={setCurrency} />
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          label={t('gifts.gift.date')}
          type="date"
          value={date}
          error={errors.date}
          onChange={(e) => {
            setDate(e.target.value);
          }}
        />
        {eventId ? (
          <TextField
            label={t('gifts.envelopes.number')}
            optional
            inputMode="numeric"
            value={envelope}
            error={errors.envelope}
            onChange={(e) => {
              setEnvelope(e.target.value);
            }}
          />
        ) : null}
      </div>
      <TextField
        label={t('gifts.gift.note')}
        optional
        maxLength={500}
        value={note}
        onChange={(e) => {
          setNote(e.target.value);
        }}
      />
      <PhotoField
        value={photo}
        onChange={setPhoto}
        name={itemName || family.name}
        onBusyChange={setPhotoBusy}
      />
      <PaymentChoice
        direction={gift.direction}
        currency={currency}
        register={register}
        mode={mode}
        onModeChange={setMode}
        account=""
        onAccountChange={() => undefined}
        linked={shown}
        onLinkedChange={setPicked}
        linkedLoading={keepCurrent && current.isPending}
        linkError={errors.link}
        allowRecord={false}
        currentLinkId={currentLink}
      />
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" disabled={pending} onClick={onCancel}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={pending} disabled={photoBusy}>
          {t('gifts.editGift.save')}
        </Button>
      </div>
    </form>
  );
}

/**
 * Edit a gift (PATCH with the version on screen). When it changed
 * somewhere else meanwhile (409 VERSION_CONFLICT, or it was voided), the
 * latest version is loaded into the form and the person is told so.
 */
export function EditGiftDialog({
  gift,
  open,
  onOpenChange,
}: {
  gift: Gift;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const familyKey = useIdempotencyKey();
  const [current, setCurrent] = useState(gift);
  const [reloaded, setReloaded] = useState(false);
  const [created, setCreated] = useState<{ name: string; id: string } | null>(null);
  const save = useMutation({
    mutationFn: async ({ patch, newFamily }: SaveInput) => {
      let body = patch;
      if (newFamily) {
        let familyId = created?.name === newFamily ? created.id : null;
        if (!familyId) {
          // Like a typed name anywhere else: the one active card with this name, if any.
          const found = await giftApi.families(current.register_id, newFamily, 'active', '');
          const same = found.items.filter((f) => f.name.toLowerCase() === newFamily.toLowerCase());
          if (same.length === 1) familyId = same[0]?.id ?? null;
        }
        if (!familyId) {
          const family = await giftApi.createFamily(
            { name: newFamily, register_id: current.register_id },
            familyKey.key,
          );
          familyKey.renew();
          setCreated({ name: newFamily, id: family.id });
          familyId = family.id;
        }
        body = { ...patch, family_id: familyId };
      }
      return giftApi.updateGift(current.id, body);
    },
    onSuccess: () => {
      afterGiftWrite(queryClient);
      toast.show({ tone: 'success', title: t('gifts.editGift.saved') });
      onOpenChange(false);
    },
    onError: async (error) => {
      if (!isStale(error)) return;
      afterGiftWrite(queryClient);
      try {
        setCurrent(await giftApi.gift(current.id));
        setReloaded(true);
      } catch {
        // The reload failed: the error stays on screen.
      }
    },
  });
  const message =
    save.isError && !(reloaded && isStale(save.error)) ? giftErrorMessage(save.error, t) : null;
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('gifts.editGift.title')}
      busy={save.isPending}
      size="lg"
    >
      {reloaded ? (
        <Alert
          tone="warning"
          live="assertive"
          title={t('gifts.editGift.conflictTitle')}
          className="mb-4"
        >
          {current.voided ? t('gifts.editGift.voidedMeanwhile') : t('gifts.editGift.conflict')}
        </Alert>
      ) : null}
      {current.voided ? (
        <div className="flex justify-end">
          <Button
            variant="secondary"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('common.close')}
          </Button>
        </div>
      ) : (
        <EditGiftForm
          key={current.version}
          gift={current}
          pending={save.isPending}
          error={message}
          onSave={(input) => {
            setReloaded(false);
            save.mutate(input);
          }}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      )}
    </Dialog>
  );
}
