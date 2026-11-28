import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { EnvelopeBoard } from '@/features/cash-drawer/types';
import type { TransactionInput } from '@/shared/finance/types';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  ENVELOPE_GROCERIES,
  ENVELOPE_RENT,
  makeBoard,
  makeEnvelope,
} from '@/tests/cashDrawerFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  ACCOUNT_CARD,
  ACCOUNT_CASH,
  CATEGORY_GROCERIES,
  makeAccount,
  makeTransaction,
  money,
  starterCategories,
} from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

/** Groceries (₹400, pays the Groceries category), Rent (₹300), Unassigned ₹300. */
function board(): EnvelopeBoard {
  return makeBoard({
    envelopes: [
      makeEnvelope({ category_id: CATEGORY_GROCERIES, category_name: 'Groceries' }),
      makeEnvelope({
        id: ENVELOPE_RENT,
        name: 'Rent',
        color: '#1565C0',
        balance: money('300.00'),
        monthly_target: undefined,
        position: 1,
      }),
    ],
  });
}

interface Seen {
  bodies: TransactionInput[];
  keys: (string | null)[];
}

/**
 * A cash account with envelopes and a bank account. POST /transactions
 * refuses an expense an envelope cannot pay unless it says what to do
 * (when `short` is set), like the API.
 */
function serve({
  short = false,
  boardResponse = () => HttpResponse.json(envelope(board())),
}: { short?: boolean; boardResponse?: () => Response } = {}): Seen {
  const seen: Seen = { bodies: [], keys: [] };
  testBackend.accounts = [
    makeAccount(),
    makeAccount({ id: ACCOUNT_CARD, name: 'HDFC Bank', account_type: 'bank' }),
  ];
  testBackend.categories = starterCategories();
  testBackend.preferences = { ...testBackend.preferences, default_account_id: ACCOUNT_CASH };
  server.use(
    http.get(`${API}/cash-drawer/accounts/:id/envelopes`, () => boardResponse()),
    http.post(`${API}/transactions`, async ({ request }) => {
      const body = (await request.json()) as TransactionInput;
      seen.bodies.push(body);
      seen.keys.push(request.headers.get('Idempotency-Key'));
      const choice = body.cash_envelope;
      if (short && choice && !choice.cover && !choice.allow_negative) {
        return HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [
              {
                message: 'This envelope does not hold enough.',
                code: 'envelope_would_go_negative',
                params: {
                  envelope:
                    choice.envelope.mode === 'envelope'
                      ? (choice.envelope.envelope_id ?? '')
                      : 'unassigned',
                  available: choice.envelope.mode === 'envelope' ? '400.00' : '300.00',
                  shortfall: choice.envelope.mode === 'envelope' ? '100.00' : '200.00',
                  currency: 'INR',
                },
              },
            ],
          }),
          { status: 422 },
        );
      }
      const paidBy = choice?.envelope.mode === 'envelope' ? choice.envelope.envelope_id : null;
      return HttpResponse.json(
        envelope({
          transaction: makeTransaction(),
          possible_duplicates: [],
          ...(choice
            ? {
                cash_envelope: {
                  ...(paidBy === ENVELOPE_GROCERIES
                    ? { envelope_id: ENVELOPE_GROCERIES, envelope_name: 'Groceries' }
                    : paidBy === ENVELOPE_RENT
                      ? { envelope_id: ENVELOPE_RENT, envelope_name: 'Rent' }
                      : {}),
                  envelope_balance: money('0.00'),
                  ...(choice.cover ? { covered: money('100.00') } : {}),
                },
              }
            : {}),
        }),
        { status: 201 },
      );
    }),
    http.get(`${API}/transactions/:id`, () => HttpResponse.json(envelope(makeTransaction()))),
    http.get(`${API}/transactions/:id/audit`, () => HttpResponse.json(envelope([]))),
    http.get(`${API}/transactions/:id/attachments`, () => HttpResponse.json(envelope([]))),
  );
  return seen;
}

async function openForm(path = '/transactions/new') {
  const user = userEvent.setup();
  const view = renderRoute(path, { user: signedIn() });
  await findPageHeading('Add a transaction');
  expect(await screen.findByLabelText('Account')).toHaveValue(ACCOUNT_CASH);
  return { user, ...view };
}

describe('TransactionCreatePage — Cash Drawer envelope (spec §7.3 C.4)', () => {
  it('follows the category’s envelope by default and sends the shown choice explicitly', async () => {
    const seen = serve();
    const { user, router } = await openForm();
    const picker = await screen.findByRole('combobox', { name: /^Envelope/ });
    // What each envelope holds is shown; no category yet: Unassigned.
    expect(picker).toHaveValue('unassigned');
    expect(
      within(picker).getByRole('option', { name: 'Unassigned (holds ₹300.00)' }),
    ).toBeVisible();
    expect(within(picker).getByRole('option', { name: 'Groceries (holds ₹400.00)' })).toBeVisible();

    await user.selectOptions(screen.getByLabelText(/^Category/), CATEGORY_GROCERIES);
    expect(picker).toHaveValue(ENVELOPE_GROCERIES);
    await user.selectOptions(screen.getByLabelText(/^Category/), '');
    expect(picker).toHaveValue('unassigned');
    await user.selectOptions(screen.getByLabelText(/^Category/), CATEGORY_GROCERIES);
    await expectNoAxeViolations();

    await user.type(screen.getByLabelText('Amount'), '120');
    await user.click(screen.getByRole('button', { name: 'Save transaction' }));
    await waitFor(() => {
      expect(router.state.location.pathname).toMatch(/^\/transactions\/[^/]+$/);
    });
    expect(seen.bodies[0]?.cash_envelope).toEqual({
      envelope: { mode: 'envelope', envelope_id: ENVELOPE_GROCERIES },
    });
    // The toast says which envelope paid.
    expect(
      await screen.findByText('Paid from Groceries, which now holds ₹0.00.'),
    ).toBeInTheDocument();
  });

  it('keeps an envelope the person chose, including Unassigned, when the category changes', async () => {
    const seen = serve();
    const { user } = await openForm();
    const picker = await screen.findByRole('combobox', { name: /^Envelope/ });
    await user.selectOptions(picker, ENVELOPE_RENT);
    await user.selectOptions(screen.getByLabelText(/^Category/), CATEGORY_GROCERIES);
    expect(picker).toHaveValue(ENVELOPE_RENT);
    await user.type(screen.getByLabelText('Amount'), '50');
    await user.click(screen.getByRole('button', { name: 'Save and add another' }));
    expect(await screen.findByText('Paid from Rent, which now holds ₹0.00.')).toBeInTheDocument();
    expect(seen.bodies[0]?.cash_envelope).toEqual({
      envelope: { mode: 'envelope', envelope_id: ENVELOPE_RENT },
    });

    // The next entry starts from the default again (category cleared: Unassigned).
    await waitFor(() => {
      expect(screen.getByLabelText('Amount')).toHaveValue('');
    });
    expect(screen.getByRole('combobox', { name: /^Envelope/ })).toHaveValue('unassigned');
    await user.selectOptions(screen.getByLabelText(/^Category/), CATEGORY_GROCERIES);
    await user.selectOptions(screen.getByRole('combobox', { name: /^Envelope/ }), 'unassigned');
    await user.type(screen.getByLabelText('Amount'), '20');
    await user.click(screen.getByRole('button', { name: 'Save and add another' }));
    await waitFor(() => {
      expect(seen.bodies).toHaveLength(2);
    });
    expect(seen.bodies[1]?.cash_envelope).toEqual({ envelope: { mode: 'unassigned' } });
  });

  it('warns before the envelope goes below zero and takes the rest from another one', async () => {
    const seen = serve({ short: true });
    const { user } = await openForm();
    await user.selectOptions(screen.getByLabelText(/^Category/), CATEGORY_GROCERIES);
    await user.type(screen.getByLabelText('Amount'), '500');
    await user.click(screen.getByRole('button', { name: 'Save transaction' }));

    expect(await screen.findByText('Groceries would go below zero')).toBeInTheDocument();
    expect(screen.getByText('It holds ₹400.00; ₹100.00 is missing.')).toBeInTheDocument();
    const cover = screen.getByRole('combobox', { name: 'Take the rest from' });
    // Never the envelope that pays.
    expect(within(cover).queryByRole('option', { name: /^Groceries/ })).not.toBeInTheDocument();
    expect(within(cover).getByRole('option', { name: 'Unassigned (holds ₹300.00)' })).toBeVisible();
    await expectNoAxeViolations();

    await user.selectOptions(cover, ENVELOPE_RENT);
    await user.click(screen.getByRole('button', { name: 'Take it from there and save' }));
    expect(
      await screen.findByText('₹100.00 was moved into Groceries first; it now holds ₹0.00.'),
    ).toBeInTheDocument();
    expect(seen.bodies[1]?.cash_envelope).toEqual({
      envelope: { mode: 'envelope', envelope_id: ENVELOPE_GROCERIES },
      cover: { mode: 'envelope', envelope_id: ENVELOPE_RENT },
    });
    // Nothing was stored by the refused request: the same draft key is sent again.
    expect(seen.keys[1]).toBe(seen.keys[0]);
  });

  it('lets Unassigned go below zero when chosen, offering only envelopes to take from', async () => {
    const seen = serve({ short: true });
    const { user } = await openForm();
    await user.type(screen.getByLabelText('Amount'), '500');
    await user.click(screen.getByRole('button', { name: 'Save transaction' }));
    expect(await screen.findByText('Unassigned would go below zero')).toBeInTheDocument();
    const cover = screen.getByRole('combobox', { name: 'Take the rest from' });
    expect(within(cover).queryByRole('option', { name: /^Unassigned/ })).not.toBeInTheDocument();
    expect(within(cover).getAllByRole('option')).toHaveLength(2);

    await user.click(screen.getByRole('button', { name: 'Let it go below zero and save' }));
    await waitFor(() => {
      expect(seen.bodies).toHaveLength(2);
    });
    expect(seen.bodies[1]?.cash_envelope).toEqual({
      envelope: { mode: 'unassigned' },
      allow_negative: true,
    });
  });

  it('clears the warning when the amount changes', async () => {
    serve({ short: true });
    const { user } = await openForm();
    await user.type(screen.getByLabelText('Amount'), '500');
    await user.click(screen.getByRole('button', { name: 'Save transaction' }));
    expect(await screen.findByText('Unassigned would go below zero')).toBeInTheDocument();
    await user.type(screen.getByLabelText('Amount'), '0');
    expect(screen.queryByText('Unassigned would go below zero')).not.toBeInTheDocument();
  });

  it('shows no envelope for a bank account or for income, and sends none', async () => {
    const seen = serve();
    const { user } = await openForm();
    expect(await screen.findByRole('combobox', { name: /^Envelope/ })).toBeInTheDocument();
    await user.selectOptions(screen.getByLabelText('Account'), ACCOUNT_CARD);
    expect(screen.queryByRole('combobox', { name: /^Envelope/ })).not.toBeInTheDocument();
    await user.type(screen.getByLabelText('Amount'), '75');
    await user.click(screen.getByRole('button', { name: 'Save and add another' }));
    await waitFor(() => {
      expect(seen.bodies).toHaveLength(1);
    });
    expect(seen.bodies[0]).not.toHaveProperty('cash_envelope');

    await user.selectOptions(screen.getByLabelText('Account'), ACCOUNT_CASH);
    await user.click(screen.getByLabelText('Income'));
    expect(screen.queryByRole('combobox', { name: /^Envelope/ })).not.toBeInTheDocument();
    await user.type(screen.getByLabelText('Amount'), '75');
    await user.click(screen.getByRole('button', { name: 'Save and add another' }));
    await waitFor(() => {
      expect(seen.bodies).toHaveLength(2);
    });
    expect(seen.bodies[1]).not.toHaveProperty('cash_envelope');
  });

  it('says when the envelopes can’t be loaded and leaves the default to the server', async () => {
    const seen = serve({
      boardResponse: () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
    });
    const { user } = await openForm();
    expect(
      await screen.findByText('We couldn’t load the envelopes of this cash'),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        'If you save now, it is paid from the envelope linked to its category, or else from Unassigned.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
    await user.type(screen.getByLabelText('Amount'), '40');
    await user.click(screen.getByRole('button', { name: 'Save and add another' }));
    await waitFor(() => {
      expect(seen.bodies).toHaveLength(1);
    });
    expect(seen.bodies[0]).not.toHaveProperty('cash_envelope');
  });
});
