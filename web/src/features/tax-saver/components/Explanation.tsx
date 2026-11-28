import { useId, useState } from 'react';
import { Icon } from '@/shared/components/Icon';
import { formatMoney } from '@/shared/formatting/money';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { explainInputKey } from '../labels';
import type { TaxExplanation } from '../types';

const DECIMAL = /^-?\d+(\.\d+)?$/;

/** An amount from the explanation in rupees; any other value as sent. */
function shownValue(value: string, locale: string): string {
  if (!DECIMAL.test(value)) return value;
  try {
    return formatMoney(value, 'INR', locale);
  } catch {
    return value;
  }
}

/**
 * "How is this calculated" for one category (WAVE3 §0 "Calculations are
 * shown"): a button with aria-expanded and aria-controls that shows the
 * formula, its inputs, the result and the rounding exactly as the API
 * computed them.
 */
export function CategoryExplanation({
  explanation,
  figure,
}: {
  explanation: TaxExplanation;
  /** The category's name, for the button's text. */
  figure: string;
}) {
  const { t, formatLocale } = useI18n();
  const [open, setOpen] = useState(false);
  const id = useId();
  const rounding =
    explanation.rounding === 'none (exact paise)'
      ? t('taxSaver.explain.roundingNone')
      : explanation.rounding;
  return (
    <div>
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => {
          setOpen((value) => !value);
        }}
        className="inline-flex min-h-11 max-w-full min-w-0 items-center gap-1.5 rounded-md text-start text-sm font-medium [overflow-wrap:anywhere] text-accent underline decoration-1 underline-offset-4 hover:text-accent-hover"
      >
        <Icon
          name="chevron-down"
          className={cx(
            'size-4 transition-transform motion-reduce:transition-none',
            open && 'rotate-180',
          )}
        />
        {t('taxSaver.explain.how', { figure })}
      </button>
      <div id={id} hidden={!open} className="mt-2">
        {open ? (
          <dl className="space-y-2 border-s-2 border-accent py-1 ps-4 text-sm text-fg">
            <div>
              <dt className="font-medium text-fg-muted">{t('taxSaver.explain.formula')}</dt>
              <dd>
                <code lang="en" className="font-mono break-words whitespace-pre-wrap text-fg">
                  {explanation.formula}
                </code>
              </dd>
            </div>
            {explanation.inputs.length > 0 ? (
              <div>
                <dt className="font-medium text-fg-muted">{t('taxSaver.explain.inputs')}</dt>
                <dd>
                  <ul className="mt-1 space-y-1">
                    {explanation.inputs.map((input) => {
                      const key = explainInputKey(input.name);
                      return (
                        <li key={input.name} className="flex flex-wrap items-baseline gap-x-2">
                          <span>{key ? t(key) : input.name}</span>
                          <code className="font-mono text-fg-muted">{input.name}</code>
                          <span aria-hidden="true">=</span>
                          <span className="sr-only">{t('taxSaver.explain.equals')}</span>
                          <span className="font-medium tabular-nums">
                            {input.value === 'true'
                              ? t('taxSaver.explain.yes')
                              : shownValue(input.value, formatLocale)}
                          </span>
                        </li>
                      );
                    })}
                  </ul>
                </dd>
              </div>
            ) : null}
            <div className="flex flex-wrap gap-x-2">
              <dt className="font-medium text-fg-muted">{t('taxSaver.explain.result')}</dt>
              <dd className="font-semibold tabular-nums">
                {shownValue(explanation.result, formatLocale)}
              </dd>
            </div>
            <div className="flex flex-wrap gap-x-2">
              <dt className="font-medium text-fg-muted">{t('taxSaver.explain.rounding')}</dt>
              <dd>{rounding}</dd>
            </div>
          </dl>
        ) : null}
      </div>
    </div>
  );
}
