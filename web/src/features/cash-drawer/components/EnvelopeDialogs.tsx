import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useMemo, useState, type SyntheticEvent } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { decimalToMinor, minorToDecimalString } from '@/shared/finance/cashCount';
import { domainRuleCode } from '@/shared/finance/domainErrors';
import { invalidateFinance } from '@/shared/finance/keys';
import { categoryOptions } from '@/shared/finance/options';
import { useCategories } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cashDrawerApi } from '../api';
import { cashDrawerErrorMessage } from '../errors';
import { cashDrawerKeys } from '../keys';
import type { Envelope, EnvelopeBoard } from '../types';

const ENVELOPE_COLORS = [
  '#2E7D32',
  '#1565C0',
  '#C62828',
  '#6A1B9A',
  '#EF6C00',
  '#00838F',
  '#4E342E',
  '#455A64',
];

function exponentOf(amount: string): number {
  return (amount.split('.')[1] ?? '').length;
}

/** Adds or edits an envelope: name, colour, optional monthly target and category, monthly reset. */
export function EnvelopeDialog({
  board,
  envelope,
  open,
  onOpenChange,
}: {
  board: EnvelopeBoard;
  envelope: Envelope | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={envelope ? t('cashDrawer.envelopes.editTitle') : t('cashDrawer.envelopes.addTitle')}
      description={t('cashDrawer.envelopes.formHelp')}
    >
      {open ? (
        <EnvelopeForm
          board={board}
          envelope={envelope}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      ) : null}
    </Dialog>
  );
}

function EnvelopeForm({
  board,
  envelope,
  onDone,
}: {
  board: EnvelopeBoard;
  envelope: Envelope | null;
  onDone: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const categories = useCategories();
  const exponent = exponentOf(board.balance.amount);
  const [name, setName] = useState(envelope?.name ?? '');
  const [color, setColor] = useState(
    envelope?.color ??
      ENVELOPE_COLORS[board.envelopes.length % ENVELOPE_COLORS.length] ??
      '#2E7D32',
  );
  const [target, setTarget] = useState(
    envelope?.monthly_target ? decimalToInput(envelope.monthly_target.amount, formatLocale) : '',
  );
  const [category, setCategory] = useState(envelope?.category_id ?? '');
  const [reset, setReset] = useState(envelope?.reset_monthly ?? false);
  const [leftover, setLeftover] = useState<'keep' | 'return'>(envelope?.reset_leftover ?? 'keep');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  // The version being edited: replaced by the latest one after a conflict.
  const [current, setCurrent] = useState<Envelope | null>(envelope);
  const [notice, setNotice] = useState<string | null>(null);
  const [gone, setGone] = useState(false);
  const options = useMemo(
    () =>
      categoryOptions(
        categories.data ?? [],
        t,
        formatLocale,
        (c) => c.status === 'active' && c.kind !== 'income',
      ),
    [categories.data, t, formatLocale],
  );

  /** Changed elsewhere: load the latest version, show its values and say so. */
  const reload = async (id: string) => {
    try {
      const fresh = await queryClient.query({
        queryKey: cashDrawerKeys.envelopes(board.account_id),
        queryFn: ({ signal }) => cashDrawerApi.envelopes(board.account_id, signal),
        staleTime: 0,
      });
      const latest = fresh.envelopes.find((x) => x.id === id && x.status === 'active');
      if (!latest) {
        setGone(true);
        setFormError(t('cashDrawer.envelopes.gone'));
        return;
      }
      setCurrent(latest);
      setName(latest.name);
      setColor(latest.color);
      setTarget(
        latest.monthly_target ? decimalToInput(latest.monthly_target.amount, formatLocale) : '',
      );
      setCategory(latest.category_id ?? '');
      setReset(latest.reset_monthly);
      setLeftover(latest.reset_leftover);
      setErrors({});
      setNotice(t('cashDrawer.envelopes.reloaded'));
    } catch (e) {
      setFormError(cashDrawerErrorMessage(e, t, formatLocale));
    }
  };

  const mutation = useMutation({
    mutationFn: (monthlyTarget: string) =>
      current
        ? cashDrawerApi.updateEnvelope(current.id, {
            version: current.version,
            name: name.trim(),
            color,
            monthly_target: monthlyTarget,
            reset_monthly: reset,
            reset_leftover: leftover,
            ...(category ? { category_id: category } : { clear_category: true }),
          })
        : cashDrawerApi.createEnvelope(
            board.account_id,
            {
              name: name.trim(),
              color,
              ...(monthlyTarget ? { monthly_target: monthlyTarget } : {}),
              ...(category ? { category_id: category } : {}),
              reset_monthly: reset,
              reset_leftover: leftover,
            },
            idempotency.key,
          ),
    onSuccess: () => {
      idempotency.renew();
      void queryClient.invalidateQueries({ queryKey: cashDrawerKeys.all });
      toast.show({ tone: 'success', title: t('cashDrawer.envelopes.saved') });
      onDone();
    },
    onError: async (e) => {
      if (current && hasErrorCode(e, 'VERSION_CONFLICT')) {
        await reload(current.id);
        return;
      }
      if (current && domainRuleCode(e)?.code === 'envelope_archived') setGone(true);
      setFormError(cashDrawerErrorMessage(e, t, formatLocale));
    },
  });

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (gone) return;
    const next: Record<string, string> = {};
    if (!name.trim()) next.name = t('cashDrawer.envelopes.nameRequired');
    let monthly = '';
    if (target.trim()) {
      const p = normalizeDecimalInput(target, formatLocale, { exponent });
      if (p.ok) monthly = p.value;
      else next.target = t('cashDrawer.envelopes.targetInvalid');
    }
    setErrors(next);
    if (Object.keys(next).length > 0) return;
    setFormError(null);
    setNotice(null);
    mutation.mutate(monthly);
  };

  return (
    <form onSubmit={submit} noValidate className="space-y-4">
      <FormAlert message={formError} />
      <FormAlert tone="warning" message={notice} />
      <TextField
        label={t('cashDrawer.envelopes.name')}
        maxLength={60}
        value={name}
        error={errors.name}
        onChange={(event) => {
          setName(event.target.value);
        }}
      />
      <fieldset>
        <legend className="mb-2 text-sm font-semibold text-fg">
          {t('cashDrawer.envelopes.color')}
        </legend>
        <div className="flex flex-wrap gap-2">
          {ENVELOPE_COLORS.map((c, index) => (
            <label
              key={c}
              className="inline-flex min-h-11 min-w-11 cursor-pointer items-center justify-center rounded-md border border-line has-[:checked]:border-accent has-[:checked]:ring-2 has-[:checked]:ring-accent"
            >
              <input
                type="radio"
                name="envelope-color"
                value={c}
                className="sr-only"
                checked={color === c}
                onChange={() => {
                  setColor(c);
                }}
              />
              <span
                className="size-6 rounded-full"
                style={{ backgroundColor: c }}
                aria-hidden="true"
              />
              <span className="sr-only">{t('cashDrawer.envelopes.colorN', { n: index + 1 })}</span>
            </label>
          ))}
        </div>
      </fieldset>
      <MoneyField
        label={t('cashDrawer.envelopes.target')}
        optional
        currency={board.currency}
        value={target}
        error={errors.target}
        onChange={(event) => {
          setTarget(event.target.value);
        }}
      />
      <Select
        label={t('cashDrawer.envelopes.category')}
        optional
        help={t('cashDrawer.envelopes.categoryHelp')}
        value={category}
        onChange={(event) => {
          setCategory(event.target.value);
        }}
        options={[{ value: '', label: t('cashDrawer.envelopes.noCategory') }, ...options]}
      />
      <Checkbox
        label={t('cashDrawer.envelopes.reset')}
        checked={reset}
        onChange={(event) => {
          setReset(event.target.checked);
        }}
      />
      {reset ? (
        <RadioGroup
          legend={t('cashDrawer.envelopes.leftover')}
          value={leftover}
          onChange={(value) => {
            setLeftover(value === 'return' ? 'return' : 'keep');
          }}
          options={[
            { value: 'keep', label: t('cashDrawer.envelopes.leftoverKeep') },
            { value: 'return', label: t('cashDrawer.envelopes.leftoverReturn') },
          ]}
        />
      ) : null}
      <div className="flex justify-end">
        <Button type="submit" loading={mutation.isPending} disabled={gone} className="min-h-12">
          {t('cashDrawer.envelopes.save')}
        </Button>
      </div>
    </form>
  );
}

/**
 * Fill envelopes (§7.3 C.3): every envelope's amount and Unassigned. The
 * parts must add up exactly to the balance; Save stays off until they do.
 */
export function SplitDialog({
  board,
  open,
  onOpenChange,
}: {
  board: EnvelopeBoard;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('cashDrawer.split.title')}
      description={t('cashDrawer.split.description')}
    >
      {open ? (
        <SplitForm
          board={board}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      ) : null}
    </Dialog>
  );
}

function SplitForm({ board, onDone }: { board: EnvelopeBoard; onDone: () => void }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const exponent = exponentOf(board.balance.amount);
  const [amounts, setAmounts] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      board.envelopes.map((e) => [
        e.id,
        e.balance.amount.startsWith('-') ? '0' : decimalToInput(e.balance.amount, formatLocale),
      ]),
    ),
  );
  const [formError, setFormError] = useState<string | null>(null);
  const parsed = board.envelopes.map((e) => ({
    id: e.id,
    result: normalizeDecimalInput(amounts[e.id] ?? '', formatLocale, { exponent, allowZero: true }),
  }));
  const allValid = parsed.every((p) => p.result.ok);
  const balance = decimalToMinor(board.balance.amount, exponent);
  const assigned = parsed.reduce(
    (sum, p) => sum + (p.result.ok ? decimalToMinor(p.result.value, exponent) : 0n),
    0n,
  );
  const unassigned = balance - assigned;
  const unassignedMoney = {
    amount: minorToDecimalString(unassigned, board.currency === '' ? 2 : exponent),
    currency: board.currency,
  };

  const mutation = useMutation({
    mutationFn: () =>
      cashDrawerApi.split(
        board.account_id,
        {
          balance: board.balance.amount,
          unassigned: unassignedMoney.amount,
          envelopes: parsed.map((p) => ({
            envelope_id: p.id,
            amount: p.result.ok ? p.result.value : '0',
          })),
        },
        idempotency.key,
      ),
    onSuccess: (next) => {
      idempotency.renew();
      queryClient.setQueryData(cashDrawerKeys.envelopes(board.account_id), next);
      void invalidateFinance(queryClient);
      toast.show({ tone: 'success', title: t('cashDrawer.split.saved') });
      onDone();
    },
    onError: (e) => {
      setFormError(cashDrawerErrorMessage(e, t, formatLocale));
      void queryClient.invalidateQueries({ queryKey: cashDrawerKeys.envelopes(board.account_id) });
    },
  });

  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (allValid && unassigned >= 0n) mutation.mutate();
      }}
    >
      <FormAlert message={formError} />
      <p className="text-sm text-fg">
        {t('cashDrawer.split.balance')} <MoneyText money={board.balance} />
      </p>
      {board.envelopes.map((e, index) => (
        <MoneyField
          key={e.id}
          label={e.name}
          currency={board.currency}
          value={amounts[e.id] ?? ''}
          error={
            parsed[index]?.result.ok === false ? t('cashDrawer.split.amountInvalid') : undefined
          }
          onChange={(event) => {
            const value = event.target.value;
            setAmounts((prev) => ({ ...prev, [e.id]: value }));
          }}
        />
      ))}
      <div className="rounded-lg bg-surface-muted p-4" aria-live="polite" aria-atomic="true">
        <p className="text-sm font-medium text-fg-muted">{t('cashDrawer.split.unassigned')}</p>
        <p
          className="mt-1 text-2xl font-bold tracking-tight text-fg"
          data-testid="split-unassigned"
        >
          {formatMoney(unassignedMoney)}
        </p>
        {unassigned < 0n ? (
          <p className="text-sm text-danger">{t('cashDrawer.split.overBudget')}</p>
        ) : null}
      </div>
      <div className="flex justify-end">
        <Button
          type="submit"
          loading={mutation.isPending}
          disabled={!allValid || unassigned < 0n}
          className="min-h-12"
        >
          {t('cashDrawer.split.save')}
        </Button>
      </div>
    </form>
  );
}

const UNASSIGNED = '';

/** Moves money between two envelopes (or Unassigned). Not a transaction. */
export function MoveDialog({
  board,
  open,
  onOpenChange,
}: {
  board: EnvelopeBoard;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('cashDrawer.move.title')}
      description={t('cashDrawer.move.description')}
    >
      {open ? (
        <MoveForm
          board={board}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      ) : null}
    </Dialog>
  );
}

function MoveForm({ board, onDone }: { board: EnvelopeBoard; onDone: () => void }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const exponent = exponentOf(board.balance.amount);
  const [from, setFrom] = useState(UNASSIGNED);
  const [to, setTo] = useState(board.envelopes[0]?.id ?? UNASSIGNED);
  const [amount, setAmount] = useState('');
  const [error, setError] = useState<string | undefined>();
  const [formError, setFormError] = useState<string | null>(null);
  const options = [
    { value: UNASSIGNED, label: t('cashDrawer.envelopes.unassigned') },
    ...board.envelopes.map((e) => ({ value: e.id, label: e.name })),
  ];
  const mutation = useMutation({
    mutationFn: (value: string) =>
      cashDrawerApi.move(
        board.account_id,
        {
          amount: value,
          ...(from ? { from_envelope_id: from } : {}),
          ...(to ? { to_envelope_id: to } : {}),
        },
        idempotency.key,
      ),
    onSuccess: (next) => {
      idempotency.renew();
      queryClient.setQueryData(cashDrawerKeys.envelopes(board.account_id), next);
      void queryClient.invalidateQueries({ queryKey: cashDrawerKeys.all });
      toast.show({ tone: 'success', title: t('cashDrawer.move.saved') });
      onDone();
    },
    onError: (e) => {
      setFormError(cashDrawerErrorMessage(e, t, formatLocale));
    },
  });
  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (from === to) {
          setError(t('cashDrawer.move.same'));
          return;
        }
        const p = normalizeDecimalInput(amount, formatLocale, { exponent });
        if (!p.ok) {
          setError(t('cashDrawer.move.amountInvalid'));
          return;
        }
        setError(undefined);
        setFormError(null);
        mutation.mutate(p.value);
      }}
    >
      <FormAlert message={formError} />
      <Select
        label={t('cashDrawer.move.from')}
        value={from}
        onChange={(e) => {
          setFrom(e.target.value);
        }}
        options={options}
      />
      <Select
        label={t('cashDrawer.move.to')}
        value={to}
        onChange={(e) => {
          setTo(e.target.value);
        }}
        options={options}
      />
      <MoneyField
        label={t('cashDrawer.move.amount')}
        currency={board.currency}
        value={amount}
        error={error}
        onChange={(event) => {
          setAmount(event.target.value);
        }}
      />
      <div className="flex justify-end">
        <Button type="submit" loading={mutation.isPending} className="min-h-12">
          {t('cashDrawer.move.save')}
        </Button>
      </div>
    </form>
  );
}
