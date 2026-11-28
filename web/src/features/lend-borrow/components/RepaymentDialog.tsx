import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { currencyOptions, exponentFor, useCurrencies } from '@/shared/currency/api';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { isLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useI18n } from '@/shared/i18n/I18nContext';
import { lendBorrowApi } from '../api';
import type { IouDetail, IouRepaymentInput } from '../types';
import { useIouAction } from '../useRecordAction';
import { AccountField } from './AccountField';
import { usePersonName } from '../usePersonName';

const METHOD_MAX = 60;

interface Errors {
  amount?: string | undefined;
  paidOn?: string | undefined;
  originalAmount?: string | undefined;
  originalCurrency?: string | undefined;
}

/**
 * Record repayment (spec §2.4 C). The lender's record is confirmed at once;
 * the borrower's waits for the lender. A repayment in another currency keeps
 * the amount actually paid, and the rate is derived and shown.
 */
export function RepaymentDialog({
  iou,
  open,
  onOpenChange,
}: {
  iou: IouDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const name = usePersonName();
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('lendBorrow.repay.title')}
      description={
        iou.visibility === 'private'
          ? t('lendBorrow.repay.descriptionPrivate')
          : iou.my_role === 'lender'
            ? t('lendBorrow.repay.descriptionLender', { name: name(iou.person) })
            : t('lendBorrow.repay.descriptionBorrower', { name: name(iou.person) })
      }
    >
      {open ? (
        <RepaymentForm
          iou={iou}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      ) : null}
    </Dialog>
  );
}

function RepaymentForm({ iou, onDone }: { iou: IouDetail; onDone: () => void }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const idempotency = useIdempotencyKey();
  const today = todayInTimeZone(user.timezone);
  const [amount, setAmount] = useState('');
  const [paidOn, setPaidOn] = useState(today);
  const [method, setMethod] = useState('');
  const [foreign, setForeign] = useState(false);
  const [originalAmount, setOriginalAmount] = useState('');
  const [originalCurrency, setOriginalCurrency] = useState('');
  const [accountId, setAccountId] = useState('');
  const [errors, setErrors] = useState<Errors>({});
  const action = useIouAction(
    iou.id,
    (body: IouRepaymentInput) => lendBorrowApi.recordRepayment(iou.id, body, idempotency.key),
    iou.my_role === 'lender' || iou.visibility === 'private'
      ? 'lendBorrow.repay.doneConfirmed'
      : 'lendBorrow.repay.doneReported',
    () => {
      idempotency.renew();
      onDone();
    },
  );

  const read = (value: string, currency: string) =>
    normalizeDecimalInput(value, formatLocale, {
      exponent: exponentFor(currencies.data, currency),
    });

  const submit = () => {
    const next: Errors = {};
    const exact = read(amount, iou.currency);
    if (!exact.ok) {
      next.amount = decimalIssueMessage(
        exact.issue,
        t,
        iou.currency,
        exponentFor(currencies.data, iou.currency),
      );
    }
    if (!paidOn || !isLocalDate(paidOn)) next.paidOn = t('validation.dateInvalid');
    else if (paidOn > today) next.paidOn = t('lendBorrow.repay.notFuture');
    else if (paidOn < iou.given_on) next.paidOn = t('lendBorrow.errors.date_before_given');
    let original: string | null = null;
    if (foreign) {
      if (!originalCurrency) next.originalCurrency = t('lendBorrow.form.currencyRequired');
      else if (originalCurrency === iou.currency) {
        next.originalCurrency = t('lendBorrow.repay.sameCurrency');
      } else {
        const paid = read(originalAmount, originalCurrency);
        if (paid.ok) original = paid.value;
        else {
          next.originalAmount = decimalIssueMessage(
            paid.issue,
            t,
            originalCurrency,
            exponentFor(currencies.data, originalCurrency),
          );
        }
      }
    }
    setErrors(next);
    if (Object.values(next).some(Boolean) || !exact.ok) return;
    action.run({
      amount: exact.value,
      paid_on: paidOn,
      ...(method.trim() ? { method_label: method.trim() } : {}),
      ...(foreign && original
        ? { original_amount: original, original_currency: originalCurrency }
        : {}),
      ...(accountId ? { account_id: accountId } : {}),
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
      <FormAlert message={action.error} />
      <MoneyField
        label={t('lendBorrow.repay.amount')}
        currency={iou.currency}
        help={t('lendBorrow.repay.amountHelp')}
        value={amount}
        error={errors.amount}
        onChange={(event) => {
          setAmount(event.target.value);
        }}
      />
      <TextField
        label={t('lendBorrow.repay.paidOn')}
        type="date"
        min={iou.given_on}
        max={today}
        value={paidOn}
        error={errors.paidOn}
        onChange={(event) => {
          setPaidOn(event.target.value);
        }}
      />
      <TextField
        label={t('lendBorrow.repay.method')}
        optional
        help={t('lendBorrow.repay.methodHelp')}
        maxLength={METHOD_MAX}
        value={method}
        onChange={(event) => {
          setMethod(event.target.value);
        }}
      />
      <Checkbox
        label={t('lendBorrow.repay.foreign')}
        description={t('lendBorrow.repay.foreignHelp')}
        checked={foreign}
        onChange={(event) => {
          setForeign(event.target.checked);
        }}
      />
      {foreign ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <MoneyField
            label={t('lendBorrow.repay.originalAmount')}
            currency={originalCurrency || null}
            value={originalAmount}
            error={errors.originalAmount}
            onChange={(event) => {
              setOriginalAmount(event.target.value);
            }}
          />
          <Select
            label={t('lendBorrow.repay.originalCurrency')}
            placeholder={t('lendBorrow.form.choose')}
            options={currencyOptions(currencies.data, formatLocale).filter(
              (option) => option.value !== iou.currency,
            )}
            value={originalCurrency}
            error={errors.originalCurrency}
            onChange={(event) => {
              setOriginalCurrency(event.target.value);
            }}
          />
        </div>
      ) : null}
      <AccountField
        currency={iou.currency}
        otherCurrency={foreign && originalCurrency ? originalCurrency : undefined}
        value={accountId}
        label={
          iou.my_role === 'lender'
            ? t('lendBorrow.repay.accountIn')
            : t('lendBorrow.repay.accountOut')
        }
        onChange={setAccountId}
      />
      <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <Button variant="secondary" disabled={action.pending} onClick={onDone}>
          {t('common.cancel')}
        </Button>
        <Button type="submit" loading={action.pending}>
          {t('lendBorrow.repay.submit')}
        </Button>
      </div>
    </form>
  );
}
