import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser, meta } from '@/tests/fixtures';
import {
  ACCOUNT_CASH,
  makeAccount,
  makeTransaction,
  starterCategories,
} from '@/tests/financeFixtures';
import { MONEY_GROUP, makeGroupExpense, serveMoneyGroup } from '@/tests/groupMoneyFixtures';
import { makeBatch } from '@/tests/importsFixtures';
import { testBackend } from '@/tests/msw/backend';
import { makeNotification, notificationPage } from '@/tests/notificationsFixtures';
import { makeStatementLine } from '@/tests/reconciliationFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

/**
 * OPS-002: long cursor-paged lists render a window of rows. Each page here
 * gets 150 loaded rows (past the windowing threshold) in one response, and
 * is checked for list semantics, a bounded DOM and axe violations.
 */
const signedIn = () => makeUser({ onboarding_completed: true });
const COUNT = 150;

const uuid = (prefix: string, index: number) =>
  `${prefix}-0000-4000-8000-${String(index).padStart(12, '0')}`;

/** The windowed list: every rendered row knows its place in all 150. */
function expectWindowed(list: HTMLElement) {
  const items = within(list).getAllByRole('listitem');
  expect(items.length).toBeLessThan(40);
  expect(items[0]).toHaveAttribute('aria-posinset', '1');
  for (const item of items) expect(item).toHaveAttribute('aria-setsize', String(COUNT));
}

describe('virtualized lists (axe)', () => {
  it('transactions', async () => {
    testBackend.categories = starterCategories();
    server.use(
      http.get(`${API}/transactions`, () =>
        HttpResponse.json({
          data: Array.from({ length: COUNT }, (_, index) =>
            makeTransaction({
              id: uuid('77777777', index),
              merchant: { id: uuid('99999999', index), name: `Shop ${String(index + 1)}` },
            }),
          ),
          meta: { ...meta(), has_more: true, next_cursor: 'next' },
        }),
      ),
    );
    renderRoute('/transactions', { user: signedIn() });
    await findPageHeading('Transactions');
    await screen.findByRole('link', { name: 'Shop 1' });
    const list = screen.getByRole('list', { name: 'Transactions' });
    expectWindowed(list);
    expect(screen.queryByRole('link', { name: `Shop ${String(COUNT)}` })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Load more' })).toBeInTheDocument();

    // Keyboard: End reaches the last loaded row although it was not rendered.
    const user = userEvent.setup();
    screen.getByRole('link', { name: 'Shop 1' }).focus();
    await user.keyboard('{End}');
    expect(screen.getByRole('link', { name: `Shop ${String(COUNT)}` })).toHaveFocus();
    await expectNoAxeViolations();
  });

  it('notifications', async () => {
    server.use(
      http.get(`${API}/notifications`, () =>
        HttpResponse.json(
          notificationPage(
            Array.from({ length: COUNT }, (_, index) =>
              makeNotification({
                id: uuid('a0a0a0a0', index),
                title: `Notice ${String(index + 1)}`,
              }),
            ),
            'next',
          ),
        ),
      ),
    );
    renderRoute('/notifications', { user: signedIn() });
    await findPageHeading('Notifications');
    await screen.findByRole('link', { name: 'Notice 1' });
    expectWindowed(within(screen.getByRole('main')).getByRole('list', { name: 'Notifications' }));
    await expectNoAxeViolations();
  });

  it('group expenses', async () => {
    serveMoneyGroup();
    server.use(
      http.get(`${API}/groups/:id/expenses`, () =>
        HttpResponse.json(
          envelope(
            Array.from({ length: COUNT }, (_, index) =>
              makeGroupExpense({
                id: uuid('e1e1e1e1', index),
                description: `Expense ${String(index + 1)}`,
              }),
            ),
          ),
        ),
      ),
    );
    renderRoute(`/groups/${MONEY_GROUP}/expenses`, { user: signedIn() });
    await findPageHeading('Expenses');
    await screen.findByRole('link', { name: 'Expense 1' });
    expectWindowed(screen.getByRole('list', { name: 'Shared expenses' }));
    await expectNoAxeViolations();
  });

  it('reconciliation statement lines', async () => {
    server.use(
      http.get(`${API}/accounts/:id`, () => HttpResponse.json(envelope(makeAccount()))),
      http.get(`${API}/accounts/:id/reconciliations`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/reconciliation/candidates`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/reconciliation/matches`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/accounts/:id/statement-lines`, () =>
        HttpResponse.json(
          envelope(
            Array.from({ length: COUNT }, (_, index) =>
              makeStatementLine({
                import_row_id: uuid('b0b0b0b0', index),
                row_number: index + 1,
                description: `LINE ${String(index + 1)}`,
              }),
            ),
          ),
        ),
      ),
      http.get(`${API}/imports`, () =>
        HttpResponse.json(envelope([makeBatch({ status: 'completed', imported_count: 3 })])),
      ),
    );
    renderRoute(`/accounts/${ACCOUNT_CASH}/reconcile`, { user: signedIn() });
    await findPageHeading('Reconcile Wallet');
    await screen.findByText('LINE 1');
    expectWindowed(screen.getByRole('list', { name: 'Statement lines to match' }));
    await expectNoAxeViolations();
  });
});
