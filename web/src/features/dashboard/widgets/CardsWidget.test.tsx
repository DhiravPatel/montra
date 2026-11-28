import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { CARD_ID, makeCardsSummary } from '@/tests/cardsFixtures';
import { makeAccount, makeSummary as makeDashboardSummary } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function onlyCards() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'cards', position: 0, visible: true, settings: {} }];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
  );
}

describe('CardsWidget', () => {
  it('shows outstanding and limits per currency, the next due date and what needs attention', async () => {
    onlyCards();
    server.use(
      http.get(`${API}/cards/summary`, () => HttpResponse.json(envelope(makeCardsSummary()))),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Credit cards' });
    const inr = await within(card).findByLabelText('Cards in INR');
    expect(within(inr).getByText('₹34,500.00')).toBeInTheDocument();
    expect(within(inr).getByText('34.5 % of limits used')).toBeInTheDocument();
    expect(
      within(card).getByText('Using more than 30 % of a limit can lower credit scores.'),
    ).toBeInTheDocument();
    expect(within(card).getByRole('link', { name: /^Next due: HDFC Regalia on/ })).toHaveAttribute(
      'href',
      `/cards/${CARD_ID}`,
    );
    expect(within(card).getByText('1 card payment is due within 7 days')).toBeInTheDocument();
    expect(within(card).getByText('1 statement is ready to record')).toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('invites managing a card when there is none', async () => {
    onlyCards();
    server.use(
      http.get(`${API}/cards/summary`, () =>
        HttpResponse.json(
          envelope(
            makeCardsSummary({
              count: 0,
              totals: [],
              next_due: undefined,
              due_soon: 0,
              to_record: 0,
            }),
          ),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    expect(await screen.findByText('No cards managed yet')).toBeInTheDocument();
  });

  it('shows an error with a retry', async () => {
    onlyCards();
    server.use(
      http.get(`${API}/cards/summary`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    expect(await screen.findByText('We couldn’t load your cards')).toBeInTheDocument();
  });
});
