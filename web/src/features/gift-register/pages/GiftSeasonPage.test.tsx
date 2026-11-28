import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { makeSeason, SEASON_ALERT, SEASON_WEDDINGS } from '@/tests/giftRegisterFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const SEASON_ALERT_100 = 'e6e6e6e6-0000-4000-8000-000000000002';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('GiftSeasonPage alerts', () => {
  it('shows each alert’s status and snoozes or dismisses it as a budget alert', async () => {
    let status: 'active' | 'dismissed' = 'active';
    const patches: { id: string; body: unknown }[] = [];
    server.use(
      http.get(`${API}/gift-register/registers`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/gift-register/seasons/${SEASON_WEDDINGS}`, () =>
        HttpResponse.json(
          envelope(
            makeSeason({
              alerts: [
                {
                  id: SEASON_ALERT,
                  currency: 'INR',
                  threshold: 80,
                  reached_at: '2026-11-17T10:00:00Z',
                  status,
                },
                {
                  id: SEASON_ALERT_100,
                  currency: 'INR',
                  threshold: 100,
                  reached_at: '2026-11-18T10:00:00Z',
                  status: 'snoozed',
                  snoozed_until: '2026-11-25T10:00:00Z',
                },
              ],
            }),
          ),
        ),
      ),
      http.patch(`${API}/budget-alerts/:id`, async ({ request, params }) => {
        patches.push({ id: String(params.id), body: await request.json() });
        status = 'dismissed';
        return HttpResponse.json(envelope({ ok: true }));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/gifts/seasons/${SEASON_WEDDINGS}`, { user: signedIn() });
    await findPageHeading('Wedding season');
    const alerts = screen.getByRole('region', { name: 'Alerts' });
    expect(within(alerts).getByText('Active')).toBeInTheDocument();
    expect(within(alerts).getByText(/^Snoozed until/)).toBeInTheDocument();
    const at80 = 'Gift season “Wedding season” at 80% of its budget (INR)';
    const at100 = 'Gift season “Wedding season” at 100% of its budget (INR)';
    expect(within(alerts).getByRole('button', { name: `Snooze: ${at80}` })).toBeInTheDocument();
    // A snoozed alert can be made active again, or dismissed.
    expect(
      within(alerts).getByRole('button', { name: `Reactivate: ${at100}` }),
    ).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(within(alerts).getByRole('button', { name: `Dismiss: ${at80}` }));
    expect(await screen.findByText('Alert dismissed')).toBeInTheDocument();
    expect(patches).toEqual([{ id: SEASON_ALERT, body: { status: 'dismissed' } }]);
    // The season is read again: the alert now shows as dismissed.
    await waitFor(() => {
      expect(within(alerts).getByText('Dismissed')).toBeInTheDocument();
    });
    expect(within(alerts).getByRole('button', { name: `Reactivate: ${at80}` })).toBeInTheDocument();
  });
});
