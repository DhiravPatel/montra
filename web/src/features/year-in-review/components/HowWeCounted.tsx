import { useId, useState } from 'react';
import { Icon } from '@/shared/components/Icon';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { figureLabel, ruleText } from '../labels';
import type { RecapFigure, YearReviewRecap } from '../types';

/**
 * "How we counted" beside a figure: a disclosure (aria-expanded and
 * aria-controls) with the rule in the interface language. Its accessible
 * name says which figure ("How we counted: Money in") and starts with
 * its visible text. Nothing is shown
 * for a figure the server did not explain.
 */
export function HowWeCounted({ figure, recap }: { figure: RecapFigure; recap: YearReviewRecap }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const id = useId();
  const explanation = recap.how_we_counted.find((item) => item.figure === figure);
  if (!explanation) return null;
  return (
    <div className="mt-1">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        aria-label={t('yearInReview.how.buttonFor', { figure: figureLabel(figure, t) })}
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
        {t('yearInReview.how.button')}
      </button>
      <p
        id={id}
        hidden={!open}
        className="mt-1 max-w-prose border-s-2 border-accent py-1 ps-4 text-sm text-fg"
      >
        {ruleText(explanation, t)}
      </p>
    </div>
  );
}
