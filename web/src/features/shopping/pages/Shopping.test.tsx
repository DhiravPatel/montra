import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeTransaction, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  FRIEND,
  ITEM_EGGS,
  ITEM_MILK,
  LIST_ID,
  makeDetail,
  makeItem,
  makeList,
  makeTotals,
  TX_ID,
} from '@/tests/shoppingFixtures';
import type { ShoppingListDetail } from '../types';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function common() {
  server.use(
    http.get(`${API}/budgets`, () => HttpResponse.json(envelope([]))),
    http.get(`${API}/shopping/suggestions`, () =>
      HttpResponse.json(envelope({ products: [], items: [] })),
    ),
  );
}

describe('ShoppingListsPage', () => {
  it('lists active lists with exact totals, how many items have no estimate, and sharing in words', async () => {
    common();
    const asked: string[] = [];
    server.use(
      http.get(`${API}/shopping/lists`, ({ request }) => {
        asked.push(new URL(request.url).searchParams.get('status') ?? '');
        return HttpResponse.json(
          envelope([
            makeList(),
            makeList({
              id: 'a1a1a1a1-0000-4000-8000-000000000009',
              name: 'Party',
              role: 'member',
              owner: { user_id: FRIEND, name: 'Meera', kind: 'member' },
              status: 'open',
              totals: makeTotals({ items_without_estimate: 0 }),
            }),
          ]),
        );
      }),
    );
    renderRoute('/shopping', { user: signedIn() });
    await findPageHeading('Shopping lists');
    expect(await screen.findByRole('heading', { name: 'Weekly shop' })).toBeInTheDocument();
    expect(screen.getByText('1 item has no estimate')).toBeInTheDocument();
    expect(screen.getByText('Shared by Meera')).toBeInTheDocument();
    expect(screen.getByText('Shopping now')).toBeInTheDocument();
    expect(screen.getAllByText(/1 of 3 ticked/)).toHaveLength(2);
    expect(
      screen.getByText('A list never changes a balance. Only the purchase you record does.'),
    ).toBeInTheDocument();
    expect(asked).toEqual(['active']);
    await expectNoAxeViolations();
  });

  it('shows an honest empty state and an error with a retry', async () => {
    common();
    server.use(http.get(`${API}/shopping/lists`, () => HttpResponse.json(envelope([]))));
    renderRoute('/shopping', { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'No shopping lists yet' }),
    ).toBeInTheDocument();
    server.use(
      http.get(`${API}/shopping/lists`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/shopping?status=done', { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'We couldn’t load your shopping lists' }),
    ).toBeInTheDocument();
  });

  it('creates a list with an Idempotency-Key and opens it', async () => {
    common();
    const bodies: unknown[] = [];
    const keys: (string | null)[] = [];
    server.use(
      http.get(`${API}/shopping/lists`, () => HttpResponse.json(envelope([]))),
      http.post(`${API}/shopping/lists`, async ({ request }) => {
        bodies.push(await request.json());
        keys.push(request.headers.get('Idempotency-Key'));
        return HttpResponse.json(envelope(makeDetail()), { status: 201 });
      }),
      http.get(`${API}/shopping/lists/:id`, () => HttpResponse.json(envelope(makeDetail()))),
    );
    const user = userEvent.setup();
    renderRoute('/shopping', { user: signedIn() });
    await findPageHeading('Shopping lists');
    await user.click(screen.getAllByRole('button', { name: 'New list' })[0]!);
    const dialog = await screen.findByRole('dialog', { name: 'New shopping list' });
    await user.type(within(dialog).getByLabelText('Name'), 'Weekly shop');
    await user.type(within(dialog).getByLabelText(/Store/), 'Fresh Mart');
    await user.click(within(dialog).getByRole('button', { name: 'Create list' }));
    await findPageHeading('Weekly shop');
    expect(bodies).toEqual([{ name: 'Weekly shop', store: 'Fresh Mart', currency: 'INR' }]);
    expect(keys[0]).toMatch(/^web-/);
  });
});

describe('ShoppingListPage', () => {
  it('shows estimates with their label, who ticked what, the reasons for no estimate, and the totals with the budget', async () => {
    common();
    server.use(
      http.get(`${API}/shopping/lists/:id`, () => HttpResponse.json(envelope(makeDetail()))),
    );
    renderRoute(`/shopping/${LIST_ID}`, { user: signedIn() });
    await findPageHeading('Weekly shop');
    expect(screen.getByText('estimate, last price · Nov 11, 2026')).toBeInTheDocument();
    expect(screen.getByText('your estimate')).toBeInTheDocument();
    expect(screen.getByText('Ticked by Ravi (no longer on this list)')).toBeInTheDocument();
    expect(
      screen.getByText('No estimate: type one or link a Price Book product'),
    ).toBeInTheDocument();
    expect(screen.getByText('Added by Meera')).toBeInTheDocument();
    const totals = screen.getByRole('region', { name: 'Totals' });
    expect(within(totals).getByText('1 item has no estimate')).toBeInTheDocument();
    expect(within(totals).getByText('Left in Groceries this period')).toBeInTheDocument();
    expect(within(totals).getByText(/6,500\.00/)).toBeInTheDocument();
    // The tick target is a real checkbox with a name, and the state is in words too.
    const milk = screen.getByRole('checkbox', { name: 'Tick Milk' });
    expect(milk).toHaveAttribute('aria-checked', 'false');
    expect(screen.getByRole('checkbox', { name: 'Untick Bread' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    await expectNoAxeViolations();
  });

  it('ticks optimistically, sends only that tick, and merges the answer and the totals', async () => {
    common();
    let detail = makeDetail();
    const ticks: unknown[] = [];
    server.use(
      http.get(`${API}/shopping/lists/:id`, () => HttpResponse.json(envelope(detail))),
      http.post(`${API}/shopping/lists/:id/items/:itemId/tick`, async ({ request, params }) => {
        ticks.push({ item: params.itemId, body: await request.json() });
        const item = makeItem({
          ticked: true,
          ticked_at: '2026-11-21T06:01:00Z',
          ticked_by: {
            user_id: '7c9e6679-7425-40de-944b-e07fc1f90ae7',
            name: 'Asha Rao',
            kind: 'you',
          },
        });
        const totals = makeTotals({
          ticked_count: 2,
          ticked: money('177.50'),
          remaining: money('0.00'),
        });
        detail = {
          ...detail,
          items: detail.items.map((x) => (x.id === ITEM_MILK ? item : x)),
          list: { ...detail.list, totals },
        };
        return HttpResponse.json(
          envelope({ item, totals, list_status: 'shopping', list_version: 5 }),
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/shopping/${LIST_ID}`, { user: signedIn() });
    await findPageHeading('Weekly shop');
    await user.click(screen.getByRole('checkbox', { name: 'Tick Milk' }));
    expect(await screen.findByRole('checkbox', { name: 'Untick Milk' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    expect(await screen.findByText('Ticked by you')).toBeInTheDocument();
    expect(ticks).toEqual([{ item: ITEM_MILK, body: { ticked: true } }]);
    const totals = screen.getByRole('region', { name: 'Totals' });
    await waitFor(() => {
      expect(within(totals).getAllByText(/177\.50/)).toHaveLength(2);
    });
  });

  it('rolls a failed tick back and says why', async () => {
    common();
    server.use(
      http.get(`${API}/shopping/lists/:id`, () => HttpResponse.json(envelope(makeDetail()))),
      http.post(`${API}/shopping/lists/:id/items/:itemId/tick`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [{ code: 'list_not_open', message: 'This list is done.' }],
          }),
          { status: 409 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/shopping/${LIST_ID}`, { user: signedIn() });
    await findPageHeading('Weekly shop');
    await user.click(screen.getByRole('checkbox', { name: 'Tick Milk' }));
    expect(
      await screen.findByText(
        'This list is done or archived. Reopen or duplicate it to change it.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: 'Tick Milk' })).toHaveAttribute(
      'aria-checked',
      'false',
    );
  });

  it('answers a list that is not yours, or no longer shared with you, as not found', async () => {
    common();
    server.use(
      http.get(`${API}/shopping/lists/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/shopping/${LIST_ID}`, { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'List not found' })).toBeInTheDocument();
    expect(
      screen.getByText('It may have been deleted, or it is no longer shared with you.'),
    ).toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('refetches while the list is open, so other people’s ticks appear', async () => {
    common();
    let calls = 0;
    server.use(
      http.get(`${API}/shopping/lists/:id`, () => {
        calls += 1;
        const detail: ShoppingListDetail =
          calls === 1
            ? makeDetail()
            : makeDetail({
                items: makeDetail().items.map((x) =>
                  x.id === ITEM_EGGS
                    ? {
                        ...x,
                        ticked: true,
                        ticked_by: { user_id: FRIEND, name: 'Meera', kind: 'member' },
                      }
                    : x,
                ),
              });
        return HttpResponse.json(envelope(detail));
      }),
    );
    renderRoute(`/shopping/${LIST_ID}`, { user: signedIn() });
    await findPageHeading('Weekly shop');
    await act(async () => {
      await screen.findByText('Ticked by Meera', undefined, { timeout: 12_000 });
    });
    expect(calls).toBeGreaterThan(1);
  }, 15_000);

  it('a member sees no owner controls and can leave', async () => {
    common();
    server.use(
      http.get(`${API}/shopping/lists/:id`, () =>
        HttpResponse.json(
          envelope(
            makeDetail({
              list: makeList({
                role: 'member',
                owner: { user_id: FRIEND, name: 'Meera', kind: 'member' },
                budget_id: undefined,
              }),
              budget: undefined,
              people: [
                { user_id: FRIEND, name: 'Meera', role: 'owner', is_you: false },
                {
                  user_id: '7c9e6679-7425-40de-944b-e07fc1f90ae7',
                  name: 'Asha Rao',
                  role: 'friend',
                  is_you: true,
                },
              ],
              can: {
                edit_list: false,
                manage_members: false,
                edit_items: true,
                start: false,
                reopen: true,
                finish: true,
                leave: true,
                carry_over: false,
              },
            }),
          ),
        ),
      ),
    );
    renderRoute(`/shopping/${LIST_ID}`, { user: signedIn() });
    await findPageHeading('Weekly shop');
    expect(screen.getByText('Shared by Meera')).toBeInTheDocument();
    expect(screen.getByText('Only the owner manages who is on the list.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete list' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Settings' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Leave this list' })).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Totals' })).not.toHaveTextContent('Groceries');
  });
});

describe('ShoppingFinishPage', () => {
  it('opens add-expense prefilled with the store and the list', async () => {
    common();
    server.use(
      http.get(`${API}/shopping/lists/:id`, () => HttpResponse.json(envelope(makeDetail()))),
    );
    renderRoute(`/shopping/${LIST_ID}/finish`, { user: signedIn() });
    await findPageHeading('Record the purchase');
    const link = screen.getByRole('link', { name: 'Record my expense' });
    const href = new URL(link.getAttribute('href') ?? '', 'http://x');
    expect(href.pathname).toBe('/transactions/new');
    expect(Object.fromEntries(href.searchParams)).toEqual({
      type: 'expense',
      shopping_list: LIST_ID,
      merchant: 'Fresh Mart',
    });
  });

  it('marks the list done once with the recorded expense and the prices, and retries with the same expense', async () => {
    common();
    const bodies: unknown[] = [];
    let fail = true;
    server.use(
      http.get(`${API}/shopping/lists/:id`, () => HttpResponse.json(envelope(makeDetail()))),
      http.post(`${API}/shopping/lists/:id/finish`, async ({ request }) => {
        bodies.push(await request.json());
        if (fail) {
          fail = false;
          return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 });
        }
        return HttpResponse.json(
          envelope(
            makeDetail({ list: makeList({ status: 'done', done_at: '2026-11-21T07:00:00Z' }) }),
          ),
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/shopping/${LIST_ID}/finish?transaction_id=${TX_ID}`, { user: signedIn() });
    await findPageHeading('Record the purchase');
    expect(
      screen.getByText('The expense is recorded. Mark the list done to link it.'),
    ).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Price paid for 2 L of Milk/), '136');
    await user.click(screen.getByRole('button', { name: 'Mark done' }));
    expect(await screen.findByText(/nothing is recorded twice/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Try again' }));
    await findPageHeading('Weekly shop');
    const expected = { transaction_id: TX_ID, prices: [{ item_id: ITEM_MILK, paid: '136.00' }] };
    expect(bodies).toEqual([expected, expected]);
  });

  it('the add-expense form starts with the store and comes back to link the expense', async () => {
    common();
    testBackend.accounts = [makeAccount()];
    const created = makeTransaction();
    let body: unknown = null;
    server.use(
      http.get(`${API}/shopping/lists/:id`, () => HttpResponse.json(envelope(makeDetail()))),
      http.post(`${API}/transactions`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(envelope({ transaction: created, possible_duplicates: [] }), {
          status: 201,
        });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(
      `/transactions/new?type=expense&shopping_list=${LIST_ID}&merchant=Fresh%20Mart`,
      {
        user: signedIn(),
      },
    );
    await findPageHeading('Add a transaction');
    expect(await screen.findByLabelText(/^Merchant or payee/)).toHaveValue('Fresh Mart');
    await user.type(screen.getByLabelText('Amount'), '441.50');
    await user.click(screen.getByRole('button', { name: 'Save transaction' }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/shopping/${LIST_ID}/finish`);
    });
    expect(router.state.location.search).toBe(`?transaction_id=${created.id}`);
    expect(body).toMatchObject({ type: 'expense', amount: '441.50', merchant_name: 'Fresh Mart' });
  });
});
