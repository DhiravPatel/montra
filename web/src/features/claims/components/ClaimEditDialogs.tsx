import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyText } from '@/shared/components/MoneyText';
import { Select } from '@/shared/components/Select';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { claimsApi, usePayers, useReimbursables } from '../api';
import { foreignCurrencies, isValidRate, previewConversion } from '../preview';
import type { Claim, ClaimItemsInput, ClaimPatch, ReimbursableExpense } from '../types';
import { useClaimAction } from '../useClaimAction';

interface DialogProps {
  claim: Claim;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

const NEW_PAYER = '__new__';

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

interface EditFields {
  title: string;
  payer: string;
  payerName: string;
  periodFrom: string;
  periodTo: string;
  reference: string;
  notes: string;
}

function fieldsOf(claim: Claim): EditFields {
  return {
    title: claim.title,
    payer: claim.payer_id,
    payerName: '',
    periodFrom: claim.period_from ?? '',
    periodTo: claim.period_to ?? '',
    reference: claim.reference_label ?? '',
    notes: claim.notes ?? '',
  };
}

/**
 * The PATCH for what changed (nothing else is sent). The payer changes only
 * in a draft without expenses; an emptied period is cleared.
 */
function claimPatch(claim: Claim, f: EditFields): ClaimPatch | null {
  const patch: ClaimPatch = { version: claim.version };
  const title = f.title.trim();
  if (title !== claim.title) patch.title = title;
  if (f.notes.trim() !== (claim.notes ?? '')) patch.notes = f.notes.trim();
  if (f.reference.trim() !== (claim.reference_label ?? '')) {
    patch.reference_label = f.reference.trim();
  }
  const from = claim.period_from ?? '';
  const to = claim.period_to ?? '';
  if (f.periodFrom !== from || f.periodTo !== to) {
    if (!f.periodFrom && !f.periodTo) patch.clear_period = true;
    else {
      patch.period_from = f.periodFrom;
      patch.period_to = f.periodTo;
    }
  }
  if (f.payer === NEW_PAYER) patch.payer_name = f.payerName.trim();
  else if (f.payer !== claim.payer_id) patch.payer_id = f.payer;
  return Object.keys(patch).length > 1 ? patch : null;
}

/**
 * Edit a claim's title, payer, period, reference and notes (PATCH with the
 * version shown). A change made elsewhere answers 409: the claim reloads
 * and the form shows the reloaded details to check before saving again.
 */
export function EditClaimDialog({ claim, open, onOpenChange }: DialogProps) {
  const { t } = useI18n();
  const payers = usePayers();
  const [fields, setFields] = useState<EditFields>(() => fieldsOf(claim));
  const [seeded, setSeeded] = useState(claim.version);
  const [problems, setProblems] = useState<Readonly<Record<string, string>>>({});
  // The claim reloaded (409 or a change elsewhere): show what it says now.
  if (seeded !== claim.version) {
    setSeeded(claim.version);
    setFields(fieldsOf(claim));
  }
  const payerEditable = claim.status === 'draft' && claim.item_count === 0;
  const action = useClaimAction(
    claim.id,
    (body: ClaimPatch) => claimsApi.update(claim.id, body),
    'claims.edit.done',
  );
  const set = (patch: Partial<EditFields>) => {
    setFields({ ...fields, ...patch });
  };
  const close = () => {
    onOpenChange(false);
  };
  const submit = () => {
    const found: Record<string, string> = {};
    if (!fields.title.trim()) found.title = t('claims.builder.titleRequired');
    if (fields.payer === NEW_PAYER && !fields.payerName.trim()) {
      found.payerName = t('claims.builder.payerRequired');
    }
    if (fields.periodFrom && fields.periodTo && fields.periodTo < fields.periodFrom) {
      found.periodTo = t('claims.edit.periodOrder');
    }
    setProblems(found);
    if (Object.keys(found).length > 0) return;
    const body = claimPatch(claim, fields);
    if (!body) {
      close();
      return;
    }
    void action.submit(body).then((ok) => {
      if (ok) close();
    });
  };
  const payerOptions = [
    ...(payers.data ?? [])
      .filter((p) => !p.archived || p.id === claim.payer_id)
      .map((p) => ({ value: p.id, label: p.name })),
    ...(payers.data?.some((p) => p.id === claim.payer_id)
      ? []
      : [{ value: claim.payer_id, label: claim.payer_name }]),
    { value: NEW_PAYER, label: t('claims.builder.payerNew') },
  ];
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('claims.edit.title')}
      description={t('claims.edit.body')}
      busy={action.pending}
    >
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <FormAlert message={action.error} />
        <fieldset className="grid gap-4" disabled={action.pending}>
          <TextField
            label={t('claims.builder.claimTitle')}
            value={fields.title}
            maxLength={120}
            required
            error={problems.title}
            onChange={(event) => {
              set({ title: event.target.value });
            }}
          />
          {payerEditable ? (
            <>
              <Select
                label={t('claims.builder.payer')}
                value={fields.payer}
                options={payerOptions}
                onChange={(event) => {
                  set({ payer: event.target.value });
                }}
              />
              {fields.payer === NEW_PAYER ? (
                <TextField
                  label={t('claims.builder.payerName')}
                  value={fields.payerName}
                  maxLength={80}
                  error={problems.payerName}
                  onChange={(event) => {
                    set({ payerName: event.target.value });
                  }}
                />
              ) : null}
            </>
          ) : (
            <TextField
              label={t('claims.builder.payer')}
              value={claim.payer_name}
              readOnly
              help={t('claims.edit.payerLocked')}
            />
          )}
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField
              type="date"
              label={t('claims.builder.periodFrom')}
              optional
              value={fields.periodFrom}
              onChange={(event) => {
                set({ periodFrom: event.target.value });
              }}
            />
            <TextField
              type="date"
              label={t('claims.builder.periodTo')}
              optional
              value={fields.periodTo}
              error={problems.periodTo}
              onChange={(event) => {
                set({ periodTo: event.target.value });
              }}
            />
          </div>
          <TextField
            label={t('claims.builder.reference')}
            help={t('claims.builder.referenceHelp')}
            optional
            maxLength={40}
            value={fields.reference}
            onChange={(event) => {
              set({ reference: event.target.value });
            }}
          />
          <TextArea
            label={t('claims.builder.notes')}
            optional
            maxLength={2000}
            value={fields.notes}
            onChange={(event) => {
              set({ notes: event.target.value });
            }}
          />
        </fieldset>
        <DialogButtons
          pending={action.pending}
          submitLabel={t('claims.edit.save')}
          onCancel={close}
        />
      </form>
    </Dialog>
  );
}

/**
 * Add the payer's unclaimed reimbursable expenses to a draft (POST
 * /claims/{id}/items with the version shown). An expense in another
 * currency needs the rate the claim uses; a stale version reloads the claim.
 */
export function AddExpensesDialog({ claim, open, onOpenChange }: DialogProps) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const expenses = useReimbursables({ payerId: claim.payer_id, status: 'unclaimed' }, open);
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [rates, setRates] = useState<Readonly<Record<string, string>>>({});
  const [problems, setProblems] = useState<Readonly<Record<string, string>>>({});
  const action = useClaimAction(
    claim.id,
    (body: ClaimItemsInput) => claimsApi.addItems(claim.id, body),
    'claims.items.added',
  );
  const exponent = currencies.data?.find((c) => c.code === claim.currency)?.exponent ?? 2;
  const chosen = (expenses.data ?? []).filter((e) => selected.has(e.transaction_id));
  const foreign = foreignCurrencies(chosen, claim.currency);
  const close = () => {
    onOpenChange(false);
  };
  const toggle = (id: string, on: boolean) => {
    const next = new Set(selected);
    if (on) next.add(id);
    else next.delete(id);
    setSelected(next);
  };
  const submit = () => {
    const found: Record<string, string> = {};
    if (chosen.length === 0) found.items = t('claims.addItems.chooseOne');
    for (const code of foreign) {
      if (!isValidRate(rates[code] ?? '')) {
        found[`rate:${code}`] = t('claims.builder.rateRequiredFor', { currency: code });
      }
    }
    setProblems(found);
    if (Object.keys(found).length > 0) return;
    const body: ClaimItemsInput = {
      version: claim.version,
      items: chosen.map((e) => ({ transaction_id: e.transaction_id })),
      ...(foreign.length > 0
        ? {
            fx_rates: foreign.map((code) => ({ currency: code, rate: (rates[code] ?? '').trim() })),
          }
        : {}),
    };
    void action.submit(body).then((ok) => {
      if (ok) close();
    });
  };
  const describe = (e: ReimbursableExpense) =>
    [formatLocalDate(e.local_date, formatLocale), e.category?.name, e.merchant_name]
      .filter(Boolean)
      .join(' · ');
  const conversion = (e: ReimbursableExpense) => {
    if (e.amount.currency === claim.currency) return null;
    const rate = (rates[e.amount.currency] ?? '').trim();
    const converted = isValidRate(rate) ? previewConversion(e.amount.amount, rate, exponent) : null;
    return (
      <p className="text-sm text-fg-muted">
        {converted
          ? t('claims.builder.convertedAt', {
              amount: `${converted} ${claim.currency}`,
              rate,
              claim: claim.currency,
              expense: e.amount.currency,
            })
          : t('claims.builder.needsRate', { currency: e.amount.currency })}
      </p>
    );
  };

  let list;
  if (expenses.isPending) {
    list = (
      <LoadingState label={t('claims.builder.expensesLoading')}>
        <Skeleton className="h-24 w-full" aria-hidden="true" />
      </LoadingState>
    );
  } else if (expenses.isError) {
    list = (
      <ErrorState
        titleAs="p"
        title={t('claims.builder.expensesError')}
        error={expenses.error}
        retrying={expenses.isFetching}
        onRetry={() => {
          void expenses.refetch();
        }}
      />
    );
  } else if (expenses.data.length === 0) {
    list = (
      <EmptyState
        titleAs="p"
        icon="receipt"
        title={t('claims.builder.noExpenses')}
        description={t('claims.builder.noExpensesBody')}
      />
    );
  } else {
    list = (
      <>
        <div className="mb-2 flex flex-wrap items-center gap-2">
          <p className="me-auto text-sm text-fg-muted" aria-live="polite">
            {t('claims.builder.selected', { count: chosen.length })}
          </p>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setSelected(new Set(expenses.data.map((e) => e.transaction_id)));
            }}
          >
            {t('claims.builder.selectAll')}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setSelected(new Set());
            }}
          >
            {t('claims.builder.selectNone')}
          </Button>
        </div>
        {problems.items ? (
          <p className="mb-2 text-sm font-medium text-danger" role="alert">
            {problems.items}
          </p>
        ) : null}
        <ul className="max-h-80 overflow-y-auto">
          {expenses.data.map((e) => {
            const ticked = selected.has(e.transaction_id);
            return (
              <li
                key={e.transaction_id}
                className="flex flex-wrap items-start justify-between gap-3 border-b border-line py-3 last:border-b-0"
              >
                <Checkbox
                  label={e.description ?? e.merchant_name ?? t('claims.items.noDescription')}
                  description={describe(e)}
                  checked={ticked}
                  onChange={(event) => {
                    toggle(e.transaction_id, event.target.checked);
                  }}
                />
                <div className="text-end">
                  <MoneyText money={e.amount} className="font-semibold" />
                  {ticked ? conversion(e) : null}
                </div>
              </li>
            );
          })}
        </ul>
      </>
    );
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('claims.addItems.title')}
      description={t('claims.addItems.body', { payer: claim.payer_name })}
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
        <fieldset className="space-y-4" disabled={action.pending}>
          <legend className="sr-only">{t('claims.builder.expenses')}</legend>
          {list}
          {foreign.length > 0 ? (
            <div className="grid gap-4 sm:grid-cols-2">
              {foreign.map((code) => (
                <TextField
                  key={code}
                  label={t('claims.builder.rate', { claim: claim.currency, expense: code })}
                  inputMode="decimal"
                  value={rates[code] ?? ''}
                  error={problems[`rate:${code}`]}
                  help={t('claims.builder.rateFormula', { claim: claim.currency, expense: code })}
                  onChange={(event) => {
                    setRates({ ...rates, [code]: event.target.value });
                  }}
                />
              ))}
            </div>
          ) : null}
        </fieldset>
        <DialogButtons
          pending={action.pending}
          submitLabel={t('claims.items.add')}
          onCancel={close}
        />
      </form>
    </Dialog>
  );
}
