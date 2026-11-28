import { cx } from '@/shared/utils/cx';

export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger';
export type ButtonSize = 'md' | 'sm';

// A label stays on one line while it fits: in a row the button does not shrink
// (siblings give way first, as with a one-line label). Only when the button's
// container is narrower than the label (large text sizes, a cramped column) is
// it capped at the container's width, and the label wraps, centred, instead of
// pushing the page sideways (WCAG 1.4.4, 1.4.10). A single word longer than the
// button still breaks.
const base =
  'inline-flex max-w-full shrink-0 items-center justify-center gap-2 rounded-md border text-center font-semibold select-none ' +
  'break-words whitespace-normal ' +
  'transition-[background-color,border-color,color,box-shadow,transform] duration-150 motion-reduce:transition-none ' +
  'active:scale-[0.98] motion-reduce:active:scale-100 ' +
  'disabled:cursor-not-allowed disabled:opacity-60 aria-disabled:cursor-not-allowed aria-disabled:opacity-70';

const sizes: Record<ButtonSize, string> = {
  md: 'min-h-11 px-5 py-2 text-sm',
  sm: 'min-h-9 px-3.5 py-1.5 text-sm',
};

// A transparent border keeps buttons visible in Windows forced-colors mode.
const variants: Record<ButtonVariant, string> = {
  primary:
    'border-transparent bg-accent text-on-accent shadow-card hover:bg-accent-hover hover:shadow-raised',
  secondary: 'border-line-strong bg-surface text-fg hover:border-fg-muted hover:bg-surface-muted',
  ghost: 'border-transparent bg-transparent text-fg hover:bg-surface-muted',
  danger: 'border-transparent bg-danger text-on-danger shadow-card hover:bg-danger-hover',
};

export function buttonClasses(
  variant: ButtonVariant = 'primary',
  size: ButtonSize = 'md',
  className?: string,
): string {
  return cx(base, sizes[size], variants[variant], className);
}
