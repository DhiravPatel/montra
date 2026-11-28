import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { money } from '@/tests/financeFixtures';
import { GOAL_FUND, GOAL_TRIP, makeGoal } from '@/tests/goalsFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { ITEM_HEADPHONES, makeDecision, makeItemDetail } from '@/tests/thinkTwiceFixtures';

const ITEM_URL = `${API}/think-twice/items/${ITEM_HEADPHONES}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('ThinkTwiceDecidePage', () => {
  it('shows the price, budget before and after, bills before the next income per currency and the regret history', async () => {
    server.use(http.get(`${ITEM_URL}/decision`, () => HttpResponse.json(envelope(makeDecision()))));
    renderRoute(`/think-twice/items/${ITEM_HEADPHONES}/decide`, { user: signedIn() });
    await findPageHeading('Decide: Noise-cancelling headphones');

    const price = screen.getByRole('region', { name: 'The price' });
    expect(within(price).getByText('₹18,800.00')).toBeInTheDocument();
    expect(within(price).getByText('₹20,000.00')).toBeInTheDocument();
    expect(within(price).getByText('You didn’t ask a friend about this item.')).toBeInTheDocument();

    const budget = screen.getByRole('region', { name: 'Budget check' });
    expect(within(budget).getByText('₹20,000.00 left')).toBeInTheDocument();
    expect(within(budget).getByText('₹1,200.00 left')).toBeInTheDocument();
    expect(within(budget).getByText('Spending faster than expected')).toBeInTheDocument();
    expect(within(budget).getByText('The whole budget: On track')).toBeInTheDocument();

    const income = screen.getByRole('region', { name: 'Before your next income' });
    expect(
      within(income).getByText(/^₹18,400\.00 of bills are due before your next salary on /),
    ).toBeInTheDocument();
    // Never added across currencies: a separate line per currency.
    expect(
      within(income).getByText(/^\$2\.99 of bills are due before your next salary on /),
    ).toBeInTheDocument();
    expect(within(income).getByText('Electricity')).toBeInTheDocument();
    expect(
      within(income).getByText('1 item has no fixed amount, so it isn’t in the total.'),
    ).toBeInTheDocument();

    expect(screen.getByText('You marked 2 of 3 Gadgets purchases “Regret”.')).toBeInTheDocument();

    await expectNoAxeViolations();
  });

  it('explains a missing budget and missing recurring income', async () => {
    server.use(
      http.get(`${ITEM_URL}/decision`, () =>
        HttpResponse.json(
          envelope(
            makeDecision({
              budget_check: { status: 'no_budget' },
              before_income: {
                status: 'no_recurring_income',
                from: '2026-11-17',
                items: [],
                totals: [],
                without_amount: 0,
              },
              history: undefined,
            }),
          ),
        ),
      ),
    );
    renderRoute(`/think-twice/items/${ITEM_HEADPHONES}/decide`, { user: signedIn() });
    await findPageHeading('Decide: Noise-cancelling headphones');
    expect(screen.getByText('No active budget limits this item’s category.')).toBeInTheDocument();
    expect(
      screen.getByText(
        'No recurring income is scheduled in the next 93 days, so we can’t show what’s due before it.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Your history' })).toBeNull();
  });

  it('skips and plans the kept amount into a goal in the same currency', async () => {
    const skips: unknown[] = [];
    server.use(
      http.get(`${ITEM_URL}/decision`, () => HttpResponse.json(envelope(makeDecision()))),
      http.get(`${API}/goals`, () =>
        HttpResponse.json(
          envelope([
            makeGoal(),
            makeGoal({ id: GOAL_FUND, name: 'US trip', target: money('5000.00', 'USD') }),
          ]),
        ),
      ),
      http.post(`${ITEM_URL}/skip`, async ({ request }) => {
        skips.push(await request.json());
        return HttpResponse.json(
          envelope(
            makeItemDetail({
              status: 'skipped',
              kept: money('18800.00'),
              planned_goal_id: GOAL_TRIP,
              planned_contribution_id: 'a7a7a7a7-0000-4000-8000-000000000001',
              version: 4,
            }),
          ),
        );
      }),
      http.get(ITEM_URL, () =>
        HttpResponse.json(
          envelope(makeItemDetail({ status: 'skipped', kept: money('18800.00'), version: 4 })),
        ),
      ),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/think-twice/items/${ITEM_HEADPHONES}/decide`, {
      user: signedIn(),
    });
    await findPageHeading('Decide: Noise-cancelling headphones');
    await user.click(screen.getByRole('button', { name: 'Skip' }));
    const dialog = await screen.findByRole('dialog', { name: 'Skip this purchase?' });
    expect(within(dialog).getByText('₹18,800.00 will be added to Kept.')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('checkbox', { name: /Plan it into a goal/ }));
    const goal = await within(dialog).findByLabelText(/^Goal/);
    // Only goals in the item currency are offered.
    expect(within(goal).queryByRole('option', { name: 'US trip' })).toBeNull();
    await user.selectOptions(goal, 'Goa trip');
    await user.click(within(dialog).getByRole('button', { name: 'Skip it' }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/think-twice/items/${ITEM_HEADPHONES}`);
    });
    expect(skips).toEqual([{ version: 3, goal_id: GOAL_TRIP }]);
  });

  it('asks again when the server says the wait is still running (impulse)', async () => {
    const buys: unknown[] = [];
    server.use(
      http.get(`${ITEM_URL}/decision`, () => HttpResponse.json(envelope(makeDecision()))),
      http.post(`${ITEM_URL}/buy`, async ({ request }) => {
        const body = (await request.json()) as { confirm_impulse?: boolean };
        buys.push(body);
        if (!body.confirm_impulse) {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [
                {
                  message: 'Confirm.',
                  code: 'impulse_needs_confirmation',
                  params: { wait_hours: '168', wait_ends_at: '2026-11-20T06:00:00Z' },
                },
              ],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(
          envelope(makeItemDetail({ status: 'bought', impulse: true, version: 4 })),
        );
      }),
      http.get(ITEM_URL, () =>
        HttpResponse.json(
          envelope(makeItemDetail({ status: 'bought', impulse: true, version: 4 })),
        ),
      ),
      http.get(`${ITEM_URL}/purchase-matches`, () => HttpResponse.json(envelope([]))),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/think-twice/items/${ITEM_HEADPHONES}/decide`, {
      user: signedIn(),
    });
    await findPageHeading('Decide: Noise-cancelling headphones');
    await user.click(screen.getByRole('button', { name: 'Buy' }));
    const dialog = await screen.findByRole('dialog', { name: 'Buy before the wait ends?' });
    expect(within(dialog).getByText('You set a 7-day wait. Buy now?')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Buy now' }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/think-twice/items/${ITEM_HEADPHONES}`);
    });
    expect(buys).toEqual([{ version: 3 }, { version: 3, confirm_impulse: true }]);
  });
});
