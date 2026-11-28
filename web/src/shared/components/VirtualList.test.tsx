import { act, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { VIRTUALIZE_AT, VirtualList } from './VirtualList';

interface Row {
  id: string;
  name: string;
}

const rows = (count: number, from = 0): Row[] =>
  Array.from({ length: count }, (_, index) => ({
    id: `row-${String(from + index)}`,
    name: `Item ${String(from + index + 1)}`,
  }));

function renderRow(row: Row) {
  return (
    <div className="flex gap-2">
      <input type="checkbox" aria-label={`Select ${row.name}`} />
      <a href={`/items/${row.id}`}>{row.name}</a>
      <input type="text" aria-label={`Note for ${row.name}`} />
    </div>
  );
}

/** A paged list as the pages use it: rows, then "Load more" outside the list. */
function PagedList({ pageSize, pages }: { pageSize: number; pages: number }) {
  const [loaded, setLoaded] = useState(1);
  const items = rows(pageSize * loaded);
  return (
    <main>
      <h1>Items</h1>
      <VirtualList
        items={items}
        getKey={(row) => row.id}
        estimateSize={60}
        aria-label="Items"
        renderItem={renderRow}
      />
      {loaded < pages ? (
        <button
          type="button"
          onClick={() => {
            setLoaded((count) => count + 1);
          }}
        >
          Load more
        </button>
      ) : null}
    </main>
  );
}

const listItems = () =>
  within(screen.getByRole('list', { name: 'Items' })).getAllByRole('listitem');

function scrollWindowTo(y: number) {
  act(() => {
    window.scrollY = y;
    window.dispatchEvent(new Event('scroll'));
  });
}

afterEach(() => {
  window.scrollY = 0;
});

describe('VirtualList', () => {
  it('renders every row of a short list, with native list semantics only', () => {
    render(<PagedList pageSize={5} pages={1} />);
    const items = listItems();
    expect(items).toHaveLength(5);
    expect(items[0]).not.toHaveAttribute('aria-setsize');
  });

  it('keeps only a window of a long list in the DOM, sized for screen readers', () => {
    render(<PagedList pageSize={500} pages={1} />);
    const items = listItems();
    // jsdom's 768px window at ~60px a row, plus overscan: far fewer than 500.
    expect(items.length).toBeGreaterThan(5);
    expect(items.length).toBeLessThan(40);
    expect(items[0]).toHaveAttribute('aria-posinset', '1');
    expect(items[0]).toHaveAttribute('aria-setsize', '500');
    expect(screen.queryByRole('link', { name: 'Item 500' })).not.toBeInTheDocument();
    // The list keeps the height of all its rows, so the page scrolls as before.
    expect(screen.getByRole('list', { name: 'Items' }).style.height).toBe(`${String(500 * 60)}px`);
  });

  it('moves the window as the page scrolls', () => {
    render(<PagedList pageSize={500} pages={1} />);
    scrollWindowTo(60 * 300);
    expect(screen.getByRole('link', { name: 'Item 301' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Item 1' })).not.toBeInTheDocument();
    expect(listItems().length).toBeLessThan(40);
  });

  it('switches to windowing as "Load more" appends pages, and keeps the button working', async () => {
    const user = userEvent.setup();
    render(<PagedList pageSize={50} pages={4} />);
    expect(listItems()).toHaveLength(50);
    await user.click(screen.getByRole('button', { name: 'Load more' }));
    await user.click(screen.getByRole('button', { name: 'Load more' }));
    expect(listItems().length).toBeLessThan(40);
    expect(listItems()[0]).toHaveAttribute('aria-setsize', '150');
    await user.click(screen.getByRole('button', { name: 'Load more' }));
    expect(listItems()[0]).toHaveAttribute('aria-setsize', '200');
    expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
  });

  it('moves focus between rows with the arrow keys, Home and End, rendering rows outside the window', async () => {
    const user = userEvent.setup();
    render(<PagedList pageSize={500} pages={1} />);
    screen.getByRole('link', { name: 'Item 1' }).focus();

    await user.keyboard('{ArrowDown}');
    // The same control in the next row.
    expect(screen.getByRole('link', { name: 'Item 2' })).toHaveFocus();

    await user.keyboard('{End}');
    const last = screen.getByRole('link', { name: 'Item 500' });
    expect(last).toHaveFocus();
    expect(last.closest('li')).toHaveAttribute('aria-posinset', '500');

    await user.keyboard('{ArrowUp}');
    expect(screen.getByRole('link', { name: 'Item 499' })).toHaveFocus();

    await user.keyboard('{Home}');
    expect(screen.getByRole('link', { name: 'Item 1' })).toHaveFocus();

    // From a checkbox, the checkbox of the next row.
    screen.getByRole('checkbox', { name: 'Select Item 1' }).focus();
    await user.keyboard('{ArrowDown}');
    expect(screen.getByRole('checkbox', { name: 'Select Item 2' })).toHaveFocus();

    // Arrow keys inside a text field stay with the field.
    screen.getByRole('textbox', { name: 'Note for Item 2' }).focus();
    await user.keyboard('{ArrowDown}');
    expect(screen.getByRole('textbox', { name: 'Note for Item 2' })).toHaveFocus();
  });

  it('never recycles the focused row when it scrolls out of the window', async () => {
    const user = userEvent.setup();
    render(<PagedList pageSize={500} pages={1} />);
    const first = screen.getByRole('link', { name: 'Item 1' });
    first.focus();
    scrollWindowTo(60 * 300);
    expect(screen.getByRole('link', { name: 'Item 301' })).toBeInTheDocument();
    expect(first).toBeInTheDocument();
    expect(first).toHaveFocus();
    // DOM order stays the visual order: Tab goes on to row 1's text field.
    await user.tab();
    expect(screen.getByRole('textbox', { name: 'Note for Item 1' })).toHaveFocus();
    const indexes = listItems().map((item) => Number(item.getAttribute('aria-posinset')));
    expect(indexes).toEqual([...indexes].sort((a, b) => a - b));
    expect(indexes[0]).toBe(1);
  });

  it('has no axe violations when windowed', async () => {
    const { container } = render(<PagedList pageSize={VIRTUALIZE_AT * 2} pages={2} />);
    await expectNoAxeViolations(container);
  });
});
