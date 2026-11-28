import { useState } from 'react';
import { FamilyCombobox } from '@/features/gift-register/components/FamilyCombobox';
import { type FamilyChoice, NO_FAMILY } from '@/features/gift-register/familyChoice';
import { isApiError } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import {
  giftFamilyPath,
  itemLoanPath,
  ownedItemClaimPath,
  ownedItemEditPath,
  paths,
  transactionPath,
} from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { TransactionPickerDialog } from '@/shared/finance/components/TransactionPickerDialog';
import { accountGroups } from '@/shared/finance/options';
import { useAccounts, writableAccounts } from '@/shared/finance/reference';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { ownedApi, useOwnedGift } from '../api';
import { ownedFieldMessage } from '../errors';
import { claimKindLabel, END_KINDS, endKindLabel, isEnded } from '../labels';
import type {
  OwnedDisposal,
  OwnedEndGift,
  OwnedEndInput,
  OwnedEndKind,
  OwnedItemDetail,
  OwnedLoanLink,
} from '../types';
import { DialogButtons } from './DialogButtons';
import { useItemAction } from './useItemAction';

type IncomeMode = 'none' | 'create' | 'link';
type Errors = Partial<
  Record<'on' | 'salePrice' | 'account' | 'link' | 'family' | 'giftValue' | 'giftNote', string>
>;

/** Where the API reports a problem with the gift part of the request. */
const giftFields: Readonly<Record<string, keyof Errors>> = {
  'body.record_gift.family_id': 'family',
  'body.record_gift.family_name': 'family',
  'body.record_gift.estimated_value': 'giftValue',
  'body.record_gift.currency': 'giftValue',
  'body.record_gift.amount': 'giftValue',
  'body.record_gift.note': 'giftNote',
};

const loanStatusLabel: Readonly<Record<OwnedLoanLink['status'], MessageKey>> = {
  lent: 'thingsIOwn.loan.status.lent',
  returned: 'thingsIOwn.loan.status.returned',
  closed_with_note: 'thingsIOwn.loan.status.closed_with_note',
  given_away: 'thingsIOwn.loan.status.given_away',
};

function EndDialog({ item, onClose }: { item: OwnedItemDetail; onClose: () => void }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const accounts = useAccounts();
  const idempotency = useIdempotencyKey();
  const today = todayInTimeZone(user.timezone);
  const currency = item.price.currency;
  const exponent = exponentFor(currencies.data, currency);
  const [kind, setKind] = useState<OwnedEndKind>('sold');
  const [on, setOn] = useState(today);
  const [salePrice, setSalePrice] = useState('');
  const [buyer, setBuyer] = useState('');
  const [incomeMode, setIncomeMode] = useState<IncomeMode>('none');
  const [accountId, setAccountId] = useState('');
  const [linked, setLinked] = useState('');
  const [picking, setPicking] = useState(false);
  const [notes, setNotes] = useState('');
  const [claimId, setClaimId] = useState('');
  const [recordGift, setRecordGift] = useState(false);
  const [family, setFamily] = useState<FamilyChoice>(NO_FAMILY);
  // The estimate starts from what the item cost (in its currency).
  const [giftValue, setGiftValue] = useState(item.price.amount_minor > 0 ? item.price.amount : '');
  const [giftNote, setGiftNote] = useState('');
  const [errors, setErrors] = useState<Errors>({});
  const choices = writableAccounts(accounts.data).filter(
    (account) => account.currency === currency,
  );
  const action = useItemAction(
    item.id,
    (body: OwnedEndInput) => ownedApi.end(item.id, body, idempotency.key),
    'thingsIOwn.end.done',
    () => {
      idempotency.renew();
      onClose();
    },
    (failure) => {
      if (!isApiError(failure)) return;
      const next: Errors = {};
      for (const detail of failure.details) {
        const field = detail.field ? giftFields[detail.field] : undefined;
        if (field) next[field] ??= ownedFieldMessage(detail, t);
      }
      if (Object.keys(next).length > 0) setErrors((current) => ({ ...current, ...next }));
    },
  );

  const submit = () => {
    const next: Errors = {};
    if (!isLocalDate(on)) next.on = t('validation.dateInvalid');
    else if (on > today) next.on = t('thingsIOwn.end.future');
    let price = '';
    if (kind === 'sold') {
      const parsed = normalizeDecimalInput(salePrice, formatLocale, { exponent, allowZero: true });
      if (parsed.ok) price = parsed.value;
      else next.salePrice = decimalIssueMessage(parsed.issue, t, currency, exponent);
      if (incomeMode === 'create' && !accountId)
        next.account = t('thingsIOwn.service.accountRequired');
      if (incomeMode === 'link' && !linked) next.link = t('thingsIOwn.service.linkRequired');
    }
    let gift: OwnedEndGift | null = null;
    if (kind === 'given_away' && recordGift) {
      if (!family.name.trim()) next.family = t('thingsIOwn.end.gift.familyRequired');
      const parsed = normalizeDecimalInput(giftValue, formatLocale, { exponent });
      if (!parsed.ok) next.giftValue = decimalIssueMessage(parsed.issue, t, currency, exponent);
      if (parsed.ok && family.name.trim()) {
        gift = {
          ...(family.id ? { family_id: family.id } : { family_name: family.name.trim() }),
          estimated_value: parsed.value,
          currency,
          ...(giftNote.trim() ? { note: giftNote.trim() } : {}),
        };
      }
    }
    setErrors(next);
    if (Object.values(next).some(Boolean)) return;
    action.run({
      version: item.version,
      kind,
      on,
      ...(notes.trim() ? { notes: notes.trim() } : {}),
      ...(kind === 'sold'
        ? {
            sale_price: price,
            sale_currency: currency,
            ...(buyer.trim() ? { buyer_label: buyer.trim() } : {}),
            ...(incomeMode === 'create' ? { create_income: { account_id: accountId } } : {}),
            ...(incomeMode === 'link' ? { income_transaction_id: linked } : {}),
          }
        : {}),
      ...((kind === 'lost' || kind === 'stolen' || kind === 'discarded') && claimId
        ? { insurance_claim_id: claimId }
        : {}),
      ...(gift ? { record_gift: gift } : {}),
    });
  };

  return (
    <Dialog
      open
      size="lg"
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      busy={action.pending}
      title={t('thingsIOwn.end.title')}
      description={t('thingsIOwn.end.help')}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={action.error} />
        <RadioGroup
          legend={t('thingsIOwn.end.kind')}
          value={kind}
          onChange={setKind}
          options={END_KINDS.map((value) => ({ value, label: t(endKindLabel[value]) }))}
        />
        <TextField
          label={t('thingsIOwn.end.on')}
          type="date"
          max={today}
          value={on}
          error={errors.on}
          onChange={(event) => {
            setOn(event.target.value);
          }}
        />
        {kind === 'sold' ? (
          <>
            <div className="grid gap-4 sm:grid-cols-2">
              <MoneyField
                label={t('thingsIOwn.end.salePrice')}
                currency={currency}
                help={t('thingsIOwn.end.salePriceHelp')}
                value={salePrice}
                error={errors.salePrice}
                onChange={(event) => {
                  setSalePrice(event.target.value);
                }}
              />
              <TextField
                label={t('thingsIOwn.end.buyer')}
                optional
                maxLength={80}
                autoComplete="off"
                help={t('thingsIOwn.end.buyerHelp')}
                value={buyer}
                onChange={(event) => {
                  setBuyer(event.target.value);
                }}
              />
            </div>
            <RadioGroup<IncomeMode>
              legend={t('thingsIOwn.end.income')}
              variant="cards"
              value={incomeMode}
              onChange={setIncomeMode}
              options={[
                { value: 'none', label: t('thingsIOwn.end.incomeNone') },
                {
                  value: 'create',
                  label: t('thingsIOwn.end.incomeCreate'),
                  description: t('thingsIOwn.end.incomeCreateHelp'),
                },
                { value: 'link', label: t('thingsIOwn.end.incomeLink') },
              ]}
            />
            {incomeMode === 'create' ? (
              choices.length === 0 ? (
                <p className="text-sm text-fg-muted">
                  {t('thingsIOwn.service.noAccount', { currency })}
                </p>
              ) : (
                <Select
                  label={t('thingsIOwn.end.account')}
                  placeholder={t('thingsIOwn.service.accountChoose')}
                  groups={accountGroups(choices, t)}
                  value={accountId}
                  error={errors.account}
                  onChange={(event) => {
                    setAccountId(event.target.value);
                  }}
                />
              )
            ) : null}
            {incomeMode === 'link' ? (
              <div className="space-y-2">
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => {
                    setPicking(true);
                  }}
                >
                  <Icon name="link" className="size-4" />
                  {linked ? t('thingsIOwn.service.linkChange') : t('thingsIOwn.end.linkChoose')}
                </Button>
                {linked ? (
                  <p className="text-sm text-fg">{t('thingsIOwn.service.linkChosen')}</p>
                ) : null}
                {errors.link ? (
                  <p role="alert" className="text-sm text-danger">
                    {errors.link}
                  </p>
                ) : null}
              </div>
            ) : null}
          </>
        ) : null}
        {(kind === 'lost' || kind === 'stolen' || kind === 'discarded') &&
        item.claims.length > 0 ? (
          <Select
            label={t('thingsIOwn.end.claim')}
            optional
            placeholder={t('common.none')}
            options={item.claims.map((claim) => ({
              value: claim.id,
              label: t('thingsIOwn.end.claimOption', {
                kind: t(claimKindLabel[claim.kind]),
                date: formatLocalDate(claim.opened_on, formatLocale),
              }),
            }))}
            value={claimId}
            onChange={(event) => {
              setClaimId(event.target.value);
            }}
          />
        ) : null}
        {kind === 'given_away' ? (
          <fieldset className="space-y-4 rounded-lg bg-surface-muted p-4">
            <legend className="float-start w-full text-sm font-bold text-fg [&+*]:clear-both">
              {t('thingsIOwn.end.gift.legend')}
            </legend>
            <Checkbox
              label={t('thingsIOwn.end.gift.record')}
              description={t('thingsIOwn.end.gift.recordHelp')}
              checked={recordGift}
              onChange={(event) => {
                setRecordGift(event.target.checked);
              }}
            />
            {recordGift ? (
              <>
                <FamilyCombobox
                  register=""
                  label={t('thingsIOwn.end.gift.family')}
                  help={t('thingsIOwn.end.gift.familyHelp')}
                  value={family}
                  onChange={setFamily}
                  error={errors.family}
                />
                <MoneyField
                  label={t('thingsIOwn.end.gift.value')}
                  currency={currency}
                  help={t('thingsIOwn.end.gift.valueHelp')}
                  value={giftValue}
                  error={errors.giftValue}
                  onChange={(event) => {
                    setGiftValue(event.target.value);
                  }}
                />
                <TextField
                  label={t('thingsIOwn.end.gift.note')}
                  optional
                  maxLength={500}
                  autoComplete="off"
                  value={giftNote}
                  error={errors.giftNote}
                  onChange={(event) => {
                    setGiftNote(event.target.value);
                  }}
                />
              </>
            ) : null}
          </fieldset>
        ) : null}
        <TextArea
          label={t('thingsIOwn.end.notes')}
          optional
          maxLength={1000}
          value={notes}
          onChange={(event) => {
            setNotes(event.target.value);
          }}
        />
        <p className="text-sm text-fg-muted">{t('thingsIOwn.end.final')}</p>
        <DialogButtons
          pending={action.pending}
          onCancel={onClose}
          submitLabel={t('thingsIOwn.end.submit')}
        />
      </form>
      <TransactionPickerDialog
        open={picking}
        onOpenChange={setPicking}
        title={t('thingsIOwn.end.linkTitle')}
        search={{ types: ['income'] }}
        confirmLabel={t('thingsIOwn.service.linkConfirm')}
        onConfirm={(transactionId) => {
          setLinked(transactionId);
          setPicking(false);
        }}
      />
    </Dialog>
  );
}

/** The gift given an item was recorded as, linked to its family in the Gift register. */
function RecordedGift({ disposal }: { disposal: OwnedDisposal }) {
  const { t } = useI18n();
  const gift = useOwnedGift(disposal.gift_id);
  if (!gift.data) {
    return <TextLink to={paths.gifts}>{t('thingsIOwn.end.gift.open')}</TextLink>;
  }
  return (
    <span className="block space-y-1">
      <TextLink to={giftFamilyPath(gift.data.family.id)}>
        {t('thingsIOwn.end.gift.recordedTo', { family: gift.data.family.name })}
      </TextLink>
      <span className="block text-sm text-fg-muted">
        <MoneyText money={gift.data.amount} /> ({t('thingsIOwn.end.gift.estimated')})
      </span>
    </span>
  );
}

/** How the item's life ended (kept for history). */
export function DisposalCard({ item }: { item: OwnedItemDetail }) {
  const { t, formatLocale } = useI18n();
  const disposal = item.disposal;
  if (!disposal) return null;
  return (
    <Card title={t('thingsIOwn.end.cardTitle')}>
      <Facts>
        <Fact label={t('thingsIOwn.end.kind')}>{t(endKindLabel[disposal.kind])}</Fact>
        <Fact label={t('thingsIOwn.end.on')}>{formatLocalDate(disposal.on, formatLocale)}</Fact>
        {disposal.sale_price ? (
          <Fact label={t('thingsIOwn.end.salePrice')}>
            <MoneyText money={disposal.sale_price} />
          </Fact>
        ) : null}
        {disposal.buyer_label ? (
          <Fact label={t('thingsIOwn.end.buyer')}>{disposal.buyer_label}</Fact>
        ) : null}
        {disposal.income_transaction_id ? (
          <Fact label={t('thingsIOwn.end.income')}>
            <TextLink to={transactionPath(disposal.income_transaction_id)}>
              {t('thingsIOwn.end.openIncome')}
            </TextLink>
          </Fact>
        ) : null}
        {disposal.gift_id ? (
          <Fact label={t('thingsIOwn.end.gift.cardLabel')}>
            <RecordedGift disposal={disposal} />
          </Fact>
        ) : null}
        {disposal.item_loan_id ? (
          <Fact label={t('thingsIOwn.loan.title')}>
            <TextLink to={itemLoanPath(disposal.item_loan_id)}>
              {t('thingsIOwn.loan.open')}
            </TextLink>
          </Fact>
        ) : null}
        {disposal.notes ? (
          <Fact label={t('thingsIOwn.end.notes')}>
            <span className="whitespace-pre-line break-words">{disposal.notes}</span>
          </Fact>
        ) : null}
      </Facts>
    </Card>
  );
}

/** What can be done with the item now: edit, repair and back, claims, lending and its end of life. */
export function ManageCard({ item }: { item: OwnedItemDetail }) {
  const { t, formatLocale } = useI18n();
  const [ending, setEnding] = useState(false);
  const repair = useItemAction(
    item.id,
    () => ownedApi.repair(item.id, item.version),
    'thingsIOwn.manage.repairDone',
  );
  const back = useItemAction(
    item.id,
    () => ownedApi.back(item.id, item.version),
    'thingsIOwn.manage.backDone',
  );
  const ended = isEnded(item.status);
  const loan = item.loan;
  return (
    <Card title={t('thingsIOwn.manage.title')}>
      <div className="space-y-4">
        <FormAlert message={repair.error ?? back.error} />
        {loan ? (
          <div className="space-y-1 rounded-lg bg-surface-muted p-4 text-sm">
            <p className="font-semibold text-fg">
              {t('thingsIOwn.loan.title')}: {t(loanStatusLabel[loan.status])}
            </p>
            {loan.due_back_on && loan.status === 'lent' ? (
              <p className="text-fg-muted">
                {t('thingsIOwn.loan.dueBack', {
                  date: formatLocalDate(loan.due_back_on, formatLocale),
                })}
              </p>
            ) : null}
            {item.status === 'lent' ? (
              <p className="text-fg-muted">{t('thingsIOwn.loan.changesThere')}</p>
            ) : null}
            <TextLink to={itemLoanPath(loan.item_loan_id)}>{t('thingsIOwn.loan.open')}</TextLink>
          </div>
        ) : null}
        {ended ? (
          <p className="text-sm text-fg-muted">{t('thingsIOwn.manage.endedNote')}</p>
        ) : (
          <div className="flex flex-col gap-2">
            <ButtonLink to={ownedItemEditPath(item.id)} variant="secondary">
              <Icon name="pencil" className="size-4" />
              {t('thingsIOwn.manage.edit')}
            </ButtonLink>
            <ButtonLink to={ownedItemClaimPath(item.id)} variant="secondary">
              <Icon name="file-text" className="size-4" />
              {t('thingsIOwn.manage.claim')}
            </ButtonLink>
            {item.status === 'owned' ? (
              <Button
                variant="secondary"
                loading={repair.pending}
                onClick={() => {
                  repair.run(undefined);
                }}
              >
                <Icon name="wrench" className="size-4" />
                {t('thingsIOwn.manage.repair')}
              </Button>
            ) : null}
            {item.status === 'in_repair' ? (
              <Button
                variant="secondary"
                loading={back.pending}
                onClick={() => {
                  back.run(undefined);
                }}
              >
                <Icon name="check-circle" className="size-4" />
                {t('thingsIOwn.manage.back')}
              </Button>
            ) : null}
            {item.status !== 'lent' ? (
              <Button
                variant="secondary"
                onClick={() => {
                  setEnding(true);
                }}
              >
                <Icon name="archive" className="size-4" />
                {t('thingsIOwn.manage.end')}
              </Button>
            ) : null}
          </div>
        )}
      </div>
      {ending ? (
        <EndDialog
          item={item}
          onClose={() => {
            setEnding(false);
          }}
        />
      ) : null}
    </Card>
  );
}
