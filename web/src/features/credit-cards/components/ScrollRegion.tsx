import type { ReactNode } from 'react';
import { cx } from '@/shared/utils/cx';

/**
 * A wide table's horizontally scrolling box: a named region that takes
 * keyboard focus, so it can be scrolled without a mouse (WCAG 2.1.1).
 */
export function ScrollRegion({
  label,
  className,
  children,
}: {
  label: string;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div
      role="region"
      aria-label={label}
      // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- a scrollable region needs focus to scroll by keyboard (WCAG 2.1.1)
      tabIndex={0}
      className={cx('max-w-full overflow-x-auto', className)}
    >
      {children}
    </div>
  );
}
