import { Icon } from '@/shared/components/Icon';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';

export interface WizardStep {
  id: string;
  label: string;
}

/** Where the person is in the import (the current step is announced as such). */
export function StepIndicator({
  steps,
  current,
}: {
  steps: readonly WizardStep[];
  current: string;
}) {
  const t = useT();
  const index = steps.findIndex((step) => step.id === current);
  return (
    <nav aria-label={t('splitwise.steps.label')} className="mb-6">
      <ol className="flex flex-wrap gap-x-5 gap-y-2 text-sm">
        {steps.map((step, position) => {
          const done = position < index;
          const active = position === index;
          return (
            <li
              key={step.id}
              aria-current={active ? 'step' : undefined}
              className={cx(
                'flex items-center gap-2',
                active ? 'font-bold text-fg' : done ? 'font-medium text-fg' : 'text-fg-muted',
              )}
            >
              <span
                aria-hidden="true"
                className={cx(
                  'inline-flex size-7 shrink-0 items-center justify-center rounded-full border text-xs font-bold',
                  active
                    ? 'border-accent bg-accent text-on-accent'
                    : done
                      ? 'border-transparent bg-accent-soft text-accent'
                      : 'border-line-strong',
                )}
              >
                {done ? <Icon name="check" className="size-3.5" /> : position + 1}
              </span>
              <span>
                <span className="sr-only">
                  {t('splitwise.steps.position', {
                    number: position + 1,
                    total: steps.length,
                  })}{' '}
                </span>
                {step.label}
                {done ? <span className="sr-only"> {t('splitwise.steps.done')}</span> : null}
              </span>
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
