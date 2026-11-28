import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import {
  CARD_ID,
  TX_REFUND,
  TX_SPEND,
  makeCardDetail,
  makeComparison,
  makeTxn,
} from '@/tests/cardsFixtures';
import { money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { CardEMIInput } from '../types';

const signedIn = () => makeUser({ onboarding_completed: true });

const TX_CURRENT = 'cc0c0c0c-0000-4000-8000-0000000000d1';
const TX_OLD = 'cc0c0c0c-0000-4000-8000-0000000000d2';

/**
 * A card with three purchases: one in the open cycle (16 Nov–15 Dec, due
 * 5 Jan), one in the last closed cycle (16 Oct–15 Nov, due 5 Dec) and one
 * older than both.
 */
function serve() {
  const card = makeCardDetail({ emi_available: true });
  card.current_cycle?.transactions.push(
    makeTxn({
      id: TX_CURRENT,
      local_date: '2026-11-18',
      merchant: 'Croma',
      amount: money('30000.00'),
      counted: money('30000.00'),
    }),
  );
  const posted: { body: CardEMIInput; key: string | null }[] = [];
  let answer: () => Response = () => HttpResponse.json(envelope(card), { status: 201 });
  server.use(
    http.get(`${API}/cards/:id`, () => HttpResponse.json(envelope(card))),
    http.get(`${API}/cards/:id/cycles/:date`, () =>
      HttpResponse.json(
        envelope(
          makeComparison({
            in_cycle: [
              makeTxn({
                id: TX_OLD,
                local_date: '2026-10-02',
                merchant: 'Old purchase',
                amount: money('9000.00'),
                counted: money('9000.00'),
              }),
              makeTxn({ id: TX_REFUND, kind: 'credit', type: 'income', merchant: 'Refund' }),
            ],
          }),
        ),
      ),
    ),
    http.post(`${API}/cards/:id/emis`, async ({ request }) => {
      posted.push({
        body: (await request.json()) as CardEMIInput,
        key: request.headers.get('Idempotency-Key'),
      });
      return answer();
    }),
  );
  return {
    posted,
    failWith: (code: string, params?: Record<string, string>) => {
      answer = () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ code, message: code, ...(params ? { params } : {}) }],
          }),
          { status: 422 },
        );
    },
  };
}

async function openDialog() {
  const user = userEvent.setup();
  renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
  await findPageHeading('HDFC Regalia');
  await user.click(screen.getByRole('button', { name: 'Turn a purchase into an EMI' }));
  const dialog = await screen.findByRole('dialog', { name: 'Turn a purchase into an EMI' });
  await within(dialog).findByLabelText(/^Purchase/);
  return { user, dialog };
}

describe('EmiDialog', () => {
  it('prefills the first EMI date from the card’s cycle and sends it with the EMI', async () => {
    const { posted } = serve();
    const { user, dialog } = await openDialog();
    const purchase = within(dialog).getByLabelText(/^Purchase/);
    const firstDue = within(dialog).getByLabelText(/^First EMI on/);
    // Newest purchase first: it is in the open cycle, so its due date.
    expect(purchase).toHaveValue(TX_CURRENT);
    expect(firstDue).toHaveValue('2027-01-05');

    await user.selectOptions(purchase, TX_SPEND);
    expect(firstDue).toHaveValue('2026-12-05');
    // Older than both cycles: left empty for the server to work out.
    await user.selectOptions(purchase, TX_OLD);
    expect(firstDue).toHaveValue('');

    await user.selectOptions(purchase, TX_SPEND);
    await user.type(within(dialog).getByLabelText(/^Number of EMIs/), '6');
    await user.click(within(dialog).getByRole('button', { name: 'Create EMI' }));
    expect(await screen.findByText('EMI created in Loans & EMIs.')).toBeInTheDocument();
    expect(posted.map((item) => item.body)).toEqual([
      {
        transaction_id: TX_SPEND,
        kind: 'no_cost',
        tenure_months: 6,
        first_due_on: '2026-12-05',
      },
    ]);
    expect(posted[0]?.key).toMatch(/^web-/);
  });

  it('leaves the first EMI date to the server when it is left empty', async () => {
    const { posted } = serve();
    const { user, dialog } = await openDialog();
    await user.selectOptions(within(dialog).getByLabelText(/^Purchase/), TX_OLD);
    await user.type(within(dialog).getByLabelText(/^Number of EMIs/), '3');
    await user.click(within(dialog).getByRole('button', { name: 'Create EMI' }));
    await screen.findByText('EMI created in Loans & EMIs.');
    expect(posted.map((item) => item.body)).toEqual([
      { transaction_id: TX_OLD, kind: 'no_cost', tenure_months: 3 },
    ]);
  });

  it('sends a standard EMI with an edited first EMI date', async () => {
    const { posted } = serve();
    const { user, dialog } = await openDialog();
    await user.selectOptions(within(dialog).getByLabelText(/^Purchase/), TX_OLD);
    await user.type(within(dialog).getByLabelText(/^First EMI on/), '2026-11-05');
    await user.click(within(dialog).getByRole('radio', { name: 'Standard EMI (with interest)' }));
    await user.type(within(dialog).getByLabelText(/^Number of EMIs/), '12');
    await user.type(within(dialog).getByLabelText(/^Interest rate/), '15.5');
    await user.type(within(dialog).getByLabelText(/^Processing fee/), '199');
    await user.click(within(dialog).getByRole('button', { name: 'Create EMI' }));
    await screen.findByText('EMI created in Loans & EMIs.');
    expect(posted[0]?.body).toEqual({
      transaction_id: TX_OLD,
      kind: 'standard',
      tenure_months: 12,
      annual_rate: '15.5000',
      processing_fee: '199.00',
      first_due_on: '2026-11-05',
    });
  });

  it('checks the tenure per kind and the first EMI date before sending', async () => {
    const { posted } = serve();
    const { user, dialog } = await openDialog();
    const tenure = within(dialog).getByLabelText(/^Number of EMIs/);
    const firstDue = within(dialog).getByLabelText(/^First EMI on/);
    const submit = within(dialog).getByRole('button', { name: 'Create EMI' });

    await user.click(submit);
    expect(await within(dialog).findByText('Enter 1 to 60 months.')).toBeInTheDocument();

    await user.type(tenure, '61');
    await user.click(submit);
    expect(await within(dialog).findByText('Enter 1 to 60 months.')).toBeInTheDocument();

    await user.click(within(dialog).getByRole('radio', { name: 'Standard EMI (with interest)' }));
    await user.click(submit);
    expect(within(dialog).queryByText(/^Enter 1 to/)).not.toBeInTheDocument();
    expect(
      within(dialog).getByText('Enter the rate as a number, up to 4 decimals.'),
    ).toBeInTheDocument();
    await user.clear(tenure);
    await user.type(tenure, '121');
    await user.click(submit);
    expect(await within(dialog).findByText('Enter 1 to 120 months.')).toBeInTheDocument();

    // The purchase is on 18 Nov 2026: the first EMI must fall after it, within a year.
    const invalidDue = /^Pick a date after the purchase \(.+\) and no more than a year after it\.$/;
    await user.clear(firstDue);
    await user.type(firstDue, '2026-11-18');
    await user.click(submit);
    expect(await within(dialog).findByText(invalidDue)).toBeInTheDocument();
    await user.clear(firstDue);
    await user.type(firstDue, '2027-11-19');
    await user.click(submit);
    expect(await within(dialog).findByText(invalidDue)).toBeInTheDocument();
    await user.clear(firstDue);
    await user.type(firstDue, '2027-11-18');
    await user.click(submit);
    expect(within(dialog).queryByText(invalidDue)).not.toBeInTheDocument();
    expect(posted).toHaveLength(0);
  });

  it.each<{ code: string; params: Record<string, string> | undefined; text: string | RegExp }>([
    {
      code: 'card_emi_tenure_too_long',
      params: { max: '60' },
      text: 'This kind of EMI runs for at most 60 months.',
    },
    {
      code: 'card_emi_first_due_invalid',
      params: { purchase_on: '2026-11-18' },
      text: /^The first EMI must fall after the purchase \(.*2026\) and within a year of it\.$/,
    },
    {
      code: 'card_emi_loan_limit',
      params: { limit: '50' },
      text: 'You have 50 active loans, as many as Montra keeps. Close or archive one in Loans & EMIs first.',
    },
    {
      code: 'card_emi_terms_invalid',
      params: { field: 'tenure_months' },
      text: 'Loans & EMIs can’t use these EMI terms. Check “Number of EMIs (months)”.',
    },
    {
      code: 'card_emi_terms_invalid',
      params: { field: 'principal' },
      text: 'Loans & EMIs can’t use these EMI terms. Check the tenure, rate and amounts.',
    },
    {
      code: 'balance_too_large',
      params: undefined,
      text: 'The balance would grow too large to record.',
    },
    {
      code: 'card_emi_exists',
      params: undefined,
      text: 'That purchase is already an EMI.',
    },
  ])('explains $code from the server', async ({ code, params, text }) => {
    const { posted, failWith } = serve();
    failWith(code, params);
    const { user, dialog } = await openDialog();
    await user.type(within(dialog).getByLabelText(/^Number of EMIs/), '6');
    await user.click(within(dialog).getByRole('button', { name: 'Create EMI' }));
    expect(await within(dialog).findByText(text)).toBeInTheDocument();
    expect(posted).toHaveLength(1);
  });
});
