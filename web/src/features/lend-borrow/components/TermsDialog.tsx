import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { isLocalDate } from '@/shared/formatting/dates';
import { compareDecimal, decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { lendBorrowApi } from '../api';
import { basisPointsToPercent, percentToBasisPoints } from '../interest';
import type { IouDetail, IouPatch, IouProposalInput } from '../types';
import { useIouAction } from '../useRecordAction';
import { PERSON_NAME_MAX } from '../person';

export type TermsMode = 'edit' | 'propose';

const TERMS_MAX = 1000;
const MESSAGE_MAX = 500;

interface Errors {
  amount?: string | undefined;
  givenOn?: string | undefined;
  promiseDate?: string | undefined;
  interest?: string | undefined;
  name?: string | undefined;
  form?: string | undefined;
}

/**
 * Edit the terms directly (private records, or shared ones before they are
 * confirmed) or suggest a change to a confirmed shared loan, which the other
 * person accepts or rejects. Only the fields that change are sent.
 */
export function TermsDialog({
  iou,
  mode,
  open,
  onOpenChange,
}: {
  iou: IouDetail;
  mode: TermsMode;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={mode === 'edit' ? t('lendBorrow.terms.editTitle') : t('lendBorrow.terms.proposeTitle')}
      description={
        mode === 'edit' ? t('lendBorrow.terms.editBody') : t('lendBorrow.terms.proposeBody')
      }
      size="lg"
    >
      {open ? (
        <TermsForm
          iou={iou}
          mode={mode}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      ) : null}
    </Dialog>
  );
}

function TermsForm({ iou, mode, onDone }: { iou: IouDetail; mode: TermsMode; onDone: () => void }) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const exponent = exponentFor(currencies.data, iou.currency);
  const [amount, setAmount] = useState(decimalToInput(iou.principal.amount, formatLocale));
  const [givenOn, setGivenOn] = useState(iou.given_on);
  const [promiseDate, setPromiseDate] = useState(iou.promise_date ?? '');
  const [interest, setInterest] = useState(
    iou.interest_rate_bp === undefined ? '' : basisPointsToPercent(iou.interest_rate_bp),
  );
  const [terms, setTerms] = useState(iou.shared_terms ?? '');
  const [name, setName] = useState(iou.person.name ?? '');
  const [message, setMessage] = useState('');
  const [errors, setErrors] = useState<Errors>({});
  const editName =
    mode === 'edit' && !iou.person.on_montra && !iou.person.user_id && !iou.person.deleted;
  const shared = iou.visibility === 'shared';

  const action = useIouAction(
    iou.id,
    (body: IouPatch | IouProposalInput) =>
      mode === 'edit'
        ? lendBorrowApi.updateIou(iou.id, body as IouPatch)
        : lendBorrowApi.propose(iou.id, body as IouProposalInput),
    mode === 'edit' ? 'lendBorrow.terms.doneEdit' : 'lendBorrow.terms.donePropose',
    onDone,
  );

  const submit = () => {
    const next: Errors = {};
    const exact = normalizeDecimalInput(amount, formatLocale, { exponent });
    if (!exact.ok) next.amount = decimalIssueMessage(exact.issue, t, iou.currency, exponent);
    if (!givenOn || !isLocalDate(givenOn)) next.givenOn = t('validation.dateInvalid');
    if (promiseDate && !isLocalDate(promiseDate)) next.promiseDate = t('validation.dateInvalid');
    else if (promiseDate && promiseDate < givenOn) {
      next.promiseDate = t('lendBorrow.form.promiseBeforeGiven');
    }
    const rate = interest.trim() ? percentToBasisPoints(interest) : null;
    if (interest.trim() && rate === null) next.interest = t('lendBorrow.form.interestInvalid');
    if (editName && !name.trim()) next.name = t('lendBorrow.form.nameRequired');
    if (Object.values(next).some(Boolean) || !exact.ok) {
      setErrors(next);
      return;
    }
    const changes: Omit<IouPatch, 'version'> = {
      ...(compareDecimal(exact.value, iou.principal.amount) !== 0 ? { amount: exact.value } : {}),
      ...(givenOn !== iou.given_on ? { given_on: givenOn } : {}),
      ...(promiseDate && promiseDate !== iou.promise_date ? { promise_date: promiseDate } : {}),
      ...(!promiseDate && iou.promise_date ? { clear_promise_date: true } : {}),
      ...(rate !== null && rate !== iou.interest_rate_bp ? { interest_rate_bp: rate } : {}),
      ...(rate === null && iou.interest_rate_bp !== undefined ? { clear_interest: true } : {}),
      ...(shared && terms.trim() !== (iou.shared_terms ?? '')
        ? { shared_terms: terms.trim() }
        : {}),
      ...(editName && name.trim() !== iou.person.name ? { counterpart_name: name.trim() } : {}),
    };
    if (Object.keys(changes).length === 0) {
      setErrors({ form: t('lendBorrow.terms.nothingChanged') });
      return;
    }
    setErrors({});
    action.run({
      version: iou.version,
      ...changes,
      ...(mode === 'propose' && message.trim() ? { message: message.trim() } : {}),
    });
  };

  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      <FormAlert message={errors.form ?? action.error} />
      {editName ? (
        <TextField
          label={t('lendBorrow.form.name')}
          maxLength={PERSON_NAME_MAX}
          value={name}
          error={errors.name}
          onChange={(event) => {
            setName(event.target.value);
          }}
        />
      ) : null}
      <div className="grid gap-4 sm:grid-cols-2">
        <MoneyField
          label={t('lendBorrow.form.amount')}
          currency={iou.currency}
          value={amount}
          error={errors.amount}
          onChange={(event) => {
            setAmount(event.target.value);
          }}
        />
        <TextField
          label={t('lendBorrow.form.givenOn')}
          type="date"
          value={givenOn}
          error={errors.givenOn}
          onChange={(event) => {
            setGivenOn(event.target.value);
          }}
        />
        <TextField
          label={t('lendBorrow.form.promiseDate')}
          type="date"
          optional
          help={t('lendBorrow.terms.clearHelp')}
          value={promiseDate}
          error={errors.promiseDate}
          onChange={(event) => {
            setPromiseDate(event.target.value);
          }}
        />
        <TextField
          label={t('lendBorrow.form.interest')}
          inputMode="decimal"
          optional
          help={t('lendBorrow.terms.interestHelp')}
          value={interest}
          error={errors.interest}
          onChange={(event) => {
            setInterest(event.target.value);
          }}
        />
      </div>
      {shared ? (
        <TextArea
          label={t('lendBorrow.form.sharedTerms')}
          optional
          help={t('lendBorrow.form.sharedTermsHelp')}
          maxLength={TERMS_MAX}
          value={terms}
          onChange={(event) => {
            setTerms(event.target.value);
          }}
        />
      ) : null}
      {mode === 'propose' ? (
        <TextArea
          label={t('lendBorrow.terms.message')}
          optional
          help={t('lendBorrow.terms.messageHelp')}
          maxLength={MESSAGE_MAX}
          value={message}
          onChange={(event) => {
            setMessage(event.target.value);
          }}
        />
      ) : null}
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" disabled={action.pending} onClick={onDone}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={action.pending}>
          {mode === 'edit' ? t('lendBorrow.terms.save') : t('lendBorrow.terms.send')}
        </Button>
      </div>
    </form>
  );
}
