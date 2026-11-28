import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CashCount, CashCountInput, ResolveInput } from '@/features/cash-drawer/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeBoard, makeCount, makeDenominations, makeDrawer } from '@/tests/cashDrawerFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  ACCOUNT_CARD,
  ACCOUNT_CASH,
  ACCOUNT_USD,
  CATEGORY_GROCERIES,
  CATEGORY_SALARY,
  makeAccount,
  makeCategory,
  money,
} from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const user = () => makeUser({ onboarding_completed: true });
const countPath = `/accounts/${ACCOUNT_CASH}/cash/count`;

interface Seen {
  counts: { body: CashCountInput; key: string | null }[];
  resolves: { body: ResolveInput; key: string | null }[];
}

function serve({
  count = makeCount(),
  resolved,
}: { count?: CashCount; resolved?: CashCount } = {}) {
  const seen: Seen = { counts: [], resolves: [] };
  testBackend.categories = [
    makeCategory({ id: CATEGORY_GROCERIES, name: 'Groceries', kind: 'expense' }),
  ];
  server.use(
    http.get(`${API}/cash-drawer/accounts/:id`, () => HttpResponse.json(envelope(makeDrawer()))),
    http.get(`${API}/cash-denominations`, () => HttpResponse.json(envelope(makeDenominations()))),
    http.get(`${API}/cash-drawer/accounts/:id/envelopes`, () =>
      HttpResponse.json(envelope(makeBoard({ envelopes: [] }))),
    ),
    http.post(`${API}/cash-drawer/accounts/:id/counts`, async ({ request }) => {
      seen.counts.push({
        body: (await request.json()) as CashCountInput,
        key: request.headers.get('Idempotency-Key'),
      });
      return HttpResponse.json(envelope(count), { status: 201 });
    }),
    http.post(`${API}/cash-drawer/counts/:id/resolve`, async ({ request }) => {
      seen.resolves.push({
        body: (await request.json()) as ResolveInput,
        key: request.headers.get('Idempotency-Key'),
      });
      return HttpResponse.json(
        envelope(
          resolved ??
            makeCount({
              status: 'resolved',
              resolution: 'forgotten_items',
              version: 2,
              resolved_at: '2026-11-05T06:05:00Z',
            }),
        ),
      );
    }),
  );
  return seen;
}

beforeAll(async () => {
  await import('./CashCountPage');
});

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date('2026-11-05T06:00:00Z'));
});

describe('CashCountPage', () => {
  it('counts notes and coins with an exact live total and resolves the gap with forgotten expenses', async () => {
    const seen = serve();
    const u = userEvent.setup();
    renderRoute(countPath, { user: user() });
    await findPageHeading('Count Wallet');
    expect(await screen.findByTestId('count-total')).toHaveTextContent('₹0.00');

    await u.click(screen.getByRole('button', { name: 'One more ₹500.00 note' }));
    await u.click(screen.getByRole('button', { name: 'One more ₹100.00 note' }));
    const twenties = screen.getByRole('textbox', { name: 'How many ₹20.00 notes' });
    await u.clear(twenties);
    await u.type(twenties, '3');
    await u.click(screen.getByRole('button', { name: 'One more ₹2.00 coin' }));
    await u.click(screen.getByRole('button', { name: 'One fewer ₹2.00 coin' }));
    expect(screen.getByTestId('count-total')).toHaveTextContent('₹660.00');
    await expectNoAxeViolations();

    await u.click(screen.getByRole('button', { name: 'Done' }));
    expect(await screen.findByText('₹340.00 less than Montra expects.')).toBeInTheDocument();
    expect(seen.counts).toHaveLength(1);
    expect(seen.counts[0]?.key).toBeTruthy();
    expect(seen.counts[0]?.body.lines).toEqual([
      { kind: 'note', value: '500.00', quantity: 1 },
      { kind: 'note', value: '100.00', quantity: 1 },
      { kind: 'note', value: '20.00', quantity: 3 },
    ]);

    // The remaining difference updates as items are added.
    expect(screen.getByTestId('remaining')).toHaveTextContent('-₹340.00');
    await u.click(screen.getByRole('button', { name: 'Add a forgotten expense' }));
    const first = screen.getByRole('group', { name: 'Item 1' });
    await u.type(within(first).getByRole('textbox', { name: /Amount/ }), '120');
    await u.selectOptions(
      within(first).getByRole('combobox', { name: /Category/ }),
      CATEGORY_GROCERIES,
    );
    await u.type(within(first).getByRole('textbox', { name: /Note/ }), 'Chai');
    expect(screen.getByTestId('remaining')).toHaveTextContent('-₹220.00');
    await u.click(screen.getByRole('button', { name: 'Add a forgotten expense' }));
    await u.type(
      within(screen.getByRole('group', { name: 'Item 2' })).getByRole('textbox', {
        name: /Amount/,
      }),
      '220',
    );
    expect(screen.getByTestId('remaining')).toHaveTextContent('₹0.00');
    expect(screen.getByText('Your items explain the whole difference.')).toBeInTheDocument();
    await expectNoAxeViolations();

    await u.click(screen.getByRole('button', { name: 'Save' }));
    expect(
      await screen.findByText('The tracked balance now equals what you counted.'),
    ).toBeInTheDocument();
    expect(seen.resolves[0]?.body).toEqual({
      version: 1,
      remainder: 'leave',
      items: [
        {
          type: 'expense',
          amount: '120.00',
          category_id: CATEGORY_GROCERIES,
          note: 'Chai',
          local_date: '2026-11-05',
        },
        { type: 'expense', amount: '220.00', local_date: '2026-11-05' },
      ],
    });
    expect(seen.resolves[0]?.key).toBeTruthy();
  });

  it('records the rest as unexplained, or leaves it', async () => {
    const seen = serve({
      resolved: makeCount({
        status: 'left',
        resolution: 'left',
        open_difference: money('-340.00'),
        version: 2,
        resolved_at: '2026-11-05T06:05:00Z',
      }),
    });
    const u = userEvent.setup();
    renderRoute(countPath, { user: user() });
    await findPageHeading('Count Wallet');
    await u.click(await screen.findByRole('button', { name: 'Done' }));
    expect(
      await screen.findByRole('button', { name: 'Save and record ₹340.00 as unexplained' }),
    ).toBeInTheDocument();
    await u.click(screen.getByRole('button', { name: 'Leave it' }));
    expect(await screen.findByText('Left as it is')).toBeInTheDocument();
    expect(seen.resolves[0]?.body).toEqual({ version: 1, remainder: 'leave' });
  });

  it('says when the count matches', async () => {
    serve({
      count: makeCount({ total: money('1000.00'), difference: money('0.00'), status: 'matched' }),
    });
    const u = userEvent.setup();
    renderRoute(countPath, { user: user() });
    await findPageHeading('Count Wallet');
    await u.click(await screen.findByRole('button', { name: 'Done' }));
    expect(await screen.findByText('Counted, matches.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to the drawer' })).toHaveAttribute(
      'href',
      `/accounts/${ACCOUNT_CASH}/cash`,
    );
    await expectNoAxeViolations();
  });

  it('adds a denomination for currencies without a default set', async () => {
    serve();
    let saved: unknown;
    server.use(
      http.get(`${API}/cash-drawer/accounts/:id`, () =>
        HttpResponse.json(
          envelope(makeDrawer({ currency: 'CHF', balance: money('10.00', 'CHF') })),
        ),
      ),
      http.get(`${API}/cash-denominations`, () =>
        HttpResponse.json(
          envelope({ currency: 'CHF', exponent: 2, has_defaults: false, denominations: [] }),
        ),
      ),
      http.put(`${API}/cash-denominations/:currency`, async ({ request }) => {
        saved = await request.json();
        return HttpResponse.json(
          envelope({
            currency: 'CHF',
            exponent: 2,
            has_defaults: false,
            denominations: [
              {
                kind: 'note',
                value: money('10.00', 'CHF'),
                default: false,
                custom: true,
                hidden: false,
              },
            ],
          }),
        );
      }),
    );
    const u = userEvent.setup();
    renderRoute(countPath, { user: user() });
    await findPageHeading('Count Wallet');
    expect(await screen.findByText('No standard notes and coins for CHF')).toBeInTheDocument();
    await u.type(screen.getByRole('textbox', { name: /Add a denomination/ }), '10');
    await u.click(screen.getByRole('button', { name: 'Add' }));
    expect(
      await screen.findByRole('button', { name: /One more CHF.10\.00 note/ }),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(saved).toEqual({ denominations: [{ kind: 'note', value: '10.00' }] });
    });
  });

  it('explains accounts that are not cash, and missing ones', async () => {
    server.use(
      http.get(`${API}/cash-drawer/accounts/:id`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ message: 'x', code: 'not_cash_account', params: { account_type: 'bank' } }],
          }),
          { status: 422 },
        ),
      ),
    );
    renderRoute(countPath, { user: user() });
    expect(await screen.findByText('Cash Drawer is for cash accounts')).toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('answers not found for someone else’s account', async () => {
    server.use(
      http.get(`${API}/cash-drawer/accounts/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(countPath, { user: user() });
    expect(await screen.findByText('Account not found')).toBeInTheDocument();
  });
});

const TX_INCOME = '77777777-7777-4777-8777-7777777777a1';
const TX_ATM = '77777777-7777-4777-8777-7777777777a2';

/** ₹1,500 counted against ₹1,000 tracked: ₹500 more cash than Montra expects. */
function moreCash(overrides: Partial<CashCount> = {}): CashCount {
  return makeCount({
    lines: [{ kind: 'note', value: money('500.00'), quantity: 3, subtotal: money('1500.00') }],
    total: money('1500.00'),
    difference: money('500.00'),
    ...overrides,
  });
}

/** The person's accounts: this cash, a bank in INR and one in USD (not offered). */
function banks() {
  testBackend.accounts = [
    makeAccount(),
    makeAccount({ id: ACCOUNT_CARD, name: 'HDFC Bank', account_type: 'bank' }),
    makeAccount({ id: ACCOUNT_USD, name: 'Chase', account_type: 'bank', currency: 'USD' }),
  ];
}

async function countThreeFiveHundreds(u: ReturnType<typeof userEvent.setup>) {
  renderRoute(countPath, { user: user() });
  await findPageHeading('Count Wallet');
  for (let i = 0; i < 3; i += 1) {
    await u.click(await screen.findByRole('button', { name: 'One more ₹500.00 note' }));
  }
  await u.click(screen.getByRole('button', { name: 'Done' }));
  expect(await screen.findByText('₹500.00 more than Montra expects.')).toBeInTheDocument();
}

describe('CashCountPage — more cash than tracked', () => {
  it('records forgotten income and a forgotten ATM withdrawal (a transfer, never income)', async () => {
    const seen = serve({
      count: moreCash(),
      resolved: moreCash({
        status: 'resolved',
        resolution: 'forgotten_items',
        version: 2,
        resolved_at: '2026-11-05T06:05:00Z',
        transactions: [
          {
            transaction_id: TX_INCOME,
            type: 'income',
            role: 'forgotten',
            direction: 'inflow',
            amount: money('150.00'),
            local_date: '2026-11-05',
            status: 'posted',
            description: 'Refund from Ravi',
            category_id: CATEGORY_SALARY,
          },
          {
            transaction_id: TX_ATM,
            type: 'transfer',
            transfer_id: '88888888-8888-4888-8888-8888888888a1',
            role: 'forgotten',
            direction: 'inflow',
            amount: money('350.00'),
            local_date: '2026-11-04',
            status: 'posted',
          },
        ],
      }),
    });
    testBackend.categories = [
      makeCategory(),
      makeCategory({ id: CATEGORY_SALARY, name: 'Salary', kind: 'income', system_key: 'salary' }),
    ];
    banks();
    const u = userEvent.setup();
    await countThreeFiveHundreds(u);
    expect(screen.getByTestId('remaining')).toHaveTextContent('+₹500.00');

    await u.click(screen.getByRole('button', { name: 'Add forgotten income or ATM withdrawal' }));
    const first = screen.getByRole('group', { name: 'Item 1' });
    expect(within(first).getByRole('radio', { name: 'Income' })).toBeChecked();
    await u.type(within(first).getByRole('textbox', { name: /^Amount/ }), '150');
    await u.selectOptions(
      within(first).getByRole('combobox', { name: /Category/ }),
      CATEGORY_SALARY,
    );
    await u.type(within(first).getByRole('textbox', { name: /Note/ }), 'Refund from Ravi');
    expect(screen.getByTestId('remaining')).toHaveTextContent('+₹350.00');

    await u.click(screen.getByRole('button', { name: 'Add forgotten income or ATM withdrawal' }));
    const second = screen.getByRole('group', { name: 'Item 2' });
    await u.click(within(second).getByRole('radio', { name: 'ATM withdrawal' }));
    // A transfer from the bank: no category, and only active bank accounts in INR.
    expect(within(second).queryByRole('combobox', { name: /Category/ })).not.toBeInTheDocument();
    const bank = within(second).getByRole('combobox', { name: 'From account' });
    expect(
      within(bank)
        .getAllByRole('option')
        .map((option) => option.textContent),
    ).toEqual(['Choose an account', 'HDFC Bank (INR)']);
    await u.selectOptions(bank, ACCOUNT_CARD);
    await u.type(within(second).getByRole('textbox', { name: /^Amount/ }), '350');
    await u.type(within(second).getByRole('textbox', { name: /ATM fee/ }), '20');
    // The cash came in like income; the fee is charged to the bank, not the cash.
    expect(screen.getByTestId('remaining')).toHaveTextContent('₹0.00');
    const date = within(second).getByLabelText('Date');
    await u.clear(date);
    await u.type(date, '2026-11-04');
    await expectNoAxeViolations();

    await u.click(screen.getByRole('button', { name: 'Save' }));
    expect(
      await screen.findByText('The tracked balance now equals what you counted.'),
    ).toBeInTheDocument();
    expect(seen.resolves[0]?.body).toEqual({
      version: 1,
      remainder: 'leave',
      items: [
        {
          type: 'income',
          amount: '150.00',
          category_id: CATEGORY_SALARY,
          note: 'Refund from Ravi',
          local_date: '2026-11-05',
        },
        {
          type: 'atm_withdrawal',
          amount: '350.00',
          bank_account_id: ACCOUNT_CARD,
          fee: '20.00',
          local_date: '2026-11-04',
        },
      ],
    });

    // What the count recorded; each opens its transaction.
    const recorded = screen.getByRole('region', { name: 'Recorded with this count' });
    expect(within(recorded).getByRole('link', { name: 'Refund from Ravi' })).toHaveAttribute(
      'href',
      `/transactions/${TX_INCOME}`,
    );
    expect(
      within(recorded).getByRole('link', {
        name: 'Forgotten ATM withdrawal (a transfer from your bank)',
      }),
    ).toHaveAttribute('href', `/transactions/${TX_ATM}`);
    expect(within(recorded).getByText('+₹350.00')).toBeInTheDocument();
    expect(screen.getByText('Forgotten items explained it')).toBeInTheDocument();
  });

  it('needs the bank of a forgotten ATM withdrawal and shows the API’s problems on the item', async () => {
    const seen = serve({ count: moreCash() });
    server.use(
      http.post(`${API}/cash-drawer/counts/:id/resolve`, async ({ request }) => {
        seen.resolves.push({
          body: (await request.json()) as ResolveInput,
          key: request.headers.get('Idempotency-Key'),
        });
        return HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [
              {
                field: 'body.items[0].bank_account_id',
                message: 'Choose a bank or card account, not a cash account.',
              },
            ],
          }),
          { status: 422 },
        );
      }),
    );
    banks();
    const u = userEvent.setup();
    await countThreeFiveHundreds(u);
    await u.click(screen.getByRole('button', { name: 'Add forgotten income or ATM withdrawal' }));
    const item = screen.getByRole('group', { name: 'Item 1' });
    await u.click(within(item).getByRole('radio', { name: 'ATM withdrawal' }));
    await u.type(within(item).getByRole('textbox', { name: /^Amount/ }), '500');
    await u.click(screen.getByRole('button', { name: 'Save' }));
    const bank = within(item).getByRole('combobox', { name: 'From account' });
    expect(bank).toHaveAccessibleDescription(/Choose an account\./);
    expect(seen.resolves).toHaveLength(0);

    await u.selectOptions(bank, ACCOUNT_CARD);
    await u.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(bank).toHaveAccessibleDescription(
        /Choose one of your active bank or card accounts in INR\./,
      );
    });
    expect(seen.resolves).toHaveLength(1);
  });
});

describe('CashCountPage — a count changed elsewhere', () => {
  it('reloads it, keeps the typed items and saves with the fresh version', async () => {
    const seen = serve();
    server.use(
      http.post(`${API}/cash-drawer/counts/:id/resolve`, async ({ request }) => {
        seen.resolves.push({
          body: (await request.json()) as ResolveInput,
          key: request.headers.get('Idempotency-Key'),
        });
        if (seen.resolves.length === 1) {
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        return HttpResponse.json(
          envelope(
            makeCount({
              status: 'resolved',
              resolution: 'forgotten_items_and_unexplained',
              version: 3,
              resolved_at: '2026-11-05T06:05:00Z',
            }),
          ),
        );
      }),
      http.get(`${API}/cash-drawer/counts/:id`, () =>
        HttpResponse.json(envelope(makeCount({ version: 2 }))),
      ),
    );
    const u = userEvent.setup();
    renderRoute(countPath, { user: user() });
    await findPageHeading('Count Wallet');
    await u.click(await screen.findByRole('button', { name: 'Done' }));
    await u.click(await screen.findByRole('button', { name: 'Add a forgotten expense' }));
    const item = screen.getByRole('group', { name: 'Item 1' });
    await u.type(within(item).getByRole('textbox', { name: /Amount/ }), '120');
    await u.click(screen.getByRole('button', { name: 'Save and record ₹220.00 as unexplained' }));

    expect(
      await screen.findByText(
        'This count changed elsewhere. We’ve reloaded it and kept your items: check them and save again.',
      ),
    ).toBeInTheDocument();
    expect(within(item).getByRole('textbox', { name: /Amount/ })).toHaveValue('120');
    await u.click(screen.getByRole('button', { name: 'Save and record ₹220.00 as unexplained' }));
    expect(
      await screen.findByText('Forgotten items, and the rest recorded as unexplained'),
    ).toBeInTheDocument();
    expect(seen.resolves[0]?.body.version).toBe(1);
    expect(seen.resolves[1]?.body).toEqual({
      version: 2,
      remainder: 'unexplained',
      items: [{ type: 'expense', amount: '120.00', local_date: '2026-11-05' }],
    });
  });

  it('shows a count already resolved elsewhere as it stands now', async () => {
    serve();
    server.use(
      http.post(`${API}/cash-drawer/counts/:id/resolve`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ message: 'x', code: 'count_not_open', params: { status: 'left' } }],
          }),
          { status: 422 },
        ),
      ),
      http.get(`${API}/cash-drawer/counts/:id`, () =>
        HttpResponse.json(
          envelope(
            makeCount({
              status: 'left',
              resolution: 'left',
              open_difference: money('-340.00'),
              version: 2,
              resolved_at: '2026-11-05T06:03:00Z',
            }),
          ),
        ),
      ),
    );
    const u = userEvent.setup();
    renderRoute(countPath, { user: user() });
    await findPageHeading('Count Wallet');
    await u.click(await screen.findByRole('button', { name: 'Done' }));
    await u.click(await screen.findByRole('button', { name: 'Leave it' }));
    expect(
      await screen.findByText(
        'This count was already resolved elsewhere. This is how it stands now.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByText('Left as it is')).toBeInTheDocument();
    expect(screen.getByText('Difference left open')).toBeInTheDocument();
    expect(
      screen.queryByRole('region', { name: 'Resolve the difference' }),
    ).not.toBeInTheDocument();
  });

  it('says on the result when back-dated entries changed the balance since', async () => {
    serve({
      count: makeCount({ balance_changed_since: true, changed_by: money('-45.00') }),
    });
    const u = userEvent.setup();
    renderRoute(countPath, { user: user() });
    await findPageHeading('Count Wallet');
    await u.click(await screen.findByRole('button', { name: 'Done' }));
    expect(await screen.findByText('The balance changed since this count')).toBeInTheDocument();
    expect(
      screen.getByText(
        'Entries dated on or before the count were added or changed later. They moved the balance it was compared with by -₹45.00.',
      ),
    ).toBeInTheDocument();
  });
});

describe('CashCountPage — notes and coins on the counter', () => {
  it('hides a denomination for this currency, and keeps it when the save fails', async () => {
    serve();
    const saved: unknown[] = [];
    let fail = false;
    server.use(
      http.put(`${API}/cash-denominations/:currency`, async ({ request }) => {
        saved.push(await request.json());
        if (fail) {
          return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 });
        }
        const set = makeDenominations();
        return HttpResponse.json(
          envelope({
            ...set,
            denominations: set.denominations.map((d) =>
              d.kind === 'note' && d.value.amount === '500.00' ? { ...d, hidden: true } : d,
            ),
          }),
        );
      }),
    );
    const u = userEvent.setup();
    renderRoute(countPath, { user: user() });
    await findPageHeading('Count Wallet');
    await u.click(await screen.findByRole('button', { name: 'Show or hide notes and coins' }));
    const fiveHundred = screen.getByRole('checkbox', { name: '₹500.00 note' });
    expect(fiveHundred).toBeChecked();
    await u.click(fiveHundred);
    await waitFor(() => {
      expect(
        screen.queryByRole('button', { name: 'One more ₹500.00 note' }),
      ).not.toBeInTheDocument();
    });
    expect(saved[0]).toEqual({ denominations: [{ kind: 'note', value: '500.00', hidden: true }] });
    expect(screen.getByRole('checkbox', { name: '₹500.00 note' })).not.toBeChecked();
    await expectNoAxeViolations();

    fail = true;
    await u.click(screen.getByRole('checkbox', { name: '₹200.00 note' }));
    expect(
      await screen.findByText('Something went wrong on our side. Try again in a moment.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: '₹200.00 note' })).toBeChecked();
    expect(screen.getByRole('button', { name: 'One more ₹200.00 note' })).toBeInTheDocument();
  });

  it('says when an added denomination could not be remembered, and tries again', async () => {
    serve();
    const saved: unknown[] = [];
    server.use(
      http.get(`${API}/cash-drawer/accounts/:id`, () =>
        HttpResponse.json(
          envelope(makeDrawer({ currency: 'CHF', balance: money('10.00', 'CHF') })),
        ),
      ),
      http.get(`${API}/cash-denominations`, () =>
        HttpResponse.json(
          envelope({ currency: 'CHF', exponent: 2, has_defaults: false, denominations: [] }),
        ),
      ),
      http.put(`${API}/cash-denominations/:currency`, async ({ request }) => {
        saved.push(await request.json());
        if (saved.length === 1) {
          return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 });
        }
        return HttpResponse.json(
          envelope({
            currency: 'CHF',
            exponent: 2,
            has_defaults: false,
            denominations: [
              {
                kind: 'note',
                value: money('10.00', 'CHF'),
                default: false,
                custom: true,
                hidden: false,
              },
            ],
          }),
        );
      }),
    );
    const u = userEvent.setup();
    renderRoute(countPath, { user: user() });
    await findPageHeading('Count Wallet');
    await u.type(await screen.findByRole('textbox', { name: /Add a denomination/ }), '10');
    await u.click(screen.getByRole('button', { name: 'Add' }));
    expect(
      await screen.findByText(/We couldn’t save the CHF.10\.00 note for next time/),
    ).toBeInTheDocument();
    // It stays on the counter for this count.
    expect(screen.getByRole('button', { name: /One more CHF.10\.00 note/ })).toBeInTheDocument();
    await u.click(screen.getByRole('button', { name: 'Try again' }));
    await waitFor(() => {
      expect(screen.queryByText(/We couldn’t save the CHF/)).not.toBeInTheDocument();
    });
    expect(saved[1]).toEqual({ denominations: [{ kind: 'note', value: '10.00' }] });
  });
});
