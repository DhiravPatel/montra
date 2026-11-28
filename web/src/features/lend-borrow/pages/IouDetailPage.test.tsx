import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { ACCOUNT_CASH, ACCOUNT_USD, makeAccount, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  IOU_ID,
  PROPOSAL_ID,
  REPAYMENT_ID,
  makeIouDetail,
  makeLendingCandidate,
} from '@/tests/lendBorrowFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { IouDetail } from '../types';

const PATH = `/lend-borrow/ious/${IOU_ID}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function serveIou(iou: IouDetail) {
  let current = iou;
  server.use(http.get(`${API}/lend-borrow/ious/:id`, () => HttpResponse.json(envelope(current))));
  return (next: IouDetail) => {
    current = next;
  };
}

describe('IouDetailPage', () => {
  it('shows the full interest calculation, the timeline and the private note', async () => {
    serveIou(makeIouDetail());
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');

    expect(screen.getByText('₹10,147.95', { selector: 'p *' })).toBeInTheDocument();
    expect(screen.getByText('Repay before Diwali.')).toBeInTheDocument();
    expect(screen.getByText('₹10,000.00 × 12% × 45/365 = ₹147.94520548')).toBeInTheDocument();
    expect(
      screen.getByText('Accrued interest ₹147.94520548 → ₹147.95 (rounded half away from zero)'),
    ).toBeInTheDocument();
    expect(screen.getByText('Rounding difference: -₹0.00479452')).toBeInTheDocument();
    expect(
      screen.getByText(
        'Remaining = amount given + accrued interest − confirmed repayments − forgiven',
      ),
    ).toBeInTheDocument();

    const history = screen.getByRole('region', { name: 'History' });
    expect(within(history).getByText('Recorded')).toBeInTheDocument();
    expect(within(history).getByText(/^by Rohan Mehta/)).toBeInTheDocument();

    expect(screen.getByText('Lent for the bike repair.')).toBeInTheDocument();
    expect(screen.getByText('Only you can see this.')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('sends a reminder and explains when the next one may go', async () => {
    const update = serveIou(makeIouDetail());
    let calls = 0;
    server.use(
      http.post(`${API}/lend-borrow/ious/:id/reminders`, () => {
        calls += 1;
        if (calls === 2) {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [
                {
                  message: 'too soon',
                  code: 'reminder_too_soon',
                  params: { next_allowed_at: '2099-11-24T10:00:00Z' },
                },
              ],
            }),
            { status: 422 },
          );
        }
        const next = makeIouDetail(
          { last_reminder_at: '2099-11-17T10:00:00Z', next_reminder_at: '2099-11-24T10:00:00Z' },
          { send_reminder: true },
        );
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    await user.click(screen.getByRole('button', { name: 'Send a reminder' }));
    expect(await screen.findByText('Reminder sent')).toBeInTheDocument();
    expect(
      screen.getByText(/^You can send the next reminder after .*2099.*\.$/),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Send a reminder' }));
    expect(
      await screen.findByText(
        /^You can send one reminder a week\. The next one can go after .*2099.*\.$/,
      ),
    ).toBeInTheDocument();
  });

  it('tells the lender when reminders are muted', async () => {
    serveIou(makeIouDetail({ reminders_muted: true }, { send_reminder: false }));
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    expect(screen.getByText('Rohan Mehta muted reminders for this loan.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Send a reminder' })).toBeDisabled();
  });

  it('lets the borrower confirm a loan recorded with them, or decline it with a reason', async () => {
    const pending = makeIouDetail(
      {
        my_role: 'borrower',
        owned: false,
        status: 'pending_confirmation',
        waiting_for_me: ['confirm'],
        my_note: undefined,
      },
      {
        confirm: true,
        decline: true,
        record_repayment: false,
        forgive: false,
        send_reminder: false,
      },
    );
    serveIou(pending);
    const bodies: { path: string; body: unknown }[] = [];
    server.use(
      http.post(`${API}/lend-borrow/ious/:id/decline`, async ({ request }) => {
        bodies.push({ path: 'decline', body: await request.json() });
        return HttpResponse.json(
          envelope({
            ...pending,
            status: 'declined',
            actions: { ...pending.actions, confirm: false, decline: false },
          }),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money borrowed from Rohan Mehta');
    expect(screen.getByRole('heading', { name: 'Please confirm this loan' })).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Decline' }));
    const dialog = await screen.findByRole('dialog', { name: 'Decline this loan?' });
    await user.type(within(dialog).getByLabelText(/Reason/), 'Not mine');
    await user.click(within(dialog).getByRole('button', { name: 'Decline' }));
    expect(await screen.findByText('Loan declined')).toBeInTheDocument();
    expect(bodies).toEqual([{ path: 'decline', body: { version: 3, reason: 'Not mine' } }]);
  });

  it('confirms a pending loan with an optional account', async () => {
    const pending = makeIouDetail(
      { my_role: 'borrower', owned: false, status: 'pending_confirmation' },
      { confirm: true, decline: true, record_repayment: false, forgive: false },
    );
    serveIou(pending);
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/lend-borrow/ious/:id/confirm`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(
          envelope({
            ...pending,
            status: 'open',
            actions: { ...pending.actions, confirm: false, decline: false },
          }),
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money borrowed from Rohan Mehta');
    await user.click(screen.getByRole('button', { name: 'Confirm' }));
    const dialog = await screen.findByRole('dialog', { name: 'Confirm the loan' });
    await user.click(within(dialog).getByRole('button', { name: 'Confirm' }));
    expect(await screen.findByText('Loan confirmed')).toBeInTheDocument();
    expect(bodies).toEqual([{ version: 3 }]);
  });

  it('records a repayment made in another currency (reported until the lender confirms)', async () => {
    const borrower = makeIouDetail(
      { my_role: 'borrower', owned: false },
      { forgive: false, send_reminder: false, mute_reminders: true },
    );
    const update = serveIou(borrower);
    const requests: { body: unknown; key: string | null }[] = [];
    server.use(
      http.post(`${API}/lend-borrow/ious/:id/repayments`, async ({ request }) => {
        requests.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        const next = makeIouDetail(
          {
            my_role: 'borrower',
            owned: false,
            repayments: [
              {
                id: REPAYMENT_ID,
                amount: money('1000.00'),
                original_amount: money('12.00', 'USD'),
                fx_rate: '83.333333',
                fx_rate_source: 'manual',
                paid_on: '2026-11-10',
                method_label: 'UPI',
                status: 'reported',
                recorded_by_me: true,
                recorded_role: 'borrower',
                my_transaction_voided: false,
                version: 1,
                created_at: '2026-11-10T10:00:00Z',
              },
            ],
          },
          { forgive: false, send_reminder: false, mute_reminders: true },
        );
        update(next);
        return HttpResponse.json(envelope(next), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money borrowed from Rohan Mehta');
    expect(screen.getByText('Reminders from the lender are on.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Record repayment' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record a repayment' });
    expect(within(dialog).getByText('It counts once Rohan Mehta confirms it.')).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText('Amount repaid'), '1000');
    await user.clear(within(dialog).getByLabelText('Paid on'));
    await user.type(within(dialog).getByLabelText('Paid on'), '2026-11-10');
    await user.type(within(dialog).getByLabelText(/How it was paid/), 'UPI');
    await user.click(within(dialog).getByRole('checkbox', { name: /Paid in another currency/ }));
    await user.type(within(dialog).getByLabelText('Amount actually paid'), '12');
    await user.selectOptions(within(dialog).getByLabelText('Currency actually paid'), 'USD');
    await user.click(within(dialog).getByRole('button', { name: 'Record repayment' }));

    expect(
      await screen.findByText('Repayment recorded. It counts once they confirm it.'),
    ).toBeInTheDocument();
    expect(requests).toEqual([
      {
        body: {
          amount: '1000.00',
          paid_on: '2026-11-10',
          method_label: 'UPI',
          original_amount: '12.00',
          original_currency: 'USD',
        },
        key: expect.stringMatching(/^web-/) as string,
      },
    ]);
    expect(
      screen.getByText('Waiting for the lender to confirm. It doesn’t count until then.'),
    ).toBeInTheDocument();
    expect(
      screen.getByText('Paid $12.00 at 83.333333 INR per USD (as entered)'),
    ).toBeInTheDocument();
  });

  it('offers accounts in the currency actually paid once another currency is ticked', async () => {
    testBackend.accounts = [
      makeAccount({ id: ACCOUNT_CASH, name: 'Wallet', currency: 'INR' }),
      makeAccount({ id: ACCOUNT_USD, name: 'Travel card', currency: 'USD' }),
    ];
    const borrower = makeIouDetail(
      { my_role: 'borrower', owned: false },
      { forgive: false, send_reminder: false, mute_reminders: true },
    );
    serveIou(borrower);
    const requests: unknown[] = [];
    server.use(
      http.post(`${API}/lend-borrow/ious/:id/repayments`, async ({ request }) => {
        requests.push(await request.json());
        return HttpResponse.json(envelope(borrower), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money borrowed from Rohan Mehta');
    await user.click(screen.getByRole('button', { name: 'Record repayment' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record a repayment' });
    const account = within(dialog).getByLabelText(/Account the money came from/);
    expect(within(account).queryByRole('option', { name: /Travel card/ })).not.toBeInTheDocument();
    await user.type(within(dialog).getByLabelText('Amount repaid'), '1000');
    await user.click(within(dialog).getByRole('checkbox', { name: /Paid in another currency/ }));
    await user.type(within(dialog).getByLabelText('Amount actually paid'), '12');
    await user.selectOptions(within(dialog).getByLabelText('Currency actually paid'), 'USD');
    const usd = await within(account).findByRole('option', { name: 'Travel card (USD)' });
    expect(within(account).getByRole('option', { name: 'Wallet (INR)' })).toBeInTheDocument();
    await user.selectOptions(account, usd);
    await user.click(within(dialog).getByRole('button', { name: 'Record repayment' }));
    await screen.findByText('Repayment recorded. It counts once they confirm it.');
    expect(requests[0]).toMatchObject({ original_currency: 'USD', account_id: ACCOUNT_USD });
  });

  it('localizes a repayment larger than what remains', async () => {
    serveIou(makeIouDetail());
    server.use(
      http.post(`${API}/lend-borrow/ious/:id/repayments`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [
              {
                message: 'too much',
                code: 'repayment_exceeds_remaining',
                params: { remaining_minor: '1014795', currency: 'INR' },
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    await user.click(screen.getByRole('button', { name: 'Record repayment' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record a repayment' });
    await user.type(within(dialog).getByLabelText('Amount repaid'), '20000');
    await user.click(within(dialog).getByRole('button', { name: 'Record repayment' }));
    expect(
      await within(dialog).findByText(
        'This is more than what remains on that date, interest included: ₹10,147.95.',
      ),
    ).toBeInTheDocument();
  });

  it('confirms a reported repayment by linking the income that already arrived', async () => {
    const iou = makeIouDetail({
      repayments: [
        {
          id: REPAYMENT_ID,
          amount: money('1000.00'),
          paid_on: '2026-11-10',
          status: 'reported',
          recorded_by_me: false,
          recorded_role: 'borrower',
          my_transaction_voided: false,
          version: 4,
          created_at: '2026-11-10T10:00:00Z',
        },
      ],
    });
    serveIou(iou);
    const queries: string[] = [];
    const bodies: unknown[] = [];
    const income = makeLendingCandidate({
      type: 'income',
      direction: 'inflow',
      amount: money('1000.00'),
      local_date: '2026-11-10',
      description: 'UPI from Rohan',
    });
    server.use(
      http.get(`${API}/lend-borrow/ious/:id/link-candidates`, ({ request }) => {
        queries.push(new URL(request.url).searchParams.get('repayment_id') ?? '');
        return HttpResponse.json(envelope([income]));
      }),
      http.post(`${API}/lend-borrow/ious/:id/repayments/:rid/confirm`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(envelope(iou));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    await user.click(screen.getByRole('button', { name: 'Confirm repayment' }));
    const dialog = await screen.findByRole('dialog', { name: 'Confirm this repayment' });
    await user.click(
      within(dialog).getByRole('radio', { name: /^Link a transaction I already have/ }),
    );
    expect(
      await within(dialog).findByText(/₹1,000.00 · income · UPI from Rohan/),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('radio', { name: /^HDFC Savings · / }));
    await user.click(within(dialog).getByRole('button', { name: 'Confirm repayment' }));
    await screen.findByText('Repayment confirmed');
    expect(queries[0]).toBe(REPAYMENT_ID);
    expect(bodies).toEqual([{ version: 4, transaction_id: income.transaction_id }]);
  });

  it('lets the lender confirm a reported repayment and accept a suggested change', async () => {
    const iou = makeIouDetail({
      repayments: [
        {
          id: REPAYMENT_ID,
          amount: money('1000.00'),
          paid_on: '2026-11-10',
          status: 'reported',
          recorded_by_me: false,
          recorded_role: 'borrower',
          my_transaction_voided: false,
          version: 4,
          created_at: '2026-11-10T10:00:00Z',
        },
      ],
      proposals: [
        {
          id: PROPOSAL_ID,
          proposed_by_me: false,
          status: 'pending',
          changes: {
            promise_date: '2027-01-15',
            clear_promise_date: false,
            clear_interest: true,
            clear_shared_terms: false,
          },
          message: 'Need a bit more time',
          created_at: '2026-11-12T10:00:00Z',
        },
      ],
      waiting_for_me: ['confirm_repayment', 'review_change'],
    });
    serveIou(iou);
    const calls: { url: string; body: unknown }[] = [];
    server.use(
      http.post(`${API}/lend-borrow/ious/:id/repayments/:rid/confirm`, async ({ request }) => {
        calls.push({ url: 'confirm', body: await request.json() });
        return HttpResponse.json(
          envelope({
            ...iou,
            repayments: [{ ...iou.repayments[0]!, status: 'confirmed' as const }],
          }),
        );
      }),
      http.post(`${API}/lend-borrow/ious/:id/proposals/:pid/accept`, async ({ request }) => {
        calls.push({ url: 'accept', body: await request.json() });
        return HttpResponse.json(
          envelope({
            ...iou,
            proposals: [{ ...iou.proposals[0]!, status: 'accepted' as const }],
            timeline: [
              ...iou.timeline,
              {
                id: 9,
                kind: 'change_accepted',
                actor_is_me: true,
                actor_kind: 'named' as const,
                actor_name: 'Asha Rao',
                params: {},
                at: '2026-11-13T10:00:00Z',
              },
            ],
          }),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    expect(screen.getByText('No interest')).toBeInTheDocument();
    expect(screen.getByText('Message: Need a bit more time')).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Confirm repayment' }));
    const dialog = await screen.findByRole('dialog', { name: 'Confirm this repayment' });
    await user.click(within(dialog).getByRole('button', { name: 'Confirm repayment' }));
    expect(await screen.findByText('Repayment confirmed')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Accept' }));
    expect(await screen.findByText('Change accepted')).toBeInTheDocument();
    expect(calls).toEqual([
      { url: 'confirm', body: { version: 4 } },
      { url: 'accept', body: { version: 3 } },
    ]);
  });

  it('forgives part of a loan as a gift and edits the private note', async () => {
    const iou = makeIouDetail();
    const update = serveIou(iou);
    const calls: { url: string; body: unknown }[] = [];
    server.use(
      http.post(`${API}/lend-borrow/ious/:id/forgive`, async ({ request }) => {
        calls.push({ url: 'forgive', body: await request.json() });
        return HttpResponse.json(envelope({ ...iou, remaining: money('9147.95') }));
      }),
      http.put(`${API}/lend-borrow/ious/:id/note`, async ({ request }) => {
        const body = (await request.json()) as { body: string };
        calls.push({ url: 'note', body });
        const next = { ...iou, my_note: body.body || undefined };
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    await user.click(screen.getByRole('button', { name: 'Forgive' }));
    const dialog = await screen.findByRole('dialog', { name: 'Forgive this loan' });
    expect(
      within(dialog).getByText('A forgiven amount is recorded as a gift given.'),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('radio', { name: 'A part' }));
    await user.type(within(dialog).getByLabelText('Amount to forgive'), '1000');
    await user.click(within(dialog).getByRole('button', { name: 'Forgive' }));
    expect(await screen.findByText('Part of the loan forgiven')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Edit note' }));
    const note = screen.getByLabelText('Note');
    await user.clear(note);
    await user.type(note, 'Paid half in cash');
    await user.click(screen.getByRole('button', { name: 'Save note' }));
    expect(await screen.findByText('Paid half in cash')).toBeInTheDocument();
    expect(calls).toEqual([
      { url: 'forgive', body: { version: 3, record_as_gift: true, amount: '1000.00' } },
      { url: 'note', body: { body: 'Paid half in cash' } },
    ]);
  });

  it('forgives everything without adding it to the Gift Register when the toggle is off (gap 26)', async () => {
    const iou = makeIouDetail();
    serveIou(iou);
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/lend-borrow/ious/:id/forgive`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(envelope({ ...iou, status: 'forgiven' }));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    await user.click(screen.getByRole('button', { name: 'Forgive' }));
    const dialog = await screen.findByRole('dialog', { name: 'Forgive this loan' });
    const toggle = within(dialog).getByRole('checkbox', {
      name: 'Also add it to my Gift Register',
    });
    expect(toggle).toBeChecked();
    await expectNoAxeViolations(dialog);
    await user.click(toggle);
    expect(toggle).not.toBeChecked();
    await user.click(within(dialog).getByRole('button', { name: 'Forgive' }));
    expect(await screen.findByText('Loan forgiven')).toBeInTheDocument();
    expect(bodies).toEqual([{ version: 3, record_as_gift: false }]);
  });

  it('links an existing transaction instead of recording a new transfer (gap 29)', async () => {
    const iou = makeIouDetail({}, { link_account: true });
    serveIou(iou);
    const bodies: unknown[] = [];
    const queries: string[] = [];
    server.use(
      http.get(`${API}/lend-borrow/ious/:id/link-candidates`, ({ request }) => {
        queries.push(new URL(request.url).search);
        return HttpResponse.json(envelope([makeLendingCandidate()]));
      }),
      http.post(`${API}/lend-borrow/ious/:id/link-account`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(
          envelope({
            ...iou,
            my_transaction_id: 'a0a0a0a0-0000-4000-8000-000000000009',
            actions: { ...iou.actions, link_account: false },
          }),
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    await user.click(screen.getByRole('button', { name: 'Record in an account' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record it in one of your accounts' });
    await user.click(
      within(dialog).getByRole('radio', { name: /^Link a transaction I already have/ }),
    );
    await user.click(within(dialog).getByRole('button', { name: 'Record in an account' }));
    expect(await within(dialog).findByText('Choose a transaction.')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('radio', { name: /^HDFC Savings · / }));
    await expectNoAxeViolations(dialog);
    await user.click(within(dialog).getByRole('button', { name: 'Record in an account' }));
    expect(
      await screen.findByText('Recorded in your account as a lending transfer'),
    ).toBeInTheDocument();
    expect(queries.length).toBeGreaterThan(0);
    expect(queries.every((query) => query === '')).toBe(true);
    expect(bodies).toEqual([{ transaction_id: makeLendingCandidate().transaction_id }]);
  });

  it('says when no transaction matches and explains a refused link', async () => {
    const iou = makeIouDetail({}, { link_account: true });
    serveIou(iou);
    server.use(
      http.get(`${API}/lend-borrow/ious/:id/link-candidates`, () =>
        HttpResponse.json(envelope([])),
      ),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    await user.click(screen.getByRole('button', { name: 'Record in an account' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record it in one of your accounts' });
    await user.click(
      within(dialog).getByRole('radio', { name: /^Link a transaction I already have/ }),
    );
    expect(
      await within(dialog).findByText(/^None of your transactions match exactly this amount/),
    ).toBeInTheDocument();
  });

  it('localizes why an existing transaction cannot be linked', async () => {
    const iou = makeIouDetail({}, { link_account: true });
    serveIou(iou);
    server.use(
      http.get(`${API}/lend-borrow/ious/:id/link-candidates`, () =>
        HttpResponse.json(envelope([makeLendingCandidate()])),
      ),
      http.post(`${API}/lend-borrow/ious/:id/link-account`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [{ code: 'transaction_already_linked', message: 'server text' }],
          }),
          { status: 409 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    await user.click(screen.getByRole('button', { name: 'Record in an account' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record it in one of your accounts' });
    await user.click(
      within(dialog).getByRole('radio', { name: /^Link a transaction I already have/ }),
    );
    await user.click(await within(dialog).findByRole('radio', { name: /^HDFC Savings · / }));
    await user.click(within(dialog).getByRole('button', { name: 'Record in an account' }));
    expect(
      await within(dialog).findByText(
        'This transaction is already recorded as money lent, borrowed or repaid.',
      ),
    ).toBeInTheDocument();
  });

  it('lets the creator void or keep the transfer of a declined loan (gap 30)', async () => {
    const declined = makeIouDetail(
      {
        status: 'declined',
        decline_reason: 'Not mine',
        my_transaction_id: 'a0a0a0a0-0000-4000-8000-000000000009',
        warnings: ['declined_transfer_open'],
        waiting_for_me: ['resolve_transfer'],
      },
      {
        resolve_declined_transfer: true,
        record_repayment: false,
        send_reminder: false,
        forgive: false,
        propose_change: false,
      },
    );
    const update = serveIou(declined);
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/lend-borrow/ious/:id/declined-transfer`, async ({ request }) => {
        bodies.push(await request.json());
        const next: IouDetail = {
          ...declined,
          warnings: [],
          waiting_for_me: [],
          actions: { ...declined.actions, resolve_declined_transfer: false },
          timeline: [
            ...declined.timeline,
            {
              id: 10,
              kind: 'declined_transfer_kept',
              actor_is_me: true,
              actor_kind: 'named',
              params: {},
              at: '2026-11-16T10:00:00Z',
            },
          ],
        };
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    expect(screen.getByText('Rohan Mehta declined this loan')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Void the transfer' })).toBeInTheDocument();
    await expectNoAxeViolations(container);
    await user.click(screen.getByRole('button', { name: 'Keep it' }));
    expect(await screen.findByText('Transfer kept')).toBeInTheDocument();
    expect(screen.queryByText('Rohan Mehta declined this loan')).not.toBeInTheDocument();
    expect(
      screen.getByText('Lending transfer kept after the decline', { selector: 'p' }),
    ).toBeInTheDocument();
    expect(bodies).toEqual([{ version: 3, action: 'keep' }]);
  });

  it('labels a group move withdrawn after a deletion', async () => {
    serveIou(
      makeIouDetail(
        {
          status: 'declined',
          origin: 'group_conversion',
          timeline: [
            {
              id: 11,
              kind: 'conversion_cancelled',
              actor_is_me: false,
              actor_kind: 'deleted',
              params: { reason: 'counterpart_deleted' },
              at: '2026-11-16T10:00:00Z',
            },
          ],
        },
        { record_repayment: false, send_reminder: false, forgive: false, propose_change: false },
      ),
    );
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Rohan Mehta');
    expect(
      screen.getByText(
        'Move from the group withdrawn (the other person deleted their account; the group balance is unchanged)',
      ),
    ).toBeInTheDocument();
  });

  it('warns about a voided transaction, read-only history and a deleted member', async () => {
    serveIou(
      makeIouDetail(
        {
          person: { party_kind: 'deleted', on_montra: false, deleted: true },
          timeline: [
            {
              id: 9,
              kind: 'confirmed',
              actor_is_me: false,
              actor_kind: 'deleted',
              params: {},
              at: '2026-10-01T10:00:00Z',
            },
          ],
          read_only: true,
          warnings: ['linked_transaction_voided', 'read_only', 'counterpart_deleted'],
        },
        { record_repayment: false, send_reminder: false, forgive: false, propose_change: false },
      ),
    );
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Money lent to Deleted member');
    expect(screen.getByText('A linked transaction no longer exists')).toBeInTheDocument();
    expect(screen.getByText('This record is read-only')).toBeInTheDocument();
    expect(screen.getByText('The other person deleted their account')).toBeInTheDocument();
    expect(screen.getByText(/by Deleted member/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Record repayment' })).not.toBeInTheDocument();
  });

  it('answers not found for a record you may not see', async () => {
    server.use(
      http.get(`${API}/lend-borrow/ious/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Loan');
    expect(await screen.findByText('Record not found')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to Lend & Borrow' })).toHaveAttribute(
      'href',
      '/lend-borrow',
    );
    await expectNoAxeViolations(container);
  });
});
