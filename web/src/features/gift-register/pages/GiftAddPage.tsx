import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useId, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import type { Transaction } from '@/shared/finance/types';
import { FormAlert } from '@/shared/forms/FormAlert';
import { giftFamilyPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import {
  afterGiftWrite,
  giftApi,
  useEvents,
  useFamily,
  useRegister,
  useRegisterParam,
} from '../api';
import { readAmount, todayLocal } from '../amount';
import { CurrencySelect } from '../components/CurrencySelect';
import { FamilyCombobox } from '../components/FamilyCombobox';
import { type FamilyChoice, NO_FAMILY } from '../familyChoice';
import { GiftNav } from '../components/GiftNav';
import { NewEventPanel } from '../components/NewEventPanel';
import { PaymentChoice } from '../components/PaymentChoice';
import { PhotoField } from '../components/PhotoField';
import { QueryProblem } from '../components/QueryProblem';
import { giftErrorMessage } from '../errors';
import { fittingLink, type PaymentMode } from '../payment';
import type { GiftEventDetail } from '../types';

type Direction = 'given' | 'received';
type Kind = 'cash' | 'item';

/**
 * Record a gift (spec §3.4 A): I gave or I received, cash or an item (its
 * value is an estimate), the family (picked or typed to create the card),
 * an event (picked, or created right here), photo and note, and optionally
 * the money: one of your transactions linked, or a new one recorded in one
 * of your accounts.
 */
export function GiftAddPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('gifts.gift.add'));
  const [params] = useSearchParams();
  const register = useRegisterParam();
  const settings = useRegister(register);
  const currencies = useCurrencies();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const events = useEvents(register, 'all');
  const preFamily = useFamily(params.get('family') ?? '');
  const panelId = useId();
  const eventRef = useRef<HTMLSelectElement>(null);
  const newEventRef = useRef<HTMLButtonElement>(null);
  const [direction, setDirection] = useState<Direction>(
    params.get('direction') === 'received' ? 'received' : 'given',
  );
  const [chosenFamily, setFamily] = useState<FamilyChoice | null>(null);
  // Opened from a family card: that family until the person changes it.
  const family: FamilyChoice =
    chosenFamily ??
    (preFamily.data ? { id: preFamily.data.id, name: preFamily.data.name } : NO_FAMILY);
  const [eventId, setEventId] = useState(params.get('event') ?? '');
  const [newEventOpen, setNewEventOpen] = useState(false);
  const [created, setCreated] = useState<GiftEventDetail[]>([]);
  const [kind, setKind] = useState<Kind>('cash');
  const [itemName, setItemName] = useState('');
  const [amount, setAmount] = useState('');
  const [currency, setCurrency] = useState('');
  const [date, setDate] = useState('');
  const [note, setNote] = useState('');
  const [photo, setPhoto] = useState('');
  const [photoBusy, setPhotoBusy] = useState(false);
  const [payment, setPayment] = useState<PaymentMode>('none');
  const [account, setAccount] = useState('');
  const [picked, setPicked] = useState<Transaction | null>(null);
  const [errors, setErrors] = useState<Record<string, string | undefined>>({});
  const cur = currency || settings.data?.default_currency || '';
  // A transaction picked for another direction or currency no longer applies.
  const linked = fittingLink(picked, direction, cur);

  const create = useMutation({
    mutationFn: (value: string) =>
      giftApi.createGift(
        {
          ...(register ? { register_id: register } : {}),
          direction,
          kind,
          ...(family.id ? { family_id: family.id } : { family_name: family.name.trim() }),
          ...(eventId ? { event_id: eventId } : {}),
          amount: value,
          currency: cur,
          ...(kind === 'item' ? { item_name: itemName.trim() } : {}),
          ...(note.trim() ? { note: note.trim() } : {}),
          ...(photo ? { photo_file_id: photo } : {}),
          ...(date ? { gift_date: date } : {}),
          ...(payment === 'record' && account ? { payment: { account_id: account } } : {}),
          ...(payment === 'link' && linked ? { link_transaction_id: linked.id } : {}),
        },
        idempotency.key,
      ),
    onSuccess: (gift) => {
      idempotency.renew();
      afterGiftWrite(queryClient);
      void navigate(giftFamilyPath(gift.family.id));
    },
  });

  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    const next: Record<string, string | undefined> = {};
    if (!family.name.trim()) next.family = t('gifts.gift.familyRequired');
    if (kind === 'item' && !itemName.trim()) next.item = t('gifts.gift.itemRequired');
    const r = readAmount(amount, formatLocale, cur, exponentFor(currencies.data, cur), t);
    if (!r.ok) next.amount = r.message;
    if (payment === 'record' && !account) next.account = t('gifts.payment.accountRequired');
    if (payment === 'link' && !linked) next.link = t('gifts.payment.linkRequired');
    setErrors(next);
    if (Object.values(next).some(Boolean) || !r.ok) return;
    create.mutate(r.value);
  };

  if (!settings.isSuccess) {
    return (
      <>
        <PageHeader title={t('gifts.gift.add')} />
        <QueryProblem
          isPending={settings.isPending}
          error={settings.error}
          retrying={settings.isFetching}
          onRetry={() => {
            void settings.refetch();
          }}
          loadingLabel={t('gifts.loading')}
          errorTitle={t('gifts.error')}
        />
      </>
    );
  }
  const listed = events.data?.items ?? [];
  const eventOptions = [
    ...created.filter((e) => !listed.some((x) => x.id === e.id)),
    ...listed,
  ].map((e) => ({ value: e.id, label: `${e.title} (${e.event_date})` }));
  return (
    <>
      <PageHeader title={t('gifts.gift.add')} />
      <GiftNav />
      <Card>
        <form onSubmit={submit} className="space-y-5" noValidate>
          <FormAlert message={create.isError ? giftErrorMessage(create.error, t) : null} />
          <RadioGroup<Direction>
            legend={t('gifts.gift.direction')}
            variant="segmented"
            value={direction}
            onChange={setDirection}
            options={[
              { value: 'given', label: t('gifts.gift.iGave') },
              { value: 'received', label: t('gifts.gift.iReceived') },
            ]}
          />
          <FamilyCombobox
            register={register}
            label={
              direction === 'given' ? t('gifts.gift.familyGiven') : t('gifts.gift.familyReceived')
            }
            value={family}
            onChange={setFamily}
            error={errors.family}
          />
          <div className="space-y-3">
            <Select
              ref={eventRef}
              label={t('gifts.gift.event')}
              optional
              placeholder={t('gifts.gift.noEvent')}
              options={eventOptions}
              value={eventId}
              onChange={(e) => {
                setEventId(e.target.value);
              }}
            />
            <Button
              ref={newEventRef}
              variant="secondary"
              size="sm"
              aria-expanded={newEventOpen}
              aria-controls={newEventOpen ? panelId : undefined}
              onClick={() => {
                setNewEventOpen((open) => !open);
              }}
            >
              <Icon name="plus" className="size-4" />
              {t('gifts.newEvent.open')}
            </Button>
            {newEventOpen ? (
              <NewEventPanel
                id={panelId}
                register={register}
                defaultSide={direction === 'given' ? 'theirs' : 'ours'}
                defaultHost={family}
                defaultDate={date || todayLocal()}
                onCreated={(event) => {
                  setCreated((prev) => [event, ...prev]);
                  setEventId(event.id);
                  // The new event is picked: focus the field that shows it.
                  eventRef.current?.focus();
                  setNewEventOpen(false);
                }}
                onCancel={() => {
                  newEventRef.current?.focus();
                  setNewEventOpen(false);
                }}
              />
            ) : null}
          </div>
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
              currency={cur}
              value={amount}
              error={errors.amount}
              onChange={(e) => {
                setAmount(e.target.value);
              }}
            />
            <CurrencySelect value={cur} onChange={setCurrency} />
          </div>
          <TextField
            label={t('gifts.gift.date')}
            type="date"
            optional
            help={t('gifts.gift.dateHelp')}
            value={date}
            max={eventId ? undefined : todayLocal()}
            onChange={(e) => {
              setDate(e.target.value);
            }}
          />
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
            direction={direction}
            currency={cur}
            register={register}
            mode={payment}
            onModeChange={setPayment}
            account={account}
            onAccountChange={setAccount}
            linked={linked}
            onLinkedChange={setPicked}
            accountError={errors.account}
            linkError={errors.link}
          />
          <Button type="submit" loading={create.isPending} disabled={photoBusy}>
            {t('gifts.gift.save')}
          </Button>
        </form>
      </Card>
    </>
  );
}
