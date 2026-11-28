import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type SyntheticEvent, useMemo, useRef, useState } from 'react';
import { useParams } from 'react-router';
import { useAnnounce } from '@/shared/accessibility/AnnouncerContext';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { DenominationCounter } from '@/shared/components/DenominationCounter';
import { Disclosure } from '@/shared/components/Disclosure';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { giftEventPath } from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import {
  type CounterDenomination,
  countTotal,
  denominationKey,
  minorToDecimalString,
  sortDenominations,
} from '@/shared/finance/cashCount';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi, useDenominations, useEnvelopes, useRegister } from '../api';
import { readAmount } from '../amount';
import { AccountSelect } from '../components/AccountSelect';
import { CurrencySelect } from '../components/CurrencySelect';
import { EstimatedBadge } from '../components/EstimatedBadge';
import { FamilyCombobox } from '../components/FamilyCombobox';
import { type FamilyChoice, NO_FAMILY } from '../familyChoice';
import { GiftRow } from '../components/GiftRow';
import { PhotoField } from '../components/PhotoField';
import { QueryProblem } from '../components/QueryProblem';
import { giftErrorMessage } from '../errors';
import { giftKeys } from '../keys';
import type { GiftEnvelopeCount, GiftEnvelopeSession, GiftEnvelopeTotals } from '../types';

/** Running total and count, always visible at the top (announced politely). */
function RunningTotals({
  totals,
  count,
}: {
  totals: readonly GiftEnvelopeTotals[];
  count: number;
}) {
  const { t } = useI18n();
  return (
    <div
      className="sticky top-0 z-10 rounded-2xl border border-line bg-surface p-5 shadow-raised"
      aria-live="polite"
      aria-atomic="true"
      data-testid="envelope-totals"
    >
      <p className="mb-1 text-sm font-medium text-fg-muted">
        {t('gifts.envelopes.count', { count })}
      </p>
      {totals.length === 0 ? (
        <p className="text-2xl font-bold tracking-tight text-fg">
          {t('gifts.envelopes.nothingYet')}
        </p>
      ) : (
        <ul className="flex flex-wrap gap-x-6 gap-y-1">
          {totals.map((total) => (
            <li key={total.currency}>
              <MoneyText
                money={total.cash}
                className="text-3xl font-extrabold tracking-tight text-fg sm:text-4xl"
              />
              {total.item_count > 0 ? (
                <span className="ms-2 text-sm text-fg-muted">
                  {t('gifts.envelopes.items', { count: total.item_count })}{' '}
                  <MoneyText money={total.items_estimated} /> <EstimatedBadge />
                </span>
              ) : null}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** One envelope (or an item): family, amount, optional envelope number. Enter saves and starts the next. */
function EntryForm({
  session,
  defaultCurrency,
}: {
  session: GiftEnvelopeSession;
  defaultCurrency: string;
}) {
  const { t, formatLocale } = useI18n();
  const announce = useAnnounce();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const idempotency = useIdempotencyKey();
  const familyRef = useRef<HTMLInputElement>(null);
  const amountRef = useRef<HTMLInputElement>(null);
  const eventId = session.event.id;
  const register = session.event.register_id;
  const [family, setFamily] = useState<FamilyChoice>(NO_FAMILY);
  const [amount, setAmount] = useState('');
  const [envelope, setEnvelope] = useState(String(session.next_envelope_number));
  const [currency, setCurrency] = useState(defaultCurrency);
  const [isItem, setIsItem] = useState(false);
  const [itemName, setItemName] = useState('');
  const [photo, setPhoto] = useState('');
  const [photoBusy, setPhotoBusy] = useState(false);
  const [errors, setErrors] = useState<{
    family?: string;
    amount?: string;
    envelope?: string;
    item?: string;
  }>({});
  const add = useMutation({
    mutationFn: (value: string) =>
      giftApi.addEnvelope(
        eventId,
        {
          ...(family.id ? { family_id: family.id } : { family_name: family.name.trim() }),
          amount: value,
          currency,
          ...(envelope.trim() ? { envelope_number: Number(envelope.trim()) } : {}),
          ...(isItem ? { kind: 'item' as const, item_name: itemName.trim() } : {}),
          ...(isItem && photo ? { photo_file_id: photo } : {}),
        },
        idempotency.key,
      ),
    onSuccess: (result) => {
      idempotency.renew();
      queryClient.setQueryData<GiftEnvelopeSession>(giftKeys.envelopes(eventId), (old) =>
        old
          ? {
              ...old,
              entries: [result.gift, ...old.entries],
              totals: result.totals,
              count: result.count,
              next_envelope_number: result.next_envelope_number,
            }
          : old,
      );
      afterGiftWrite(queryClient);
      announce(t('gifts.envelopes.saved', { count: result.count }));
      setFamily(NO_FAMILY);
      setAmount('');
      setEnvelope(String(result.next_envelope_number));
      setIsItem(false);
      setItemName('');
      setPhoto('');
      familyRef.current?.focus();
    },
  });
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    if (add.isPending) return;
    const next: typeof errors = {};
    if (!family.name.trim()) next.family = t('gifts.gift.familyRequired');
    const r = readAmount(amount, formatLocale, currency, exponentFor(currencies.data, currency), t);
    if (!r.ok) next.amount = r.message;
    if (envelope.trim() && !/^\d{1,6}$/.test(envelope.trim()))
      next.envelope = t('gifts.envelopes.numberInvalid');
    if (isItem && !itemName.trim()) next.item = t('gifts.gift.itemRequired');
    setErrors(next);
    if (next.family) {
      familyRef.current?.focus();
      return;
    }
    if (!r.ok || next.envelope || next.item) {
      if (!r.ok) amountRef.current?.focus();
      return;
    }
    add.mutate(r.value);
  };
  return (
    <Card title={t('gifts.envelopes.entryTitle')}>
      <form
        onSubmit={submit}
        className="space-y-4"
        noValidate
        aria-label={t('gifts.envelopes.entryTitle')}
      >
        <p className="text-sm text-fg-muted">{t('gifts.envelopes.keyboardHelp')}</p>
        <FormAlert message={add.isError ? giftErrorMessage(add.error, t) : null} />
        <div className="grid gap-4 md:grid-cols-[2fr_1fr_8rem]">
          <FamilyCombobox
            register={register}
            label={t('gifts.envelopes.family')}
            value={family}
            onChange={setFamily}
            inputRef={familyRef}
            focusOnMount
            error={errors.family}
            onEnter={() => {
              amountRef.current?.focus();
            }}
          />
          <MoneyField
            ref={amountRef}
            label={isItem ? t('gifts.gift.estimatedValue') : t('gifts.envelopes.amount')}
            currency={currency}
            value={amount}
            error={errors.amount}
            className="[&_input]:text-lg"
            onChange={(e) => {
              setAmount(e.target.value);
            }}
          />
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
        </div>
        <Checkbox
          label={t('gifts.envelopes.isItem')}
          checked={isItem}
          onChange={(e) => {
            setIsItem(e.target.checked);
          }}
        />
        {isItem ? (
          <div className="space-y-4">
            <TextField
              label={t('gifts.gift.itemName')}
              value={itemName}
              error={errors.item}
              maxLength={120}
              onChange={(e) => {
                setItemName(e.target.value);
              }}
            />
            <PhotoField
              value={photo}
              onChange={setPhoto}
              name={itemName}
              onBusyChange={setPhotoBusy}
            />
          </div>
        ) : null}
        <Disclosure summary={t('gifts.envelopes.otherCurrency', { currency })}>
          <div className="max-w-sm">
            <CurrencySelect value={currency} onChange={setCurrency} />
          </div>
        </Disclosure>
        <Button
          type="submit"
          size="md"
          loading={add.isPending}
          disabled={photoBusy}
          className="min-h-12 w-full sm:w-auto"
        >
          {t('gifts.envelopes.saveNext')}
        </Button>
      </form>
    </Card>
  );
}

/** The result of a count: entries vs the cash counted, and the difference. */
function CountResult({ count }: { count: GiftEnvelopeCount }) {
  const { t } = useI18n();
  const money = useFormatMoney();
  return (
    <div
      className="space-y-2 rounded-lg bg-surface-muted p-4"
      role="status"
      data-testid="count-result"
    >
      <p className="text-lg font-bold tracking-tight text-fg">
        {count.status === 'matched'
          ? t('gifts.envelopes.matched', {
              entries: money(count.entries),
              counted: money(count.counted),
            })
          : t('gifts.envelopes.difference', {
              entries: money(count.entries),
              counted: money(count.counted),
              difference: money({
                amount: count.difference.amount.replace(/^-/, ''),
                currency: count.currency,
              }),
            })}
      </p>
      {count.status === 'difference' ? (
        <p className="text-sm text-fg">
          {count.difference.amount.startsWith('-')
            ? t('gifts.envelopes.lessCash')
            : t('gifts.envelopes.moreCash')}
        </p>
      ) : null}
      {count.deposited ? (
        <StatusBadge tone="success" icon="check">
          {t('gifts.envelopes.depositedBadge')}
        </StatusBadge>
      ) : null}
    </div>
  );
}

/**
 * Finish: enter the cash counted (or count notes and coins) and compare with
 * the entries. A recount sends the saved count's version: when someone
 * counted meanwhile (409 VERSION_CONFLICT) the session reloads and the
 * person is told the count changed.
 */
function FinishCard({
  session,
  defaultCurrency,
  countChanged,
  onCountChanged,
}: {
  session: GiftEnvelopeSession;
  defaultCurrency: string;
  /** A recount was refused because the count changed elsewhere (kept across the reload). */
  countChanged: boolean;
  onCountChanged: (changed: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const idempotency = useIdempotencyKey();
  const eventId = session.event.id;
  const currencyChoices = Array.from(
    new Set([
      ...session.totals.map((x) => x.currency),
      ...session.counts.map((c) => c.currency),
      defaultCurrency,
    ]),
  );
  const [currency, setCurrency] = useState(currencyChoices[0] ?? defaultCurrency);
  const [counted, setCounted] = useState('');
  const [error, setError] = useState<string | undefined>(undefined);
  const [quantities, setQuantities] = useState<Record<string, number>>({});
  const [useCounter, setUseCounter] = useState(false);
  const denominations = useDenominations(useCounter ? currency : '');
  const exponent = denominations.data?.exponent ?? exponentFor(currencies.data, currency);
  const visible = useMemo(
    () =>
      sortDenominations(
        (denominations.data?.denominations ?? [])
          .filter((d) => !d.hidden)
          .map((d): CounterDenomination => ({ kind: d.kind, value: d.value.amount })),
        exponent,
      ),
    [denominations.data, exponent],
  );
  const counterTotal = countTotal(
    visible.map((d) => ({ ...d, quantity: quantities[denominationKey(d)] ?? 0 })),
    exponent,
  );
  const existing = session.counts.find((c) => c.currency === currency);
  const save = useMutation({
    mutationFn: (value: string) =>
      giftApi.count(
        eventId,
        {
          currency,
          counted: value,
          // Recounting: the version of the count on screen (none for the first count).
          ...(existing ? { version: existing.version } : {}),
          ...(useCounter
            ? {
                lines: visible
                  .map((d) => ({
                    kind: d.kind,
                    value: d.value,
                    quantity: quantities[denominationKey(d)] ?? 0,
                  }))
                  .filter((l) => l.quantity > 0),
              }
            : {}),
        },
        idempotency.key,
      ),
    onSuccess: (next) => {
      idempotency.renew();
      onCountChanged(false);
      queryClient.setQueryData(giftKeys.envelopes(eventId), next);
      afterGiftWrite(queryClient);
    },
    onError: (error) => {
      if (!hasErrorCode(error, 'VERSION_CONFLICT')) return;
      onCountChanged(true);
      void queryClient.invalidateQueries({ queryKey: giftKeys.envelopes(eventId) });
    },
  });
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    if (save.isPending) return;
    if (useCounter) {
      setError(undefined);
      save.mutate(minorToDecimalString(counterTotal, exponent));
      return;
    }
    const r = readAmount(counted, formatLocale, currency, exponent, t);
    if (!r.ok) {
      setError(r.message);
      return;
    }
    setError(undefined);
    save.mutate(r.value);
  };
  return (
    <Card title={t('gifts.envelopes.finishTitle')} description={t('gifts.envelopes.finishHelp')}>
      <form onSubmit={submit} className="space-y-4" noValidate>
        {countChanged ? (
          <Alert tone="warning" live="assertive" title={t('gifts.envelopes.countChangedTitle')}>
            {t('gifts.envelopes.countChanged')}
          </Alert>
        ) : null}
        <FormAlert
          message={
            save.isError && !hasErrorCode(save.error, 'VERSION_CONFLICT')
              ? giftErrorMessage(save.error, t)
              : null
          }
        />
        {currencyChoices.length > 1 ? (
          <div className="max-w-sm">
            <CurrencySelect
              value={currency}
              onChange={setCurrency}
              label={t('gifts.envelopes.countCurrency')}
            />
          </div>
        ) : null}
        <Checkbox
          label={t('gifts.envelopes.useCounter')}
          checked={useCounter}
          onChange={(e) => {
            setUseCounter(e.target.checked);
          }}
        />
        {useCounter ? (
          denominations.isPending ? (
            <p className="text-fg-muted">{t('gifts.envelopes.counterLoading')}</p>
          ) : (
            <DenominationCounter
              currency={currency}
              exponent={exponent}
              denominations={visible}
              quantities={quantities}
              onQuantityChange={(key, q) => {
                setQuantities((prev) => ({ ...prev, [key]: q }));
              }}
              label={t('gifts.envelopes.counterLabel')}
            />
          )
        ) : (
          <MoneyField
            label={t('gifts.envelopes.counted')}
            currency={currency}
            value={counted}
            error={error}
            onChange={(e) => {
              setCounted(e.target.value);
            }}
          />
        )}
        <Button type="submit" loading={save.isPending} disabled={existing?.deposited}>
          {t('gifts.envelopes.compare')}
        </Button>
      </form>
      {existing ? (
        <div className="mt-4 space-y-4">
          <CountResult count={existing} />
          {existing.deposited ? null : <DepositForm eventId={eventId} count={existing} />}
        </div>
      ) : null}
    </Card>
  );
}

interface Split {
  account: string;
  amount: string;
}

/** Optional deposit: income in "Gifts received" into one account, or split across accounts. */
function DepositForm({ eventId, count }: { eventId: string; count: GiftEnvelopeCount }) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const idempotency = useIdempotencyKey();
  const exponent = exponentFor(currencies.data, count.currency);
  const [splits, setSplits] = useState<Split[]>([{ account: '', amount: '' }]);
  const [error, setError] = useState<string | null>(null);
  const deposit = useMutation({
    mutationFn: (body: { account_id: string; amount: string }[]) =>
      giftApi.deposit(eventId, { currency: count.currency, splits: body }, idempotency.key),
    onSuccess: (next) => {
      idempotency.renew();
      queryClient.setQueryData(giftKeys.envelopes(eventId), next);
      afterGiftWrite(queryClient);
    },
  });
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    const body: { account_id: string; amount: string }[] = [];
    for (const [i, s] of splits.entries()) {
      if (!s.account) {
        setError(t('gifts.deposit.accountMissing', { n: i + 1 }));
        return;
      }
      // One account: the whole counted cash.
      const raw = splits.length === 1 && !s.amount.trim() ? count.counted.amount : s.amount;
      const r = readAmount(raw, formatLocale, count.currency, exponent, t);
      if (!r.ok) {
        setError(r.message);
        return;
      }
      body.push({ account_id: s.account, amount: r.value });
    }
    setError(null);
    deposit.mutate(body);
  };
  return (
    <form onSubmit={submit} className="space-y-4 border-t border-line pt-4" noValidate>
      <h3 className="font-semibold text-fg">{t('gifts.deposit.title')}</h3>
      <p className="text-sm text-fg-muted">{t('gifts.deposit.help')}</p>
      <FormAlert message={error ?? (deposit.isError ? giftErrorMessage(deposit.error, t) : null)} />
      {splits.map((s, i) => (
        <div key={i} className="grid gap-3 sm:grid-cols-[2fr_1fr_auto] sm:items-end">
          <AccountSelect
            currency={count.currency}
            value={s.account}
            optional={false}
            label={t('gifts.deposit.account', { n: i + 1 })}
            onChange={(account) => {
              setSplits((prev) => prev.map((x, j) => (j === i ? { ...x, account } : x)));
            }}
          />
          <MoneyField
            label={t('gifts.deposit.amount', { n: i + 1 })}
            currency={count.currency}
            optional={splits.length === 1}
            help={splits.length === 1 ? t('gifts.deposit.wholeHelp') : undefined}
            value={s.amount}
            onChange={(e) => {
              const amount = e.target.value;
              setSplits((prev) => prev.map((x, j) => (j === i ? { ...x, amount } : x)));
            }}
          />
          {splits.length > 1 ? (
            <Button
              variant="ghost"
              onClick={() => {
                setSplits((prev) => prev.filter((_, j) => j !== i));
              }}
            >
              <Icon name="trash" className="size-4" />
              <span className="sr-only">{t('gifts.deposit.remove', { n: i + 1 })}</span>
            </Button>
          ) : null}
        </div>
      ))}
      <div className="flex flex-wrap gap-2">
        {splits.length < 10 ? (
          <Button
            variant="secondary"
            onClick={() => {
              setSplits((prev) => [...prev, { account: '', amount: '' }]);
            }}
          >
            {t('gifts.deposit.split')}
          </Button>
        ) : null}
        <Button type="submit" loading={deposit.isPending}>
          {t('gifts.deposit.save')}
        </Button>
      </div>
    </form>
  );
}

/**
 * Envelope counting mode (spec §3.4 C): full-screen and keyboard-first.
 * Type the family (autocomplete; a new name creates a card on the fly),
 * Enter, the amount, Enter: saved, and the next envelope starts with the
 * family field focused. The running total and count stay at the top. Then
 * count the cash, see any difference and optionally deposit it.
 */
export function EnvelopePage() {
  const { t } = useI18n();
  useDocumentTitle(t('gifts.envelopes.documentTitle'));
  const { eventId = '' } = useParams();
  const session = useEnvelopes(eventId);
  const register = useRegister(session.data?.event.register_id ?? '');
  const [countChanged, setCountChanged] = useState(false);
  if (!session.isSuccess) {
    return (
      <div className="mx-auto max-w-4xl">
        <PageHeader title={t('gifts.envelopes.documentTitle')} />
        <QueryProblem
          isPending={session.isPending}
          error={session.error}
          retrying={session.isFetching}
          onRetry={() => {
            void session.refetch();
          }}
          loadingLabel={t('gifts.envelopes.loading')}
          errorTitle={t('gifts.envelopes.error')}
          notFoundTitle={t('gifts.event.notFound')}
        />
      </div>
    );
  }
  const data = session.data;
  const defaultCurrency = register.data?.default_currency ?? data.totals[0]?.currency ?? 'INR';
  return (
    <div className="mx-auto max-w-4xl space-y-6">
      <p>
        <TextLink to={giftEventPath(data.event.id)}>
          <Icon name="arrow-left" className="me-1 inline size-4" />
          {t('gifts.envelopes.back')}
        </TextLink>
      </p>
      <PageHeader title={t('gifts.envelopes.title', { event: data.event.title })} />
      <RunningTotals totals={data.totals} count={data.count} />
      {register.isSuccess ? (
        <EntryForm session={data} defaultCurrency={defaultCurrency} />
      ) : (
        // The register (its currency and families) is needed to enter envelopes.
        <Card title={t('gifts.envelopes.entryTitle')}>
          <QueryProblem
            isPending={register.isPending}
            error={register.error}
            retrying={register.isFetching}
            onRetry={() => {
              void register.refetch();
            }}
            loadingLabel={t('gifts.loading')}
            errorTitle={t('gifts.envelopes.registerError')}
            notFoundTitle={t('gifts.envelopes.registerNotFound')}
          />
        </Card>
      )}
      <FinishCard
        key={data.counts.map((c) => c.version).join('-')}
        session={data}
        defaultCurrency={defaultCurrency}
        countChanged={countChanged}
        onCountChanged={setCountChanged}
      />
      <Card title={t('gifts.envelopes.entries')} description={t('gifts.envelopes.entriesHelp')}>
        {data.entries.length === 0 ? (
          <p className="text-fg-muted">{t('gifts.envelopes.noEntries')}</p>
        ) : (
          <ul className="divide-y divide-line">
            {data.entries.map((gift) => (
              <GiftRow key={gift.id} gift={gift} showEvent={false} />
            ))}
          </ul>
        )}
      </Card>
    </div>
  );
}
