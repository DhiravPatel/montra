import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  BUDGET_ID,
  GIFT_SEASON_ID,
  makeBudgetAlert,
  makeSeasonAlert,
  SEASON_ALERT_ID,
} from '@/tests/budgetsFixtures';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { emptyPlanning, makeAccount, makeSummary } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function onlyAlerts() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'alerts', position: 0, visible: true, settings: {} }];
}

describe('AlertsWidget', () => {
  it('lists a gift season’s budget alert linking to the season, with snooze and dismiss', async () => {
    onlyAlerts();
    let planning = emptyPlanning({
      alerts: [makeSeasonAlert(), makeBudgetAlert()],
      alert_count: 2,
    });
    const patches: { id: string; body: unknown }[] = [];
    server.use(
      http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
      http.get(`${API}/dashboard/planning`, () => HttpResponse.json(envelope(planning))),
      http.patch(`${API}/budget-alerts/:id`, async ({ request, params }) => {
        patches.push({ id: String(params.id), body: await request.json() });
        planning = emptyPlanning({ alerts: [makeBudgetAlert()], alert_count: 1 });
        return HttpResponse.json(envelope({ ok: true }));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const alerts = await screen.findByRole('region', { name: 'Budget alerts' });
    const season = 'Gift season “Wedding season” at 80% of its budget (INR)';
    expect(await within(alerts).findByRole('link', { name: season })).toHaveAttribute(
      'href',
      `/gifts/seasons/${GIFT_SEASON_ID}`,
    );
    // A budget's alert still opens its budget.
    expect(
      within(alerts).getByRole('link', { name: 'Food reached 75% of its limit' }),
    ).toHaveAttribute('href', `/budgets/${BUDGET_ID}`);
    expect(within(alerts).getByRole('button', { name: `Snooze: ${season}` })).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(within(alerts).getByRole('button', { name: `Dismiss: ${season}` }));
    expect(await screen.findByText('Alert dismissed')).toBeInTheDocument();
    expect(patches).toEqual([{ id: SEASON_ALERT_ID, body: { status: 'dismissed' } }]);
    await waitFor(() => {
      expect(within(alerts).queryByRole('link', { name: season })).not.toBeInTheDocument();
    });
  });

  it('names the season without a currency when the alert carries none', async () => {
    onlyAlerts();
    server.use(
      http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
      http.get(`${API}/dashboard/planning`, () =>
        HttpResponse.json(
          envelope(
            emptyPlanning({
              alerts: [makeSeasonAlert({ currency: undefined, threshold: 100 })],
              alert_count: 1,
            }),
          ),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    const alerts = await screen.findByRole('region', { name: 'Budget alerts' });
    expect(
      await within(alerts).findByRole('link', {
        name: 'Gift season “Wedding season” at 100% of its budget',
      }),
    ).toHaveAttribute('href', `/gifts/seasons/${GIFT_SEASON_ID}`);
  });
});
