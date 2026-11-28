import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CashCount, CountTransaction, ResolveInput } from '@/features/cash-drawer/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { COUNT_ID, makeCount, makeDrawer } from '@/tests/cashDrawerFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { ACCOUNT_CARD, ACCOUNT_CASH, makeCategory, money } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const user = () => makeUser({ onboarding_completed: true });
const detailPath = `/accounts/${ACCOUNT_CASH}/cash/counts/${COUNT_ID}`;
const TX_CHAI = '77777777-7777-4777-8777-7777777777b1';
const TX_ATM = '77777777-7777-4777-8777-7777777777b2';
const TX_ADJUSTMENT = '77777777-7777-4777-8777-7777777777b3';

/** Serves the drawer and the count (the latest `state.count` on every read). */
function serve(count: CashCount) {
  const state = { count, resolves: [] as ResolveInput[] };
  testBackend.categories = [makeCategory()];
  server.use(
    http.get(`${API}/cash-drawer/accounts/:id`, () => HttpResponse.json(envelope(makeDrawer()))),
    http.get(`${API}/cash-drawer/counts/:id`, () => HttpResponse.json(envelope(state.count))),
  );
  return state;
}

/** A resolved count: a forgotten expense, a forgotten ATM withdrawal and the unexplained rest. */
function resolvedCount(overrides: Partial<CashCount> = {}): CashCount {
  return makeCount({
    status: 'resolved',
    resolution: 'forgotten_items_and_unexplained',
    version: 2,
    resolved_at: '2026-11-05T06:05:00Z',
    balance_changed_since: true,
    changed_by: money('-45.00'),
    transactions: [
      {
        transaction_id: TX_CHAI,
        type: 'expense',
        role: 'forgotten',
        direction: 'outflow',
        amount: money('120.00'),
        local_date: '2026-11-05',
        status: 'posted',
        description: 'Chai',
      },
      {
        transaction_id: TX_ATM,
        type: 'transfer',
        transfer_id: '88888888-8888-4888-8888-8888888888b1',
        role: 'forgotten',
        direction: 'inflow',
        amount: money('100.00'),
        local_date: '2026-11-04',
        status: 'voided',
      },
      {
        transaction_id: TX_ADJUSTMENT,
        type: 'adjustment',
        role: 'unexplained',
        direction: 'outflow',
        amount: money('320.00'),
        local_date: '2026-11-05',
        status: 'posted',
        description_code: 'cash_count_unexplained',
      },
    ],
    ...overrides,
  });
}

beforeAll(async () => {
  await import('./CashCountDetailPage');
});

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date('2026-11-05T06:30:00Z'));
});

describe('CashCountDetailPage', () => {
  it('shows what was counted, how it was resolved, what it recorded and later changes', async () => {
    serve(resolvedCount());
    renderRoute(detailPath, { user: user() });
    await findPageHeading('Count of Wallet');
    expect(screen.getByText(/^Counted Nov 5, 2026/)).toBeInTheDocument();

    // Value × quantity = subtotal, and the total.
    const lines = screen.getByRole('table', { name: 'Notes and coins counted' });
    const twenties = within(lines).getByRole('row', { name: /₹20\.00 note/ });
    expect(within(twenties).getByText('× 3')).toBeInTheDocument();
    expect(within(twenties).getByText('₹60.00')).toBeInTheDocument();
    expect(within(lines).getByRole('row', { name: /Total counted ₹660\.00/ })).toBeInTheDocument();

    expect(screen.getByText('Resolved')).toBeInTheDocument();
    expect(
      screen.getByText('Forgotten items, and the rest recorded as unexplained'),
    ).toBeInTheDocument();
    expect(screen.getByText('-₹340.00')).toBeInTheDocument();

    const recorded = screen.getByRole('region', { name: 'Recorded with this count' });
    expect(within(recorded).getByRole('link', { name: 'Chai' })).toHaveAttribute(
      'href',
      `/transactions/${TX_CHAI}`,
    );
    expect(within(recorded).getByText(/Forgotten expense/)).toBeInTheDocument();
    // The ATM withdrawal is a transfer into the cash (deleted later here).
    expect(
      within(recorded).getByRole('link', {
        name: 'Forgotten ATM withdrawal (a transfer from your bank)',
      }),
    ).toHaveAttribute('href', `/transactions/${TX_ATM}`);
    expect(within(recorded).getByText(/Deleted/)).toBeInTheDocument();
    expect(within(recorded).getByText('+₹100.00')).toBeInTheDocument();
    expect(
      within(recorded).getByRole('link', { name: 'Unexplained: cash missing' }),
    ).toHaveAttribute('href', `/transactions/${TX_ADJUSTMENT}`);
    expect(within(recorded).getByText('-₹320.00')).toBeInTheDocument();

    expect(screen.getByText('The balance changed since this count')).toBeInTheDocument();
    expect(screen.getByText(/moved the balance it was compared with by -₹45\.00\./)).toBeVisible();
    expect(screen.getByRole('link', { name: 'Count again' })).toHaveAttribute(
      'href',
      `/accounts/${ACCOUNT_CASH}/cash/count`,
    );
    expect(screen.getByRole('link', { name: 'Back to the drawer' })).toHaveAttribute(
      'href',
      `/accounts/${ACCOUNT_CASH}/cash`,
    );
    await expectNoAxeViolations();
  });

  it("leads with the person's own note and never shows the server's English text", async () => {
    const [chai, atm, adjustment] = resolvedCount().transactions as [
      CountTransaction,
      CountTransaction,
      CountTransaction,
    ];
    serve(
      resolvedCount({
        transactions: [
          chai,
          // Recorded now: a code, and description only when the person typed one.
          { ...atm, description_code: 'atm_withdrawal', description: 'SBI ATM' },
          // Recorded before description codes: English default text, not shown.
          {
            ...adjustment,
            description_code: undefined,
            description: 'Unexplained cash difference',
          },
        ],
      }),
    );
    renderRoute(detailPath, { user: user() });
    await findPageHeading('Count of Wallet');
    const recorded = screen.getByRole('region', { name: 'Recorded with this count' });
    expect(within(recorded).getByRole('link', { name: 'SBI ATM' })).toHaveAttribute(
      'href',
      `/transactions/${TX_ATM}`,
    );
    expect(
      within(recorded).getByText(/Forgotten ATM withdrawal \(a transfer from your bank\) ·/),
    ).toBeInTheDocument();
    expect(
      within(recorded).getByRole('link', { name: 'Unexplained: cash missing' }),
    ).toBeInTheDocument();
    expect(within(recorded).queryByText(/Unexplained cash difference/)).not.toBeInTheDocument();
  });

  it('resolves an open count right there', async () => {
    const state = serve(makeCount());
    server.use(
      http.post(`${API}/cash-drawer/counts/:id/resolve`, async ({ request }) => {
        state.resolves.push((await request.json()) as ResolveInput);
        state.count = makeCount({
          status: 'resolved',
          resolution: 'unexplained',
          version: 2,
          resolved_at: '2026-11-05T06:31:00Z',
        });
        return HttpResponse.json(envelope(state.count));
      }),
    );
    const u = userEvent.setup();
    renderRoute(detailPath, { user: user() });
    await findPageHeading('Count of Wallet');
    expect(screen.getByText('₹340.00 less than Montra expects.')).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Resolve the difference' })).toBeInTheDocument();
    await expectNoAxeViolations();

    await u.click(screen.getByRole('button', { name: 'Save and record ₹340.00 as unexplained' }));
    expect(
      await screen.findByText('The tracked balance now equals what you counted.'),
    ).toBeInTheDocument();
    expect(screen.getByText('Recorded as unexplained')).toBeInTheDocument();
    expect(state.resolves).toEqual([{ version: 1, remainder: 'unexplained' }]);
    expect(
      screen.queryByRole('region', { name: 'Resolve the difference' }),
    ).not.toBeInTheDocument();
  });

  it('shows a count left open, without offering a new count on an archived account', async () => {
    serve(
      makeCount({
        status: 'left',
        resolution: 'left',
        open_difference: money('-340.00'),
        version: 2,
        resolved_at: '2026-11-05T06:05:00Z',
      }),
    );
    server.use(
      http.get(`${API}/cash-drawer/accounts/:id`, () =>
        HttpResponse.json(envelope(makeDrawer({ status: 'archived' }))),
      ),
    );
    renderRoute(detailPath, { user: user() });
    await findPageHeading('Count of Wallet');
    expect(screen.getByText('Left as it is')).toBeInTheDocument();
    expect(screen.getByText('Difference left open')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Count again' })).not.toBeInTheDocument();
  });

  it('answers not found for a count of another account, and for a missing one', async () => {
    serve(makeCount({ account_id: ACCOUNT_CARD }));
    const first = renderRoute(detailPath, { user: user() });
    expect(await screen.findByRole('heading', { name: 'Count not found' })).toBeInTheDocument();
    expect(screen.queryByText('₹660.00')).not.toBeInTheDocument();
    await expectNoAxeViolations();
    first.unmount();

    server.use(
      http.get(`${API}/cash-drawer/counts/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(detailPath, { user: user() });
    expect(await screen.findByRole('heading', { name: 'Count not found' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to the drawer' })).toHaveAttribute(
      'href',
      `/accounts/${ACCOUNT_CASH}/cash`,
    );
  });

  it('explains a failure and recovers with retry', async () => {
    const state = serve(resolvedCount());
    let fail = true;
    server.use(
      http.get(`${API}/cash-drawer/counts/:id`, () =>
        fail
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(envelope(state.count)),
      ),
    );
    const u = userEvent.setup();
    renderRoute(detailPath, { user: user() });
    expect(await screen.findByText('We couldn’t load this count')).toBeInTheDocument();
    fail = false;
    await u.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('table', { name: 'Notes and coins counted' })).toBeVisible();
  });
});
