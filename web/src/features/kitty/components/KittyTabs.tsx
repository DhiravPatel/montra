import { type KeyboardEvent, type ReactNode, useId, useRef } from 'react';
import { cx } from '@/shared/utils/cx';

export interface TabItem<T extends string> {
  id: T;
  label: string;
  badge?: number;
}

/**
 * Accessible tabs (WAI-ARIA tabs pattern): arrow keys, Home and End move
 * between tabs; the selected tab's panel is labelled by it.
 */
export function KittyTabs<T extends string>({
  label,
  tabs,
  selected,
  onSelect,
  children,
}: {
  label: string;
  tabs: readonly TabItem<T>[];
  selected: T;
  onSelect: (tab: T) => void;
  children: ReactNode;
}) {
  const base = useId();
  const refs = useRef<Partial<Record<string, HTMLButtonElement | null>>>({});
  const move = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    let next = -1;
    if (event.key === 'ArrowRight') next = (index + 1) % tabs.length;
    else if (event.key === 'ArrowLeft') next = (index - 1 + tabs.length) % tabs.length;
    else if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = tabs.length - 1;
    const tab = tabs[next];
    if (!tab) return;
    event.preventDefault();
    onSelect(tab.id);
    refs.current[tab.id]?.focus();
  };
  return (
    <div className="space-y-6">
      <div
        role="tablist"
        aria-label={label}
        className="-mx-1 flex gap-1.5 overflow-x-auto px-1 py-1"
      >
        {tabs.map((tab, index) => {
          const active = tab.id === selected;
          return (
            <button
              key={tab.id}
              ref={(element) => {
                refs.current[tab.id] = element;
              }}
              type="button"
              role="tab"
              id={`${base}-tab-${tab.id}`}
              aria-selected={active}
              aria-controls={`${base}-panel`}
              tabIndex={active ? 0 : -1}
              onClick={() => {
                onSelect(tab.id);
              }}
              onKeyDown={(event) => {
                move(event, index);
              }}
              className={cx(
                'inline-flex min-h-11 shrink-0 items-center gap-2 rounded-full border-2 px-4 text-sm whitespace-nowrap transition-colors motion-reduce:transition-none',
                active
                  ? 'border-accent bg-accent-soft font-bold text-fg'
                  : 'border-transparent font-medium text-fg-muted hover:bg-surface-muted hover:text-fg',
              )}
            >
              {tab.label}
              {tab.badge ? (
                <span className="rounded-full bg-accent px-2 text-xs font-semibold text-on-accent">
                  {tab.badge}
                </span>
              ) : null}
            </button>
          );
        })}
      </div>
      <div role="tabpanel" id={`${base}-panel`} aria-labelledby={`${base}-tab-${selected}`}>
        {children}
      </div>
    </div>
  );
}
