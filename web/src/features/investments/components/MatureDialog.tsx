import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { Select } from '@/shared/components/Select';
import { TextField } from '@/shared/components/TextField';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { investmentsApi } from '../api';
import { investmentErrorMessage, investmentFieldErrors } from '../errors';
import { cleanDecimal } from '../form';
import { COMPOUNDINGS, compoundingLabel } from '../labels';
import { useHoldingAction } from '../useHoldingAction';
import type { Compounding, HoldingDetail, HoldingMatureInput } from '../types';

interface MatureDialogProps {
  detail: HoldingDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onDone: (detail: HoldingDetail) => void;
}

/**
 * At maturity: record the payout (optionally a money-in transaction) or a
 * renewal, which creates the next deposit linked to this one.
 */
export function MatureDialog({ detail, open, onOpenChange, onDone }: MatureDialogProps) {
  const { t, formatLocale } = useI18n();
  const holding = detail.holding;
  const canRenew = detail.actions.renew;
  const [action, setAction] = useState<'payout' | 'renewal'>('payout');
  const [date, setDate] = useState(holding.maturity?.date ?? '');
  const [amount, setAmount] = useState(detail.maturity?.value.amount ?? '');
  const [rate, setRate] = useState(detail.terms.rate_percent ?? '');
  const [months, setMonths] = useState(String(detail.terms.tenure_months ?? 12));
  const [days, setDays] = useState(String(detail.terms.tenure_days ?? 0));
  const [compounding, setCompounding] = useState<Compounding>(
    detail.terms.compounding ?? 'quarterly',
  );
  const [installment, setInstallment] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const save = useHoldingAction(holding.id, (body: HoldingMatureInput) =>
    investmentsApi.mature(holding.id, body),
  );
  function submit(event: { preventDefault: () => void }) {
    event.preventDefault();
    setErrors({});
    setFormError(null);
    const body: HoldingMatureInput = {
      version: holding.version,
      action,
      ...(date ? { date } : {}),
      ...(amount.trim() ? { amount: cleanDecimal(amount) } : {}),
    };
    if (action === 'renewal') {
      body.renewal = {
        rate_percent: rate.trim(),
        tenure_months: Number(months) || 0,
        ...(holding.holding_type === 'fd'
          ? { compounding, tenure_days: Number(days) || 0 }
          : { amount: cleanDecimal(installment) }),
      };
    }
    save.mutate(body, {
      onSuccess: (next) => {
        onOpenChange(false);
        onDone(next);
      },
      onError: (error) => {
        setErrors(investmentFieldErrors(error, t));
        setFormError(investmentErrorMessage(error, t, formatLocale));
      },
    });
  }
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('investments.mature.title')}
      busy={save.isPending}
    >
      <form noValidate onSubmit={submit} className="space-y-4">
        <FormAlert message={formError} />
        {canRenew ? (
          <RadioGroup
            legend={t('investments.mature.what')}
            value={action}
            onChange={setAction}
            options={[
              { value: 'payout', label: t('investments.mature.payout') },
              { value: 'renewal', label: t('investments.mature.renewal') },
            ]}
          />
        ) : null}
        <TextField
          type="date"
          label={t('investments.field.date')}
          value={date}
          error={errors.date}
          onChange={(event) => {
            setDate(event.target.value);
          }}
        />
        <TextField
          label={t('investments.mature.amount')}
          help={t('investments.mature.amountHelp')}
          inputMode="decimal"
          value={amount}
          error={errors.amount}
          onChange={(event) => {
            setAmount(event.target.value);
          }}
        />
        {action === 'renewal' ? (
          <fieldset className="space-y-4">
            <legend className="font-medium text-fg">{t('investments.mature.nextTerms')}</legend>
            {holding.holding_type === 'rd' ? (
              <TextField
                label={t('investments.field.installment')}
                inputMode="decimal"
                value={installment}
                error={errors['renewal.amount']}
                onChange={(event) => {
                  setInstallment(event.target.value);
                }}
              />
            ) : null}
            <TextField
              label={t('investments.field.ratePercent')}
              inputMode="decimal"
              value={rate}
              error={errors['renewal.rate_percent']}
              onChange={(event) => {
                setRate(event.target.value);
              }}
            />
            {holding.holding_type === 'fd' ? (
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
              error={errors['renewal.tenure_months']}
              onChange={(event) => {
                setMonths(event.target.value);
              }}
            />
            {holding.holding_type === 'fd' ? (
              <TextField
                label={t('investments.field.days')}
                inputMode="numeric"
                value={days}
                onChange={(event) => {
                  setDays(event.target.value);
                }}
              />
            ) : null}
          </fieldset>
        ) : null}
        <div className="flex justify-end gap-2">
          <Button
            variant="secondary"
            type="button"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('investments.cancel')}
          </Button>
          <Button type="submit" loading={save.isPending}>
            {t('investments.mature.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
