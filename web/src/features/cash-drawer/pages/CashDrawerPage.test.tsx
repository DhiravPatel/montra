import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  CashExpenseInput,
  DepositInput,
  EnvelopeBoard,
  EnvelopePatch,
  EnvelopeTransaction,
  MoveInput,
  SplitInput,
  WithdrawalInput,
} from '@/features/cash-drawer/types';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  COUNT_ID,
  ENVELOPE_GROCERIES,
  ENVELOPE_RENT,
  makeBoard,
  makeCount,
  makeDrawer,
  makeEnvelope,
  makeLeak,
} from '@/tests/cashDrawerFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { ACCOUNT_CARD, ACCOUNT_CASH, makeAccount, money } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const user = () => makeUser({ onboarding_completed: true });
const path = `/accounts/${ACCOUNT_CASH}/cash`;

function serve(board: EnvelopeBoard = makeBoard()) {
  const seen = {
    splits: [] as SplitInput[],
    expenses: [] as CashExpenseInput[],
    withdrawals: [] as WithdrawalInput[],
    settings: [] as unknown[],
  };
  testBackend.accounts = [
    makeAccount(),
    makeAccount({ id: ACCOUNT_CARD, name: 'HDFC Bank', account_type: 'bank', currency: 'INR' }),
  ];
  server.use(
    http.get(`${API}/cash-drawer/accounts/:id`, () =>
      HttpResponse.json(
        envelope(
          makeDrawer({
            last_counted_at: '2026-11-04T08:00:00Z',
            last_count: {
              id: 'c1',
              counted_at: '2026-11-04T08:00:00Z',
              status: 'left',
              total: money('900.00'),
              difference: money('-100.00'),
            },
          }),
        ),
      ),
    ),
    http.get(`${API}/cash-drawer/accounts/:id/envelopes`, () => HttpResponse.json(envelope(board))),
    http.get(`${API}/cash-drawer/accounts/:id/envelope-transactions`, () =>
      HttpResponse.json(envelope([])),
    ),
    http.get(`${API}/cash-drawer/accounts/:id/counts`, () =>
      HttpResponse.json(
        envelope([
          makeCount({
            status: 'matched',
            difference: money('0.00'),
            balance_changed_since: true,
            changed_by: money('-45.00'),
          }),
        ]),
      ),
    ),
    http.get(`${API}/cash-drawer/leak`, () => HttpResponse.json(envelope(makeLeak()))),
    http.post(`${API}/cash-drawer/accounts/:id/envelopes/split`, async ({ request }) => {
      seen.splits.push((await request.json()) as SplitInput);
      return HttpResponse.json(envelope(board));
    }),
    http.post(`${API}/cash-drawer/accounts/:id/expenses`, async ({ request }) => {
      const body = (await request.json()) as CashExpenseInput;
      seen.expenses.push(body);
      if (!body.cover && !body.allow_negative) {
        return HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [
              {
                message: 'x',
                code: 'envelope_would_go_negative',
                params: {
                  envelope: ENVELOPE_RENT,
                  available: '300.00',
                  shortfall: '200.00',
                  currency: 'INR',
                },
              },
            ],
          }),
          { status: 422 },
        );
      }
      return HttpResponse.json(
        envelope({
          transaction_id: 't1',
          envelope_id: ENVELOPE_RENT,
          envelope_name: 'Rent',
          envelope_balance: money('0.00'),
          covered: money('200.00'),
          board,
        }),
        { status: 201 },
      );
    }),
    http.post(`${API}/cash-drawer/accounts/:id/atm-withdrawals`, async ({ request }) => {
      seen.withdrawals.push((await request.json()) as WithdrawalInput);
      return HttpResponse.json(envelope({ id: 'tr1' }), { status: 201 });
    }),
    http.patch(`${API}/cash-drawer/accounts/:id/settings`, async ({ request }) => {
      seen.settings.push(await request.json());
      return HttpResponse.json(
        envelope(
          makeDrawer({
            reminder_frequency: 'weekly',
            settings_version: 1,
            next_reminder_at: '2026-11-12T06:00:00Z',
          }),
        ),
      );
    }),
  );
  return seen;
}

beforeAll(async () => {
  await import('./CashDrawerPage');
});

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date('2026-11-05T06:00:00Z'));
});

describe('CashDrawerPage', () => {
  it('shows the drawer, envelopes that add up, history with back-dated changes and the cash leak', async () => {
    serve();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    expect(screen.getByRole('link', { name: 'Count cash' })).toHaveAttribute(
      'href',
      `${path}/count`,
    );
    const envelopes = await screen.findByRole('region', { name: 'Envelopes' });
    expect(
      await within(envelopes).findByRole('heading', { name: 'Groceries' }),
    ).toBeInTheDocument();
    expect(within(envelopes).getByRole('link', { name: 'Count Groceries' })).toHaveAttribute(
      'href',
      `${path}/count?envelope=${ENVELOPE_GROCERIES}`,
    );
    const history = screen.getByRole('region', { name: 'Count history' });
    expect(
      await within(history).findByText(/Balance changed since this count/),
    ).toBeInTheDocument();
    const leak = screen.getByRole('region', { name: 'Cash leak' });
    expect(
      await within(leak).findByText(
        '₹70.00 unexplained in the last six months: 5.2% of cash spending.',
      ),
    ).toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('fills envelopes only when they add up exactly to the balance', async () => {
    const seen = serve();
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    await u.click(await screen.findByRole('button', { name: 'Fill envelopes' }));
    const dialog = await screen.findByRole('dialog', { name: 'Fill envelopes' });
    const groceries = within(dialog).getByRole('textbox', { name: /Groceries/ });
    await u.clear(groceries);
    await u.type(groceries, '800');
    expect(within(dialog).getByTestId('split-unassigned')).toHaveTextContent('-₹100.00');
    expect(within(dialog).getByRole('button', { name: 'Save split' })).toBeDisabled();
    await u.clear(groceries);
    await u.type(groceries, '500.50');
    expect(within(dialog).getByTestId('split-unassigned')).toHaveTextContent('₹199.50');
    await expectNoAxeViolations(dialog);
    await u.click(within(dialog).getByRole('button', { name: 'Save split' }));
    await waitFor(() => {
      expect(seen.splits).toEqual([
        {
          balance: '1000.00',
          unassigned: '199.50',
          envelopes: [
            { envelope_id: ENVELOPE_GROCERIES, amount: '500.50' },
            { envelope_id: ENVELOPE_RENT, amount: '300.00' },
          ],
        },
      ]);
    });
  });

  it('warns before an envelope goes below zero and takes the shortfall from another', async () => {
    const seen = serve();
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    await u.click(await screen.findByRole('button', { name: 'Add cash expense' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add a cash expense' });
    await u.type(within(dialog).getByRole('textbox', { name: /Amount/ }), '500');
    await u.selectOptions(
      within(dialog).getByRole('combobox', { name: 'Paid from' }),
      ENVELOPE_RENT,
    );
    await u.click(within(dialog).getByRole('button', { name: 'Save expense' }));
    expect(
      await within(dialog).findByText('It holds ₹300.00; ₹200.00 is missing.'),
    ).toBeInTheDocument();
    await u.selectOptions(
      within(dialog).getByRole('combobox', { name: 'Take the missing amount from' }),
      ENVELOPE_GROCERIES,
    );
    await u.click(within(dialog).getByRole('button', { name: 'Take it and save' }));
    await waitFor(() => {
      expect(seen.expenses[1]).toMatchObject({
        amount: '500.00',
        envelope: { mode: 'envelope', envelope_id: ENVELOPE_RENT },
        cover: { mode: 'envelope', envelope_id: ENVELOPE_GROCERIES },
      });
    });
  });

  it('records an ATM withdrawal with its fee and sets the reminder', async () => {
    const seen = serve();
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    await u.click(screen.getByRole('button', { name: 'Withdrew from ATM' }));
    const dialog = await screen.findByRole('dialog', { name: 'Withdrew from an ATM' });
    await u.selectOptions(
      within(dialog).getByRole('combobox', { name: 'From account' }),
      ACCOUNT_CARD,
    );
    await u.type(within(dialog).getByRole('textbox', { name: /^Amount/ }), '2000');
    await u.type(within(dialog).getByRole('textbox', { name: /ATM fee/ }), '21');
    await u.click(within(dialog).getByRole('button', { name: 'Save withdrawal' }));
    await waitFor(() => {
      expect(seen.withdrawals[0]).toMatchObject({
        bank_account_id: ACCOUNT_CARD,
        amount: '2000.00',
        fee: '21.00',
      });
    });

    await u.selectOptions(screen.getByRole('combobox', { name: 'Remind me' }), 'weekly');
    await waitFor(() => {
      expect(seen.settings).toEqual([{ version: 0, reminder_frequency: 'weekly' }]);
    });
    expect(await screen.findByText(/Next reminder/)).toBeInTheDocument();
  });

  it('shows an empty envelope board and a load error with retry', async () => {
    serve(makeBoard({ envelopes: [], unassigned: money('1000.00') }));
    server.use(
      http.get(`${API}/cash-drawer/leak`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    expect(
      await screen.findByText('No envelopes yet. Add one for rent, groceries or school fees.'),
    ).toBeInTheDocument();
    expect(await screen.findByText('We couldn’t load the cash leak')).toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('opens each count from the history', async () => {
    serve();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    const history = screen.getByRole('region', { name: 'Count history' });
    expect(
      await within(history).findByRole('link', { name: /^Open the count of Nov 5, 2026/ }),
    ).toHaveAttribute('href', `${path}/counts/${COUNT_ID}`);
  });
});

describe('CashDrawerPage — moving money and cash in or out', () => {
  it('moves money between envelopes (not a transaction) and explains a refusal', async () => {
    serve();
    const moves: MoveInput[] = [];
    server.use(
      http.post(`${API}/cash-drawer/accounts/:id/envelope-moves`, async ({ request }) => {
        const body = (await request.json()) as MoveInput;
        moves.push(body);
        if (body.amount === '400.00') {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [
                {
                  message: 'x',
                  code: 'envelope_insufficient',
                  params: { available: '300.00', currency: 'INR' },
                },
              ],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(envelope(makeBoard()), { status: 201 });
      }),
    );
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    await u.click(await screen.findByRole('button', { name: 'Move money' }));
    const dialog = await screen.findByRole('dialog', { name: 'Move money between envelopes' });
    // Unassigned → Groceries by default; the same envelope twice is refused here.
    await u.selectOptions(within(dialog).getByRole('combobox', { name: 'To' }), '');
    await u.type(within(dialog).getByRole('textbox', { name: /Amount/ }), '400');
    await u.click(within(dialog).getByRole('button', { name: 'Move' }));
    expect(within(dialog).getByText('Choose two different envelopes.')).toBeInTheDocument();
    expect(moves).toHaveLength(0);

    await u.selectOptions(within(dialog).getByRole('combobox', { name: 'From' }), ENVELOPE_RENT);
    await u.selectOptions(within(dialog).getByRole('combobox', { name: 'To' }), ENVELOPE_GROCERIES);
    await u.click(within(dialog).getByRole('button', { name: 'Move' }));
    expect(
      await within(dialog).findByText('That envelope holds only ₹300.00.'),
    ).toBeInTheDocument();
    await expectNoAxeViolations(dialog);

    const amount = within(dialog).getByRole('textbox', { name: /Amount/ });
    await u.clear(amount);
    await u.type(amount, '100');
    await u.click(within(dialog).getByRole('button', { name: 'Move' }));
    expect(await screen.findByText('Money moved.')).toBeInTheDocument();
    expect(moves[1]).toEqual({
      amount: '100.00',
      from_envelope_id: ENVELOPE_RENT,
      to_envelope_id: ENVELOPE_GROCERIES,
    });
    await waitFor(() => {
      expect(
        screen.queryByRole('dialog', { name: 'Move money between envelopes' }),
      ).not.toBeInTheDocument();
    });
  });

  it('records a cash deposit into a bank account, with no fee and no fill prompt', async () => {
    serve();
    const deposits: DepositInput[] = [];
    server.use(
      http.post(`${API}/cash-drawer/accounts/:id/deposits`, async ({ request }) => {
        deposits.push((await request.json()) as DepositInput);
        return HttpResponse.json(envelope({ id: 'tr2' }), { status: 201 });
      }),
    );
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    await u.click(screen.getByRole('button', { name: 'Deposited cash' }));
    const dialog = await screen.findByRole('dialog', { name: 'Deposited cash' });
    expect(within(dialog).queryByRole('textbox', { name: /ATM fee/ })).not.toBeInTheDocument();
    await u.click(within(dialog).getByRole('button', { name: 'Save deposit' }));
    expect(
      within(dialog).getByRole('combobox', { name: 'Into account' }),
    ).toHaveAccessibleDescription(/Choose an account\./);
    await u.selectOptions(
      within(dialog).getByRole('combobox', { name: 'Into account' }),
      ACCOUNT_CARD,
    );
    await u.type(within(dialog).getByRole('textbox', { name: /^Amount/ }), '500');
    await u.type(within(dialog).getByRole('textbox', { name: /Note/ }), 'Rent money to bank');
    await expectNoAxeViolations(dialog);
    await u.click(within(dialog).getByRole('button', { name: 'Save deposit' }));
    expect(await screen.findByText('Deposit saved.')).toBeInTheDocument();
    expect(deposits).toEqual([
      {
        bank_account_id: ACCOUNT_CARD,
        amount: '500.00',
        local_date: '2026-11-05',
        note: 'Rent money to bank',
      },
    ]);
    expect(screen.queryByText('Cash added to the drawer')).not.toBeInTheDocument();
  });

  it('offers to fill the envelopes after an ATM withdrawal', async () => {
    serve();
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    const withdraw = async () => {
      await u.click(screen.getByRole('button', { name: 'Withdrew from ATM' }));
      const dialog = await screen.findByRole('dialog', { name: 'Withdrew from an ATM' });
      await u.selectOptions(
        within(dialog).getByRole('combobox', { name: 'From account' }),
        ACCOUNT_CARD,
      );
      await u.type(within(dialog).getByRole('textbox', { name: /^Amount/ }), '2000');
      await u.click(within(dialog).getByRole('button', { name: 'Save withdrawal' }));
    };
    await withdraw();
    const envelopes = screen.getByRole('region', { name: 'Envelopes' });
    expect(await within(envelopes).findByText('Cash added to the drawer')).toBeInTheDocument();
    await u.click(within(envelopes).getByRole('button', { name: 'Not now' }));
    expect(within(envelopes).queryByText('Cash added to the drawer')).not.toBeInTheDocument();

    await withdraw();
    await u.click(await within(envelopes).findByRole('button', { name: 'Fill envelopes now' }));
    expect(await screen.findByRole('dialog', { name: 'Fill envelopes' })).toBeInTheDocument();
    expect(screen.queryByText('Cash added to the drawer')).not.toBeInTheDocument();
  });
});

describe('CashDrawerPage — stale envelopes reload', () => {
  /** The board as the server has it now (changed by a test to simulate another device). */
  function liveBoard() {
    const state = { board: makeBoard() };
    server.use(
      http.get(`${API}/cash-drawer/accounts/:id/envelopes`, () =>
        HttpResponse.json(envelope(state.board)),
      ),
    );
    return state;
  }

  /** Groceries renamed to Food (target ₹600) on another device: version 2. */
  function changedElsewhere(): EnvelopeBoard {
    const board = makeBoard();
    return {
      ...board,
      envelopes: board.envelopes.map((e) =>
        e.id === ENVELOPE_GROCERIES
          ? { ...e, name: 'Food', monthly_target: money('600.00'), version: 2 }
          : e,
      ),
    };
  }

  it('reloads an envelope edited elsewhere and saves with the fresh version', async () => {
    serve();
    const state = liveBoard();
    const patches: EnvelopePatch[] = [];
    server.use(
      http.patch(`${API}/cash-drawer/envelopes/:id`, async ({ request }) => {
        patches.push((await request.json()) as EnvelopePatch);
        if (patches.length === 1) {
          state.board = changedElsewhere();
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        return HttpResponse.json(envelope(makeEnvelope({ name: 'Food & milk', version: 3 })));
      }),
    );
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    await u.click(await screen.findByRole('button', { name: 'Edit Groceries' }));
    const dialog = await screen.findByRole('dialog', { name: 'Edit envelope' });
    const name = within(dialog).getByRole('textbox', { name: /^Name/ });
    await u.clear(name);
    await u.type(name, 'Groceries & milk');
    await u.click(within(dialog).getByRole('button', { name: 'Save envelope' }));

    expect(
      await within(dialog).findByText(
        'This envelope was changed elsewhere. We’ve loaded the latest version: check it and save again.',
      ),
    ).toBeInTheDocument();
    expect(name).toHaveValue('Food');
    expect(within(dialog).getByRole('textbox', { name: /Monthly target/ })).toHaveValue('600.00');
    expect(patches[0]?.version).toBe(1);
    await expectNoAxeViolations(dialog);

    await u.clear(name);
    await u.type(name, 'Food & milk');
    await u.click(within(dialog).getByRole('button', { name: 'Save envelope' }));
    expect(await screen.findByText('Envelope saved.')).toBeInTheDocument();
    expect(patches[1]).toMatchObject({ version: 2, name: 'Food & milk', monthly_target: '600.00' });
  });

  it('reloads the board when archiving a changed envelope, then archives the fresh version', async () => {
    serve();
    const state = liveBoard();
    const versions: (string | null)[] = [];
    server.use(
      http.post(`${API}/cash-drawer/envelopes/:id/archive`, ({ request }) => {
        versions.push(new URL(request.url).searchParams.get('version'));
        if (versions.length === 1) {
          state.board = changedElsewhere();
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        return HttpResponse.json(envelope(makeBoard({ envelopes: [] })));
      }),
    );
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    await u.click(await screen.findByRole('button', { name: 'Archive Groceries' }));
    const dialog = await screen.findByRole('dialog', { name: 'Archive Groceries?' });
    await u.click(within(dialog).getByRole('button', { name: 'Archive' }));

    // The board shows the fresh envelope and the dialog asks again.
    const reloaded = await screen.findByRole('dialog', { name: 'Archive Food?' });
    expect(
      within(reloaded).getByText(
        'This envelope was changed elsewhere and we’ve reloaded it. Archive it now?',
      ),
    ).toBeInTheDocument();
    expect(
      within(screen.getByRole('region', { name: 'Envelopes', hidden: true })).getByRole('heading', {
        name: 'Food',
        hidden: true,
      }),
    ).toBeInTheDocument();
    await u.click(within(reloaded).getByRole('button', { name: 'Archive' }));
    expect(await screen.findByText('Envelope archived.')).toBeInTheDocument();
    expect(versions).toEqual(['1', '2']);
  });
});

describe('CashDrawerPage — changing the envelope of a transaction', () => {
  const LUNCH = '77777777-7777-4777-8777-7777777777c1';
  const lunch: EnvelopeTransaction = {
    transaction_id: LUNCH,
    type: 'expense',
    direction: 'outflow',
    amount: money('500.00'),
    local_date: '2026-11-04',
    description: 'Lunch',
    assignment: 'unassigned',
    version: 1,
  };

  /** The API refuses an expense an envelope cannot pay unless the request says what to do. */
  function serveAssign() {
    const bodies: unknown[] = [];
    server.use(
      http.get(`${API}/cash-drawer/accounts/:id/envelope-transactions`, () =>
        HttpResponse.json(envelope([lunch])),
      ),
      http.put(`${API}/cash-drawer/transactions/:id/envelope`, async ({ request }) => {
        const body = (await request.json()) as { cover?: unknown; allow_negative?: boolean };
        bodies.push(body);
        if (!body.cover && !body.allow_negative) {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [
                {
                  message: 'x',
                  code: 'envelope_would_go_negative',
                  params: {
                    envelope: ENVELOPE_GROCERIES,
                    available: '400.00',
                    shortfall: '100.00',
                    currency: 'INR',
                  },
                },
              ],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(
          envelope({
            transaction_id: LUNCH,
            envelope_id: ENVELOPE_GROCERIES,
            envelope_name: 'Groceries',
            envelope_balance: money('0.00'),
            ...(body.cover ? { covered: money('100.00') } : {}),
            board: makeBoard(),
          }),
        );
      }),
    );
    return bodies;
  }

  it('warns before an envelope goes below zero and takes the rest from another one', async () => {
    serve();
    const bodies = serveAssign();
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    const select = await screen.findByRole('combobox', { name: 'Envelope for Lunch' });
    await u.selectOptions(select, ENVELOPE_GROCERIES);

    const dialog = await screen.findByRole('dialog', { name: 'Groceries would go below zero' });
    expect(dialog).toHaveAccessibleDescription('It holds ₹400.00; ₹100.00 is missing.');
    const cover = within(dialog).getByRole('combobox', { name: 'Take the missing amount from' });
    expect(
      within(cover)
        .getAllByRole('option')
        .map((option) => option.textContent),
    ).toEqual(['Unassigned (holds ₹300.00)', 'Rent (holds ₹300.00)']);
    await expectNoAxeViolations(dialog);
    await u.selectOptions(cover, ENVELOPE_RENT);
    await u.click(within(dialog).getByRole('button', { name: 'Take it and move' }));
    expect(await screen.findByText('Envelope changed.')).toBeInTheDocument();
    expect(bodies).toEqual([
      { envelope: { mode: 'envelope', envelope_id: ENVELOPE_GROCERIES } },
      {
        envelope: { mode: 'envelope', envelope_id: ENVELOPE_GROCERIES },
        cover: { mode: 'envelope', envelope_id: ENVELOPE_RENT },
      },
    ]);
    await waitFor(() => {
      expect(
        screen.queryByRole('dialog', { name: 'Groceries would go below zero' }),
      ).not.toBeInTheDocument();
    });
  });

  it('leaves the transaction where it was on cancel, or lets the envelope go below zero', async () => {
    serve();
    const bodies = serveAssign();
    const u = userEvent.setup();
    renderRoute(path, { user: user() });
    await findPageHeading('Cash Drawer: Wallet');
    const select = await screen.findByRole('combobox', { name: 'Envelope for Lunch' });
    await u.selectOptions(select, ENVELOPE_GROCERIES);
    let dialog = await screen.findByRole('dialog', { name: 'Groceries would go below zero' });
    await u.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => {
      expect(
        screen.queryByRole('dialog', { name: 'Groceries would go below zero' }),
      ).not.toBeInTheDocument();
    });
    expect(screen.getByRole('combobox', { name: 'Envelope for Lunch' })).toHaveValue('');
    expect(bodies).toHaveLength(1);

    await u.selectOptions(
      screen.getByRole('combobox', { name: 'Envelope for Lunch' }),
      ENVELOPE_GROCERIES,
    );
    dialog = await screen.findByRole('dialog', { name: 'Groceries would go below zero' });
    await u.click(within(dialog).getByRole('button', { name: 'Move anyway (below zero)' }));
    expect(await screen.findByText('Envelope changed.')).toBeInTheDocument();
    expect(bodies[2]).toEqual({
      envelope: { mode: 'envelope', envelope_id: ENVELOPE_GROCERIES },
      allow_negative: true,
    });
  });
});
