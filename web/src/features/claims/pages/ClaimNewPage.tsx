import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { claimPath, paths } from '@/shared/config/paths';
import { currencyOptions, useCurrencies } from '@/shared/currency/api';
import { detailParam, errorDetail } from '@/shared/finance/domainErrors';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterClaimWrite, claimsApi, usePayers, useReimbursables } from '../api';
import { claimsErrorMessage } from '../errors';
import { foreignCurrencies, isValidRate, previewConversion } from '../preview';
import type { ClaimInput, ReimbursableExpense } from '../types';

const NEW_PAYER = '__new__';
const DATE = /^\d{4}-\d{2}-\d{2}$/;

/** By hand (tick expenses) or every unclaimed expense of the payer dated in a range. */
type Mode = 'hand' | 'range';

/** The claim builder: title, payer, currency, period and the unclaimed reimbursable expenses to claim. */
export function ClaimNewPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('claims.builder.documentTitle'));
  const user = useCurrentUser();
  const toast = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const currencies = useCurrencies();
  const payers = usePayers();
  const [title, setTitle] = useState('');
  const [payer, setPayer] = useState('');
  const [payerName, setPayerName] = useState('');
  const [currency, setCurrency] = useState(user.base_currency);
  const [periodFrom, setPeriodFrom] = useState('');
  const [periodTo, setPeriodTo] = useState('');
  const [reference, setReference] = useState('');
  const [notes, setNotes] = useState('');
  const [mode, setMode] = useState<Mode>('hand');
  const [rangeFrom, setRangeFrom] = useState('');
  const [rangeTo, setRangeTo] = useState('');
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  // One exchange rate per expense currency (claim-currency units per 1 unit).
  const [rates, setRates] = useState<Readonly<Record<string, string>>>({});
  const [problems, setProblems] = useState<Readonly<Record<string, string>>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const existingPayer = payer !== '' && payer !== NEW_PAYER;
  const rangeReady = DATE.test(rangeFrom) && DATE.test(rangeTo) && rangeFrom <= rangeTo;
  const expenses = useReimbursables(
    { payerId: payer, status: 'unclaimed' },
    existingPayer && mode === 'hand',
  );
  // The range preview asks the server for exactly what it will add on save.
  const ranged = useReimbursables(
    { payerId: payer, status: 'unclaimed', from: rangeFrom, to: rangeTo },
    existingPayer && mode === 'range' && rangeReady,
  );
  const exponent = currencies.data?.find((c) => c.code === currency)?.exponent ?? 2;
  const chosen: readonly ReimbursableExpense[] =
    mode === 'hand'
      ? (expenses.data ?? []).filter((e) => selected.has(e.transaction_id))
      : rangeReady
        ? (ranged.data ?? [])
        : [];
  const foreign = foreignCurrencies(chosen, currency);

  const create = useMutation({
    mutationFn: (body: ClaimInput) => claimsApi.create(body, idempotency.key),
    onSuccess: (claim) => {
      idempotency.renew();
      afterClaimWrite(queryClient, claim);
    },
  });

  const toggle = (id: string, on: boolean) => {
    const next = new Set(selected);
    if (on) next.add(id);
    else next.delete(id);
    setSelected(next);
  };

  const submit = async () => {
    if (create.isPending) return;
    const found: Record<string, string> = {};
    if (!title.trim()) found.title = t('claims.builder.titleRequired');
    if (!payer) found.payer = t('claims.builder.payerRequired');
    else if (payer === NEW_PAYER && !payerName.trim())
      found.payerName = t('claims.builder.payerRequired');
    if (!currency) found.currency = t('claims.builder.currencyRequired');
    if (mode === 'range') {
      if (!DATE.test(rangeFrom)) found.rangeFrom = t('claims.builder.rangeRequired');
      if (!DATE.test(rangeTo)) found.rangeTo = t('claims.builder.rangeRequired');
      else if (DATE.test(rangeFrom) && rangeTo < rangeFrom)
        found.rangeTo = t('claims.builder.rangeOrder');
    }
    for (const code of foreign) {
      if (!isValidRate(rates[code] ?? '')) {
        found[`rate:${code}`] = t('claims.builder.rateRequiredFor', { currency: code });
      }
    }
    setProblems(found);
    if (Object.keys(found).length > 0) return;
    setFormError(null);
    const body: ClaimInput = {
      title: title.trim(),
      currency,
      ...(existingPayer ? { payer_id: payer } : { payer_name: payerName.trim() }),
      ...(periodFrom ? { period_from: periodFrom } : {}),
      ...(periodTo ? { period_to: periodTo } : {}),
      ...(reference.trim() ? { reference_label: reference.trim() } : {}),
      ...(notes.trim() ? { notes: notes.trim() } : {}),
      ...(mode === 'hand' && chosen.length > 0
        ? { items: chosen.map((e) => ({ transaction_id: e.transaction_id })) }
        : {}),
      ...(mode === 'range' ? { range: { from: rangeFrom, to: rangeTo } } : {}),
      ...(foreign.length > 0
        ? {
            fx_rates: foreign.map((code) => ({ currency: code, rate: (rates[code] ?? '').trim() })),
          }
        : {}),
    };
    try {
      const claim = await create.mutateAsync(body);
      toast.show({ tone: 'success', title: t('claims.builder.done') });
      void navigate(claimPath(claim.id));
    } catch (error) {
      const message = claimsErrorMessage(error, t, formatLocale);
      setFormError(message);
      // A rate the server still needs goes on that currency's field too.
      const detail = errorDetail(error);
      const missing =
        detail?.code === 'fx_rate_required' ? detailParam(detail.params, 'currency') : null;
      if (missing) setProblems({ [`rate:${missing}`]: message });
    }
  };

  /** The amount in the claim currency at the entered rate (a preview), with the rate shown. */
  const conversion = (e: ReimbursableExpense) => {
    if (e.amount.currency === currency) return null;
    const rate = (rates[e.amount.currency] ?? '').trim();
    const converted = isValidRate(rate) ? previewConversion(e.amount.amount, rate, exponent) : null;
    return (
      <p className="text-sm text-fg-muted">
        {converted
          ? t('claims.builder.convertedAt', {
              amount: `${converted} ${currency}`,
              rate,
              claim: currency,
              expense: e.amount.currency,
            })
          : t('claims.builder.needsRate', { currency: e.amount.currency })}
      </p>
    );
  };

  const describe = (e: ReimbursableExpense) =>
    [formatLocalDate(e.local_date, formatLocale), e.category?.name, e.merchant_name]
      .filter(Boolean)
      .join(' · ');

  const row = (e: ReimbursableExpense) => {
    const ticked = selected.has(e.transaction_id);
    return (
      <li key={e.transaction_id} className="space-y-2 border-b border-line py-3 last:border-b-0">
        <div className="flex flex-wrap items-start justify-between gap-3">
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
        </div>
      </li>
    );
  };

  const rangeRow = (e: ReimbursableExpense) => (
    <li
      key={e.transaction_id}
      className="flex flex-wrap items-start justify-between gap-3 border-b border-line py-3.5 first:pt-0 last:border-b-0 last:pb-0"
    >
      <div className="min-w-0">
        <p className="font-semibold text-fg">
          {e.description ?? e.merchant_name ?? t('claims.items.noDescription')}
        </p>
        <p className="text-sm text-fg-muted">{describe(e)}</p>
      </div>
      <div className="text-end">
        <MoneyText money={e.amount} className="font-semibold" />
        {conversion(e)}
      </div>
    </li>
  );

  const rangeFields = (
    <div className="grid gap-4 sm:grid-cols-2">
      <TextField
        type="date"
        label={t('claims.builder.rangeFrom')}
        value={rangeFrom}
        error={problems.rangeFrom}
        onChange={(event) => {
          setRangeFrom(event.target.value);
        }}
      />
      <TextField
        type="date"
        label={t('claims.builder.rangeTo')}
        value={rangeTo}
        error={problems.rangeTo}
        onChange={(event) => {
          setRangeTo(event.target.value);
        }}
      />
    </div>
  );

  let expenseList;
  if (!existingPayer && mode === 'hand') {
    expenseList = <p className="text-fg">{t('claims.builder.choosePayerFirst')}</p>;
  } else if (mode === 'range') {
    let preview;
    if (!existingPayer) {
      preview = <p className="text-fg">{t('claims.builder.choosePayerFirst')}</p>;
    } else if (!rangeReady) {
      preview = <p className="text-fg">{t('claims.builder.rangeChooseDates')}</p>;
    } else if (ranged.isPending) {
      preview = (
        <LoadingState label={t('claims.builder.expensesLoading')}>
          <Skeleton className="h-24 w-full" aria-hidden="true" />
        </LoadingState>
      );
    } else if (ranged.isError) {
      preview = (
        <ErrorState
          titleAs="p"
          title={t('claims.builder.expensesError')}
          error={ranged.error}
          retrying={ranged.isFetching}
          onRetry={() => {
            void ranged.refetch();
          }}
        />
      );
    } else if (ranged.data.length === 0) {
      preview = (
        <EmptyState
          titleAs="p"
          icon="receipt"
          title={t('claims.builder.noExpensesInRange')}
          description={t('claims.builder.noExpensesBody')}
        />
      );
    } else {
      preview = (
        <>
          <p className="mb-2 text-sm text-fg-muted" aria-live="polite">
            {t('claims.builder.rangeCount', { count: ranged.data.length })}
          </p>
          <ul>{ranged.data.map(rangeRow)}</ul>
        </>
      );
    }
    expenseList = (
      <div className="space-y-4">
        <p className="text-sm text-fg-muted">{t('claims.builder.rangeHelp')}</p>
        {rangeFields}
        {preview}
      </div>
    );
  } else if (expenses.isPending) {
    expenseList = (
      <LoadingState label={t('claims.builder.expensesLoading')}>
        <Skeleton className="h-24 w-full" aria-hidden="true" />
      </LoadingState>
    );
  } else if (expenses.isError) {
    expenseList = (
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
    expenseList = (
      <EmptyState
        titleAs="p"
        icon="receipt"
        title={t('claims.builder.noExpenses')}
        description={t('claims.builder.noExpensesBody')}
      />
    );
  } else {
    expenseList = (
      <>
        <div className="mb-2 flex flex-wrap items-center gap-2">
          <p className="me-auto text-sm text-fg-muted" aria-live="polite">
            {t('claims.builder.selected', { count: selected.size })}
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
        <ul>{expenses.data.map(row)}</ul>
      </>
    );
  }

  return (
    <>
      <p className="mb-2">
        <TextLink to={paths.claims}>
          <Icon name="arrow-left" className="me-1 inline size-4" />
          {t('claims.back')}
        </TextLink>
      </p>
      <PageHeader title={t('claims.builder.title')} description={t('claims.builder.description')} />
      <form
        noValidate
        className="space-y-6"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <FormAlert message={formError} />
        <Card>
          <fieldset className="grid gap-4 sm:grid-cols-2" disabled={create.isPending}>
            <TextField
              label={t('claims.builder.claimTitle')}
              value={title}
              maxLength={120}
              required
              error={problems.title}
              onChange={(event) => {
                setTitle(event.target.value);
              }}
            />
            <Select
              label={t('claims.builder.payer')}
              placeholder={t('claims.builder.payerChoose')}
              value={payer}
              error={problems.payer}
              options={[
                ...(payers.data ?? [])
                  .filter((p) => !p.archived)
                  .map((p) => ({ value: p.id, label: p.name })),
                { value: NEW_PAYER, label: t('claims.builder.payerNew') },
              ]}
              onChange={(event) => {
                setPayer(event.target.value);
                setSelected(new Set());
              }}
            />
            {payer === NEW_PAYER ? (
              <TextField
                label={t('claims.builder.payerName')}
                value={payerName}
                maxLength={80}
                error={problems.payerName}
                onChange={(event) => {
                  setPayerName(event.target.value);
                }}
              />
            ) : null}
            <Select
              label={t('claims.builder.currency')}
              help={t('claims.builder.currencyHelp')}
              value={currency}
              error={problems.currency}
              options={currencyOptions(currencies.data, formatLocale, currency)}
              onChange={(event) => {
                setCurrency(event.target.value);
              }}
            />
            <TextField
              type="date"
              label={t('claims.builder.periodFrom')}
              optional
              value={periodFrom}
              onChange={(event) => {
                setPeriodFrom(event.target.value);
              }}
            />
            <TextField
              type="date"
              label={t('claims.builder.periodTo')}
              optional
              value={periodTo}
              onChange={(event) => {
                setPeriodTo(event.target.value);
              }}
            />
            <TextField
              label={t('claims.builder.reference')}
              help={t('claims.builder.referenceHelp')}
              optional
              maxLength={40}
              value={reference}
              onChange={(event) => {
                setReference(event.target.value);
              }}
            />
            <TextArea
              label={t('claims.builder.notes')}
              optional
              maxLength={2000}
              value={notes}
              onChange={(event) => {
                setNotes(event.target.value);
              }}
            />
          </fieldset>
        </Card>
        <Card title={t('claims.builder.expenses')} description={t('claims.builder.expensesHelp')}>
          <div className="space-y-4">
            <RadioGroup
              legend={t('claims.builder.mode')}
              variant="cards"
              value={mode}
              onChange={(next) => {
                setMode(next);
                setProblems({});
              }}
              options={[
                { value: 'hand', label: t('claims.builder.modeHand') },
                { value: 'range', label: t('claims.builder.modeRange') },
              ]}
            />
            {expenseList}
          </div>
        </Card>
        {foreign.length > 0 ? (
          <Card title={t('claims.builder.rates')} description={t('claims.builder.ratesHelp')}>
            <div className="grid gap-4 sm:grid-cols-2">
              {foreign.map((code) => (
                <TextField
                  key={code}
                  label={t('claims.builder.rate', { claim: currency, expense: code })}
                  inputMode="decimal"
                  value={rates[code] ?? ''}
                  error={problems[`rate:${code}`]}
                  help={t('claims.builder.rateFormula', { claim: currency, expense: code })}
                  onChange={(event) => {
                    setRates({ ...rates, [code]: event.target.value });
                  }}
                />
              ))}
            </div>
          </Card>
        ) : null}
        <Button type="submit" loading={create.isPending} className="min-h-12">
          {t('claims.builder.submit')}
        </Button>
      </form>
    </>
  );
}
