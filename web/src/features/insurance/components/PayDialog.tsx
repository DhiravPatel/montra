import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useAccounts } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput } from '@/shared/formatting/decimal';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { insuranceApi, usePremiumCandidates } from '../api';
import { insuranceErrorMessage, insuranceFieldErrors } from '../errors';
import { cleanDecimal } from '../form';
import { usePolicyAction } from '../usePolicyAction';
import type { PolicyDetail, PremiumDue, PremiumPayInput } from '../types';

type Way = 'link' | 'record';

/**
 * Pay one premium (R2): link the transaction that paid it (posted expenses
 * near the due date, exact amounts first; a transaction pays one premium
 * only), or record the expense now, prefilled from the due row. Paying
 * advances the next due date; the transaction itself never changes.
 */
export function PayDialog({
  detail,
  due,
  today,
  onOpenChange,
}: {
  detail: PolicyDetail;
  due: PremiumDue;
  today: string;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const policy = detail.policy;
  const idempotency = useIdempotencyKey();
  const candidates = usePremiumCandidates(policy.id, due.due_on, true);
  const accounts = useAccounts();
  const [way, setWay] = useState<Way>('link');
  const [transactionId, setTransactionId] = useState('');
  const eligible = (accounts.data ?? []).filter(
    (account) => account.status !== 'closed' && account.currency === policy.currency,
  );
  const [accountId, setAccountId] = useState('');
  const [paidOn, setPaidOn] = useState(today);
  const [amount, setAmount] = useState(decimalToInput(due.amount.amount, formatLocale));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const pay = usePolicyAction(policy.id, (body: PremiumPayInput) =>
    insuranceApi.pay(policy.id, body, idempotency.key),
  );
  const chosenAccount = accountId || eligible[0]?.id || '';
  const submit = (event: { preventDefault: () => void }) => {
    event.preventDefault();
    setErrors({});
    setFormError(null);
    if (way === 'link' && !transactionId) {
      setErrors({ transaction_id: t('insurance.pay.chooseTransaction') });
      return;
    }
    if (way === 'record' && !chosenAccount) {
      setErrors({ expense_account_id: t('insurance.pay.chooseAccount') });
      return;
    }
    const body: PremiumPayInput =
      way === 'link'
        ? { due_on: due.due_on, transaction_id: transactionId }
        : {
            due_on: due.due_on,
            expense: {
              account_id: chosenAccount,
              paid_on: paidOn,
              ...(cleanDecimal(amount) ? { amount: cleanDecimal(amount) } : {}),
            },
          };
    pay.mutate(body, {
      onSuccess: () => {
        idempotency.renew();
        onOpenChange(false);
      },
      onError: (error) => {
        setErrors(insuranceFieldErrors(error, t));
        setFormError(insuranceErrorMessage(error, t, formatLocale));
      },
    });
  };
  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      title={t('insurance.pay.title', { date: formatLocalDate(due.due_on, formatLocale) })}
      description={
        <>
          {t('insurance.pay.description')} <MoneyText money={due.amount} />
        </>
      }
      busy={pay.isPending}
    >
      <form noValidate onSubmit={submit} className="space-y-4">
        <FormAlert message={formError} />
        <RadioGroup
          legend={t('insurance.pay.how')}
          value={way}
          onChange={setWay}
          options={[
            { value: 'link', label: t('insurance.pay.link') },
            { value: 'record', label: t('insurance.pay.record') },
          ]}
        />
        {way === 'link' ? (
          candidates.isPending ? (
            <p className="text-sm text-fg-muted">{t('insurance.pay.loadingCandidates')}</p>
          ) : (candidates.data ?? []).length === 0 ? (
            <p className="text-sm text-fg-muted">{t('insurance.pay.noCandidates')}</p>
          ) : (
            <RadioGroup
              legend={t('insurance.pay.candidates')}
              variant="cards"
              value={transactionId}
              error={errors.transaction_id}
              onChange={setTransactionId}
              options={(candidates.data ?? []).map((candidate) => ({
                value: candidate.transaction_id,
                label: `${formatLocalDate(candidate.local_date, formatLocale)} · ${candidate.account_name}`,
                description: (
                  <>
                    <MoneyText money={candidate.amount} />
                    {candidate.description || candidate.merchant_name
                      ? ` · ${candidate.description ?? candidate.merchant_name ?? ''}`
                      : ''}
                    {candidate.exact_amount ? ` · ${t('insurance.pay.exact')}` : ''}
                  </>
                ),
              }))}
            />
          )
        ) : (
          <>
            <Select
              label={t('insurance.pay.account')}
              value={chosenAccount}
              error={errors.expense_account_id}
              onChange={(event) => {
                setAccountId(event.target.value);
              }}
              options={
                eligible.length === 0
                  ? [
                      {
                        value: '',
                        label: t('insurance.pay.noAccount', { currency: policy.currency }),
                      },
                    ]
                  : eligible.map((account) => ({ value: account.id, label: account.name }))
              }
            />
            <TextField
              type="date"
              label={t('insurance.pay.paidOn')}
              value={paidOn}
              max={today}
              error={errors.expense_paid_on}
              onChange={(event) => {
                setPaidOn(event.target.value);
              }}
            />
            <MoneyField
              label={t('insurance.pay.amount')}
              currency={policy.currency}
              value={amount}
              error={errors.expense_amount}
              onChange={(event) => {
                setAmount(event.target.value);
              }}
            />
            <p className="text-sm text-fg-muted">{t('insurance.pay.recordHelp')}</p>
          </>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            type="button"
            variant="secondary"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('insurance.cancel')}
          </Button>
          <Button type="submit" loading={pay.isPending}>
            {way === 'link' ? t('insurance.pay.linkSave') : t('insurance.pay.recordSave')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
