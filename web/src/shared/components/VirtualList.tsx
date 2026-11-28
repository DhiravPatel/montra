import {
  defaultRangeExtractor,
  measureElement as measureRenderedElement,
  type Range,
  useWindowVirtualizer,
} from '@tanstack/react-virtual';
import {
  type FocusEvent,
  type KeyboardEvent,
  type ReactNode,
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
} from 'react';
import { flushSync } from 'react-dom';
import { cx } from '@/shared/utils/cx';

/**
 * Lists with at least this many loaded rows render only the rows near the
 * viewport (OPS-002): from the third "Load more" page of most lists (pages
 * are 30-50 rows). Shorter lists render every row: there is little to gain,
 * and every row stays in the accessibility tree and in find-in-page.
 */
export const VIRTUALIZE_AT = 100;

const OVERSCAN = 6;

/** Block padding per row; the first row has no top and the last no bottom (as `first:pt-0 last:pb-0`). */
const spacingClasses = {
  sm: { only: '', first: 'pb-3', middle: 'py-3', last: 'pt-3' },
  md: { only: '', first: 'pb-4', middle: 'py-4', last: 'pt-4' },
  none: { only: '', first: '', middle: '', last: '' },
} as const;

type Spacing = keyof typeof spacingClasses;

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

/** Inputs whose arrow, Home and End keys belong to the control (text, radios, selects…). */
function ownsArrowKeys(element: Element): boolean {
  if (element instanceof HTMLInputElement) {
    return !['checkbox', 'button', 'submit', 'reset', 'image'].includes(element.type);
  }
  return (
    element instanceof HTMLSelectElement ||
    element instanceof HTMLTextAreaElement ||
    (element instanceof HTMLElement && element.isContentEditable)
  );
}

function rowIndexOf(element: Element | null): number | null {
  const row = element?.closest<HTMLElement>('[data-index]');
  if (!row) return null;
  const index = Number(row.dataset.index);
  return Number.isInteger(index) ? index : null;
}

function focusablesIn(row: Element): HTMLElement[] {
  return [...row.querySelectorAll<HTMLElement>(FOCUSABLE)];
}

/** Moves focus into `row`, to the control in the same position as `slot` when it has one. */
function focusRow(row: HTMLElement, slot: number) {
  const targets = focusablesIn(row);
  (targets[slot] ?? targets[0] ?? row).focus();
}

interface VirtualListProps<T> {
  items: readonly T[];
  getKey: (item: T) => string;
  renderItem: (item: T, index: number) => ReactNode;
  /** A typical row height in px; real heights are measured once a row renders. */
  estimateSize: number;
  spacing?: Spacing;
  /** A line between rows (as `divide-y divide-line`). */
  divided?: boolean;
  className?: string;
  'aria-label'?: string;
  'aria-labelledby'?: string;
  'aria-busy'?: boolean;
  /** Render every row below this many (tests use 0 to force windowing). */
  virtualizeAt?: number;
}

/**
 * A list (`<ul>`/`<li>`) of cursor-paged rows that scrolls with the page.
 *
 * Long lists render only a window of rows (`@tanstack/react-virtual`,
 * measured heights, so rows may wrap on a phone). Accessibility:
 * - every row carries `aria-posinset`/`aria-setsize`, so a screen reader
 *   reports "12 of 340" although only some rows are in the DOM;
 * - the row holding focus (and a row being moved to) is never recycled, so
 *   focus is not lost to the page when it scrolls out of the window;
 * - rows stay in DOM order, so Tab and Shift+Tab follow the visual order;
 * - Arrow Up/Down, Home and End move between rows (to the same control in
 *   the next row when it has one), rendering the target row first.
 * "Load more" stays outside the list and keeps working: new rows append.
 */
export function VirtualList<T>({
  items,
  getKey,
  renderItem,
  estimateSize,
  spacing = 'md',
  divided = true,
  className,
  virtualizeAt = VIRTUALIZE_AT,
  ...aria
}: VirtualListProps<T>) {
  const count = items.length;
  const windowed = count >= virtualizeAt;
  const listRef = useRef<HTMLUListElement>(null);
  const [focusedIndex, setFocusedIndex] = useState<number | null>(null);
  // A row the keyboard is moving to: rendered first, then focused.
  const [pendingIndex, setPendingIndex] = useState<number | null>(null);
  const [scrollMargin, setScrollMargin] = useState(0);

  const rangeExtractor = useCallback(
    (range: Range) => {
      const indexes = new Set(defaultRangeExtractor(range));
      for (const pinned of [focusedIndex, pendingIndex]) {
        if (pinned !== null && pinned < range.count) indexes.add(pinned);
      }
      return [...indexes].sort((a, b) => a - b);
    },
    [focusedIndex, pendingIndex],
  );

  const virtualizer = useWindowVirtualizer({
    count,
    enabled: windowed,
    estimateSize: () => estimateSize,
    overscan: OVERSCAN,
    scrollMargin,
    getItemKey: (index) => {
      const item = items[index];
      return item === undefined ? index : getKey(item);
    },
    rangeExtractor,
    // jsdom (unit tests) has no layout: start from the window's size, and
    // treat a zero-height measurement as "not measured" (no real row is 0px).
    initialRect:
      typeof window === 'undefined'
        ? undefined
        : { width: window.innerWidth, height: window.innerHeight },
    measureElement: (element, entry, instance) => {
      const size = measureRenderedElement(element, entry, instance);
      return size > 0 ? size : estimateSize;
    },
    useFlushSync: false,
  });

  // Where the list starts on the page; content above it can grow or shrink.
  useLayoutEffect(() => {
    if (!windowed) return;
    const update = () => {
      const list = listRef.current;
      if (!list) return;
      const top = Math.round(list.getBoundingClientRect().top + window.scrollY);
      setScrollMargin((current) => (current === top ? current : top));
    };
    update();
    window.addEventListener('resize', update);
    const observer = new ResizeObserver(update);
    observer.observe(document.body);
    return () => {
      window.removeEventListener('resize', update);
      observer.disconnect();
    };
  }, [windowed]);

  const onFocus = (event: FocusEvent<HTMLUListElement>) => {
    setFocusedIndex(rowIndexOf(event.target));
  };

  const onBlur = (event: FocusEvent<HTMLUListElement>) => {
    const next = event.relatedTarget;
    if (!(next instanceof Node) || !event.currentTarget.contains(next)) setFocusedIndex(null);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLUListElement>) => {
    if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey)
      return;
    const target = event.target;
    // Keys from portalled content (menus, dialogs) bubble through React but are not ours.
    if (!(target instanceof HTMLElement) || !event.currentTarget.contains(target)) return;
    if (ownsArrowKeys(target)) return;
    const index = rowIndexOf(target);
    if (index === null) return;
    let next: number;
    switch (event.key) {
      case 'ArrowDown':
        next = index + 1;
        break;
      case 'ArrowUp':
        next = index - 1;
        break;
      case 'Home':
        next = 0;
        break;
      case 'End':
        next = count - 1;
        break;
      default:
        return;
    }
    if (next < 0 || next >= count || next === index) return;
    event.preventDefault();
    const current = target.closest('[data-index]');
    const slot = current ? Math.max(focusablesIn(current).indexOf(target), 0) : 0;
    // Render the target row (it may be outside the window), then focus it;
    // focusing scrolls it into view and the window follows.
    flushSync(() => {
      setPendingIndex(next);
    });
    const row = listRef.current?.querySelector<HTMLElement>(`[data-index="${String(next)}"]`);
    if (row) focusRow(row, slot);
    setPendingIndex(null);
  };

  const rowClass = (index: number) => {
    const classes = spacingClasses[spacing];
    const position =
      count === 1 ? 'only' : index === 0 ? 'first' : index === count - 1 ? 'last' : 'middle';
    return cx(classes[position], divided && index < count - 1 && 'border-b border-line');
  };

  const listProps = {
    ref: listRef,
    'aria-label': aria['aria-label'],
    'aria-labelledby': aria['aria-labelledby'],
    'aria-busy': aria['aria-busy'] === true ? true : undefined,
    onFocus,
    onBlur,
    onKeyDown,
  };

  if (!windowed) {
    return (
      <ul {...listProps} className={className}>
        {items.map((item, index) => (
          <li key={getKey(item)} data-index={index} tabIndex={-1} className={rowClass(index)}>
            {renderItem(item, index)}
          </li>
        ))}
      </ul>
    );
  }

  return (
    <ul
      {...listProps}
      className={cx('relative', className)}
      style={{ height: virtualizer.getTotalSize() }}
    >
      {virtualizer.getVirtualItems().map((row) => {
        const item = items[row.index];
        if (item === undefined) return null;
        return (
          <li
            key={row.key}
            ref={virtualizer.measureElement}
            data-index={row.index}
            tabIndex={-1}
            aria-posinset={row.index + 1}
            aria-setsize={count}
            className={cx('absolute start-0 top-0 w-full', rowClass(row.index))}
            style={{ transform: `translateY(${row.start - virtualizer.options.scrollMargin}px)` }}
          >
            {renderItem(item, row.index)}
          </li>
        );
      })}
    </ul>
  );
}
