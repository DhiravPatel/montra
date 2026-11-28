import { Fragment, useId } from 'react';
import { MoneyText } from '@/shared/components/MoneyText';
import { useI18n } from '@/shared/i18n/I18nContext';
import { readParam } from '../messages';
import {
  assumptionText,
  inputText,
  opLabel,
  projectionLabel,
  projectionNote,
  roundingNote,
  stepText,
  tradeOffText,
} from '../savings';
import type { Savings, SavingsStep } from '../types';

/** The symbol between a step's operands (a list for median and minimum). */
function joiner(op: string): string {
  switch (op) {
    case 'sum':
      return ' + ';
    case 'subtract':
      return ' − ';
    default:
      return ', ';
  }
}

function StepLine({ step }: { step: SavingsStep }) {
  const { t, formatLocale } = useI18n();
  const context = { t, locale: formatLocale };
  return (
    <li className="space-y-1">
      <p className="font-semibold text-fg">{stepText(step, context)}</p>
      <p className="text-fg-muted">
        {opLabel(step.op, t)}:{' '}
        {step.operands.map((operand, index) => (
          // Operands may repeat (two equal prices), so their position is the key.
          <Fragment key={index}>
            {index > 0 ? joiner(step.op) : null}
            <MoneyText money={operand} />
          </Fragment>
        ))}
        {step.op === 'multiply_ratio' && step.numerator && step.denominator
          ? ` × ${String(step.numerator)} ÷ ${String(step.denominator)}`
          : null}{' '}
        = <MoneyText money={step.result} className="font-medium text-fg" />
      </p>
    </li>
  );
}

/**
 * A savings suggestion's numbers: what the amount is (a saving, an upper
 * bound or a cost), the 1-, 6- and 12-month horizon, every input and step
 * of the calculation, the assumptions and the trade-offs. Amounts are
 * shown exactly as the server sent them; nothing is recomputed here.
 */
export function SavingsDetails({ savings }: { savings: Savings }) {
  const { t, formatLocale } = useI18n();
  const context = { t, locale: formatLocale };
  const headingId = useId();
  const note = projectionNote(savings.projection, t);
  const rounding = roundingNote(savings.calculation.rounding, t);
  return (
    <section aria-labelledby={headingId} className="space-y-4 border-t border-line pt-4">
      <div className="space-y-1">
        <h4 id={headingId} className="font-semibold text-fg">
          {projectionLabel(savings.projection, t)}
        </h4>
        {note ? <p className="text-sm text-fg-muted">{note}</p> : null}
      </div>

      <div className="overflow-x-auto">
        <table className="w-full min-w-60 text-sm">
          <caption className="mb-2 text-start font-semibold text-fg">
            {t('insights.savings.horizon.caption')}
          </caption>
          <thead>
            <tr className="border-b border-line text-fg-muted">
              <th scope="col" className="py-2 pe-4 text-start font-medium">
                {t('insights.savings.horizon.period')}
              </th>
              <th scope="col" className="py-2 text-end font-medium">
                {t('insights.savings.horizon.amount')}
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-line">
            {savings.horizon.map((row) => (
              <tr key={row.months}>
                <th scope="row" className="py-2 pe-4 text-start font-normal text-fg">
                  {t('insights.fact.monthsValue', { count: row.months })}
                </th>
                <td className="py-2 text-end">
                  <MoneyText money={row.amount} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="space-y-3 text-sm">
        <h5 className="font-medium text-fg">{t('insights.savings.calculation')}</h5>
        <div className="space-y-1">
          <h6 className="font-medium text-fg-muted">{t('insights.savings.inputs')}</h6>
          <ul className="space-y-1">
            {savings.calculation.inputs.map((input, index) => (
              // Inputs have no ID of their own; their order is the server's.
              <li key={index} className="flex flex-wrap justify-between gap-x-4">
                <span className="text-fg">{inputText(input, context)}</span>
                <MoneyText money={input.amount} />
              </li>
            ))}
          </ul>
        </div>
        {savings.calculation.steps.length > 0 ? (
          <div className="space-y-1">
            <h6 className="font-medium text-fg-muted">{t('insights.savings.steps')}</h6>
            <ol className="list-decimal space-y-2 ps-5">
              {savings.calculation.steps.map((step, index) => (
                <StepLine key={index} step={step} />
              ))}
            </ol>
          </div>
        ) : null}
        <p className="flex flex-wrap justify-between gap-x-4 font-medium text-fg">
          <span>{t('insights.savings.result')}</span>
          <MoneyText money={savings.calculation.result} />
        </p>
        {savings.calculation.rates.length > 0 ? (
          <div className="space-y-1">
            <h6 className="font-medium text-fg-muted">{t('insights.savings.rates')}</h6>
            <ul className="space-y-1 text-fg">
              {savings.calculation.rates.map((rate, index) => (
                <li key={index}>
                  {t('insights.savings.rate', {
                    base: readParam(rate.base, 'money', context) ?? rate.base.amount,
                    numerator: rate.numerator,
                    denominator: rate.denominator,
                  })}
                </li>
              ))}
            </ul>
          </div>
        ) : null}
        {rounding ? <p className="text-fg-muted">{rounding}</p> : null}
      </div>

      <div className="grid gap-4 text-sm sm:grid-cols-2">
        <div className="space-y-1">
          <h5 className="font-medium text-fg">{t('insights.savings.assumptions')}</h5>
          <ul className="list-disc space-y-1 ps-5 text-fg">
            {savings.assumptions.map((note, index) => (
              <li key={`${note.code}-${String(index)}`}>{assumptionText(note, context)}</li>
            ))}
          </ul>
        </div>
        {savings.trade_offs.length > 0 ? (
          <div className="space-y-1">
            <h5 className="font-medium text-fg">{t('insights.savings.tradeOffs')}</h5>
            <ul className="list-disc space-y-1 ps-5 text-fg">
              {savings.trade_offs.map((note, index) => (
                <li key={`${note.code}-${String(index)}`}>{tradeOffText(note, context)}</li>
              ))}
            </ul>
          </div>
        ) : null}
      </div>
    </section>
  );
}
