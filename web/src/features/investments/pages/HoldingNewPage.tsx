import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { holdingPath, paths } from '@/shared/config/paths';
import { currencyOptions, useCurrencies } from '@/shared/currency/api';
import { useAccounts } from '@/shared/finance/reference';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import { useI18n } from '@/shared/i18n/I18nContext';
import { BackLink } from '../components/BackLink';
import { investmentsApi } from '../api';
import { MaturityBlock } from '../components/MaturityBlock';
import { investmentErrorMessage, investmentFieldErrors } from '../errors';
import { cleanDecimal, todayIn } from '../form';
import { investmentKeys } from '../keys';
import {
  COMPOUNDINGS,
  compoundingLabel,
  goldFormLabel,
  HOLDING_TYPES,
  holdingTypeLabel,
  isDeposit,
  isProjectable,
} from '../labels';
import type { Compounding, GoldForm, HoldingInput, HoldingType } from '../types';

/**
 * Add a holding (WAVE3 §3.2): any type, labels only (an account or folio
 * number is refused; at most its last 4 characters are kept), an optional
 * linked account, deposit terms with a live maturity preview "as per these
 * terms", a PPF/EPF estimate rate, a SIP schedule and an opening flow.
 */
export function HoldingNewPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('investments.new.title'));
  const user = useCurrentUser();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const currencies = useCurrencies();
  const accounts = useAccounts();
  const [type, setType] = useState<HoldingType>('fd');
  const [goldForm, setGoldForm] = useState<GoldForm>('physical');
  const [label, setLabel] = useState('');
  const [institution, setInstitution] = useState('');
  const [ref, setRef] = useState('');
  const [currency, setCurrency] = useState(user.base_currency);
  const [accountId, setAccountId] = useState('');
  const [counted, setCounted] = useState(false);
  const [startedOn, setStartedOn] = useState(todayIn(user.timezone));
  const [maturityDate, setMaturityDate] = useState('');
  const [amount, setAmount] = useState('');
  const [rate, setRate] = useState('');
  const [compounding, setCompounding] = useState<Compounding>('quarterly');
  const [months, setMonths] = useState('12');
  const [days, setDays] = useState('0');
  const [bank, setBank] = useState('');
  const [projRate, setProjRate] = useState('');
  const [projContrib, setProjContrib] = useState('');
  const [opening, setOpening] = useState('');
  const [openingUnits, setOpeningUnits] = useState('');
  const [sipAmount, setSipAmount] = useState('');
  const [sipDay, setSipDay] = useState('5');
  const [sipStart, setSipStart] = useState('');
  const [notes, setNotes] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);

  const deposit = isDeposit(type);
  const calcInput = {
    holding_type: type === 'rd' ? ('rd' as const) : ('fd' as const),
    currency,
    amount: cleanDecimal(amount),
    rate_percent: rate.trim(),
    tenure_months: Number(months) || 0,
    ...(type === 'fd' ? { compounding, tenure_days: Number(days) || 0 } : {}),
    started_on: startedOn,
  };
  // Debounce the text form of the input: a new object every render would never settle.
  const debouncedText = useDebouncedValue(JSON.stringify(calcInput), 400);
  const debounced = useMemo(() => JSON.parse(debouncedText) as typeof calcInput, [debouncedText]);
  const preview = useQuery({
    queryKey: ['finance', 'investments', 'calculate', debounced],
    queryFn: () => investmentsApi.calculate(debounced),
    enabled: deposit && debounced.amount !== '' && debounced.rate_percent !== '',
    retry: false,
  });

  const create = useMutation({
    mutationFn: (body: HoldingInput) => investmentsApi.create(body, idempotency.key),
    onSuccess: (detail) => {
      idempotency.renew();
      void queryClient.invalidateQueries({ queryKey: investmentKeys.all });
      void navigate(holdingPath(detail.holding.id));
    },
    onError: (error) => {
      setErrors(investmentFieldErrors(error, t));
      setFormError(investmentErrorMessage(error, t, formatLocale));
    },
  });

  const eligibleAccounts = (accounts.data ?? []).filter(
    (account) =>
      !account.is_liability && account.status !== 'closed' && account.currency === currency,
  );

  function submit(event: { preventDefault: () => void }) {
    event.preventDefault();
    setErrors({});
    setFormError(null);
    if (!label.trim()) {
      setErrors({ label: t('investments.new.labelRequired') });
      return;
    }
    const body: HoldingInput = {
      holding_type: type,
      label: label.trim(),
      currency,
      started_on: startedOn,
      ...(type === 'gold' ? { gold_form: goldForm } : {}),
      ...(institution.trim() ? { institution_label: institution.trim() } : {}),
      ...(ref.trim() ? { ref_last4: ref.trim() } : {}),
      ...(accountId ? { linked_account_id: accountId, counted_in_account: counted } : {}),
      ...(notes.trim() ? { notes: notes.trim() } : {}),
    };
    if (deposit) {
      body.amount = cleanDecimal(amount);
      body.rate_percent = rate.trim();
      body.tenure_months = Number(months) || 0;
      if (type === 'fd') {
        body.compounding = compounding;
        body.tenure_days = Number(days) || 0;
      }
      if (bank.trim()) body.bank_maturity = cleanDecimal(bank);
    } else {
      if (maturityDate) body.maturity_date = maturityDate;
      if (opening.trim()) body.opening_amount = cleanDecimal(opening);
      if (openingUnits.trim()) body.opening_units = cleanDecimal(openingUnits);
      if (sipAmount.trim()) {
        body.sip = {
          amount: cleanDecimal(sipAmount),
          day: Number(sipDay) || 1,
          start: sipStart || startedOn,
        };
      }
    }
    if (isProjectable(type) && projRate.trim()) {
      body.projection_rate_percent = projRate.trim();
      if (projContrib.trim()) body.projection_contribution = cleanDecimal(projContrib);
    }
    create.mutate(body);
  }

  return (
    <>
      <BackLink to={paths.investments} label={t('investments.backToPortfolio')} />
      <PageHeader
        title={t('investments.new.title')}
        description={t('investments.new.description')}
      />
      <form noValidate onSubmit={submit} className="space-y-6">
        <FormAlert message={formError} />
        <Card title={t('investments.new.basics')}>
          <div className="grid gap-4 sm:grid-cols-2">
            <Select
              label={t('investments.field.type')}
              value={type}
              onChange={(event) => {
                setType(event.target.value as HoldingType);
              }}
              options={HOLDING_TYPES.map((value) => ({ value, label: t(holdingTypeLabel[value]) }))}
            />
            {type === 'gold' ? (
              <Select
                label={t('investments.field.goldForm')}
                value={goldForm}
                onChange={(event) => {
                  setGoldForm(event.target.value as GoldForm);
                }}
                options={(['physical', 'digital', 'sgb'] as const).map((value) => ({
                  value,
                  label: t(goldFormLabel[value]),
                }))}
              />
            ) : null}
            <TextField
              label={t('investments.field.label')}
              help={t('investments.field.labelHelp')}
              value={label}
              error={errors.label}
              onChange={(event) => {
                setLabel(event.target.value);
              }}
            />
            <TextField
              label={t('investments.field.institution')}
              optional
              value={institution}
              error={errors.institution_label}
              onChange={(event) => {
                setInstitution(event.target.value);
              }}
            />
            <TextField
              label={t('investments.field.ref')}
              help={t('investments.field.refHelp')}
              optional
              maxLength={4}
              value={ref}
              error={errors.ref_last4}
              onChange={(event) => {
                setRef(event.target.value);
              }}
            />
            <Select
              label={t('investments.field.currency')}
              value={currency}
              onChange={(event) => {
                setCurrency(event.target.value);
                setAccountId('');
              }}
              options={currencyOptions(currencies.data, formatLocale, currency)}
            />
            <TextField
              type="date"
              label={t('investments.field.startedOn')}
              value={startedOn}
              error={errors.started_on}
              onChange={(event) => {
                setStartedOn(event.target.value);
              }}
            />
            <Select
              label={t('investments.field.account')}
              help={t('investments.field.accountHelp')}
              optional
              value={accountId}
              onChange={(event) => {
                setAccountId(event.target.value);
                if (!event.target.value) setCounted(false);
              }}
              options={[
                { value: '', label: t('investments.field.noAccount') },
                ...eligibleAccounts.map((account) => ({ value: account.id, label: account.name })),
              ]}
              error={errors.linked_account_id}
            />
          </div>
          {accountId ? (
            <div className="mt-4">
              <Checkbox
                label={t('investments.field.counted')}
                description={t('investments.field.countedHelp')}
                checked={counted}
                onChange={(event) => {
                  setCounted(event.target.checked);
                }}
              />
            </div>
          ) : null}
        </Card>

        {deposit ? (
          <Card title={t('investments.new.terms')} description={t('investments.new.termsHelp')}>
            <div className="grid gap-4 sm:grid-cols-2">
              <TextField
                label={
                  type === 'fd'
                    ? t('investments.field.principal')
                    : t('investments.field.installment')
                }
                inputMode="decimal"
                value={amount}
                error={errors.amount}
                onChange={(event) => {
                  setAmount(event.target.value);
                }}
              />
              <TextField
                label={t('investments.field.ratePercent')}
                inputMode="decimal"
                value={rate}
                error={errors.rate_percent}
                onChange={(event) => {
                  setRate(event.target.value);
                }}
              />
              {type === 'fd' ? (
                <Select
                  label={t('investments.field.compounding')}
                  value={compounding}
                  onChange={(event) => {
                    setCompounding(event.target.value as Compounding);
                  }}
                  options={COMPOUNDINGS.map((value) => ({
                    value,
                    label: t(compoundingLabel[value]),
                  }))}
                />
              ) : null}
              <TextField
                label={t('investments.field.months')}
                inputMode="numeric"
                value={months}
                error={errors.tenure_months}
                onChange={(event) => {
                  setMonths(event.target.value);
                }}
              />
              {type === 'fd' ? (
                <TextField
                  label={t('investments.field.days')}
                  inputMode="numeric"
                  value={days}
                  error={errors.tenure_days}
                  onChange={(event) => {
                    setDays(event.target.value);
                  }}
                />
              ) : null}
              <TextField
                label={t('investments.field.bankMaturity')}
                help={t('investments.field.bankMaturityHelp')}
                optional
                inputMode="decimal"
                value={bank}
                error={errors.bank_maturity}
                onChange={(event) => {
                  setBank(event.target.value);
                }}
              />
            </div>
            <div className="mt-5" aria-live="polite">
              {preview.data ? (
                <section aria-label={t('investments.new.preview')}>
                  <h3 className="mb-2 font-medium text-fg">{t('investments.new.preview')}</h3>
                  <MaturityBlock maturity={preview.data.maturity} />
                </section>
              ) : preview.isError ? (
                <p className="text-sm text-fg-muted">{t('investments.new.previewUnavailable')}</p>
              ) : null}
            </div>
          </Card>
        ) : (
          <Card title={t('investments.new.amounts')}>
            <div className="grid gap-4 sm:grid-cols-2">
              <TextField
                label={t('investments.field.opening')}
                help={t('investments.field.openingHelp')}
                optional
                inputMode="decimal"
                value={opening}
                error={errors.opening_amount}
                onChange={(event) => {
                  setOpening(event.target.value);
                }}
              />
              <TextField
                label={t('investments.field.openingUnits')}
                help={t('investments.field.unitsHelp')}
                optional
                inputMode="decimal"
                value={openingUnits}
                error={errors.opening_units}
                onChange={(event) => {
                  setOpeningUnits(event.target.value);
                }}
              />
              <TextField
                type="date"
                label={t('investments.field.maturityDate')}
                optional
                value={maturityDate}
                error={errors.maturity_date}
                onChange={(event) => {
                  setMaturityDate(event.target.value);
                }}
              />
              <TextField
                label={t('investments.field.sipAmount')}
                help={t('investments.field.sipHelp')}
                optional
                inputMode="decimal"
                value={sipAmount}
                error={errors['sip.amount']}
                onChange={(event) => {
                  setSipAmount(event.target.value);
                }}
              />
              {sipAmount.trim() ? (
                <>
                  <TextField
                    label={t('investments.field.sipDay')}
                    inputMode="numeric"
                    value={sipDay}
                    error={errors['sip.day']}
                    onChange={(event) => {
                      setSipDay(event.target.value);
                    }}
                  />
                  <TextField
                    type="date"
                    label={t('investments.field.sipStart')}
                    value={sipStart || startedOn}
                    onChange={(event) => {
                      setSipStart(event.target.value);
                    }}
                  />
                </>
              ) : null}
            </div>
          </Card>
        )}

        {isProjectable(type) ? (
          <Card
            title={t('investments.new.projection')}
            description={t('investments.new.projectionHelp')}
          >
            <div className="grid gap-4 sm:grid-cols-2">
              <TextField
                label={t('investments.field.projectionRate')}
                optional
                inputMode="decimal"
                value={projRate}
                error={errors.projection_rate_percent}
                onChange={(event) => {
                  setProjRate(event.target.value);
                }}
              />
              <TextField
                label={t('investments.field.projectionContribution')}
                optional
                inputMode="decimal"
                value={projContrib}
                error={errors.projection_contribution}
                onChange={(event) => {
                  setProjContrib(event.target.value);
                }}
              />
            </div>
          </Card>
        ) : null}

        <Card>
          <TextField
            label={t('investments.field.notes')}
            optional
            value={notes}
            error={errors.notes}
            onChange={(event) => {
              setNotes(event.target.value);
            }}
          />
        </Card>
        <Button type="submit" loading={create.isPending}>
          {t('investments.new.save')}
        </Button>
      </form>
    </>
  );
}
