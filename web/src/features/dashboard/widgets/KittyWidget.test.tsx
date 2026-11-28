import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeSummary as makeDashboardSummary } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { KITTY_2, KITTY_ID, MONEY_GROUP, inr, makeKitty, meera } from '@/tests/kittyFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function onlyKitty() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'kitty', position: 0, visible: true, settings: {} }];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
  );
}

describe('KittyWidget', () => {
  it('lists my open kitties with cash on hand and my position', async () => {
    onlyKitty();
    server.use(
      http.get(`${API}/kitties`, () =>
        HttpResponse.json(
          envelope([
            makeKitty(),
            makeKitty({
              id: KITTY_2,
              name: 'House kitty',
              holder: meera(),
              my_role: 'member',
              cash_on_hand: inr('800.00'),
              my_net: inr('-250.00'),
              to_confirm: 0,
            }),
          ]),
        ),
      ),
    );
    const { container } = renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const widget = await screen.findByRole('region', { name: 'Kitties' });
    expect(await within(widget).findByRole('link', { name: 'Goa trip' })).toHaveAttribute(
      'href',
      `/groups/${MONEY_GROUP}/kitties/${KITTY_ID}`,
    );
    expect(within(widget).getByText('₹12,000.00')).toBeInTheDocument();
    expect(within(widget).getByText('+₹4,000.00')).toBeInTheDocument();
    expect(within(widget).getByText(/You hold it/)).toHaveTextContent('You hold it · 1 to confirm');
    expect(within(widget).getByRole('link', { name: 'House kitty' })).toBeInTheDocument();
    expect(within(widget).getByText('-₹250.00')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('shows an empty state', async () => {
    onlyKitty();
    renderRoute('/dashboard', { user: returning() });
    const widget = await screen.findByRole('region', { name: 'Kitties' });
    expect(await within(widget).findByText('No open kitties')).toBeInTheDocument();
  });

  it('shows an error with a retry', async () => {
    onlyKitty();
    server.use(
      http.get(`${API}/kitties`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    const widget = await screen.findByRole('region', { name: 'Kitties' });
    expect(await within(widget).findByText('We couldn’t load your kitties')).toBeInTheDocument();
    expect(within(widget).getByRole('button', { name: /Try again/ })).toBeInTheDocument();
  });
});
