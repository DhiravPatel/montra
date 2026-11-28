import { useMutation, useQueryClient } from '@tanstack/react-query';
import { haptic } from '@/shared/utils/haptics';
import { type ReactNode, useMemo, useState } from 'react';
import { useAnnounce } from '@/shared/accessibility/AnnouncerContext';
import { hasErrorCode } from '@/shared/api/errors';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { accountCashCountPath, accountCashPath, transactionPath } from '@/shared/config/paths';
import {
  decimalToMinor,
  type ForgottenAmount,
  minorToDecimalString,
  remainingDifference,
} from '@/shared/finance/cashCount';
import { domainRuleCode, fieldIssueMessage } from '@/shared/finance/domainErrors';
import { invalidateFinance } from '@/shared/finance/keys';
import { accountOptionLabel, categoryOptions } from '@/shared/finance/options';
import { useAccounts, useCategories } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { formatLocalDate, todayInTimeZone } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { cashDrawerApi } from '../api';
import { cashDrawerErrorMessage } from '../errors';
import type { CashCount, CountTransaction, ForgottenItemInput, ForgottenItemType } from '../types';

/** A forgotten item: an expense (less cash), or income or an ATM withdrawal (more cash). */
interface Item {
  id: number;
  kind: ForgottenItemType;
  amount: string;
  categoryId: string;
  note: string;
  date: string;
  /** ATM withdrawal: the bank or card account the cash came from. */
  bankId: string;
  /** ATM withdrawal: the optional fee, charged to that account. */
  fee: string;
}

type ItemField = 'amount' | 'category' | 'note' | 'date' | 'bank' | 'fee';
type ItemErrors = Record<number, Partial<Record<ItemField, string>>>;

/** API field names of a forgotten item (`body.items[i].<name>`) → the item's fields. */
const ITEM_FIELDS: Readonly<Record<string, ItemField>> = {
  amount: 'amount',
  category_id: 'category',
  note: 'note',
  local_date: 'date',
  bank_account_id: 'bank',
  fee: 'fee',
};
const ITEM_FIELD_PATTERN = /^body\.items\[(\d+)\]\.([a-z_]+)$/;

/**
 * A count's result (§7.3 A.4): matched, or less / more cash than tracked
 * with the resolve sheet: quick-add forgotten expenses (or income and
 * forgotten ATM withdrawals) while the remaining difference updates live,
 * then record the rest as unexplained or leave it. Also shows what the
 * count recorded and when back-dated entries changed its balance since.
 */
export function CountResult({
  count,
  accountId,
  onChange,
  onCountAgain,
  active = true,
  details,
}: {
  count: CashCount;
  accountId: string;
  /** The count as the server has it now: after resolving, or reloaded after a conflict. */
  onChange: (count: CashCount) => void;
  /** Starts a new count on this screen; without it "Count again" opens the counter. */
  onCountAgain?: () => void;
  /** False when the account is archived or closed (no new count). */
  active?: boolean;
  /** Shown under the summary (e.g. the counted notes and coins). */
  details?: ReactNode;
}) {
  const { t } = useI18n();
  const formatMoney = useFormatMoney();
  const [notice, setNotice] = useState<string | null>(null);
  const less = count.difference.amount.startsWith('-');
  const magnitude = { ...count.difference, amount: count.difference.amount.replace('-', '') };

  return (
    <div className="space-y-6">
      {notice ? (
        <Alert tone="info" live="polite">
          {notice}
        </Alert>
      ) : null}
      <Card>
        <div aria-live="polite" className="space-y-3">
          {count.status === 'matched' ? (
            <Alert tone="success" title={t('cashDrawer.result.matchedTitle')}>
              {t('cashDrawer.result.matchedBody')}
            </Alert>
          ) : count.status === 'resolved' ? (
            <Alert tone="success" title={t('cashDrawer.result.resolvedTitle')}>
              {t('cashDrawer.result.resolvedBody')}
            </Alert>
          ) : count.status === 'left' ? (
            <Alert tone="info" title={t('cashDrawer.result.leftTitle')}>
              {t('cashDrawer.result.leftBody')}
            </Alert>
          ) : (
            <Alert
              tone="warning"
              title={
                less
                  ? t('cashDrawer.result.less', { amount: formatMoney(magnitude) })
                  : t('cashDrawer.result.more', { amount: formatMoney(magnitude) })
              }
            >
              {less ? t('cashDrawer.result.lessBody') : t('cashDrawer.result.moreBody')}
            </Alert>
          )}
          <Facts>
            <Fact label={t('cashDrawer.result.counted')}>
              <MoneyText money={count.total} />
            </Fact>
            <Fact
              label={
                count.envelope_name
                  ? t('cashDrawer.result.expectedEnvelope', { name: count.envelope_name })
                  : t('cashDrawer.result.expected')
              }
            >
              <MoneyText money={count.expected} />
            </Fact>
            <Fact label={t('cashDrawer.result.difference')}>
              <MoneyText money={count.difference} emphasis="signed" />
            </Fact>
            {count.resolution && count.status === 'resolved' ? (
              <Fact label={t('cashDrawer.result.resolution')}>
                {t(`cashDrawer.resolution.${count.resolution}`)}
              </Fact>
            ) : null}
            {count.status === 'left' && count.open_difference ? (
              <Fact label={t('cashDrawer.result.openDifference')}>
                <MoneyText money={count.open_difference} emphasis="signed" />
              </Fact>
            ) : null}
          </Facts>
        </div>
      </Card>
      {count.balance_changed_since ? <BalanceChangedNote count={count} /> : null}
      {details}
      {count.transactions.length > 0 ? <RecordedTransactions count={count} /> : null}
      {count.status === 'open' ? (
        <ResolveSheet
          count={count}
          less={less}
          onChange={onChange}
          onClosedElsewhere={(fresh) => {
            setNotice(t('cashDrawer.resolve.reloadedClosed'));
            onChange(fresh);
          }}
        />
      ) : (
        <div className="flex flex-wrap gap-3">
          <ButtonLink to={accountCashPath(accountId)}>{t('cashDrawer.result.toDrawer')}</ButtonLink>
          {!active ? null : onCountAgain ? (
            <Button variant="secondary" onClick={onCountAgain}>
              {t('cashDrawer.result.countAgain')}
            </Button>
          ) : (
            <ButtonLink variant="secondary" to={accountCashCountPath(accountId)}>
              {t('cashDrawer.result.countAgain')}
            </ButtonLink>
          )}
        </div>
      )}
    </div>
  );
}

/** Back-dated entries changed the balance this count was compared with (§7.4). */
function BalanceChangedNote({ count }: { count: CashCount }) {
  const { t } = useI18n();
  const formatMoney = useFormatMoney();
  return (
    <Alert tone="warning" title={t('cashDrawer.result.changedTitle')}>
      {count.changed_by
        ? t('cashDrawer.result.changedBody', {
            amount: formatMoney(count.changed_by, { signDisplay: 'exceptZero' }),
          })
        : t('cashDrawer.result.changedBodyNoAmount')}
    </Alert>
  );
}

function recordedLabel(x: CountTransaction, t: Translate): string {
  if (x.role === 'unexplained') {
    return x.direction === 'outflow'
      ? t('cashDrawer.recorded.unexplainedMissing')
      : t('cashDrawer.recorded.unexplainedExtra');
  }
  if (x.type === 'transfer') return t('cashDrawer.recorded.atm');
  if (x.type === 'income') return t('cashDrawer.recorded.income');
  return t('cashDrawer.recorded.expense');
}

/**
 * What resolving recorded: forgotten expenses and income, the cash side of
 * a forgotten ATM withdrawal (a transfer, never income) and the
 * unexplained adjustment. Each opens its transaction.
 */
function RecordedTransactions({ count }: { count: CashCount }) {
  const { t, formatLocale } = useI18n();
  return (
    <Card title={t('cashDrawer.recorded.title')}>
      <ul className="divide-y divide-line">
        {count.transactions.map((x) => {
          const kind = recordedLabel(x, t);
          // The person's note leads, then the (translated) kind. With a
          // description_code the description is only text the person typed;
          // without one, an older adjustment or ATM transfer carries the
          // server's English default text, which is not shown.
          const note =
            x.description_code || (x.role !== 'unexplained' && x.type !== 'transfer')
              ? x.description
              : undefined;
          const signed =
            x.direction === 'outflow' ? { ...x.amount, amount: `-${x.amount.amount}` } : x.amount;
          return (
            <li
              key={x.transaction_id}
              className="flex flex-wrap items-center gap-x-4 gap-y-1 py-3.5 first:pt-0 last:pb-0"
            >
              <div className="min-w-0 flex-1">
                <p className="font-semibold text-fg">
                  <TextLink to={transactionPath(x.transaction_id)}>{note ?? kind}</TextLink>
                </p>
                <p className="text-sm text-fg-muted">
                  {note ? `${kind} · ` : ''}
                  {formatLocalDate(x.local_date, formatLocale)}
                  {x.status === 'posted' ? '' : ` · ${t(`finance.txStatus.${x.status}`)}`}
                </p>
              </div>
              <MoneyText money={signed} emphasis="signed" className="font-semibold" />
            </li>
          );
        })}
      </ul>
    </Card>
  );
}

let nextItemId = 1;

function newItem(kind: ForgottenItemType, date: string): Item {
  return {
    id: nextItemId++,
    kind,
    amount: '',
    categoryId: '',
    note: '',
    date,
    bankId: '',
    fee: '',
  };
}

function toInput(item: Item, amount: string, fee: string): ForgottenItemInput {
  const common = {
    amount,
    ...(item.note.trim() ? { note: item.note.trim() } : {}),
    ...(item.date ? { local_date: item.date } : {}),
  };
  if (item.kind === 'atm_withdrawal') {
    // A transfer from the bank account: no category; the fee is charged there.
    return {
      type: 'atm_withdrawal',
      ...common,
      bank_account_id: item.bankId,
      ...(fee ? { fee } : {}),
    };
  }
  return {
    type: item.kind,
    ...common,
    ...(item.categoryId ? { category_id: item.categoryId } : {}),
  };
}

interface ResolveVariables {
  remainder: 'unexplained' | 'leave';
  items: ForgottenItemInput[];
  /** Item IDs in request order (maps `body.items[i]` errors back to the items). */
  ids: number[];
}

function ResolveSheet({
  count,
  less,
  onChange,
  onClosedElsewhere,
}: {
  count: CashCount;
  less: boolean;
  onChange: (count: CashCount) => void;
  onClosedElsewhere: (count: CashCount) => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const announce = useAnnounce();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const formatMoney = useFormatMoney();
  const categories = useCategories();
  const accounts = useAccounts();
  const currency = count.total.currency;
  const exponent = (count.total.amount.split('.')[1] ?? '').length;
  const [items, setItems] = useState<Item[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [itemErrors, setItemErrors] = useState<ItemErrors>({});
  const [reloading, setReloading] = useState(false);
  const kind = less ? 'expense' : 'income';
  // Where a forgotten ATM withdrawal came from (as the ATM shortcut offers).
  const banks = (accounts.data ?? []).filter(
    (a) => a.owned && a.status === 'active' && a.account_type !== 'cash' && a.currency === currency,
  );

  const parsed = items.map((item) =>
    normalizeDecimalInput(item.amount, formatLocale, { exponent }),
  );
  // Income and ATM withdrawals put cash in; expenses take it out.
  const valid: ForgottenAmount[] = items.flatMap((item, index) => {
    const p = parsed[index];
    return p?.ok ? [{ income: item.kind !== 'expense', amount: p.value }] : [];
  });
  const remaining = remainingDifference(
    decimalToMinor(count.total.amount, exponent),
    decimalToMinor(count.expected.amount, exponent),
    valid,
    exponent,
  );
  const remainingMoney = { amount: minorToDecimalString(remaining, exponent), currency };

  const options = useMemo(
    () =>
      categoryOptions(
        categories.data ?? [],
        t,
        formatLocale,
        (c) => c.status === 'active' && (c.kind === kind || c.kind === 'both'),
      ),
    [categories.data, t, formatLocale, kind],
  );

  const update = (id: number, patch: Partial<Item>) => {
    setItems((prev) => prev.map((x) => (x.id === id ? { ...x, ...patch } : x)));
  };

  // A stale count (changed or resolved elsewhere): show it as the server has it now.
  const reload = async () => {
    setReloading(true);
    try {
      const fresh = await cashDrawerApi.getCount(count.id);
      void invalidateFinance(queryClient);
      if (fresh.status === 'open') {
        setNotice(t('cashDrawer.resolve.reloadedOpen'));
        onChange(fresh);
      } else {
        onClosedElsewhere(fresh);
      }
    } catch (e) {
      setError(cashDrawerErrorMessage(e, t, formatLocale));
    } finally {
      setReloading(false);
    }
  };

  /** Puts `body.items[i].<field>` problems on their items; returns false when none applied. */
  const showItemErrors = (e: unknown, ids: readonly number[]): boolean => {
    if (!hasErrorCode(e, 'VALIDATION_ERROR')) return false;
    const next: ItemErrors = {};
    const rest: string[] = [];
    for (const detail of e.details) {
      const match = ITEM_FIELD_PATTERN.exec(detail.field ?? '');
      const id = match ? ids[Number(match[1])] : undefined;
      const field = match?.[2] ? ITEM_FIELDS[match[2]] : undefined;
      if (id === undefined || !field) {
        rest.push(fieldIssueMessage(detail, t));
        continue;
      }
      next[id] = {
        ...next[id],
        [field]:
          field === 'bank'
            ? t('cashDrawer.resolve.bankInvalid', { currency })
            : fieldIssueMessage(detail, t),
      };
    }
    if (Object.keys(next).length === 0) return false;
    setItemErrors(next);
    setError(rest.length > 0 ? rest.join(' ') : null);
    return true;
  };

  const resolve = useMutation({
    mutationFn: ({ remainder, items: body }: ResolveVariables) =>
      cashDrawerApi.resolve(
        count.id,
        { version: count.version, remainder, ...(body.length ? { items: body } : {}) },
        idempotency.key,
      ),
    onSuccess: (next) => {
      idempotency.renew();
      announce(
        next.status === 'left'
          ? t('cashDrawer.result.leftTitle')
          : t('cashDrawer.result.resolvedTitle'),
      );
      haptic(30);
      void invalidateFinance(queryClient);
      onChange(next);
    },
    onError: (e, variables) => {
      // Nothing was stored, so the same key can be sent again with the fresh version.
      if (hasErrorCode(e, 'VERSION_CONFLICT') || domainRuleCode(e)?.code === 'count_not_open') {
        void reload();
        return;
      }
      if (showItemErrors(e, variables.ids)) return;
      setError(cashDrawerErrorMessage(e, t, formatLocale));
    },
  });

  const submit = (remainder: 'unexplained' | 'leave') => {
    const errors: ItemErrors = {};
    const body: ForgottenItemInput[] = [];
    items.forEach((item, index) => {
      const problems: Partial<Record<ItemField, string>> = {};
      const p = parsed[index];
      if (!p?.ok) problems.amount = t('cashDrawer.resolve.amountInvalid');
      let fee = '';
      if (item.kind === 'atm_withdrawal') {
        if (!item.bankId) problems.bank = t('cashDrawer.atm.bankRequired');
        if (item.fee.trim()) {
          const f = normalizeDecimalInput(item.fee, formatLocale, { exponent, allowZero: true });
          if (!f.ok) problems.fee = t('cashDrawer.resolve.feeInvalid');
          else if (decimalToMinor(f.value, exponent) > 0n) fee = f.value;
        }
      }
      if (Object.keys(problems).length > 0 || !p?.ok) {
        errors[item.id] = problems;
        return;
      }
      body.push(toInput(item, p.value, fee));
    });
    setItemErrors(errors);
    if (Object.keys(errors).length > 0) return;
    setError(null);
    setNotice(null);
    resolve.mutate({ remainder, items: body, ids: items.map((item) => item.id) });
  };

  const today = todayInTimeZone(user.timezone);
  const settled = remaining === 0n;
  const busy = resolve.isPending || reloading;
  return (
    <Card title={t('cashDrawer.resolve.title')} description={t('cashDrawer.resolve.description')}>
      <div className="space-y-5">
        <div
          className="rounded-lg bg-surface-muted p-4 sm:p-5"
          aria-live="polite"
          aria-atomic="true"
        >
          <p className="text-sm font-medium text-fg-muted">{t('cashDrawer.resolve.remaining')}</p>
          <p className="mt-1 text-2xl font-bold tracking-tight text-fg" data-testid="remaining">
            {formatMoney(remainingMoney, { signDisplay: 'exceptZero' })}
          </p>
          {settled ? <p className="text-sm text-fg">{t('cashDrawer.resolve.explained')}</p> : null}
        </div>
        <section aria-labelledby="forgotten-heading" className="space-y-3">
          <h3 id="forgotten-heading" className="text-base font-bold tracking-tight text-fg">
            {less
              ? t('cashDrawer.resolve.forgottenExpenses')
              : t('cashDrawer.resolve.forgottenIncome')}
          </h3>
          {items.length === 0 ? (
            <p className="text-sm text-fg-muted">
              {less ? t('cashDrawer.resolve.noExpenses') : t('cashDrawer.resolve.noIncome')}
            </p>
          ) : (
            <ol className="space-y-3">
              {items.map((item, index) => {
                const problems = itemErrors[item.id] ?? {};
                const atm = item.kind === 'atm_withdrawal';
                return (
                  <li key={item.id} className="rounded-lg bg-surface-muted p-4">
                    <fieldset className="grid gap-3 sm:grid-cols-2">
                      <legend className="sr-only">
                        {t('cashDrawer.resolve.itemLegend', { n: index + 1 })}
                      </legend>
                      {less ? null : (
                        <RadioGroup<'income' | 'atm_withdrawal'>
                          className="sm:col-span-2"
                          legend={t('cashDrawer.resolve.kind')}
                          value={atm ? 'atm_withdrawal' : 'income'}
                          onChange={(next) => {
                            update(item.id, { kind: next });
                          }}
                          options={[
                            { value: 'income', label: t('cashDrawer.resolve.kindIncome') },
                            { value: 'atm_withdrawal', label: t('cashDrawer.resolve.kindAtm') },
                          ]}
                          help={atm ? t('cashDrawer.resolve.atmHelp') : undefined}
                        />
                      )}
                      {atm ? (
                        <Select
                          className="sm:col-span-2"
                          label={t('cashDrawer.atm.from')}
                          value={item.bankId}
                          placeholder={t('cashDrawer.atm.chooseBank')}
                          error={problems.bank}
                          help={
                            accounts.isSuccess && banks.length === 0
                              ? t('cashDrawer.atm.noBanks', { currency })
                              : undefined
                          }
                          onChange={(event) => {
                            update(item.id, { bankId: event.target.value });
                          }}
                          options={banks.map((a) => ({
                            value: a.id,
                            label: accountOptionLabel(a),
                          }))}
                        />
                      ) : null}
                      <MoneyField
                        label={t('cashDrawer.resolve.amount')}
                        currency={currency}
                        value={item.amount}
                        error={problems.amount}
                        onChange={(event) => {
                          update(item.id, { amount: event.target.value });
                        }}
                      />
                      {atm ? (
                        <MoneyField
                          label={t('cashDrawer.atm.fee')}
                          optional
                          help={t('cashDrawer.atm.feeHelp')}
                          currency={currency}
                          value={item.fee}
                          error={problems.fee}
                          onChange={(event) => {
                            update(item.id, { fee: event.target.value });
                          }}
                        />
                      ) : (
                        <Select
                          label={t('cashDrawer.resolve.category')}
                          optional
                          value={item.categoryId}
                          error={problems.category}
                          onChange={(event) => {
                            update(item.id, { categoryId: event.target.value });
                          }}
                          options={[
                            { value: '', label: t('cashDrawer.resolve.noCategory') },
                            ...options,
                          ]}
                        />
                      )}
                      <TextField
                        label={t('cashDrawer.resolve.note')}
                        optional
                        maxLength={500}
                        value={item.note}
                        error={problems.note}
                        onChange={(event) => {
                          update(item.id, { note: event.target.value });
                        }}
                      />
                      <TextField
                        label={t('cashDrawer.resolve.date')}
                        type="date"
                        max={count.local_date}
                        value={item.date}
                        error={problems.date}
                        onChange={(event) => {
                          update(item.id, { date: event.target.value });
                        }}
                      />
                    </fieldset>
                    <Button
                      variant="ghost"
                      size="sm"
                      className="mt-2"
                      onClick={() => {
                        setItems((prev) => prev.filter((x) => x.id !== item.id));
                      }}
                    >
                      <Icon name="trash" className="size-4" />
                      {t('cashDrawer.resolve.removeItem', { n: index + 1 })}
                    </Button>
                  </li>
                );
              })}
            </ol>
          )}
          <Button
            variant="secondary"
            className="min-h-12"
            onClick={() => {
              setItems((prev) => [...prev, newItem(kind, count.local_date || today)]);
            }}
          >
            <Icon name="plus" className="size-4" />
            {less ? t('cashDrawer.resolve.addExpense') : t('cashDrawer.resolve.addIncome')}
          </Button>
        </section>
        {notice ? (
          <Alert tone="info" live="polite">
            {notice}
          </Alert>
        ) : null}
        <FormAlert message={error} />
        <div className="flex flex-wrap gap-3">
          {settled ? (
            <Button
              className="min-h-12"
              loading={busy}
              onClick={() => {
                submit('leave');
              }}
            >
              {t('cashDrawer.resolve.save')}
            </Button>
          ) : (
            <>
              <Button
                className="min-h-12"
                loading={busy}
                onClick={() => {
                  submit('unexplained');
                }}
              >
                {t('cashDrawer.resolve.unexplained', {
                  amount: formatMoney({
                    ...remainingMoney,
                    amount: remainingMoney.amount.replace('-', ''),
                  }),
                })}
              </Button>
              <Button
                variant="secondary"
                className="min-h-12"
                loading={busy}
                onClick={() => {
                  submit('leave');
                }}
              >
                {t('cashDrawer.resolve.leave')}
              </Button>
            </>
          )}
        </div>
        <p className="text-sm text-fg-muted">{t('cashDrawer.resolve.unexplainedHelp')}</p>
      </div>
    </Card>
  );
}
