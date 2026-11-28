import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { MONEY_GROUP, makeMoneyGroup, serveMoneyGroup } from '@/tests/groupMoneyFixtures';
import { makeKitty } from '@/tests/kittyFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const PATH = `/groups/${MONEY_GROUP}/kitties`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('KittiesPage', () => {
  it('shows each kitty with its holder, cash on hand and how many have paid', async () => {
    serveMoneyGroup(makeMoneyGroup());
    server.use(
      http.get(`${API}/groups/:id/kitties`, () =>
        HttpResponse.json(
          envelope([
            makeKitty({
              holder: { user_id: '3c4d5e6f-7081-4923-8b4c-5d6e7f809102', name: 'Ravi Kumar' },
              holder_accepted: false,
              state: 'draft',
              my_role: 'member',
              low_balance: true,
              to_confirm: 0,
            }),
          ]),
        ),
      ),
    );
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Kitty');
    const card = await screen.findByRole('article', { name: 'Goa trip' });
    expect(within(card).getByText('₹12,000.00')).toBeInTheDocument();
    expect(within(card).getByText('Waiting for Ravi Kumar to accept')).toBeInTheDocument();
    expect(within(card).getAllByText('2 of 3 have paid').length).toBeGreaterThan(0);
    expect(within(card).getByText('Running low')).toBeInTheDocument();
    expect(
      within(card).getByRole('meter', { name: 'Confirmed contributions against pledges' }),
    ).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: /New kitty/ }).length).toBeGreaterThan(0);
    await expectNoAxeViolations(container);
  });

  it('says when the group has no kitties yet', async () => {
    serveMoneyGroup(makeMoneyGroup());
    const { container } = renderRoute(PATH, { user: signedIn() });
    expect(await screen.findByText('No kitties yet')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('answers not found for a group the person is not in', async () => {
    renderRoute(PATH, { user: signedIn() });
    expect(await screen.findByText('Group not found')).toBeInTheDocument();
  });
});
