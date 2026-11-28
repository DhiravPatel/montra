import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { CATEGORY_GROCERIES } from '@/tests/financeFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeSettings, makeStats } from '@/tests/thinkTwiceFixtures';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('ThinkTwiceStatsPage', () => {
  it('shows kept per currency, decisions and regret by category, and lengthens waits only on tap', async () => {
    const puts: { path: string; body: unknown }[] = [];
    server.use(
      http.get(`${API}/think-twice/stats`, () => HttpResponse.json(envelope(makeStats()))),
      http.put(
        `${API}/think-twice/settings/category-waits/:categoryId`,
        async ({ request, params }) => {
          puts.push({ path: String(params.categoryId), body: await request.json() });
          return HttpResponse.json(
            envelope(
              makeSettings({
                category_waits: [
                  {
                    category_id: CATEGORY_GROCERIES,
                    category_name: 'Gadgets',
                    min_wait_hours: 336,
                    source: 'regret_suggestion',
                  },
                ],
              }),
            ),
          );
        },
      ),
    );
    const user = userEvent.setup();
    renderRoute('/think-twice/stats', { user: signedIn() });
    await findPageHeading('Think Twice stats');

    const kept = await screen.findByRole('table', { name: 'Kept per currency' });
    const rows = within(kept).getAllByRole('row');
    expect(rows).toHaveLength(3);
    expect(
      within(rows[1]!).getByText('₹32,000.00', { selector: 'td:nth-child(4) *' }),
    ).toBeInTheDocument();
    expect(within(rows[2]!).getByRole('rowheader', { name: 'USD' })).toBeInTheDocument();
    expect(
      screen.getByText(
        'Kept is money you decided not to spend on items you listed. It is not counted as income or savings anywhere else.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByText('4 days')).toBeInTheDocument();
    expect(
      screen.getByText('3 of 11 decided items got cheaper while you waited (27.3%).'),
    ).toBeInTheDocument();
    expect(screen.getByText('Regret rate 60%')).toBeInTheDocument();

    await expectNoAxeViolations();
    expect(puts).toHaveLength(0);
    await user.click(screen.getByRole('button', { name: 'Make waits longer for Gadgets' }));
    expect(await screen.findByText('Gadgets items now wait at least 14 days')).toBeInTheDocument();
    expect(puts).toEqual([
      { path: CATEGORY_GROCERIES, body: { min_wait_hours: 336, source: 'regret_suggestion' } },
    ]);
  });

  it('has an empty state before anything is added', async () => {
    server.use(
      http.get(`${API}/think-twice/stats`, () =>
        HttpResponse.json(
          envelope(
            makeStats({
              kept: [],
              waiting: 0,
              ready_to_decide: 0,
              bought: 0,
              skipped: 0,
              impulse: 0,
              decided: 0,
              average_wait_hours: undefined,
              price_dropped: 0,
              price_dropped_bp: 0,
              categories: [],
            }),
          ),
        ),
      ),
    );
    renderRoute('/think-twice/stats', { user: signedIn() });
    expect(await screen.findByText('No stats yet')).toBeInTheDocument();
  });
});
