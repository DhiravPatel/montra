import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { IconButton } from '@/shared/components/IconButton';
import { MoneyField } from '@/shared/components/MoneyField';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { paths } from '@/shared/config/paths';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { loansApi, usePlannerSetup } from '../api';
import { EstimateNote, ExplanationList, FigureExplanation } from '../components/Explanation';
import { findExplanation } from '../explain';
import { PlannerChart } from '../components/PlannerChart';
import { formatMonth } from '../format';
import { QueryState } from '../components/States';
import { loanErrorMessage } from '../errors';
import { loanKeys } from '../keys';
import { assumptionLabel, debtKindLabel, excludedReasonLabel, strategyLabel } from '../labels';
import type {
  LoanCardTermsInput,
  LoanPlannerDebt,
  LoanPlannerInput,
  LoanPlannerResult,
  LoanPlannerSetup,
  PlannerStrategy,
} from '../types';
import { ScrollRegion } from '../components/ScrollRegion';

interface CardTermsValues {
  apr: string;
  minDuePercent: string;
  minDueFloor: string;
}

const RATE = /^\d{1,3}([.,]\d{1,4})?$/;
const PERCENT = /^\d{1,3}([.,]\d{1,2})?$/;

function initialCards(setup: LoanPlannerSetup, locale: string): Record<string, CardTermsValues> {
  const out: Record<string, CardTermsValues> = {};
  for (const card of setup.preset.cards) {
    out[card.account_id] = {
      apr: card.apr,
      minDuePercent: card.min_due_percent,
      minDueFloor: card.min_due_floor ? decimalToInput(card.min_due_floor.amount, locale) : '',
    };
  }
  return out;
}

/** Cards whose APR and minimum-due rule are entered here (not from the card manager). */
function editableCard(debt: LoanPlannerDebt): boolean {
  return debt.kind === 'card' && debt.source !== 'card_manager';
}

function Planner({ setup }: { setup: LoanPlannerSetup }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const toast = useToast();
  const queryClient = useQueryClient();
  const currencies = useCurrencies();
  const preset = setup.preset;
  const [strategy, setStrategy] = useState<PlannerStrategy>(preset.strategy);
  const [currency, setCurrency] = useState(
    preset.currency ?? setup.currencies[0] ?? setup.debts[0]?.currency ?? '',
  );
  const [extra, setExtra] = useState(
    preset.extra_monthly ? decimalToInput(preset.extra_monthly.amount, formatLocale) : '',
  );
  const [excluded, setExcluded] = useState<ReadonlySet<string>>(() => new Set(preset.excluded));
  const [order, setOrder] = useState<string[]>(() => {
    const ids = setup.debts.map((debt) => debt.id);
    const saved = preset.custom_order.filter((id) => ids.includes(id));
    return [...saved, ...ids.filter((id) => !saved.includes(id))];
  });
  const [cards, setCards] = useState(() => initialCards(setup, formatLocale));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const exponent = exponentFor(currencies.data, currency);

  const inCurrency = setup.debts.filter((debt) => debt.currency === currency);
  const otherCurrency = setup.debts.filter((debt) => debt.currency !== currency);
  const ordered = order
    .map((id) => inCurrency.find((debt) => debt.id === id))
    .filter((debt): debt is LoanPlannerDebt => debt !== undefined && !excluded.has(debt.id));

  const build = (): LoanPlannerInput | null => {
    const found: Record<string, string> = {};
    let extraValue: string | null = null;
    if (extra.trim() !== '') {
      const parsed = normalizeDecimalInput(extra, formatLocale, { exponent, allowZero: true });
      if (parsed.ok) extraValue = parsed.value;
      else found.extra = decimalIssueMessage(parsed.issue, t, currency, exponent);
    }
    const terms: LoanCardTermsInput[] = [];
    for (const debt of setup.debts.filter(editableCard)) {
      const value = cards[debt.id];
      const filled = value && (value.apr.trim() || value.minDuePercent.trim());
      if (!filled) {
        if (debt.needs_terms && debt.currency === currency && !excluded.has(debt.id)) {
          found[`${debt.id}.apr`] = t('loans.planner.card.termsRequired');
        }
        continue;
      }
      const apr = value.apr.trim();
      const percent = value.minDuePercent.trim();
      if (!RATE.test(apr)) found[`${debt.id}.apr`] = t('loans.form.rateInvalid');
      if (!PERCENT.test(percent) || Number(percent.replace(',', '.')) === 0) {
        found[`${debt.id}.min`] = t('loans.planner.card.minInvalid');
      }
      let floor: string | null = null;
      if (value.minDueFloor.trim() !== '') {
        const parsed = normalizeDecimalInput(value.minDueFloor, formatLocale, {
          exponent: exponentFor(currencies.data, debt.currency),
          allowZero: true,
        });
        if (parsed.ok) floor = parsed.value;
        else
          found[`${debt.id}.floor`] = decimalIssueMessage(parsed.issue, t, debt.currency, exponent);
      }
      terms.push({
        account_id: debt.id,
        apr: apr.replace(',', '.'),
        min_due_percent: percent.replace(',', '.'),
        ...(floor ? { min_due_floor: floor } : {}),
      });
    }
    setErrors(found);
    if (Object.keys(found).length > 0) {
      setFormError(t('loans.form.fixErrors'));
      return null;
    }
    setFormError(null);
    return {
      strategy,
      ...(currency ? { currency } : {}),
      ...(extraValue ? { extra_monthly: extraValue } : {}),
      custom_order: order,
      excluded: [...excluded],
      cards: terms,
    };
  };

  const simulate = useMutation({
    mutationFn: (body: LoanPlannerInput) => loansApi.simulate(body),
  });
  const save = useMutation({
    mutationFn: (body: LoanPlannerInput) => loansApi.savePreset(body),
    onSuccess: (next) => {
      queryClient.setQueryData(loanKeys.planner(), next);
      toast.show({ tone: 'success', title: t('loans.planner.saved') });
    },
  });

  const move = (id: string, delta: -1 | 1) => {
    setOrder((current) => {
      const visible = current.filter((item) => ordered.some((debt) => debt.id === item));
      const index = visible.indexOf(id);
      const target = visible[index + delta];
      if (index < 0 || target === undefined) return current;
      const next = [...current];
      const a = next.indexOf(id);
      const b = next.indexOf(target);
      next[a] = target;
      next[b] = id;
      return next;
    });
  };

  const setCard = (id: string, field: keyof CardTermsValues, value: string) => {
    setCards((current) => ({
      ...current,
      [id]: { apr: '', minDuePercent: '', minDueFloor: '', ...current[id], [field]: value },
    }));
  };

  return (
    <div className="space-y-6">
      <Card title={t('loans.planner.settings')} description={t('loans.planner.settingsHelp')}>
        <div className="space-y-6">
          <FormAlert message={formError} />
          {setup.currencies.length > 1 ? (
            <Select
              label={t('loans.planner.currency')}
              help={t('loans.planner.currencyHelp')}
              options={setup.currencies.map((code) => ({ value: code, label: code }))}
              value={currency}
              onChange={(event) => {
                setCurrency(event.target.value);
              }}
            />
          ) : null}
          <fieldset className="space-y-3">
            <legend className="text-base font-semibold text-fg">{t('loans.planner.debts')}</legend>
            {inCurrency.length === 0 ? (
              <p className="text-sm text-fg-muted">{t('loans.planner.noDebtsInCurrency')}</p>
            ) : (
              <ul className="space-y-3">
                {inCurrency.map((debt) => (
                  <li key={debt.id} className="space-y-3 rounded-lg bg-surface-muted p-4">
                    <Checkbox
                      label={t('loans.planner.include', { label: debt.label })}
                      description={[
                        t(debtKindLabel[debt.kind]),
                        debt.annual_rate
                          ? t('loans.ratePercent', { rate: debt.annual_rate })
                          : null,
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                      checked={!excluded.has(debt.id)}
                      onChange={(event) => {
                        const include = event.target.checked;
                        setExcluded((current) => {
                          const next = new Set(current);
                          if (include) next.delete(debt.id);
                          else next.add(debt.id);
                          return next;
                        });
                      }}
                    />
                    <dl className="flex flex-wrap gap-x-6 gap-y-1 text-sm">
                      <div className="flex min-w-0 flex-wrap gap-x-2">
                        <dt className="text-fg-muted">{t('loans.planner.balance')}</dt>
                        <dd>
                          <MoneyText money={debt.balance} />
                        </dd>
                      </div>
                      {debt.min_payment ? (
                        <div className="flex min-w-0 flex-wrap gap-x-2">
                          <dt className="text-fg-muted">{t('loans.planner.minPayment')}</dt>
                          <dd>
                            <MoneyText money={debt.min_payment} />
                          </dd>
                        </div>
                      ) : null}
                    </dl>
                    {debt.in_loans ? (
                      <p className="text-sm text-fg-muted">
                        {t('loans.planner.card.inLoans', { amount: formatMoney(debt.in_loans) })}
                      </p>
                    ) : null}
                    {editableCard(debt) && !excluded.has(debt.id) ? (
                      <fieldset className="grid gap-3 sm:grid-cols-3">
                        <legend className="mb-2 text-sm font-medium text-fg">
                          {debt.needs_terms
                            ? t('loans.planner.card.needsTerms')
                            : t('loans.planner.card.terms')}
                        </legend>
                        <TextField
                          label={t('loans.planner.card.apr')}
                          inputMode="decimal"
                          value={cards[debt.id]?.apr ?? ''}
                          error={errors[`${debt.id}.apr`]}
                          onChange={(event) => {
                            setCard(debt.id, 'apr', event.target.value);
                          }}
                        />
                        <TextField
                          label={t('loans.planner.card.minPercent')}
                          inputMode="decimal"
                          value={cards[debt.id]?.minDuePercent ?? ''}
                          error={errors[`${debt.id}.min`]}
                          onChange={(event) => {
                            setCard(debt.id, 'minDuePercent', event.target.value);
                          }}
                        />
                        <MoneyField
                          label={t('loans.planner.card.minFloor')}
                          currency={debt.currency}
                          optional
                          value={cards[debt.id]?.minDueFloor ?? ''}
                          error={errors[`${debt.id}.floor`]}
                          onChange={(event) => {
                            setCard(debt.id, 'minDueFloor', event.target.value);
                          }}
                        />
                      </fieldset>
                    ) : null}
                  </li>
                ))}
              </ul>
            )}
            {otherCurrency.length > 0 ? (
              <p className="text-sm text-fg-muted">
                {t('loans.planner.otherCurrencies', { count: otherCurrency.length })}
              </p>
            ) : null}
          </fieldset>
          <RadioGroup<PlannerStrategy>
            legend={t('loans.planner.strategyLegend')}
            value={strategy}
            onChange={setStrategy}
            variant="cards"
            options={(['avalanche', 'snowball', 'custom'] as const).map((value) => ({
              value,
              label: t(strategyLabel[value].label),
              description: t(strategyLabel[value].help),
            }))}
          />
          {strategy === 'custom' ? (
            <section aria-labelledby="custom-order-title" className="space-y-2">
              <h3 id="custom-order-title" className="text-sm font-semibold text-fg">
                {t('loans.planner.order')}
              </h3>
              <ol className="space-y-2">
                {ordered.map((debt, index) => (
                  <li
                    key={debt.id}
                    className="flex items-center justify-between gap-3 rounded-lg bg-surface-muted py-2 ps-4 pe-2"
                  >
                    <span className="min-w-0 text-sm font-semibold break-words text-fg">
                      {index + 1}. {debt.label}
                    </span>
                    <span className="flex gap-1">
                      <IconButton
                        icon="arrow-up"
                        label={t('loans.planner.moveUp', { label: debt.label })}
                        disabled={index === 0}
                        onClick={() => {
                          move(debt.id, -1);
                        }}
                      />
                      <IconButton
                        icon="arrow-down"
                        label={t('loans.planner.moveDown', { label: debt.label })}
                        disabled={index === ordered.length - 1}
                        onClick={() => {
                          move(debt.id, 1);
                        }}
                      />
                    </span>
                  </li>
                ))}
              </ol>
            </section>
          ) : null}
          <MoneyField
            label={t('loans.planner.extra')}
            help={t('loans.planner.extraHelp')}
            currency={currency}
            optional
            value={extra}
            error={errors.extra}
            onChange={(event) => {
              setExtra(event.target.value);
            }}
          />
          {save.isError ? <FormAlert message={loanErrorMessage(save.error, t)} /> : null}
          <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
            <Button
              variant="secondary"
              loading={save.isPending}
              onClick={() => {
                const body = build();
                if (body) save.mutate(body);
              }}
            >
              {t('loans.planner.save')}
            </Button>
            <Button
              loading={simulate.isPending}
              onClick={() => {
                const body = build();
                if (body) simulate.mutate(body);
              }}
            >
              {t('loans.planner.run')}
            </Button>
          </div>
        </div>
      </Card>
      <section
        aria-labelledby="planner-result-title"
        aria-busy={simulate.isPending}
        className="space-y-6"
      >
        <h2 id="planner-result-title" className="sr-only">
          {t('loans.planner.result')}
        </h2>
        {simulate.isError ? (
          <Alert tone="danger" live="assertive">
            {loanErrorMessage(simulate.error, t)}
          </Alert>
        ) : null}
        {simulate.data ? <PlannerResult result={simulate.data} /> : null}
        {!simulate.data && !simulate.isError ? (
          <p className="text-sm text-fg-muted">{t('loans.planner.notRun')}</p>
        ) : null}
      </section>
    </div>
  );
}

function PlannerResult({ result }: { result: LoanPlannerResult }) {
  const { t, formatLocale } = useI18n();
  const plan = result.plan;
  const explain = (figure: Parameters<typeof findExplanation>[1]) =>
    findExplanation(result.explanations, figure);
  return (
    <>
      {!plan.finished ? (
        <Alert tone="warning" title={t('loans.planner.neverFinishes')} live="polite">
          {plan.diverging ? t('loans.planner.diverging') : t('loans.planner.tooLong')}
        </Alert>
      ) : null}
      <Card
        title={t('loans.planner.planTitle', { strategy: t(strategyLabel[plan.strategy].label) })}
      >
        <div className="space-y-4">
          <EstimateNote estimate="planner_assumptions" />
          <dl className="grid gap-3 sm:grid-cols-3">
            <div className="rounded-lg bg-surface-muted p-4">
              <dt className="text-sm text-fg-muted">{t('loans.planner.debtFreeOn')}</dt>
              <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                {plan.finished && plan.debt_free_on
                  ? formatMonth(plan.debt_free_on, formatLocale)
                  : t('loans.planner.notWithin')}
              </dd>
              <dd>
                <FigureExplanation explanation={explain('debt_free_date')} />
              </dd>
            </div>
            <div className="rounded-lg bg-surface-muted p-4">
              <dt className="text-sm text-fg-muted">{t('loans.planner.totalInterest')}</dt>
              <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                <MoneyText money={plan.total_interest} />
              </dd>
              <dd>
                <FigureExplanation explanation={explain('planner_total_interest')} />
              </dd>
            </div>
            <div className="rounded-lg bg-surface-muted p-4">
              <dt className="text-sm text-fg-muted">{t('loans.planner.budget')}</dt>
              <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                <MoneyText money={plan.monthly_budget} />
              </dd>
              <dd>
                <FigureExplanation explanation={explain('planner_budget')} />
              </dd>
            </div>
          </dl>
          <p className="text-sm text-fg">
            {t('loans.planner.monthsAndPaid', { count: plan.months })}{' '}
            <MoneyText money={plan.total_paid} className="font-medium" />
          </p>
          <section aria-labelledby="assumptions-title" className="space-y-1">
            <h3 id="assumptions-title" className="text-sm font-semibold text-fg">
              {t('loans.planner.assumptions')}
            </h3>
            <ul className="list-disc space-y-1 ps-5 text-sm text-fg">
              {result.assumptions.map((item) => (
                <li key={item}>{t(assumptionLabel[item])}</li>
              ))}
            </ul>
          </section>
          {result.excluded.length > 0 ? (
            <section aria-labelledby="excluded-title" className="space-y-1">
              <h3 id="excluded-title" className="text-sm font-semibold text-fg">
                {t('loans.planner.excluded')}
              </h3>
              <ul className="space-y-1 text-sm text-fg">
                {result.excluded.map((item) => (
                  <li key={item.id}>
                    {t('loans.planner.excludedItem', {
                      label: item.label,
                      reason: t(excludedReasonLabel[item.reason]),
                    })}
                  </li>
                ))}
              </ul>
            </section>
          ) : null}
          <p className="text-sm text-fg-muted">{t('loans.planner.notAdvice')}</p>
        </div>
      </Card>
      <Card title={t('loans.planner.compareTitle')} description={t('loans.planner.compareHelp')}>
        <ScrollRegion label={t('loans.tableRegion', { name: t('loans.planner.compareTitle') })}>
          <table className="w-full min-w-max border-collapse text-sm">
            <caption className="sr-only">{t('loans.planner.compareTitle')}</caption>
            <thead>
              <tr className="border-b border-line">
                <th scope="col" className="py-2 pe-4 text-start font-medium text-fg-muted">
                  {t('loans.planner.strategyLegend')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.planner.debtFreeOn')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.planner.months')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.planner.totalInterest')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.planner.interestSaved')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.planner.totalPaid')}
                </th>
              </tr>
            </thead>
            <tbody>
              {result.comparison.map((row) => (
                <tr key={row.strategy} className="border-b border-line last:border-b-0">
                  <th scope="row" className="py-2 pe-4 text-start font-normal text-fg">
                    {t(strategyLabel[row.strategy].label)}
                    {row.strategy === plan.strategy ? (
                      <span className="ms-2 text-xs text-fg-muted">
                        {t('loans.planner.chosen')}
                      </span>
                    ) : null}
                  </th>
                  <td className="py-2 pe-4 text-end tabular-nums">
                    {row.finished && row.debt_free_on
                      ? formatMonth(row.debt_free_on, formatLocale)
                      : t('loans.planner.notWithin')}
                  </td>
                  <td className="py-2 pe-4 text-end tabular-nums">{row.months}</td>
                  <td className="py-2 pe-4 text-end tabular-nums">
                    <MoneyText money={row.total_interest} />
                  </td>
                  <td className="py-2 pe-4 text-end tabular-nums">
                    {row.interest_saved ? <MoneyText money={row.interest_saved} /> : '—'}
                  </td>
                  <td className="py-2 pe-4 text-end tabular-nums">
                    <MoneyText money={row.total_paid} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </ScrollRegion>
      </Card>
      <Card title={t('loans.planner.debtsTitle')}>
        <ScrollRegion label={t('loans.tableRegion', { name: t('loans.planner.debtsTitle') })}>
          <table className="w-full min-w-max border-collapse text-sm">
            <caption className="sr-only">{t('loans.planner.debtsTitle')}</caption>
            <thead>
              <tr className="border-b border-line">
                <th scope="col" className="py-2 pe-4 text-start font-medium text-fg-muted">
                  {t('loans.planner.order')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.planner.rate')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.planner.balance')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.planner.minPayment')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.planner.interest')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                  {t('loans.planner.paidOff')}
                </th>
              </tr>
            </thead>
            <tbody>
              {plan.order
                .map((id) => plan.debts.find((debt) => debt.id === id))
                .filter((debt) => debt !== undefined)
                .map((debt, index) => (
                  <tr key={debt.id} className="border-b border-line last:border-b-0">
                    <th scope="row" className="py-2 pe-4 text-start font-normal text-fg">
                      {index + 1}. {debt.label}
                      <span className="block text-xs text-fg-muted">
                        {t(debtKindLabel[debt.kind])}
                      </span>
                    </th>
                    <td className="py-2 pe-4 text-end tabular-nums">
                      {t('loans.ratePercent', { rate: debt.annual_rate })}
                    </td>
                    <td className="py-2 pe-4 text-end tabular-nums">
                      <MoneyText money={debt.balance} />
                    </td>
                    <td className="py-2 pe-4 text-end tabular-nums">
                      <MoneyText money={debt.min_payment} />
                    </td>
                    <td className="py-2 pe-4 text-end tabular-nums">
                      <MoneyText money={debt.interest} />
                    </td>
                    <td className="py-2 pe-4 text-end tabular-nums">
                      {debt.payoff_on
                        ? formatMonth(debt.payoff_on, formatLocale)
                        : t('loans.planner.notWithin')}
                    </td>
                  </tr>
                ))}
            </tbody>
          </table>
        </ScrollRegion>
      </Card>
      {plan.months_detail.length > 0 ? (
        <Card title={t('loans.planner.chart.title')}>
          <PlannerChart result={result} />
        </Card>
      ) : null}
      <Card title={t('loans.planner.monthly')}>
        <ScrollRegion
          label={t('loans.tableRegion', { name: t('loans.planner.monthly') })}
          className="max-h-[32rem] overflow-auto rounded-lg border border-line"
        >
          <table className="w-full min-w-max border-collapse text-sm">
            <caption className="sr-only">{t('loans.planner.monthly')}</caption>
            <thead className="sticky top-0 bg-surface-muted">
              <tr>
                <th scope="col" className="px-3 py-2 text-start font-medium text-fg-muted">
                  {t('loans.planner.month')}
                </th>
                <th scope="col" className="px-3 py-2 text-end font-medium text-fg-muted">
                  {t('loans.planner.opening')}
                </th>
                <th scope="col" className="px-3 py-2 text-end font-medium text-fg-muted">
                  {t('loans.planner.payment')}
                </th>
                <th scope="col" className="px-3 py-2 text-end font-medium text-fg-muted">
                  {t('loans.planner.interest')}
                </th>
                <th scope="col" className="px-3 py-2 text-end font-medium text-fg-muted">
                  {t('loans.planner.closing')}
                </th>
              </tr>
            </thead>
            <tbody>
              {plan.months_detail.map((month) => (
                <tr key={month.n} className="border-t border-line">
                  <th scope="row" className="px-3 py-2 text-start font-normal">
                    {formatMonth(month.month, formatLocale)}
                  </th>
                  <td className="px-3 py-2 text-end tabular-nums">
                    <MoneyText money={month.opening} />
                  </td>
                  <td className="px-3 py-2 text-end tabular-nums">
                    <MoneyText money={month.payment} />
                  </td>
                  <td className="px-3 py-2 text-end tabular-nums">
                    <MoneyText money={month.interest} />
                  </td>
                  <td className="px-3 py-2 text-end tabular-nums">
                    <MoneyText money={month.closing} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </ScrollRegion>
      </Card>
      <ExplanationList
        explanations={result.explanations}
        exclude={['debt_free_date', 'planner_total_interest', 'planner_budget']}
      />
    </>
  );
}

/** The debt-free planner (WAVE3 §1.3, §1.5 D): every loan and card, one plan. Never advice. */
export function LoanPlannerPage() {
  const { t } = useI18n();
  const setup = usePlannerSetup();
  useDocumentTitle(t('loans.planner.title'));
  return (
    <>
      <p className="mb-2">
        <TextLink to={paths.loans}>{t('loans.backToList')}</TextLink>
      </p>
      <PageHeader title={t('loans.planner.title')} description={t('loans.planner.description')} />
      {setup.isPending || setup.isError ? (
        <QueryState
          isPending={setup.isPending}
          error={setup.error}
          retrying={setup.isFetching}
          onRetry={() => {
            void setup.refetch();
          }}
          loadingLabel={t('loans.planner.loading')}
          errorTitle={t('loans.planner.error')}
        />
      ) : setup.data.debts.length === 0 ? (
        <Card>
          <p className="text-fg">{t('loans.planner.empty')}</p>
          <p className="mt-2">
            <TextLink to={paths.loanNew}>{t('loans.add')}</TextLink>
          </p>
        </Card>
      ) : (
        <Planner setup={setup.data} />
      )}
    </>
  );
}
