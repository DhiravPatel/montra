import { useId, useState } from 'react';
import { Icon } from '@/shared/components/Icon';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { estimateLabel, figureLabel, inputKeyLabel, roundingLabel } from '../labels';
import type { LoanExplanation } from '../types';

/**
 * "Estimate", naming the assumption it rests on (never a bare word): the
 * figures depend on it, so the person can judge them.
 */
export function EstimateNote({ estimate }: { estimate: NonNullable<LoanExplanation['estimate']> }) {
  const t = useT();
  return (
    <p className="flex items-start gap-2 text-sm text-fg">
      <span className="inline-flex shrink-0 items-center gap-1 rounded-full border border-warning/40 bg-warning-soft px-2 py-0.5 text-xs font-semibold text-fg">
        <Icon name="info" className="size-3.5" />
        {t('loans.estimate.tag')}
      </span>
      <span>{t(estimateLabel[estimate])}</span>
    </p>
  );
}

/** Formula, inputs, the exact value and the rounding of one figure. */
function ExplanationBody({ explanation }: { explanation: LoanExplanation }) {
  const t = useT();
  return (
    <div className="space-y-3 border-s-2 border-accent py-1 ps-4 text-sm text-fg">
      {explanation.estimate ? <EstimateNote estimate={explanation.estimate} /> : null}
      <dl className="space-y-2">
        <div>
          <dt className="font-medium text-fg-muted">{t('loans.explain.formula')}</dt>
          <dd>
            <code className="font-mono break-words whitespace-pre-wrap text-fg">
              {explanation.formula}
            </code>
          </dd>
        </div>
        {explanation.inputs.length > 0 ? (
          <div>
            <dt className="font-medium text-fg-muted">{t('loans.explain.inputs')}</dt>
            <dd>
              <ul className="mt-1 space-y-1">
                {explanation.inputs.map((input) => (
                  <li
                    key={`${input.key}-${input.symbol}`}
                    className="flex flex-wrap items-baseline gap-x-2"
                  >
                    <span>{t(inputKeyLabel[input.key])}</span>
                    <code className="font-mono text-fg-muted">{input.symbol}</code>
                    <span aria-hidden="true">=</span>
                    <span className="sr-only">{t('loans.explain.equals')}</span>
                    <span className="font-medium tabular-nums">{input.value}</span>
                  </li>
                ))}
              </ul>
            </dd>
          </div>
        ) : null}
        {explanation.exact ? (
          <div className="flex flex-wrap gap-x-2">
            <dt className="font-medium text-fg-muted">{t('loans.explain.exact')}</dt>
            <dd className="tabular-nums">{explanation.exact}</dd>
          </div>
        ) : null}
        <div className="flex flex-wrap gap-x-2">
          <dt className="font-medium text-fg-muted">{t('loans.explain.result')}</dt>
          <dd className="font-semibold tabular-nums">{explanation.result}</dd>
        </div>
        <div className="flex flex-wrap gap-x-2">
          <dt className="font-medium text-fg-muted">{t('loans.explain.rounding')}</dt>
          <dd>{t(roundingLabel[explanation.rounding])}</dd>
        </div>
      </dl>
    </div>
  );
}

/**
 * The disclosure every computed figure carries (WAVE3 §0 "Calculations are
 * shown"): a button naming the figure, with aria-expanded and
 * aria-controls, that shows its formula, inputs, exact value and rounding.
 */
export function FigureExplanation({
  explanation,
  className,
}: {
  explanation: LoanExplanation | undefined;
  className?: string;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const id = useId();
  if (!explanation) return null;
  const figure = t(figureLabel[explanation.figure]);
  return (
    <div className={className}>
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
        {t('loans.explain.how', { figure })}
      </button>
      <div id={id} hidden={!open} className="mt-2">
        {open ? <ExplanationBody explanation={explanation} /> : null}
      </div>
    </div>
  );
}

/** Every explanation a response carries, one disclosure each. */
export function ExplanationList({
  explanations,
  exclude = [],
}: {
  explanations: readonly LoanExplanation[];
  exclude?: readonly LoanExplanation['figure'][];
}) {
  const t = useT();
  const shown = explanations.filter((item) => !exclude.includes(item.figure));
  if (shown.length === 0) return null;
  return (
    <section aria-label={t('loans.explain.all')} className="space-y-1">
      <h3 className="text-sm font-semibold text-fg">{t('loans.explain.all')}</h3>
      <ul className="space-y-1">
        {shown.map((item, index) => (
          <li key={`${item.figure}-${index}`}>
            <FigureExplanation explanation={item} />
          </li>
        ))}
      </ul>
    </section>
  );
}
