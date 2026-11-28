import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  ARCHIVED_CARD_ID,
  CARD_ACCOUNT_OPTION,
  CARD_ID,
  makeCardDetail,
  makeOverview,
} from '@/tests/cardsFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

describe('CardsPage', () => {
  it('shows each card’s utilization as a meter with the same value in words', async () => {
    server.use(http.get(`${API}/cards`, () => HttpResponse.json(envelope(makeOverview()))));
    const { container } = renderRoute('/cards', { user: signedIn() });
    await findPageHeading('Credit cards');

    const link = await screen.findByRole('link', { name: 'HDFC Regalia' });
    expect(link).toHaveAttribute('href', `/cards/${CARD_ID}`);
    const meter = screen.getByRole('meter', {
      name: 'Credit limit used on HDFC Regalia ending 4242',
    });
    expect(meter).toHaveAttribute(
      'aria-valuetext',
      '34.5 % of limit used: ₹34,500.00 of ₹100,000.00',
    );
    expect(screen.getByText('34.5 % of limit used')).toBeInTheDocument();
    expect(
      screen.getByText('Using more than 30 % of a limit can lower credit scores.'),
    ).toBeInTheDocument();
    expect(screen.getByText(/^Spend today, pay by .* — 47 days$/)).toBeInTheDocument();
    expect(screen.getByText(/^Next due on .* \(estimate from the due day\)$/)).toBeInTheDocument();
    expect(screen.getByText('Statement not recorded')).toBeInTheDocument();
    expect(screen.getByText('1 of up to 30 card managed')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('manages a card, asking for the cycle days the account lacks, with an Idempotency-Key', async () => {
    const posted: { body: unknown; key: string | null }[] = [];
    server.use(
      http.get(`${API}/cards`, () => HttpResponse.json(envelope(makeOverview()))),
      http.post(`${API}/cards`, async ({ request }) => {
        posted.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        return HttpResponse.json(envelope(makeCardDetail({ id: CARD_ACCOUNT_OPTION })), {
          status: 201,
        });
      }),
      http.get(`${API}/cards/:id`, () =>
        HttpResponse.json(envelope(makeCardDetail({ id: CARD_ACCOUNT_OPTION }))),
      ),
    );
    const user = userEvent.setup();
    const { router } = renderRoute('/cards', { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Manage a card' }));
    const dialog = await screen.findByRole('dialog', { name: 'Manage a card' });
    expect(
      within(dialog).getByRole('link', { name: 'Create a credit-card account in Accounts' }),
    ).toHaveAttribute('href', '/accounts/new');
    await user.click(within(dialog).getByRole('button', { name: 'Manage card' }));
    expect(await within(dialog).findAllByText('Enter a day from 1 to 31.')).toHaveLength(2);
    expect(posted).toHaveLength(0);

    await user.type(within(dialog).getByLabelText('Statement day'), '15');
    await user.type(within(dialog).getByLabelText('Payment due day'), '5');
    await user.type(within(dialog).getByLabelText(/^Last 4 digits/), '12345');
    expect(within(dialog).getByLabelText(/^Last 4 digits/)).toHaveValue('1234');
    await user.click(within(dialog).getByRole('button', { name: 'Manage card' }));
    await screen.findByText('The card is managed here now.');
    expect(posted).toHaveLength(1);
    expect(posted[0]?.body).toEqual({
      account_id: CARD_ACCOUNT_OPTION,
      statement_day: 15,
      payment_due_day: 5,
      last4: '1234',
    });
    expect(posted[0]?.key).toMatch(/^web-/);
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/cards/${CARD_ACCOUNT_OPTION}`);
    });
  });

  it('restores an archived card with its version', async () => {
    const restored: unknown[] = [];
    server.use(
      http.get(`${API}/cards`, () => HttpResponse.json(envelope(makeOverview()))),
      http.post(`${API}/cards/:id/unarchive`, async ({ params, request }) => {
        restored.push({ id: params.id, body: await request.json() });
        return HttpResponse.json(envelope(makeCardDetail({ id: ARCHIVED_CARD_ID })));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/cards', { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Manage Old SBI card again' }));
    await screen.findByText('The card is managed here again.');
    expect(restored).toEqual([{ id: ARCHIVED_CARD_ID, body: { version: 4 } }]);
  });

  it('shows a first-use state that leads to Accounts when there is no card account', async () => {
    server.use(
      http.get(`${API}/cards`, () =>
        HttpResponse.json(
          envelope(makeOverview({ cards: [], archived_cards: [], available_accounts: [] })),
        ),
      ),
    );
    renderRoute('/cards', { user: signedIn() });
    expect(await screen.findByText('No cards managed yet')).toBeInTheDocument();
    expect(
      screen.getByRole('link', { name: 'Create a credit-card account in Accounts' }),
    ).toHaveAttribute('href', '/accounts/new');
  });

  it('shows an error with a retry when the overview fails', async () => {
    server.use(
      http.get(`${API}/cards`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/cards', { user: signedIn() });
    expect(await screen.findByText('We couldn’t load your cards')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /try again/i })).toBeInTheDocument();
  });
});
