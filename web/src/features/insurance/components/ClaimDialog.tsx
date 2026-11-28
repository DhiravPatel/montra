import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { api } from '@/shared/api/client';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { apiData } from '@/shared/api/request';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput } from '@/shared/formatting/decimal';
import { formatLocalDate } from '@/shared/formatting/dates';
import { formatMoney } from '@/shared/formatting/money';
import { useI18n } from '@/shared/i18n/I18nContext';
import { insuranceApi } from '../api';
import { insuranceErrorMessage, insuranceFieldErrors } from '../errors';
import { cleanDecimal } from '../form';
import { insuranceKeys } from '../keys';
import { CLAIM_STATUSES, claimPaysOut, claimStatusLook } from '../labels';
import { usePolicyAction } from '../usePolicyAction';
import type { Claim, ClaimInput, ClaimPatch, ClaimStatus, PolicyDetail } from '../types';

/** The person's recent posted incomes in the policy's currency (a settlement's money). */
function useIncomes(currency: string, enabled: boolean) {
  return useQuery({
    queryKey: [...insuranceKeys.all, 'incomes', currency] as const,
    queryFn: ({ signal }) =>
      apiData(
        api.GET('/transactions', {
          params: { query: { type: ['income'], status: 'posted', limit: 50 } },
          signal,
        }),
      ),
    select: (list) => list.filter((tx) => tx.amount.currency === currency),
    enabled,
  });
}

/**
 * Log a claim or update one (R5): date, what for, amount claimed, status,
 * and once settled the amount settled and the income that received it.
 */
export function ClaimDialog({
  detail,
  claim,
  today,
  onOpenChange,
}: {
  detail: PolicyDetail;
  claim?: Claim;
  today: string;
  onOpenChange: (open: boolean) => void;
}) {
  const { t, formatLocale } = useI18n();
  const policy = detail.policy;
  const idempotency = useIdempotencyKey();
  const [date, setDate] = useState(claim?.claim_date ?? today);
  const [whatFor, setWhatFor] = useState(claim?.what_for ?? '');
  const [claimed, setClaimed] = useState(
    claim ? decimalToInput(claim.claimed.amount, formatLocale) : '',
  );
  const [status, setStatus] = useState<ClaimStatus>(claim?.status ?? 'filed');
  const [settled, setSettled] = useState(
    claim?.settled ? decimalToInput(claim.settled.amount, formatLocale) : '',
  );
  const [transactionId, setTransactionId] = useState(claim?.transaction?.id ?? '');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const paysOut = claimPaysOut(status);
  const incomes = useIncomes(policy.currency, paysOut);
  const save = usePolicyAction(policy.id, (fn: () => Promise<PolicyDetail>) => fn());
  const submit = (event: { preventDefault: () => void }) => {
    event.preventDefault();
    setFormError(null);
    const next: Record<string, string> = {};
    if (!whatFor.trim()) next.what_for = t('insurance.claim.whatForRequired');
    if (!cleanDecimal(claimed)) next.claimed = t('insurance.claim.claimedRequired');
    if (paysOut && !cleanDecimal(settled))
      next.settled = t('insurance.errors.settled_amount_required');
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    const run = () => {
      if (!claim) {
        const body: ClaimInput = {
          claim_date: date,
          what_for: whatFor.trim(),
          claimed: cleanDecimal(claimed),
          status,
          ...(paysOut ? { settled: cleanDecimal(settled) } : {}),
          ...(paysOut && transactionId ? { transaction_id: transactionId } : {}),
        };
        return insuranceApi.addClaim(policy.id, body, idempotency.key);
      }
      const body: ClaimPatch = { version: claim.version };
      if (date !== claim.claim_date) body.claim_date = date;
      if (whatFor.trim() !== claim.what_for) body.what_for = whatFor.trim();
      if (cleanDecimal(claimed) !== claim.claimed.amount) body.claimed = cleanDecimal(claimed);
      if (status !== claim.status) body.status = status;
      const nextSettled = paysOut ? cleanDecimal(settled) : '';
      if (nextSettled !== (claim.settled?.amount ?? '')) body.settled = nextSettled;
      const nextTx = paysOut ? transactionId : '';
      if (nextTx !== (claim.transaction?.id ?? '')) body.transaction_id = nextTx;
      return insuranceApi.updateClaim(claim.id, body);
    };
    save.mutate(run, {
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
      title={claim ? t('insurance.claim.editTitle') : t('insurance.claim.addTitle')}
      busy={save.isPending}
    >
      <form noValidate onSubmit={submit} className="space-y-4">
        <FormAlert message={formError} />
        <TextField
          type="date"
          label={t('insurance.claim.date')}
          value={date}
          max={today}
          error={errors.claim_date}
          onChange={(event) => {
            setDate(event.target.value);
          }}
        />
        <TextField
          label={t('insurance.claim.whatFor')}
          value={whatFor}
          maxLength={300}
          error={errors.what_for}
          onChange={(event) => {
            setWhatFor(event.target.value);
          }}
        />
        <MoneyField
          label={t('insurance.claim.claimed')}
          currency={policy.currency}
          value={claimed}
          error={errors.claimed}
          onChange={(event) => {
            setClaimed(event.target.value);
          }}
        />
        <Select
          label={t('insurance.claim.statusLabel')}
          value={status}
          error={errors.status}
          onChange={(event) => {
            setStatus(event.target.value as ClaimStatus);
          }}
          options={CLAIM_STATUSES.map((value) => ({
            value,
            label: t(claimStatusLook[value].label),
          }))}
        />
        {paysOut ? (
          <>
            <MoneyField
              label={t('insurance.claim.settled')}
              currency={policy.currency}
              value={settled}
              error={errors.settled}
              onChange={(event) => {
                setSettled(event.target.value);
              }}
            />
            <Select
              label={t('insurance.claim.income')}
              help={t('insurance.claim.incomeHelp')}
              optional
              value={transactionId}
              error={errors.transaction_id}
              onChange={(event) => {
                setTransactionId(event.target.value);
              }}
              options={[
                { value: '', label: t('insurance.claim.noIncome') },
                ...(incomes.data ?? []).map((tx) => ({
                  value: tx.id,
                  label: `${formatLocalDate(tx.local_date, formatLocale)} · ${formatMoney(
                    tx.amount.amount,
                    tx.amount.currency,
                    formatLocale,
                  )}${tx.description ? ` · ${tx.description}` : ''}`,
                })),
                ...(claim?.transaction &&
                !(incomes.data ?? []).some((tx) => tx.id === claim.transaction?.id)
                  ? [{ value: claim.transaction.id, label: t('insurance.claim.incomeLinked') }]
                  : []),
              ]}
            />
          </>
        ) : null}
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
          <Button type="submit" loading={save.isPending}>
            {claim ? t('insurance.claim.saveEdit') : t('insurance.claim.saveAdd')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
