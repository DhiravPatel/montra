import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { CARD_ID, TX_SPEND, makeCardDetail, makeComparison } from '@/tests/cardsFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { CardDetail, CardFeeInput } from '../types';

const signedIn = () => makeUser({ onboarding_completed: true });

function serve(card: CardDetail = makeCardDetail(), fail?: string) {
  const posted: { body: CardFeeInput; key: string | null }[] = [];
  server.use(
    http.get(`${API}/cards/:id`, () => HttpResponse.json(envelope(card))),
    http.get(`${API}/cards/:id/cycles/:date`, () => HttpResponse.json(envelope(makeComparison()))),
    http.post(`${API}/cards/:id/fees`, async ({ request }) => {
      posted.push({
        body: (await request.json()) as CardFeeInput,
        key: request.headers.get('Idempotency-Key'),
      });
      return fail
        ? HttpResponse.json(
            errorBody({ code: 'CONFLICT', details: [{ code: fail, message: fail }] }),
            { status: 409 },
          )
        : HttpResponse.json(envelope(card), { status: 201 });
    }),
  );
  return posted;
}

async function openDialog() {
  const user = userEvent.setup();
  renderRoute(`/cards/${CARD_ID}`, { user: signedIn() });
  await findPageHeading('HDFC Regalia');
  await user.click(screen.getByRole('button', { name: 'Add fee' }));
  const dialog = await screen.findByRole('dialog', { name: 'Add a fee' });
  return { user, dialog };
}

describe('FeeDialog', () => {
  it('tags a charge already on the card with its kind', async () => {
    const posted = serve();
    const { user, dialog } = await openDialog();
    const charge = await within(dialog).findByLabelText(/^Charge on the card/);
    expect(charge).toHaveValue(TX_SPEND);
    expect(within(charge).getAllByRole('option')).toHaveLength(1);
    await user.selectOptions(within(dialog).getByLabelText(/^Kind of fee/), 'late_fee');
    await user.click(within(dialog).getByRole('button', { name: 'Add fee' }));
    expect(await screen.findByText('Fee recorded.')).toBeInTheDocument();
    expect(posted.map((item) => item.body)).toEqual([
      { kind: 'late_fee', transaction_id: TX_SPEND },
    ]);
    expect(posted[0]?.key).toMatch(/^web-/);
  });

  it('checks a new charge and records it as an expense on the card', async () => {
    const posted = serve();
    const { user, dialog } = await openDialog();
    await user.click(within(dialog).getByRole('radio', { name: 'Record a new charge' }));
    const date = within(dialog).getByLabelText(/^Charged on/);
    await user.clear(date);
    await user.click(within(dialog).getByRole('button', { name: 'Add fee' }));
    expect(await within(dialog).findByText('Enter an amount.')).toBeInTheDocument();
    expect(within(dialog).getByText('Enter the date it was charged.')).toBeInTheDocument();
    expect(posted).toHaveLength(0);

    await user.type(within(dialog).getByLabelText(/^Amount charged/), '590');
    await user.type(date, '2026-11-12');
    await user.type(within(dialog).getByLabelText(/^Note/), '  November interest ');
    await user.click(within(dialog).getByRole('button', { name: 'Add fee' }));
    await screen.findByText('Fee recorded.');
    expect(posted.map((item) => item.body)).toEqual([
      {
        kind: 'finance_charge',
        amount: '590.00',
        local_date: '2026-11-12',
        description: 'November interest',
      },
    ]);
  });

  it('says when there is nothing to tag', async () => {
    serve(
      makeCardDetail({
        last_statement: undefined,
        statements: [],
        current_cycle: { ...makeCardDetail().current_cycle!, transactions: [] },
      }),
    );
    const { dialog } = await openDialog();
    expect(
      within(dialog).getByText('No untagged charges in the current or last cycle.'),
    ).toBeInTheDocument();
  });

  it('explains a charge already tagged (409 card_fee_exists)', async () => {
    serve(makeCardDetail(), 'card_fee_exists');
    const { user, dialog } = await openDialog();
    await within(dialog).findByLabelText(/^Charge on the card/);
    await user.click(within(dialog).getByRole('button', { name: 'Add fee' }));
    expect(
      await within(dialog).findByText('That charge is already tagged as a fee.'),
    ).toBeInTheDocument();
  });
});
