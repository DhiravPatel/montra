import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { LoanEventCreate, LoanEventInput, LoanLinksCreate } from '@/features/loans/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  LOAN_ACCOUNT,
  LOAN_ID,
  TX_EMI,
  makeComparison,
  makeLoanDetail,
  makeSchedule,
} from '@/tests/loansFixtures';
import { serveLoanPage } from '@/tests/loansMsw';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

function serve() {
  const calls = {
    whatIf: [] as LoanEventInput[][],
    events: [] as { body: LoanEventCreate; key: string | null }[],
    links: [] as LoanLinksCreate[],
  };
  server.use(
    http.get(`${API}/loans/${LOAN_ID}`, () => HttpResponse.json(envelope(makeLoanDetail()))),
    http.get(`${API}/loans/${LOAN_ID}/schedule`, () => HttpResponse.json(envelope(makeSchedule()))),
    http.get(`${API}/loans/${LOAN_ID}/suggestions`, () =>
      HttpResponse.json(
        envelope({
          rule: 'Same account or payee',
          rule_code: 'same_account_or_payee_1pct_5days',
          suggestions: [
            {
              installment_number: 1,
              due_on: '2026-11-05',
              amount: money('8745.15'),
              remaining: money('8745.15'),
              status: 'overdue',
              candidates: [
                {
                  transaction_id: TX_EMI,
                  account_id: 'x',
                  account_name: 'Savings',
                  amount: money('8745.15'),
                  amount_off_bp: 0,
                  days_off: 1,
                  local_date: '2026-11-06',
                  description: 'HDFC home loan EMI',
                  reasons: ['same_payee'],
                },
              ],
            },
          ],
        }),
      ),
    ),
    http.get(`${API}/loans/${LOAN_ID}/timeline`, () =>
      HttpResponse.json(
        envelope([
          {
            id: 1,
            kind: 'created',
            params: { installments: 12 },
            created_at: '2026-11-01T08:00:00Z',
          },
        ]),
      ),
    ),
    http.get(`${API}/loans/${LOAN_ID}/financial-years`, () =>
      HttpResponse.json(
        envelope({
          loan_id: LOAN_ID,
          loan_type: 'home',
          currency: 'INR',
          explanations: [],
          years: [
            {
              fy: '2026-27',
              start_year: 2026,
              from: '2026-04-01',
              to: '2027-03-31',
              installments: 5,
              paid_installments: 1,
              interest_scheduled: money('3200.00'),
              interest_paid: money('750.00'),
              principal_scheduled: money('40000.00'),
              principal_paid: money('7995.15'),
              charges: money('0.00'),
            },
          ],
        }),
      ),
    ),
    http.get(`${API}/accounts/${LOAN_ACCOUNT}`, () =>
      HttpResponse.json(
        envelope(
          makeAccount({
            id: LOAN_ACCOUNT,
            name: 'HDFC loan account',
            account_type: 'loan',
            is_liability: true,
            balance: money('-95000.00'),
          }),
        ),
      ),
    ),
    http.post(`${API}/loans/${LOAN_ID}/what-if`, async ({ request }) => {
      calls.whatIf.push(((await request.json()) as { events: LoanEventInput[] }).events);
      return HttpResponse.json(envelope(makeComparison()));
    }),
    http.post(`${API}/loans/${LOAN_ID}/events`, async ({ request }) => {
      calls.events.push({
        body: (await request.json()) as LoanEventCreate,
        key: request.headers.get('Idempotency-Key'),
      });
      return HttpResponse.json(envelope(makeLoanDetail({ version: 4 })), { status: 201 });
    }),
    http.post(`${API}/loans/${LOAN_ID}/links`, async ({ request }) => {
      calls.links.push((await request.json()) as LoanLinksCreate);
      return HttpResponse.json(envelope(makeLoanDetail({ version: 4 })), { status: 201 });
    }),
  );
  return calls;
}

describe('LoanDetailPage', () => {
  it('shows the summary, schedule and account check with the existing adjustment', async () => {
    serve();
    const user = userEvent.setup();
    const { container } = renderRoute(`/loans/${LOAN_ID}`, { user: signedIn() });
    await findPageHeading('HDFC home loan');

    expect(screen.getByText('Past EMIs aren’t linked yet')).toBeInTheDocument();
    const scheduleSays = screen.getByText('The schedule says you owe').closest('div')!;
    expect(within(scheduleSays).getByText('₹92,004.85')).toBeInTheDocument();
    const accountSays = screen.getByText('The account says you owe').closest('div')!;
    expect(within(accountSays).getByText('₹95,000.00')).toBeInTheDocument();

    const schedule = await screen.findByRole('table', {
      name: 'Loan schedule, one row per installment',
    });
    expect(within(schedule).getByText('Overdue')).toBeInTheDocument();
    expect(
      within(schedule).getByRole('button', { name: 'Link a payment to EMI #1' }),
    ).toBeVisible();
    expect(await screen.findByText('FY 2026-27')).toBeInTheDocument();
    expect(screen.getByText('Loan added · 12 installments')).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Adjust the account balance' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByLabelText(/Amount you owe now|owe/i)).toHaveValue('92004.85');
    expect(within(dialog).getByLabelText(/Reason/)).toHaveValue('Match the loan schedule');
  });

  it('confirms a suggested EMI payment with the loan version', async () => {
    const calls = serve();
    const user = userEvent.setup();
    renderRoute(`/loans/${LOAN_ID}`, { user: signedIn() });
    await findPageHeading('HDFC home loan');
    const confirm = await screen.findByRole('button', {
      name: /^This is EMI #1: ₹8,745.15 on/,
    });
    expect(screen.getByText(/Why: the payee or description names the lender/)).toBeInTheDocument();
    await user.click(confirm);
    await waitFor(() => {
      expect(calls.links).toHaveLength(1);
    });
    expect(calls.links[0]).toEqual({
      version: 3,
      links: [{ installment_number: 1, transaction_id: TX_EMI, source: 'suggestion' }],
    });
  });

  it('runs a what-if without saving, then applies it as a planned prepayment', async () => {
    const calls = serve();
    const user = userEvent.setup();
    renderRoute(`/loans/${LOAN_ID}`, { user: signedIn() });
    await findPageHeading('HDFC home loan');
    const panel = screen.getByRole('heading', { name: 'What if' }).closest('section')!;
    await user.type(within(panel).getByLabelText(/Amount prepaid/), '50000');
    await user.type(within(panel).getByLabelText('Date'), '2027-03-05');

    const result = within(panel).getByRole('region', { name: 'What-if result' });
    await waitFor(
      () => {
        expect(within(result).getByText('₹1,200.00')).toBeInTheDocument();
      },
      { timeout: 3000 },
    );
    expect(within(result).getByText('3 months')).toBeInTheDocument();
    expect(calls.whatIf.at(-1)).toEqual([
      { kind: 'prepayment', amount: '50000.00', on: '2027-03-05', mode: 'reduce_tenure' },
    ]);
    expect(calls.events).toHaveLength(0);

    await user.click(within(panel).getByRole('button', { name: 'Apply as planned' }));
    await waitFor(() => {
      expect(calls.events).toHaveLength(1);
    });
    expect(calls.events[0]?.body).toEqual({
      kind: 'prepayment',
      amount: '50000.00',
      on: '2027-03-05',
      mode: 'reduce_tenure',
      version: 3,
      planned: true,
    });
    expect(calls.events[0]?.key).toMatch(/^web-/);
  });

  it('says the loan changed elsewhere when the version is stale', async () => {
    serve();
    server.use(
      http.post(`${API}/loans/${LOAN_ID}/links`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/loans/${LOAN_ID}`, { user: signedIn() });
    await findPageHeading('HDFC home loan');
    await user.click(await screen.findByRole('button', { name: /^This is EMI #1/ }));
    expect(
      await screen.findByText(
        'This loan changed somewhere else, so we reloaded it. Check it and try again.',
      ),
    ).toBeInTheDocument();
  });

  it('shows the card purchase of a card EMI and offers no balance adjustment', async () => {
    const CARD = 'cc0c0c0c-0000-4000-8000-000000000001';
    serveLoanPage(
      makeLoanDetail({
        lender_label: 'HDFC Regalia EMI',
        card_purchase: {
          card_id: CARD,
          card_name: 'HDFC Regalia',
          transaction_id: TX_EMI,
          purchase_on: '2026-11-10',
          amount: money('30000.00'),
          description: 'Croma laptop',
          kind: 'no_cost',
        },
        account: { ...makeLoanDetail().account, matches: false },
        warnings: [],
      }),
    );
    const { container } = renderRoute(`/loans/${LOAN_ID}`, { user: signedIn() });
    await findPageHeading('HDFC Regalia EMI');
    const card = screen.getByRole('region', { name: 'From card purchase' });
    expect(within(card).getByRole('link', { name: 'HDFC Regalia' })).toHaveAttribute(
      'href',
      `/cards/${CARD}`,
    );
    expect(within(card).getByText('Purchase date').nextSibling).toHaveTextContent(/2026/);
    expect(within(card).getByText('₹30,000.00')).toBeInTheDocument();
    expect(within(card).getByText('Croma laptop')).toBeInTheDocument();
    expect(within(card).getByText('No-cost EMI')).toBeInTheDocument();

    expect(
      screen.getByText(
        'This card’s balance also holds your other spending on the card, so it isn’t compared with this schedule and no balance adjustment is offered.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText('The schedule and the account differ')).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Adjust the account balance' }),
    ).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('shows no card purchase for a loan of its own', async () => {
    serveLoanPage();
    renderRoute(`/loans/${LOAN_ID}`, { user: signedIn() });
    await findPageHeading('HDFC home loan');
    expect(screen.queryByRole('region', { name: 'From card purchase' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Adjust the account balance' })).toBeInTheDocument();
  });

  it('answers not found for a loan that is not yours', async () => {
    server.use(
      http.get(`${API}/loans/${LOAN_ID}`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/loans/${LOAN_ID}`, { user: signedIn() });
    expect(await screen.findByText('Loan not found')).toBeInTheDocument();
  });
});
