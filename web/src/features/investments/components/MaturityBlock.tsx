import { Disclosure } from '@/shared/components/Disclosure';
import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { compoundingLabel } from '../labels';
import type { InvestmentMaturity } from '../types';

/**
 * A deposit's maturity, labelled "As per these terms" or "As per bank",
 * with the calculation (formula, inputs, the exact value and the rounding)
 * one click away (WAVE3 §0: calculations are shown).
 */
export function MaturityBlock({ maturity }: { maturity: InvestmentMaturity }) {
  const { t, formatLocale } = useI18n();
  const calc = maturity.calculation;
  const inputs = calc.inputs;
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-baseline gap-3">
        <MoneyText money={maturity.value} className="text-2xl font-bold tracking-tight" />
        <StatusBadge tone={maturity.basis === 'bank' ? 'info' : 'neutral'} icon="info">
          {maturity.label_code === 'as_per_bank'
            ? t('investments.maturity.asPerBank')
            : t('investments.maturity.asPerTerms')}
        </StatusBadge>
      </div>
      <p className="text-sm text-fg-muted">
        {t('investments.maturity.on', { date: formatLocalDate(maturity.date, formatLocale) })}
      </p>
      {maturity.as_per_bank && maturity.bank_difference ? (
        <p className="text-sm text-fg-muted">
          {t('investments.maturity.termsWere')} <MoneyText money={maturity.as_per_terms} /> ·{' '}
          {t('investments.maturity.difference')}{' '}
          <MoneyText money={maturity.bank_difference} emphasis="signed" />
        </p>
      ) : null}
      <Disclosure summary={t('investments.maturity.showCalculation')}>
        <div className="space-y-2 text-sm">
          <p className="font-mono text-fg" data-testid="maturity-formula">
            {calc.formula}
          </p>
          <Facts>
            {inputs.principal ? (
              <Fact label={t('investments.field.principal')}>
                <MoneyText money={inputs.principal} />
              </Fact>
            ) : null}
            {inputs.installment ? (
              <Fact label={t('investments.field.installment')}>
                <MoneyText money={inputs.installment} />
              </Fact>
            ) : null}
            <Fact label={t('investments.field.rate')}>
              {t('investments.percent', { value: inputs.rate_percent })}
            </Fact>
            <Fact label={t('investments.field.compounding')}>
              {t(compoundingLabel[inputs.compounding])}
            </Fact>
            <Fact label={t('investments.field.tenure')}>
              {t('investments.tenure', { months: inputs.tenure_months, days: inputs.tenure_days })}
            </Fact>
            <Fact label={t('investments.maturity.periods')}>
              {calc.per_year > 0
                ? t('investments.maturity.periodsValue', {
                    periods: calc.periods,
                    perYear: calc.per_year,
                    months: calc.rem_months,
                    days: calc.rem_days,
                  })
                : String(calc.periods)}
            </Fact>
            <Fact label={t('investments.maturity.invested')}>
              <MoneyText money={calc.invested} />
            </Fact>
            <Fact label={t('investments.maturity.interest')}>
              <MoneyText money={calc.interest} />
            </Fact>
            <Fact label={t('investments.maturity.exact')}>
              <span className="tabular-nums" data-testid="maturity-exact">
                {calc.exact.decimal}
              </span>
            </Fact>
            <Fact label={t('investments.maturity.rounding')}>
              <span className="tabular-nums">
                {t('investments.maturity.roundingValue', {
                  exact: calc.exact.decimal,
                  rounded: calc.exact.rounded.amount,
                  difference: calc.exact.rounding_difference,
                })}
              </span>
            </Fact>
          </Facts>
          {calc.precision === '256_bit' ? (
            <p className="text-fg-muted">{t('investments.maturity.precision')}</p>
          ) : null}
        </div>
      </Disclosure>
    </div>
  );
}
