import type { ReactNode } from 'react';
import { Card } from '@/shared/components/Card';
import { Disclosure } from '@/shared/components/Disclosure';
import { MoneyText } from '@/shared/components/MoneyText';
import { exponentFor, useCurrencies } from '@/shared/currency/api';
import { formatLocalDate, formatLocalDateRange } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { exactMinorToMajor, formatRate } from '../interest';
import type { IouCalculation } from '../types';

function Row({
  label,
  children,
  strong,
}: {
  label: string;
  children: ReactNode;
  strong?: boolean;
}) {
  return (
    <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-2">
      <dt className={strong ? 'font-semibold text-fg' : 'text-fg-muted'}>{label}</dt>
      <dd className={strong ? 'font-semibold text-fg' : 'text-fg'}>{children}</dd>
    </div>
  );
}

/**
 * The server's calculation, shown in full: simple interest on the remaining
 * principal, actual/365, never compounded, rounded half away from zero (the
 * rounding difference shown), and repayments going to interest first.
 */
export function CalculationCard({
  calculation,
  currency,
}: {
  calculation: IouCalculation;
  currency: string;
}) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const currencies = useCurrencies();
  const exponent = exponentFor(currencies.data, currency);
  const exact = (minor: string) => {
    const major = exactMinorToMajor(minor, exponent);
    return major === null ? minor : formatMoney({ amount: major, currency });
  };
  const rate = calculation.rate_bp;
  const accruedExact = exact(calculation.accrued_interest_exact_minor);
  return (
    <Card
      title={t('lendBorrow.calc.title')}
      description={t('lendBorrow.calc.asOf', {
        date: formatLocalDate(calculation.as_of, formatLocale),
      })}
    >
      <div className="space-y-4">
        <p className="rounded-md bg-surface-muted p-3 text-sm text-fg">
          {t('lendBorrow.calc.formula')}
        </p>
        <dl className="divide-y divide-line">
          <Row label={t('lendBorrow.calc.principal')}>
            <MoneyText money={calculation.principal} />
          </Row>
          <Row label={t('lendBorrow.calc.accrued')}>
            <MoneyText money={calculation.accrued_interest} />
          </Row>
          <Row label={t('lendBorrow.calc.repaid')}>
            <MoneyText money={calculation.repaid} />
          </Row>
          <Row label={t('lendBorrow.calc.forgiven')}>
            <MoneyText money={calculation.forgiven} />
          </Row>
          <Row label={t('lendBorrow.calc.remaining')} strong>
            <MoneyText money={calculation.remaining} />
          </Row>
        </dl>
        <dl className="grid gap-x-6 sm:grid-cols-2">
          <Row label={t('lendBorrow.calc.interestPaid')}>
            <MoneyText money={calculation.interest_paid} />
          </Row>
          <Row label={t('lendBorrow.calc.principalPaid')}>
            <MoneyText money={calculation.principal_paid} />
          </Row>
          <Row label={t('lendBorrow.calc.principalRemaining')}>
            <MoneyText money={calculation.principal_remaining} />
          </Row>
          <Row label={t('lendBorrow.calc.interestOutstanding')}>
            <MoneyText money={calculation.interest_outstanding} />
          </Row>
        </dl>
        {rate === undefined ? (
          <p className="text-sm text-fg-muted">{t('lendBorrow.calc.noInterest')}</p>
        ) : (
          <Disclosure summary={t('lendBorrow.calc.showInterest')} defaultOpen>
            <div className="space-y-3 text-sm">
              <p className="text-fg-muted">
                {t('lendBorrow.calc.rules', { rate: formatRate(rate, formatLocale) })}
              </p>
              {calculation.segments.length === 0 ? (
                <p className="text-fg-muted">{t('lendBorrow.calc.noSegments')}</p>
              ) : (
                <ol className="space-y-2">
                  {calculation.segments.map((segment) => (
                    <li
                      key={`${segment.from}-${segment.to}`}
                      className="rounded-lg bg-surface-muted p-3"
                    >
                      <p className="text-fg-muted">
                        {formatLocalDateRange(segment.from, segment.to, formatLocale)}
                      </p>
                      <p className="font-medium break-words text-fg tabular-nums">
                        {t('lendBorrow.calc.segment', {
                          principal: formatMoney(segment.principal),
                          rate: formatRate(segment.rate_bp, formatLocale),
                          days: segment.days,
                          interest: exact(segment.interest_exact_minor),
                        })}
                      </p>
                    </li>
                  ))}
                </ol>
              )}
              <p className="font-medium text-fg tabular-nums">
                {t('lendBorrow.calc.rounded', {
                  exact: accruedExact,
                  rounded: formatMoney(calculation.accrued_interest),
                })}
              </p>
              <p className="text-fg-muted tabular-nums">
                {t('lendBorrow.calc.roundingDifference', {
                  amount: exact(calculation.rounding_difference_minor),
                })}
              </p>
              <p className="text-fg-muted">{t('lendBorrow.calc.interestFirst')}</p>
            </div>
          </Disclosure>
        )}
      </div>
    </Card>
  );
}
