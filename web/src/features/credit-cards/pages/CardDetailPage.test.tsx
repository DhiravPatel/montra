import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { CARD_ID, makeCardDetail, makeComparison, makeRecordedView } from '@/tests/cardsFixtures';
import { makeAccount, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { CardDetail } from '../types';

const signedIn = () => makeUser({ onboarding_completed: true });

function serve(card: CardDetail = makeCardDetail()) {
  server.use(
    http.get(`${API}/cards/:id`, () => HttpResponse.json(envelope(card))),
    http.get(`${API}/cards/:id/cycles/:date`, () => HttpResponse.json(envelope(makeComparison()))),
  );
}

describe('CardDetailPage', () => {
  it('shows the estimate (never a minimum due) beside the unbilled cycle and its transactions', async () => {
    serve();
    const user = userEvent.setup();
    const { container } = renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
    await findPageHeading('HDFC Regalia');

    const billed = screen.getByRole('region', { name: 'Billed (last statement)' });
    expect(within(billed).getByText('₹4,500.00')).toBeInTheDocument();
    expect(within(billed).getByText('Estimate')).toBeInTheDocument();
    expect(
      within(billed).getByText('Estimate — record your statement for exact figures.'),
    ).toBeInTheDocument();
    expect(within(billed).queryByText('Minimum due')).not.toBeInTheDocument();
    expect(
      within(billed).getByRole('link', { name: 'Compare this statement with Montra' }),
    ).toHaveAttribute('href', `/cards/${CARD_ID}/cycles/2026-11-15`);

    const unbilled = screen.getByRole('region', { name: 'Unbilled (current cycle)' });
    expect(within(unbilled).getByText('₹1,000.00')).toBeInTheDocument();
    const table = screen.getByRole('table', {
      name: 'Unbilled transactions in the current cycle, oldest first',
    });
    expect(within(table).getByRole('rowheader', { name: 'Blue Tokai' })).toBeInTheDocument();
    expect(within(table).getByText('Payment (not counted)')).toBeInTheDocument();
    expect(within(table).getByRole('rowheader', { name: 'Unbilled total' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'How is the cycle total calculated?' }));
    expect(
      screen.getByText(
        'Spends − refunds and credits = ₹1,200.00 − ₹200.00 = ₹1,000.00, from 2 transactions.',
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText('Payments to the card (₹300.00) are shown but never counted as spend.'),
    ).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'How is this calculated?' }));
    expect(
      screen.getByText(
        'Outstanding ÷ credit limit × 100 = ₹34,500.00 ÷ ₹100,000.00 × 100 = 34.5 %.',
      ),
    ).toBeInTheDocument();

    // Card EMIs are not available on this server: no button.
    expect(
      screen.queryByRole('button', { name: 'Turn a purchase into an EMI' }),
    ).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('shows a recorded statement with its minimum due, status and difference', async () => {
    const recorded = makeRecordedView();
    serve(
      makeCardDetail({ last_statement: recorded, statements: [recorded], emi_available: true }),
    );
    renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
    await findPageHeading('HDFC Regalia');
    const billed = screen.getByRole('region', { name: 'Billed (last statement)' });
    expect(within(billed).getByText('₹4,800.00')).toBeInTheDocument();
    expect(within(billed).getByText('₹240.00')).toBeInTheDocument();
    expect(within(billed).getByText('Minimum paid')).toBeInTheDocument();
    expect(within(billed).getByText('+₹300.00')).toBeInTheDocument();
    expect(within(billed).queryByText('Estimate')).not.toBeInTheDocument();

    const statements = screen.getByRole('table', { name: 'Statements, newest first' });
    expect(
      within(statements).getByRole('button', { name: /^Edit the .* statement$/ }),
    ).toBeInTheDocument();
    expect(
      within(statements).getByRole('button', { name: /^Void the .* statement$/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Turn a purchase into an EMI' })).toBeInTheDocument();
  });

  it('checks the statement form and explains a duplicate statement (409)', async () => {
    serve();
    const posted: { body: unknown; key: string | null }[] = [];
    server.use(
      http.post(`${API}/cards/:id/statements`, async ({ request }) => {
        posted.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        return HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [{ code: 'card_statement_exists', message: 'exists' }],
          }),
          { status: 409 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
    await findPageHeading('HDFC Regalia');
    await user.click(screen.getByRole('button', { name: 'Record statement' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record a statement' });
    // Defaults: the last statement date and its due date from the card's due day.
    expect(within(dialog).getByLabelText(/^Statement date/)).toHaveValue('2026-11-15');
    expect(within(dialog).getByLabelText(/^Due date/)).toHaveValue('2026-12-05');

    await user.click(within(dialog).getByRole('button', { name: 'Record statement' }));
    expect(await within(dialog).findAllByText('Enter an amount.')).toHaveLength(2);

    await user.type(within(dialog).getByLabelText(/^Statement amount/), '4800');
    await user.type(within(dialog).getByLabelText(/^Minimum due/), '5000');
    await user.clear(within(dialog).getByLabelText(/^Due date/));
    await user.type(within(dialog).getByLabelText(/^Due date/), '2026-11-10');
    await user.click(within(dialog).getByRole('button', { name: 'Record statement' }));
    expect(
      await within(dialog).findByText('The minimum due can’t be more than the statement amount.'),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText(
        'The due date must be after the statement date and within 90 days of it.',
      ),
    ).toBeInTheDocument();
    expect(posted).toHaveLength(0);

    await user.clear(within(dialog).getByLabelText(/^Minimum due/));
    await user.type(within(dialog).getByLabelText(/^Minimum due/), '240');
    await user.clear(within(dialog).getByLabelText(/^Due date/));
    await user.type(within(dialog).getByLabelText(/^Due date/), '2026-12-05');
    await user.type(within(dialog).getByLabelText(/^Reward points/), '120');
    await user.click(within(dialog).getByRole('button', { name: 'Record statement' }));
    expect(
      await within(dialog).findByText(
        'A statement is already recorded for this date. Edit it from the statements list instead.',
      ),
    ).toBeInTheDocument();
    expect(posted.map((item) => item.body)).toEqual([
      {
        statement_date: '2026-11-15',
        statement_amount: '4800.00',
        minimum_due: '240.00',
        due_date: '2026-12-05',
        reward_points: 120,
      },
    ]);
    expect(posted[0]?.key).toMatch(/^web-/);
  });

  it('edits a recorded statement with its version and reloads on 409 VERSION_CONFLICT', async () => {
    const recorded = makeRecordedView({ version: 2 });
    let loads = 0;
    const patched: unknown[] = [];
    server.use(
      http.get(`${API}/cards/:id`, () => {
        loads += 1;
        return HttpResponse.json(
          envelope(makeCardDetail({ last_statement: recorded, statements: [recorded] })),
        );
      }),
      http.patch(`${API}/cards/:id/statements/:sid`, async ({ request }) => {
        patched.push(await request.json());
        return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
    await findPageHeading('HDFC Regalia');
    await user.click(screen.getByRole('button', { name: /^Edit the .* statement$/ }));
    const dialog = await screen.findByRole('dialog', { name: 'Edit a statement' });
    expect(within(dialog).getByLabelText(/^Statement amount/)).toHaveValue('4800.00');
    await user.clear(within(dialog).getByLabelText(/^Statement amount/));
    await user.type(within(dialog).getByLabelText(/^Statement amount/), '4900');
    await user.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    expect(
      await within(dialog).findByText(
        'This card changed elsewhere. We reloaded it: check the figures and try again.',
      ),
    ).toBeInTheDocument();
    expect(patched).toEqual([{ version: 2, statement_amount: '4900.00' }]);
    expect(loads).toBeGreaterThan(1);
  });

  it('records a payment as a transfer from a bank account to the card', async () => {
    serve(makeCardDetail({ last_statement: makeRecordedView(), statements: [makeRecordedView()] }));
    testBackend.accounts = [
      makeAccount({
        id: 'bbbbbbbb-0000-4000-8000-000000000001',
        name: 'Salary account',
        account_type: 'bank',
      }),
      makeAccount({
        id: 'bbbbbbbb-0000-4000-8000-000000000002',
        name: 'Dollar account',
        account_type: 'bank',
        currency: 'USD',
        balance: money('5.00', 'USD'),
      }),
    ];
    const posted: { body: unknown; key: string | null }[] = [];
    server.use(
      http.post(`${API}/transactions/transfers`, async ({ request }) => {
        posted.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        return HttpResponse.json(envelope({}), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
    await findPageHeading('HDFC Regalia');
    await user.click(screen.getByRole('button', { name: 'Record payment' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record a card payment' });
    expect(within(dialog).getByText(/Montra never moves money\./)).toBeInTheDocument();
    const from = await within(dialog).findByLabelText(/^Paid from/);
    expect(
      within(from)
        .getAllByRole('option')
        .map((option) => option.textContent),
    ).toEqual(['Salary account']);
    await user.type(within(dialog).getByLabelText(/^Amount paid/), '240');
    await user.click(within(dialog).getByRole('button', { name: 'Record payment' }));
    await screen.findByText('Payment recorded.');
    expect(posted).toHaveLength(1);
    expect(posted[0]?.body).toMatchObject({
      from_account_id: 'bbbbbbbb-0000-4000-8000-000000000001',
      to_account_id: CARD_ID,
      amount: '240.00',
    });
    expect(posted[0]?.key).toMatch(/^web-/);
  });

  it('shows a statement paid late with what it may cost', async () => {
    const late = makeRecordedView({
      status: 'paid_late',
      paid_on_time: money('0.00'),
      paid_after_due: money('240.00'),
      remaining: money('4560.00'),
    });
    serve(makeCardDetail({ last_statement: late, statements: [late] }));
    renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
    await findPageHeading('HDFC Regalia');
    const billed = screen.getByRole('region', { name: 'Billed (last statement)' });
    expect(within(billed).getByText('Paid late')).toBeInTheDocument();
    expect(
      within(billed).getByText(
        'Paid after the due date. Your bank may charge a late fee and interest.',
      ),
    ).toBeInTheDocument();
    const after = within(billed).getByText('Paid after the due date').closest('div')!;
    expect(within(after).getByText('₹240.00')).toBeInTheDocument();
    const left = within(billed).getByText('Left to pay').closest('div')!;
    expect(within(left).getByText('₹4,560.00')).toBeInTheDocument();
    const statements = screen.getByRole('table', { name: 'Statements, newest first' });
    expect(within(statements).getByText('Paid late')).toBeInTheDocument();
  });

  it('lists voided statements and opens their history', async () => {
    const VOIDED_ID = 'cc0c0c0c-0000-4000-8000-0000000000c9';
    serve(
      makeCardDetail({
        voided_statements: [
          { id: VOIDED_ID, statement_date: '2026-10-15', voided_at: '2026-11-02T09:30:00Z' },
        ],
      }),
    );
    const requested: string[] = [];
    server.use(
      http.get(`${API}/cards/:id/statements/:sid/history`, ({ params }) => {
        requested.push(String(params.sid));
        return HttpResponse.json(
          envelope({
            statement_id: VOIDED_ID,
            statement_date: '2026-10-15',
            voided: true,
            revisions: [
              {
                revision: 2,
                change: 'voided',
                created_at: '2026-11-02T09:30:00Z',
                statement_amount: money('3100.00'),
                minimum_due: money('155.00'),
                due_date: '2026-11-05',
              },
            ],
          }),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
    await findPageHeading('HDFC Regalia');
    const voided = screen.getByRole('region', { name: 'Voided statements' });
    const items = within(voided).getAllByRole('listitem');
    expect(items).toHaveLength(1);
    expect(within(items[0]!).getByText(/^Statement of .*2026$/)).toBeInTheDocument();
    expect(within(items[0]!).getByText(/^Voided on /)).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(
      within(voided).getByRole('button', { name: /^History of the voided .* statement$/ }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Statement history' });
    expect(await within(dialog).findByText(/It is voided\./)).toBeInTheDocument();
    expect(within(dialog).getByText('₹3,100.00')).toBeInTheDocument();
    expect(requested).toEqual([VOIDED_ID]);
  });

  it('shows no voided statements section when none were voided', async () => {
    serve();
    renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
    await findPageHeading('HDFC Regalia');
    expect(screen.queryByRole('region', { name: 'Voided statements' })).not.toBeInTheDocument();
  });

  it('says the card was not found for anyone else’s card (404)', async () => {
    server.use(
      http.get(`${API}/cards/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
    expect(await screen.findByText('Card not found')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to cards' })).toHaveAttribute('href', '/cards');
  });
});
