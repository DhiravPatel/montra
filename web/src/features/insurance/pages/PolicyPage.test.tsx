import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { ACCOUNT_CASH, makeAccount, money } from '@/tests/financeFixtures';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  INCOME_TX_ID,
  makeClaim,
  makeDetail,
  makeDue,
  makePayment,
  makePolicy,
  PAYMENT_ID,
  POLICY_ID,
  serveInsurance,
  TX_ID,
} from '@/tests/insuranceFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';

/** Full route tree + axe at two viewports: generous when many test files run at once. */
const SLOW_PAGE_MS = 60_000;
const user = makeUser({ onboarding_completed: true });

/** The page's h1 (lazy routes can take a while to load when many test files run at once). */
function findPageHeading(name: string) {
  return screen.findByRole('heading', { level: 1, name }, { timeout: 30_000 });
}
const policyUrl = `/insurance/policies/${POLICY_ID}`;

const lapsedDetail = () =>
  makeDetail({
    policy: makePolicy({ status: 'lapsed', lapsed_on: '2026-11-01' }),
    actions: { ...makeDetail().actions, reinstate: true },
  });

async function openPolicy() {
  const u = userEvent.setup();
  const view = renderRoute(policyUrl, { user });
  await findPageHeading('Family floater');
  return { u, ...view };
}

describe('Policy detail', { timeout: SLOW_PAGE_MS }, () => {
  it('shows the facts and the premium schedule with every state in words', async () => {
    serveInsurance({
      detail: makeDetail({
        schedule: [
          makeDue({ due_on: '2025-11-10', state: 'paid', grace_ends_on: '2025-12-10' }),
          makeDue({ due_on: '2025-12-10', state: 'missed', grace_ends_on: '2026-01-09' }),
          makeDue({ due_on: '2026-10-10', state: 'overdue', grace_ends_on: '2026-11-09' }),
          makeDue(),
          makeDue({ due_on: '2026-11-18', state: 'due', grace_ends_on: '2026-12-18' }),
          makeDue({ due_on: '2027-11-10', state: 'upcoming', grace_ends_on: '2027-12-10' }),
        ],
      }),
    });
    const { container } = await openPolicy();
    expect(screen.getAllByText('Health').length).toBeGreaterThan(0);
    expect(screen.getByText('•••• 4321')).toBeVisible();
    expect(screen.getByText('Me, Asha')).toBeVisible();
    expect(screen.getByRole('link', { name: '+91 98765 43210' })).toHaveAttribute(
      'href',
      'tel:+919876543210',
    );
    // In grace: said in words with the date grace ends.
    expect(screen.getByText('In its grace period')).toBeVisible();
    const table = screen.getByRole('table', { name: 'Premium schedule' });
    const rows = within(table).getAllByRole('row').slice(1);
    expect(rows.map((row) => within(row).getAllByRole('cell')[0]!.textContent)).toEqual([
      'Paid',
      'Missed before reinstating',
      'Overdue',
      'In grace',
      'Due today',
      'Upcoming',
    ]);
    // A paid row has no Pay button; every unpaid one does.
    expect(within(rows[0]!).queryByRole('button')).not.toBeInTheDocument();
    expect(within(table).getAllByRole('button', { name: /^Pay/ })).toHaveLength(5);
    expect(screen.queryByRole('button', { name: 'Reinstate' })).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('says there is no schedule for a policy without a premium', async () => {
    serveInsurance({
      detail: makeDetail({
        policy: makePolicy({
          term: { ...makePolicy().term, premium: undefined, frequency: undefined },
          next_due_on: undefined,
          status: 'active',
        }),
        schedule: [],
      }),
    });
    await openPolicy();
    expect(screen.getByText('This policy has no premium schedule.')).toBeVisible();
  });

  it('pays a premium by linking a candidate transaction', async () => {
    const calls = serveInsurance({
      after: {
        pay: makeDetail({
          policy: makePolicy({ status: 'active' }),
          schedule: [makeDue({ state: 'paid' })],
          payments: [makePayment()],
        }),
      },
    });
    const { u } = await openPolicy();
    await u.click(screen.getByRole('button', { name: /^Pay/ }));
    const dialog = await screen.findByRole('dialog', { name: /^Pay the premium due/ });
    const candidate = await within(dialog).findByRole('radio', { name: /· Savings/ });
    expect(candidate.closest('label')).toHaveTextContent(/18,000\.00 · Premium · exact amount/);
    // Nothing chosen yet: it asks.
    await u.click(within(dialog).getByRole('button', { name: 'Link and mark paid' }));
    expect(await within(dialog).findByText('Choose the transaction that paid it.')).toBeVisible();
    expect(calls.paid).toHaveLength(0);
    await u.click(candidate);
    await expectNoAxeViolations(dialog);
    await u.click(within(dialog).getByRole('button', { name: 'Link and mark paid' }));
    await vi.waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    expect(calls.paid).toHaveLength(1);
    expect(calls.paid[0]!.body).toEqual({ due_on: '2026-11-10', transaction_id: TX_ID });
    expect(calls.paid[0]!.key).toMatch(/^web-/);
    expect(await screen.findByText(/linked transaction/)).toBeVisible();
  });

  it('pays a premium by recording the expense, prefilled from the due row', async () => {
    testBackend.accounts = [makeAccount({ name: 'Wallet' })];
    const calls = serveInsurance();
    const { u } = await openPolicy();
    await u.click(screen.getByRole('button', { name: /^Pay/ }));
    const dialog = await screen.findByRole('dialog', { name: /^Pay the premium due/ });
    await u.click(within(dialog).getByRole('radio', { name: 'Record the expense now' }));
    expect(within(dialog).getByLabelText(/^Paid from/)).toHaveValue(ACCOUNT_CASH);
    expect(within(dialog).getByRole('textbox', { name: /^Amount/ })).toHaveValue('18000.00');
    expect(
      within(dialog).getByText('Adds an expense to that account and links it to this premium.'),
    ).toBeVisible();
    const paidOn = within(dialog).getByLabelText(/^Paid on/);
    await u.clear(paidOn);
    await u.type(paidOn, '2026-11-12');
    await u.click(within(dialog).getByRole('button', { name: 'Record and mark paid' }));
    await vi.waitFor(() => {
      expect(calls.paid).toHaveLength(1);
    });
    expect(calls.paid[0]!.body).toEqual({
      due_on: '2026-11-10',
      expense: { account_id: ACCOUNT_CASH, paid_on: '2026-11-12', amount: '18000.00' },
    });
  });

  it('removes a payment after confirming, and links "Add to Tax Saver" with the transaction', async () => {
    const calls = serveInsurance({
      detail: makeDetail({ payments: [makePayment()] }),
      after: {
        removePayment: makeDetail({
          payments: [makePayment({ removed: true, counts: false, tax_saver: undefined })],
        }),
      },
    });
    const { u } = await openPolicy();
    const payments = screen.getByRole('region', { name: 'Payments' });
    expect(within(payments).getByText('Counts')).toBeVisible();
    expect(within(payments).getByRole('link', { name: 'Add to Tax Saver' })).toHaveAttribute(
      'href',
      `/tax-saver/years/2026/entries/new?category=health_insurance_self_family&transaction_id=${TX_ID}`,
    );
    expect(within(payments).getByRole('link', { name: 'Open the transaction' })).toHaveAttribute(
      'href',
      `/transactions/${TX_ID}`,
    );
    await u.click(within(payments).getByRole('button', { name: 'Remove payment' }));
    const dialog = await screen.findByRole('dialog', { name: 'Remove this payment?' });
    expect(dialog).toHaveTextContent(
      'The premium becomes unpaid again. The transaction itself is not changed, and the payment stays in the history.',
    );
    await expectNoAxeViolations(dialog);
    await u.click(within(dialog).getByRole('button', { name: 'Remove payment' }));
    await vi.waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    expect(calls.removedPayments).toEqual([PAYMENT_ID]);
    expect(await within(payments).findByText('Unpaid again')).toBeVisible();
    expect(within(payments).getByText(/removed \(kept as history\)/)).toBeVisible();
    expect(
      within(payments).queryByRole('link', { name: 'Add to Tax Saver' }),
    ).not.toBeInTheDocument();
    expect(
      within(payments).queryByRole('button', { name: 'Remove payment' }),
    ).not.toBeInTheDocument();
  });

  it('offers Reinstate only for a lapsed policy and sends the version', async () => {
    const calls = serveInsurance({
      detail: lapsedDetail(),
      after: { reinstate: makeDetail({ policy: makePolicy({ status: 'active', version: 4 }) }) },
    });
    const { u, container } = await openPolicy();
    // Status and the notice both say it in words.
    expect(screen.getAllByText('Lapsed (as recorded)')).toHaveLength(2);
    expect(
      screen.getByText(/counts as lapsed from .* in Montra\. Check with your insurer/),
    ).toBeVisible();
    expect(
      screen.getByText(
        'Active again from today. Premiums missed until now stop lapsing it and can still be paid.',
      ),
    ).toBeVisible();
    await expectNoAxeViolations(container);
    await u.click(screen.getByRole('button', { name: 'Reinstate' }));
    await vi.waitFor(() => {
      expect(calls.reinstated).toEqual([{ version: 3 }]);
    });
    await vi.waitFor(() => {
      expect(screen.queryByRole('button', { name: 'Reinstate' })).not.toBeInTheDocument();
    });
  });

  it('renews for a new term prefilled from the renewal defaults', async () => {
    const calls = serveInsurance();
    const { u } = await openPolicy();
    await u.click(screen.getByRole('button', { name: 'Renew for a new term' }));
    const dialog = await screen.findByRole('dialog', { name: 'Renew for a new term' });
    expect(within(dialog).getByLabelText(/^Start date/)).toHaveValue('2026-11-10');
    expect(within(dialog).getByLabelText(/^End date/)).toHaveValue('2027-11-09');
    expect(within(dialog).getByRole('textbox', { name: /^Cover/ })).toHaveValue('500000.00');
    const premium = within(dialog).getByRole('textbox', { name: /^Premium/ });
    expect(premium).toHaveValue('18000.00');
    expect(within(dialog).getByLabelText(/^How often/)).toHaveValue('yearly');
    await expectNoAxeViolations(dialog);
    await u.clear(premium);
    await u.type(premium, '19,500');
    await u.click(within(dialog).getByRole('button', { name: 'Renew' }));
    await vi.waitFor(() => {
      expect(calls.renewed).toHaveLength(1);
    });
    expect(calls.renewed[0]).toEqual({
      version: 3,
      start_on: '2026-11-10',
      end_on: '2027-11-09',
      cover: '500000.00',
      premium: '19500',
      frequency: 'yearly',
    });
    expect(calls.renewKeys[0]).toMatch(/^web-/);
  });

  it('records how it ended, then reopens it', async () => {
    const ended = makeDetail({
      policy: makePolicy({ status: 'surrendered', ended_on: '2026-11-15', version: 4 }),
      actions: {
        ...makeDetail().actions,
        end: false,
        reopen: true,
        renew: false,
        pay_premium: false,
      },
    });
    const calls = serveInsurance({
      after: { end: ended, reopen: makeDetail({ policy: makePolicy({ version: 5 }) }) },
    });
    const { u } = await openPolicy();
    expect(screen.queryByRole('button', { name: 'Reopen' })).not.toBeInTheDocument();
    await u.click(screen.getByRole('button', { name: 'Record how it ended' }));
    expect(screen.getByText('Its history stays. You can reopen it later.')).toBeVisible();
    await u.selectOptions(screen.getByLabelText(/^It was/), 'surrendered');
    const date = screen.getByLabelText(/^Date/);
    await u.clear(date);
    await u.type(date, '2026-11-15');
    await u.click(screen.getByRole('button', { name: 'Record' }));
    await vi.waitFor(() => {
      expect(calls.ended).toEqual([{ version: 3, status: 'surrendered', date: '2026-11-15' }]);
    });
    const reopen = await screen.findByRole('button', { name: 'Reopen' });
    expect(screen.getAllByText('Surrendered').length).toBeGreaterThan(0);
    expect(screen.queryByRole('button', { name: 'Record how it ended' })).not.toBeInTheDocument();
    await u.click(reopen);
    await vi.waitFor(() => {
      expect(calls.reopened).toEqual([{ version: 4 }]);
    });
    expect(await screen.findByRole('button', { name: 'Record how it ended' })).toBeVisible();
  });

  it('deletes after a confirmation that says linked transactions stay untouched', async () => {
    const calls = serveInsurance();
    const { u, router } = await openPolicy();
    expect(
      screen.getByText(
        'Its terms, payments, claims and document links are deleted for good. Linked transactions and your files stay as they are.',
      ),
    ).toBeVisible();
    await u.click(screen.getByRole('button', { name: 'Delete policy' }));
    const dialog = await screen.findByRole('dialog', { name: 'Delete “Family floater”?' });
    expect(dialog).toHaveTextContent(
      'This cannot be undone. Linked transactions stay untouched and your files stay in your files.',
    );
    await expectNoAxeViolations(dialog);
    await u.click(within(dialog).getByRole('button', { name: 'Delete policy' }));
    await findPageHeading('Insurance');
    expect(router.state.location.pathname).toBe('/insurance');
    expect(calls.deleted).toEqual(['3']);
    expect(await screen.findByText('Policy deleted')).toBeInTheDocument();
  });

  it('logs a claim with an Idempotency-Key', async () => {
    const calls = serveInsurance({
      after: { claim: makeDetail({ claims: [makeClaim()] }) },
    });
    const { u } = await openPolicy();
    const card = screen.getByRole('region', { name: 'Claims' });
    expect(within(card).getByText('No claims logged.')).toBeVisible();
    await u.click(within(card).getByRole('button', { name: 'Log a claim' }));
    const dialog = await screen.findByRole('dialog', { name: 'Log a claim' });
    await u.click(within(dialog).getByRole('button', { name: 'Log claim' }));
    expect(within(dialog).getByLabelText(/^What for/)).toHaveAccessibleDescription(
      expect.stringContaining('Say what the claim is for.'),
    );
    expect(
      within(dialog).getByRole('textbox', { name: /^Amount claimed/ }),
    ).toHaveAccessibleDescription(expect.stringContaining('Enter the amount claimed.'));
    const date = within(dialog).getByLabelText(/^Claim date/);
    await u.clear(date);
    await u.type(date, '2026-11-01');
    await u.type(within(dialog).getByLabelText(/^What for/), 'Knee surgery');
    await u.type(within(dialog).getByRole('textbox', { name: /^Amount claimed/ }), '1,20,000');
    await expectNoAxeViolations(dialog);
    await u.click(within(dialog).getByRole('button', { name: 'Log claim' }));
    await vi.waitFor(() => {
      expect(calls.claims).toHaveLength(1);
    });
    expect(calls.claims[0]).toEqual({
      claim_date: '2026-11-01',
      what_for: 'Knee surgery',
      claimed: '120000',
      status: 'filed',
    });
    const item = (await within(card).findByText(/^Knee surgery · /)).closest('li')!;
    expect(within(item).getByText('Filed')).toBeVisible();
  });

  it('updates a claim to settled with the money received, sending only what changed', async () => {
    const calls = serveInsurance({
      detail: makeDetail({ claims: [makeClaim()] }),
      after: {
        claimPatch: makeDetail({
          claims: [makeClaim({ status: 'settled', settled: money('100000.00'), version: 2 })],
        }),
      },
    });
    server.use(
      http.get(`${API}/transactions`, () =>
        HttpResponse.json(
          envelope([
            {
              id: INCOME_TX_ID,
              type: 'income',
              status: 'posted',
              local_date: '2026-11-20',
              amount: money('100000.00'),
              description: 'Claim settlement',
            },
          ]),
        ),
      ),
    );
    const { u } = await openPolicy();
    const card = screen.getByRole('region', { name: 'Claims' });
    await u.click(within(card).getByRole('button', { name: 'Update claim' }));
    const dialog = await screen.findByRole('dialog', { name: 'Update claim' });
    expect(within(dialog).queryByLabelText(/^Amount settled/)).not.toBeInTheDocument();
    await u.selectOptions(within(dialog).getByLabelText(/^Status/), 'settled');
    await u.click(within(dialog).getByRole('button', { name: 'Save claim' }));
    expect(
      within(dialog).getByRole('textbox', { name: /^Amount settled/ }),
    ).toHaveAccessibleDescription(expect.stringContaining('Enter the amount settled.'));
    await u.type(within(dialog).getByRole('textbox', { name: /^Amount settled/ }), '100000');
    const income = within(dialog).getByLabelText(/^Money received/);
    await within(income).findByRole('option', { name: /Claim settlement/ });
    await u.selectOptions(income, INCOME_TX_ID);
    await u.click(within(dialog).getByRole('button', { name: 'Save claim' }));
    await vi.waitFor(() => {
      expect(calls.claimPatches).toHaveLength(1);
    });
    expect(calls.claimPatches[0]).toEqual({
      version: 1,
      status: 'settled',
      settled: '100000',
      transaction_id: INCOME_TX_ID,
    });
    const item = (await within(card).findByText(/^Knee surgery · /)).closest('li')!;
    await vi.waitFor(() => {
      expect(item).toHaveTextContent(/Settled.*100,000\.00/);
    });
  });

  it('deletes a claim after confirming', async () => {
    const calls = serveInsurance({
      detail: makeDetail({ claims: [makeClaim()] }),
      after: { claimDelete: makeDetail({ claims: [] }) },
    });
    const { u } = await openPolicy();
    const card = screen.getByRole('region', { name: 'Claims' });
    await u.click(within(card).getByRole('button', { name: 'Delete claim' }));
    const dialog = await screen.findByRole('dialog', { name: 'Delete this claim?' });
    expect(dialog).toHaveTextContent(
      'It is removed from the log. Its files stay in your files and a linked transaction is not touched.',
    );
    await u.click(within(dialog).getByRole('button', { name: 'Delete claim' }));
    await vi.waitFor(() => {
      expect(calls.claimDeletes).toEqual(['1']);
    });
    expect(await within(card).findByText('No claims logged.')).toBeVisible();
  });

  it('reloads the policy and says so when it changed elsewhere (409 VERSION_CONFLICT)', async () => {
    let reads = 0;
    serveInsurance();
    server.use(
      http.get(`${API}/insurance/policies/:id`, () => {
        reads += 1;
        return HttpResponse.json(
          envelope(
            reads === 1 ? lapsedDetail() : makeDetail({ policy: makePolicy({ version: 4 }) }),
          ),
        );
      }),
      http.post(`${API}/insurance/policies/:id/reinstate`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT', message: 'Changed.' }), {
          status: 409,
        }),
      ),
    );
    const { u } = await openPolicy();
    await u.click(screen.getByRole('button', { name: 'Reinstate' }));
    const alert = (await screen.findByText('This policy changed elsewhere')).closest(
      '[role="alert"]',
    )!;
    expect(alert).toHaveTextContent('It was changed somewhere else. Here it is as it is now.');
    await vi.waitFor(() => {
      expect(reads).toBe(2);
    });
    await vi.waitFor(() => {
      expect(screen.queryByRole('button', { name: 'Reinstate' })).not.toBeInTheDocument();
    });
  });

  it('shows a not-found view for a policy that is not theirs (404)', async () => {
    serveInsurance();
    server.use(
      http.get(`${API}/insurance/policies/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND', message: 'Not found.' }), { status: 404 }),
      ),
    );
    const { container } = renderRoute(policyUrl, { user });
    expect(
      await screen.findByRole('heading', { level: 2, name: 'Policy not found' }),
    ).toBeVisible();
    expect(screen.getByText('It may have been deleted, or it isn’t yours.')).toBeVisible();
    const back = screen.getAllByRole('link', { name: 'Back to insurance' });
    expect(back.every((link) => link.getAttribute('href') === '/insurance')).toBe(true);
    await expectNoAxeViolations(container);
  });
});
