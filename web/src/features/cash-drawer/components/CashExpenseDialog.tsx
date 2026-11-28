import { useMutation, useQueryClient } from '@tanstack/react-query';
import { haptic } from '@/shared/utils/haptics';
import { useMemo, useState, type SyntheticEvent } from 'react';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyField } from '@/shared/components/MoneyField';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { invalidateFinance } from '@/shared/finance/keys';
import { categoryOptions } from '@/shared/finance/options';
import { useCategories } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { todayInTimeZone } from '@/shared/formatting/dates';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cashDrawerApi } from '../api';
import { cashDrawerErrorMessage, negativeWarning } from '../errors';
import type { CashExpenseInput, EnvelopeBoard } from '../types';

const DEFAULT = 'default';
const UNASSIGNED = 'unassigned';

/**
 * A cash expense paid from an envelope (§7.3 C.4): the default is the
 * envelope linked to the category, else Unassigned. When the envelope would
 * go below zero the person is warned and can take the rest from another
 * envelope, or let it go below zero.
 */
export function CashExpenseDialog({
  board,
  open,
  onOpenChange,
}: {
  board: EnvelopeBoard;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      busy={busy}
      size="lg"
      title={t('cashDrawer.expense.title')}
      description={t('cashDrawer.expense.description')}
    >
      {open ? (
        <ExpenseForm
          board={board}
          onBusy={setBusy}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      ) : null}
    </Dialog>
  );
}

function ExpenseForm({
  board,
  onBusy,
  onDone,
}: {
  board: EnvelopeBoard;
  onBusy: (busy: boolean) => void;
  onDone: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const toast = useToast();
  const formatMoney = useFormatMoney();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const categories = useCategories();
  const exponent = (board.balance.amount.split('.')[1] ?? '').length;
  const [amount, setAmount] = useState('');
  const [category, setCategory] = useState('');
  const [description, setDescription] = useState('');
  const [date, setDate] = useState(todayInTimeZone(user.timezone));
  const [envelope, setEnvelope] = useState(DEFAULT);
  const [cover, setCover] = useState('');
  const [warning, setWarning] = useState<{ available: string; shortfall: string } | null>(null);
  const [amountError, setAmountError] = useState<string | undefined>();
  const [formError, setFormError] = useState<string | null>(null);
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
  const linked = board.envelopes.find((e) => e.category_id && e.category_id === category);
  const envelopeOptions = [
    {
      value: DEFAULT,
      label: linked
        ? t('cashDrawer.expense.defaultLinked', { name: linked.name })
        : t('cashDrawer.expense.defaultUnassigned'),
    },
    { value: UNASSIGNED, label: t('cashDrawer.envelopes.unassigned') },
    ...board.envelopes.map((e) => ({ value: e.id, label: e.name })),
  ];
  const coverOptions = [
    { value: UNASSIGNED, label: t('cashDrawer.envelopes.unassigned') },
    ...board.envelopes.map((e) => ({ value: e.id, label: e.name })),
  ];

  const mutation = useMutation({
    mutationFn: (body: CashExpenseInput) =>
      cashDrawerApi.expense(board.account_id, body, idempotency.key),
    onMutate: () => {
      onBusy(true);
    },
    onSettled: () => {
      onBusy(false);
    },
    onSuccess: (result) => {
      idempotency.renew();
      void invalidateFinance(queryClient);
      toast.show({
        tone: 'success',
        title: t('cashDrawer.expense.saved', {
          name: result.envelope_name ?? t('cashDrawer.envelopes.unassigned'),
          balance: formatMoney(result.envelope_balance),
        }),
      });
      onDone();
    },
    onError: (e) => {
      const w = negativeWarning(e);
      if (w) {
        setWarning(w);
        haptic([20, 40, 20]);
        return;
      }
      setFormError(cashDrawerErrorMessage(e, t, formatLocale));
    },
  });

  const send = (choice: 'none' | 'cover' | 'negative') => {
    const p = normalizeDecimalInput(amount, formatLocale, { exponent });
    if (!p.ok) {
      setAmountError(t('cashDrawer.expense.amountInvalid'));
      return;
    }
    setAmountError(undefined);
    setFormError(null);
    const body: CashExpenseInput = {
      amount: p.value,
      local_date: date,
      ...(category ? { category_id: category } : {}),
      ...(description.trim() ? { description: description.trim() } : {}),
      envelope:
        envelope === DEFAULT
          ? { mode: 'default' }
          : envelope === UNASSIGNED
            ? { mode: 'unassigned' }
            : { mode: 'envelope', envelope_id: envelope },
      ...(choice === 'cover'
        ? {
            cover:
              cover && cover !== UNASSIGNED
                ? { mode: 'envelope', envelope_id: cover }
                : { mode: 'unassigned' },
          }
        : {}),
      ...(choice === 'negative' ? { allow_negative: true } : {}),
    };
    mutation.mutate(body);
  };

  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={(event: SyntheticEvent) => {
        event.preventDefault();
        setWarning(null);
        send('none');
      }}
    >
      <FormAlert message={formError} />
      <MoneyField
        label={t('cashDrawer.expense.amount')}
        currency={board.currency}
        value={amount}
        error={amountError}
        onChange={(event) => {
          setAmount(event.target.value);
          setWarning(null);
        }}
      />
      <Select
        label={t('cashDrawer.expense.category')}
        optional
        value={category}
        onChange={(event) => {
          setCategory(event.target.value);
          setWarning(null);
        }}
        options={[{ value: '', label: t('cashDrawer.resolve.noCategory') }, ...options]}
      />
      <Select
        label={t('cashDrawer.expense.envelope')}
        value={envelope}
        onChange={(event) => {
          setEnvelope(event.target.value);
          setWarning(null);
        }}
        options={envelopeOptions}
      />
      <TextField
        label={t('cashDrawer.expense.note')}
        optional
        maxLength={500}
        value={description}
        onChange={(event) => {
          setDescription(event.target.value);
        }}
      />
      <TextField
        label={t('cashDrawer.expense.date')}
        type="date"
        value={date}
        onChange={(event) => {
          setDate(event.target.value);
        }}
      />
      {warning ? (
        <Alert tone="warning" title={t('cashDrawer.expense.warningTitle')}>
          <p>
            {t('cashDrawer.expense.warningBody', {
              available: formatMoney({ amount: warning.available, currency: board.currency }),
              shortfall: formatMoney({ amount: warning.shortfall, currency: board.currency }),
            })}
          </p>
          <div className="mt-3 space-y-3">
            <Select
              label={t('cashDrawer.expense.coverFrom')}
              value={cover || UNASSIGNED}
              onChange={(event) => {
                setCover(event.target.value);
              }}
              options={coverOptions.filter((o) => o.value !== envelope)}
            />
            <div className="flex flex-wrap gap-2">
              <Button
                loading={mutation.isPending}
                onClick={() => {
                  send('cover');
                }}
              >
                {t('cashDrawer.expense.cover')}
              </Button>
              <Button
                variant="secondary"
                loading={mutation.isPending}
                onClick={() => {
                  send('negative');
                }}
              >
                {t('cashDrawer.expense.allowNegative')}
              </Button>
            </div>
          </div>
        </Alert>
      ) : (
        <div className="flex justify-end">
          <Button type="submit" loading={mutation.isPending} className="min-h-12">
            {t('cashDrawer.expense.save')}
          </Button>
        </div>
      )}
    </form>
  );
}
