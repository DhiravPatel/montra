import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { makeSettings } from '@/tests/priceBookFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';

describe('PriceBookSettingsPage', () => {
  it('saves the threshold (5–50 %) and the Insights choice with version 0 before the first save', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.get(`${API}/price-book/settings`, () => HttpResponse.json(envelope(makeSettings()))),
      http.put(`${API}/price-book/settings`, async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(
          envelope(makeSettings({ hint_threshold_pct: 20, hint_insights: false, version: 1 })),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/price-book/settings', {
      user: makeUser({ onboarding_completed: true }),
    });
    await findPageHeading('Price Book settings');
    const threshold = await screen.findByLabelText(/^Show the hint at/);
    expect(threshold).toHaveValue('15');
    await expectNoAxeViolations(container);
    await user.clear(threshold);
    await user.type(threshold, '60');
    await user.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(screen.getByText('Enter a whole number from 5 to 50.')).toBeInTheDocument();
    await user.clear(threshold);
    await user.type(threshold, '20');
    await user.click(screen.getByRole('checkbox', { name: /Also show it in Insights/ }));
    await user.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(await screen.findByText('Settings saved')).toBeInTheDocument();
    expect(body).toEqual({ hint_threshold_pct: 20, hint_insights: false, version: 0 });
  });
});
