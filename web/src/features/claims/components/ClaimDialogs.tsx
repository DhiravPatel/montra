import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { ErrorState } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { useAccounts, writableAccounts } from '@/shared/finance/reference';
import { invalidateFinance } from '@/shared/finance/keys';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { compareDecimal, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { formatMoney } from '@/shared/formatting/money';
import { useI18n } from '@/shared/i18n/I18nContext';
import { claimsApi, usePaymentCandidates } from '../api';
import { claimsErrorMessage } from '../errors';
import { claimsKeys } from '../keys';
import { PACK_PARTS, packPartLabel } from '../labels';
import type { Claim, ClaimItemDecision, ClaimPackPart } from '../types';
import { useClaimAction } from '../useClaimAction';

interface DialogProps {
  claim: Claim;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

function DialogButtons({
  pending,
  submitLabel,
  onCancel,
}: {
  pending: boolean;
  submitLabel: string;
  onCancel: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="mt-6 flex flex-wrap justify-end gap-2">
      <Button variant="secondary" onClick={onCancel} disabled={pending}>
        {t('common.cancel')}
      </Button>
      <Button type="submit" loading={pending}>
        {submitLabel}
      </Button>
    </div>
  );
}

export function SubmitDialog({ claim, open, onOpenChange }: DialogProps) {
  const { t } = useI18n();
  const user = useCurrentUser();
  const [date, setDate] = useState(() => todayInTimeZone(user.timezone));
  const action = useClaimAction(
    claim.id,
    (on: string) => claimsApi.submit(claim.id, claim.version, on),
    'claims.submit.done',
  );
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('claims.submit.title')}
      description={t('claims.submit.body')}
      busy={action.pending}
    >
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          void action.submit(date).then((ok) => {
            if (ok) onOpenChange(false);
          });
        }}
      >
        <FormAlert message={action.error} />
        <TextField
          type="date"
          label={t('claims.submit.date')}
          value={date}
          onChange={(event) => {
            setDate(event.target.value);
          }}
        />
        <DialogButtons
          pending={action.pending}
          submitLabel={t('claims.action.submit')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}

interface Decision {
  decision: 'approved' | 'rejected';
  amount: string;
  rejectedTo: 'not_claimed' | 'written_off';
}

export function ApproveDialog({ claim, open, onOpenChange }: DialogProps) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const items = claim.items.filter((item) => !item.released);
  const [date, setDate] = useState(() => todayInTimeZone(user.timezone));
  const [decisions, setDecisions] = useState<Readonly<Record<string, Decision>>>(() =>
    Object.fromEntries(
      items.map((item) => [
        item.id,
        { decision: 'approved', amount: item.claim_amount.amount, rejectedTo: 'not_claimed' },
      ]),
    ),
  );
  const [problems, setProblems] = useState<Readonly<Record<string, string>>>({});
  const action = useClaimAction(
    claim.id,
    (body: { approved_on: string; items: ClaimItemDecision[] }) =>
      claimsApi.approve(claim.id, { version: claim.version, ...body }),
    'claims.approve.done',
  );
  const set = (id: string, patch: Partial<Decision>) => {
    const current = decisions[id];
    if (current) setDecisions({ ...decisions, [id]: { ...current, ...patch } });
  };
  const submit = () => {
    const body: ClaimItemDecision[] = [];
    const found: Record<string, string> = {};
    for (const item of items) {
      const d = decisions[item.id];
      if (!d) continue;
      if (d.decision === 'rejected') {
        body.push({ item_id: item.id, decision: 'rejected', rejected_to: d.rejectedTo });
        continue;
      }
      // An approved amount is above zero and at most the item's claim amount.
      const exact = normalizeDecimalInput(d.amount, formatLocale, {
        exponent: exponentFor(currencies.data, claim.currency),
      });
      if (!exact.ok) {
        found[item.id] = t('claims.approve.amountInvalid');
        continue;
      }
      if (compareDecimal(exact.value, item.claim_amount.amount) > 0) {
        found[item.id] = t('claims.errors.approved_above_claimed', {
          amount: formatMoney(item.claim_amount.amount, claim.currency, formatLocale),
        });
        continue;
      }
      body.push({ item_id: item.id, decision: 'approved', approved_amount: exact.value });
    }
    setProblems(found);
    if (Object.keys(found).length > 0) return;
    void action.submit({ approved_on: date, items: body }).then((ok) => {
      if (ok) onOpenChange(false);
    });
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('claims.approve.title')}
      description={t('claims.approve.description')}
      busy={action.pending}
      size="lg"
    >
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={action.error} />
        <div className="space-y-4">
          <TextField
            type="date"
            label={t('claims.approve.date')}
            value={date}
            onChange={(event) => {
              setDate(event.target.value);
            }}
          />
          {items.map((item) => {
            const d = decisions[item.id];
            if (!d) return null;
            const name = item.description ?? item.merchant_name ?? t('claims.items.noDescription');
            return (
              <fieldset key={item.id} className="space-y-3 rounded-lg bg-surface-muted p-4">
                <legend className="float-start w-full font-semibold text-fg [&+*]:clear-both">
                  {name} · {formatMoney(item.claim_amount.amount, claim.currency, formatLocale)}
                </legend>
                <RadioGroup
                  legend={t('claims.approve.decision', { name })}
                  hideLegend
                  value={d.decision}
                  onChange={(value) => {
                    set(item.id, { decision: value });
                  }}
                  options={[
                    { value: 'approved', label: t('claims.approve.approved') },
                    { value: 'rejected', label: t('claims.approve.rejected') },
                  ]}
                />
                {d.decision === 'approved' ? (
                  <MoneyField
                    label={t('claims.approve.amount')}
                    currency={claim.currency}
                    value={d.amount}
                    error={problems[item.id]}
                    help={t('claims.approve.amountHelp', {
                      amount: formatMoney(item.claim_amount.amount, claim.currency, formatLocale),
                    })}
                    onChange={(event) => {
                      set(item.id, { amount: event.target.value });
                    }}
                  />
                ) : (
                  <RadioGroup
                    legend={t('claims.approve.rejectedTo')}
                    variant="cards"
                    value={d.rejectedTo}
                    onChange={(value) => {
                      set(item.id, { rejectedTo: value });
                    }}
                    options={[
                      { value: 'not_claimed', label: t('claims.approve.toNotClaimed') },
                      { value: 'written_off', label: t('claims.approve.toWrittenOff') },
                    ]}
                  />
                )}
              </fieldset>
            );
          })}
        </div>
        <DialogButtons
          pending={action.pending}
          submitLabel={t('claims.approve.submit')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}

export function PaymentDialog({ claim, open, onOpenChange }: DialogProps) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const currencies = useCurrencies();
  const accounts = useAccounts();
  const idempotency = useIdempotencyKey();
  const [mode, setMode] = useState<'record' | 'link'>('record');
  const [accountId, setAccountId] = useState('');
  const [transactionId, setTransactionId] = useState('');
  const [amount, setAmount] = useState('');
  const [date, setDate] = useState(() => todayInTimeZone(user.timezone));
  const [extra, setExtra] = useState(false);
  const [note, setNote] = useState('');
  const [problems, setProblems] = useState<
    Readonly<Partial<Record<'account' | 'amount' | 'candidate', string>>>
  >({});
  const candidates = usePaymentCandidates(claim.id, open && mode === 'link');
  const inCurrency = writableAccounts(accounts.data).filter((a) => a.currency === claim.currency);
  const action = useClaimAction(
    claim.id,
    (body: Parameters<typeof claimsApi.recordPayment>[1]) =>
      claimsApi.recordPayment(claim.id, body, idempotency.key),
    'claims.payment.done',
  );
  const outstanding = formatMoney(claim.totals.outstanding.amount, claim.currency, formatLocale);
  const submit = () => {
    const found: Partial<Record<'account' | 'amount' | 'candidate', string>> = {};
    let exact: string | undefined;
    if (amount.trim()) {
      const parsed = normalizeDecimalInput(amount, formatLocale, {
        exponent: exponentFor(currencies.data, claim.currency),
      });
      if (parsed.ok) exact = parsed.value;
      else found.amount = t('claims.payment.amountRequired');
    } else if (mode === 'record') {
      found.amount = t('claims.payment.amountRequired');
    }
    if (mode === 'record' && !accountId) {
      found.account = t('claims.payment.accountRequired', { currency: claim.currency });
    }
    if (mode === 'link' && !transactionId) {
      found.candidate = t('claims.payment.candidateRequired');
    }
    setProblems(found);
    if (Object.keys(found).length > 0) return;
    void action
      .submit({
        version: claim.version,
        ...(mode === 'record'
          ? { account_id: accountId, received_on: date }
          : { transaction_id: transactionId }),
        ...(exact ? { amount: exact } : {}),
        ...(extra ? { extra_as_other_income: true } : {}),
        ...(note.trim() ? { note: note.trim() } : {}),
      })
      .then((ok) => {
        if (ok) {
          idempotency.renew();
          onOpenChange(false);
        }
      });
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('claims.payment.title')}
      description={t('claims.payment.description')}
      busy={action.pending}
      size="lg"
    >
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={action.error} />
        <div className="space-y-4">
          <RadioGroup
            legend={t('claims.payment.mode')}
            value={mode}
            onChange={setMode}
            options={[
              { value: 'record', label: t('claims.payment.modeRecord') },
              { value: 'link', label: t('claims.payment.modeLink') },
            ]}
          />
          {mode === 'record' ? (
            <>
              <Select
                label={t('claims.payment.account')}
                placeholder={t('claims.payment.account')}
                value={accountId}
                error={problems.account}
                options={inCurrency.map((a) => ({ value: a.id, label: a.name }))}
                onChange={(event) => {
                  setAccountId(event.target.value);
                }}
              />
              <TextField
                type="date"
                label={t('claims.payment.date')}
                value={date}
                onChange={(event) => {
                  setDate(event.target.value);
                }}
              />
            </>
          ) : candidates.isPending ? (
            <p className="text-fg" role="status">
              {t('claims.payment.candidatesLoading')}
            </p>
          ) : candidates.isError ? (
            <ErrorState
              titleAs="p"
              title={t('claims.payment.candidatesError')}
              error={candidates.error}
              retrying={candidates.isFetching}
              onRetry={() => {
                void candidates.refetch();
              }}
            />
          ) : candidates.data.length === 0 ? (
            <p className="text-fg">
              {t('claims.payment.noCandidates', { currency: claim.currency })}
            </p>
          ) : (
            <Select
              label={t('claims.payment.candidate')}
              placeholder={t('claims.payment.candidate')}
              value={transactionId}
              error={problems.candidate}
              options={candidates.data.map((c) => ({
                value: c.transaction_id,
                label: t('claims.payment.candidateOption', {
                  date: formatLocalDate(c.local_date, formatLocale),
                  amount: formatMoney(c.unapplied.amount, c.unapplied.currency, formatLocale),
                  account: c.account_name,
                }),
              }))}
              onChange={(event) => {
                setTransactionId(event.target.value);
              }}
            />
          )}
          <MoneyField
            label={t('claims.payment.amount')}
            currency={claim.currency}
            value={amount}
            error={problems.amount}
            optional={mode === 'link'}
            help={t('claims.payment.amountHelp', { amount: outstanding })}
            onChange={(event) => {
              setAmount(event.target.value);
            }}
          />
          <Checkbox
            label={t('claims.payment.extra')}
            checked={extra}
            onChange={(event) => {
              setExtra(event.target.checked);
            }}
          />
          <TextField
            label={t('claims.payment.note')}
            optional
            maxLength={500}
            value={note}
            onChange={(event) => {
              setNote(event.target.value);
            }}
          />
        </div>
        <DialogButtons
          pending={action.pending}
          submitLabel={t('claims.payment.submit')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}

export function CloseDialog({ claim, open, onOpenChange }: DialogProps) {
  const { t, formatLocale } = useI18n();
  const owed = claim.totals.outstanding.amount_minor > 0;
  const [writeOff, setWriteOff] = useState(false);
  const action = useClaimAction(
    claim.id,
    (rest: boolean) =>
      claimsApi.close(claim.id, {
        version: claim.version,
        ...(rest ? { write_off_rest: true } : {}),
      }),
    'claims.close.done',
  );
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('claims.close.title')}
      description={
        <div className="space-y-3">
          <p>{t('claims.close.body')}</p>
          {owed ? (
            <Checkbox
              label={t('claims.close.writeOff', {
                amount: formatMoney(claim.totals.outstanding.amount, claim.currency, formatLocale),
              })}
              checked={writeOff}
              onChange={(event) => {
                setWriteOff(event.target.checked);
              }}
            />
          ) : null}
        </div>
      }
      confirmLabel={t('claims.close.confirm')}
      tone="primary"
      pending={action.pending}
      error={action.error}
      onConfirm={() => {
        void action.submit(writeOff).then((ok) => {
          if (ok) onOpenChange(false);
        });
      }}
    />
  );
}

export function CancelDialog({ claim, open, onOpenChange }: DialogProps) {
  const { t } = useI18n();
  const action = useClaimAction(
    claim.id,
    () => claimsApi.cancel(claim.id, claim.version),
    'claims.cancel.done',
  );
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('claims.cancel.title')}
      description={t('claims.cancel.body')}
      confirmLabel={t('claims.cancel.confirm')}
      tone="danger"
      pending={action.pending}
      error={action.error}
      onConfirm={() => {
        void action.submit(undefined).then((ok) => {
          if (ok) onOpenChange(false);
        });
      }}
    />
  );
}

export function PackDialog({ claim, open, onOpenChange }: DialogProps) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [parts, setParts] = useState<ReadonlySet<ClaimPackPart>>(new Set());
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const submit = async () => {
    if (pending) return;
    setPending(true);
    setError(null);
    try {
      await claimsApi.createPack(
        claim.id,
        PACK_PARTS.filter((p) => parts.has(p)),
        idempotency.key,
      );
      idempotency.renew();
      await queryClient.invalidateQueries({ queryKey: claimsKeys.claim(claim.id) });
      void invalidateFinance(queryClient);
      toast.show({ tone: 'success', title: t('claims.pack.created') });
      onOpenChange(false);
    } catch (failure) {
      setError(claimsErrorMessage(failure, t, formatLocale));
    } finally {
      setPending(false);
    }
  };
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('claims.pack.title')}
      description={t('claims.pack.description')}
      busy={pending}
    >
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <FormAlert message={error} />
        <fieldset className="space-y-3">
          <legend className="mb-2 font-medium text-fg">{t('claims.pack.parts')}</legend>
          {PACK_PARTS.map((part) => (
            <Checkbox
              key={part}
              label={t(packPartLabel[part])}
              checked={parts.has(part)}
              onChange={(event) => {
                const next = new Set(parts);
                if (event.target.checked) next.add(part);
                else next.delete(part);
                setParts(next);
              }}
            />
          ))}
        </fieldset>
        <DialogButtons
          pending={pending}
          submitLabel={t('claims.pack.create')}
          onCancel={() => {
            onOpenChange(false);
          }}
        />
      </form>
    </Dialog>
  );
}
