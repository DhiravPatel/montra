import type { ReactNode } from 'react';

/**
 * A data table that scrolls sideways on its own when it is wider than the
 * screen (at 200 % text), so the page itself never does. The scrolling
 * region is focusable and named, so keyboard users can scroll it too.
 */
export function TableFrame({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div
      role="region"
      aria-label={label}
      // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- a scrollable region needs focus to scroll by keyboard (WCAG 2.1.1)
      tabIndex={0}
      className="overflow-x-auto rounded-md focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
    >
      {children}
    </div>
  );
}

export const thClass = 'py-2 pe-4 text-start font-medium';
export const thEndClass = 'py-2 pe-4 text-end font-medium';
export const tdClass = 'py-2 pe-4 align-top';
export const tdEndClass = 'py-2 pe-4 text-end align-top';
