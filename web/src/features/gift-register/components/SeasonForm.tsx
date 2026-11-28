import { type SyntheticEvent, useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyField } from '@/shared/components/MoneyField';
import { TextField } from '@/shared/components/TextField';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { readAmount } from '../amount';
import { CurrencySelect } from './CurrencySelect';

export interface SeasonValues {
  name: string;
  startsOn: string;
  endsOn: string;
  budgets: { currency: string; amount: string }[];
}

export interface SeasonSubmit {
  name: string;
  starts_on: string;
  ends_on: string;
  budgets: { currency: string; amount: string }[];
}

/** A season: a date range and one budget per currency (never added across currencies). */
export function SeasonForm({
  initial,
  submitLabel,
  pending,
  error,
  onSubmit,
  onCancel,
}: {
  initial: SeasonValues;
  submitLabel: string;
  pending: boolean;
  error: string | null;
  onSubmit: (values: SeasonSubmit) => void;
  onCancel?: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const currencies = useCurrencies();
  const [values, setValues] = useState(initial);
  const [errors, setErrors] = useState<Record<string, string | undefined>>({});
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    const next: Record<string, string | undefined> = {};
    if (!values.name.trim()) next.name = t('gifts.season.nameRequired');
    if (!values.startsOn) next.startsOn = t('gifts.season.dateRequired');
    if (!values.endsOn) next.endsOn = t('gifts.season.dateRequired');
    else if (values.startsOn && values.endsOn < values.startsOn)
      next.endsOn = t('gifts.season.endBeforeStart');
    const budgets: SeasonSubmit['budgets'] = [];
    const seen = new Set<string>();
    values.budgets.forEach((b, i) => {
      if (!b.amount.trim()) return;
      if (seen.has(b.currency)) {
        next[`budget${i}`] = t('gifts.season.budgetDuplicate');
        return;
      }
      seen.add(b.currency);
      const r = readAmount(
        b.amount,
        formatLocale,
        b.currency,
        exponentFor(currencies.data, b.currency),
        t,
      );
      if (r.ok) budgets.push({ currency: b.currency, amount: r.value });
      else next[`budget${i}`] = r.message;
    });
    setErrors(next);
    if (Object.values(next).some(Boolean)) return;
    onSubmit({
      name: values.name.trim(),
      starts_on: values.startsOn,
      ends_on: values.endsOn,
      budgets,
    });
  };
  const setBudget = (i: number, patch: Partial<SeasonValues['budgets'][number]>) => {
    setValues((v) => ({
      ...v,
      budgets: v.budgets.map((b, j) => (j === i ? { ...b, ...patch } : b)),
    }));
  };
  return (
    <form onSubmit={submit} className="space-y-4" noValidate>
      <FormAlert message={error} />
      <TextField
        label={t('gifts.season.name')}
        help={t('gifts.season.nameHelp')}
        value={values.name}
        maxLength={80}
        error={errors.name}
        onChange={(e) => {
          setValues((v) => ({ ...v, name: e.target.value }));
        }}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          label={t('gifts.season.starts')}
          type="date"
          value={values.startsOn}
          error={errors.startsOn}
          onChange={(e) => {
            setValues((v) => ({ ...v, startsOn: e.target.value }));
          }}
        />
        <TextField
          label={t('gifts.season.ends')}
          type="date"
          value={values.endsOn}
          error={errors.endsOn}
          onChange={(e) => {
            setValues((v) => ({ ...v, endsOn: e.target.value }));
          }}
        />
      </div>
      <fieldset className="space-y-3">
        <legend className="text-sm font-medium text-fg">{t('gifts.season.budgets')}</legend>
        <p className="text-sm text-fg-muted">{t('gifts.season.budgetsHelp')}</p>
        {values.budgets.map((b, i) => (
          <div key={i} className="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
            <MoneyField
              label={t('gifts.season.budgetAmount', { n: i + 1 })}
              currency={b.currency}
              optional
              value={b.amount}
              error={errors[`budget${i}`]}
              onChange={(e) => {
                setBudget(i, { amount: e.target.value });
              }}
            />
            <CurrencySelect
              value={b.currency}
              label={t('gifts.season.budgetCurrency', { n: i + 1 })}
              onChange={(currency) => {
                setBudget(i, { currency });
              }}
            />
            {values.budgets.length > 1 ? (
              <Button
                variant="ghost"
                onClick={() => {
                  setValues((v) => ({ ...v, budgets: v.budgets.filter((_, j) => j !== i) }));
                }}
              >
                <Icon name="trash" className="size-4" />
                <span className="sr-only">{t('gifts.season.removeBudget', { n: i + 1 })}</span>
              </Button>
            ) : null}
          </div>
        ))}
        {values.budgets.length < 10 ? (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setValues((v) => ({
                ...v,
                budgets: [...v.budgets, { currency: v.budgets[0]?.currency ?? 'INR', amount: '' }],
              }));
            }}
          >
            {t('gifts.season.addBudget')}
          </Button>
        ) : null}
      </fieldset>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" loading={pending}>
          {submitLabel}
        </Button>
        {onCancel ? (
          <Button variant="secondary" onClick={onCancel} disabled={pending}>
            {t('common.cancel')}
          </Button>
        ) : null}
      </div>
    </form>
  );
}
