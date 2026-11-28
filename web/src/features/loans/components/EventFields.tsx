import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Checkbox } from '@/shared/components/Checkbox';
import { MoneyField } from '@/shared/components/MoneyField';
import { RadioGroup } from '@/shared/components/RadioGroup';
import { TextField } from '@/shared/components/TextField';
import { useT } from '@/shared/i18n/I18nContext';
import { loanErrorCode, loanErrorMessage } from '../errors';
import {
  type EventErrors,
  type EventField,
  type EventValues,
  MODES_BY_KIND,
  otherModeFor,
} from '../eventForm';
import { eventModeLabel } from '../labels';
import type { LoanEventMode } from '../types';

/** The fields of one event kind (prepayment, rate change, moratorium or foreclosure). */
export function EventFields({
  values,
  errors,
  currency,
  onChange,
  showPlanned = false,
  showNote = false,
}: {
  values: EventValues;
  errors: EventErrors;
  currency: string;
  onChange: <K extends EventField>(field: K, value: EventValues[K]) => void;
  /** A one-off prepayment can be recorded as planned (not paid yet). */
  showPlanned?: boolean;
  showNote?: boolean;
}) {
  const t = useT();
  const modes = MODES_BY_KIND[values.kind];
  return (
    <div className="space-y-4">
      {values.kind === 'prepayment' || values.kind === 'foreclosure' ? (
        <>
          <MoneyField
            label={
              values.kind === 'foreclosure'
                ? t('loans.event.charge')
                : values.monthly
                  ? t('loans.event.monthlyAmount')
                  : t('loans.event.amount')
            }
            help={values.kind === 'foreclosure' ? t('loans.event.chargeHelp') : undefined}
            optional={values.kind === 'foreclosure'}
            currency={currency}
            value={values.amount}
            error={errors.amount}
            onChange={(event) => {
              onChange('amount', event.target.value);
            }}
          />
          <TextField
            label={values.monthly ? t('loans.event.fromDate') : t('loans.event.on')}
            help={t('loans.event.onHelp')}
            type="date"
            value={values.on}
            error={errors.on}
            onChange={(event) => {
              onChange('on', event.target.value);
            }}
          />
        </>
      ) : null}
      {values.kind === 'rate_change' ? (
        <TextField
          label={t('loans.event.newRate')}
          help={t('loans.form.rateHelp')}
          inputMode="decimal"
          value={values.annualRate}
          error={errors.annualRate}
          onChange={(event) => {
            onChange('annualRate', event.target.value);
          }}
        />
      ) : null}
      {values.kind === 'rate_change' || values.kind === 'moratorium' ? (
        <TextField
          label={t('loans.event.fromInstallment')}
          help={t('loans.event.fromInstallmentHelp')}
          inputMode="numeric"
          value={values.fromInstallment}
          error={errors.fromInstallment}
          onChange={(event) => {
            onChange('fromInstallment', event.target.value);
          }}
        />
      ) : null}
      {values.kind === 'moratorium' ? (
        <>
          <TextField
            label={t('loans.event.months')}
            inputMode="numeric"
            value={values.months}
            error={errors.months}
            onChange={(event) => {
              onChange('months', event.target.value);
            }}
          />
          <RadioGroup<'capitalize' | 'pay'>
            legend={t('loans.event.interest')}
            value={values.interest}
            onChange={(value) => {
              onChange('interest', value);
            }}
            options={[
              { value: 'capitalize', label: t('loans.event.interestCapitalize') },
              { value: 'pay', label: t('loans.event.interestPay') },
            ]}
          />
        </>
      ) : null}
      {modes.length > 0 && !values.monthly ? (
        <RadioGroup<LoanEventMode>
          legend={t('loans.event.mode')}
          value={values.mode}
          onChange={(value) => {
            onChange('mode', value);
          }}
          options={modes.map((mode) => ({ value: mode, label: t(eventModeLabel[mode]) }))}
        />
      ) : null}
      {values.monthly ? (
        <p className="text-sm text-fg-muted">{t('loans.event.monthlyHelp')}</p>
      ) : null}
      {showPlanned && values.kind === 'prepayment' && !values.monthly ? (
        <Checkbox
          label={t('loans.event.planned')}
          description={t('loans.event.plannedHelp')}
          checked={values.planned}
          onChange={(event) => {
            onChange('planned', event.target.checked);
          }}
        />
      ) : null}
      {showNote ? (
        <TextField
          label={t('loans.event.note')}
          optional
          maxLength={200}
          value={values.note}
          onChange={(event) => {
            onChange('note', event.target.value);
          }}
        />
      ) : null}
    </div>
  );
}

/**
 * Why a preview was refused, in the interface language. When the chosen
 * mode can't work (keeping the EMI never repays the loan:
 * emi_below_interest), it offers the other mode in one tap.
 */
export function PreviewProblem({
  error,
  values,
  onMode,
}: {
  error: unknown;
  values: EventValues;
  onMode: (mode: LoanEventMode) => void;
}) {
  const t = useT();
  const other = otherModeFor(loanErrorCode(error), values);
  return (
    <Alert tone="warning" live="polite">
      <div className="space-y-3">
        <p>{loanErrorMessage(error, t)}</p>
        {other ? (
          <Button
            size="sm"
            variant="secondary"
            onClick={() => {
              onMode(other);
            }}
          >
            {t('loans.event.useMode', { mode: t(eventModeLabel[other]) })}
          </Button>
        ) : null}
      </div>
    </Alert>
  );
}
