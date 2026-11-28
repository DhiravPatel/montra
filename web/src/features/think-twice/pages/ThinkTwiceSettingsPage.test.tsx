import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { CATEGORY_GROCERIES, makeCategory } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeSettings } from '@/tests/thinkTwiceFixtures';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('ThinkTwiceSettingsPage', () => {
  it('edits the price tiers and the regret-check delay, explaining refused tiers', async () => {
    const bodies: unknown[] = [];
    server.use(
      http.get(`${API}/think-twice/settings`, () => HttpResponse.json(envelope(makeSettings()))),
      http.put(`${API}/think-twice/settings`, async ({ request }) => {
        bodies.push(await request.json());
        if (bodies.length === 1) {
          return HttpResponse.json(
            errorBody({
              code: 'VALIDATION_ERROR',
              details: [{ field: 'body.tiers', code: 'tiers_wait_decreases', message: 'x' }],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(envelope(makeSettings({ regret_check_days: 7, version: 2 })));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/think-twice/settings', { user: signedIn() });
    await findPageHeading('Cooling-off rules');
    expect(await screen.findByLabelText(/^Tier 2: from/)).toHaveValue('1000.00');
    expect(screen.getByLabelText('Tier 3: wait')).toHaveValue('7');

    await expectNoAxeViolations();

    await user.clear(screen.getByLabelText('Tier 2: wait'));
    await user.type(screen.getByLabelText('Tier 2: wait'), '10');
    await user.click(screen.getByRole('radio', { name: '7 days' }));
    await user.click(screen.getByRole('button', { name: 'Save rules' }));
    expect(
      await screen.findByText('A higher price can’t wait less than a lower one.'),
    ).toBeInTheDocument();
    expect(bodies[0]).toEqual({
      version: 1,
      currency: 'INR',
      tiers: [
        { min_amount: '0', wait_hours: 24 },
        { min_amount: '1000.00', wait_hours: 240 },
        { min_amount: '10000.00', wait_hours: 168 },
        { min_amount: '50000.00', wait_hours: 720 },
      ],
      regret_check_days: 7,
      purchase_match_alerts: true,
    });

    await user.clear(screen.getByLabelText('Tier 2: wait'));
    await user.type(screen.getByLabelText('Tier 2: wait'), '3');
    await user.click(screen.getByRole('button', { name: 'Save rules' }));
    expect(await screen.findByText('Rules saved')).toBeInTheDocument();
  });

  it('turns the possible-purchase alert off with the rules, and reloads when stale', async () => {
    let settings = makeSettings();
    const bodies: Record<string, unknown>[] = [];
    server.use(
      http.get(`${API}/think-twice/settings`, () => HttpResponse.json(envelope(settings))),
      http.put(`${API}/think-twice/settings`, async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        bodies.push(body);
        if (bodies.length === 1) {
          // Saved on another device meanwhile.
          settings = makeSettings({ version: 2 });
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        settings = makeSettings({ purchase_match_alerts: false, version: 3 });
        return HttpResponse.json(envelope(settings));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/think-twice/settings', { user: signedIn() });
    await findPageHeading('Cooling-off rules');
    const alerts = await screen.findByRole('checkbox', {
      name: 'Tell me when a purchase may have been made',
    });
    expect(alerts).toBeChecked();
    expect(
      screen.getByText(
        /A notification says “A purchase on your Think Twice list may have been made\.”/,
      ),
    ).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(alerts);
    await user.click(screen.getByRole('button', { name: 'Save rules' }));
    const conflict =
      'Your rules changed somewhere else. We’ve loaded the latest version; check it and save again.';
    expect(await screen.findByText(conflict)).toBeInTheDocument();
    expect(bodies[0]).toMatchObject({ version: 1, purchase_match_alerts: false });

    // Reloaded (version 2, still on): the notice stays; turn it off again and save.
    await waitFor(() => {
      expect(
        screen.getByRole('checkbox', { name: 'Tell me when a purchase may have been made' }),
      ).toBeChecked();
    });
    expect(screen.getByText(conflict)).toBeInTheDocument();
    await user.click(
      screen.getByRole('checkbox', { name: 'Tell me when a purchase may have been made' }),
    );
    await user.click(screen.getByRole('button', { name: 'Save rules' }));
    expect(await screen.findByText('Rules saved')).toBeInTheDocument();
    expect(screen.queryByText(conflict)).not.toBeInTheDocument();
    expect(bodies[1]).toMatchObject({ version: 2, purchase_match_alerts: false });
    expect(
      screen.getByRole('checkbox', { name: 'Tell me when a purchase may have been made' }),
    ).not.toBeChecked();
  });

  it('adds and removes a category minimum', async () => {
    testBackend.categories = [makeCategory({ name: 'Gadgets', system_key: undefined })];
    let settings = makeSettings();
    const writes: string[] = [];
    server.use(
      http.get(`${API}/think-twice/settings`, () => HttpResponse.json(envelope(settings))),
      http.put(`${API}/think-twice/settings/category-waits/:id`, async ({ request }) => {
        writes.push(`PUT ${JSON.stringify(await request.json())}`);
        settings = makeSettings({
          category_waits: [
            {
              category_id: CATEGORY_GROCERIES,
              category_name: 'Gadgets',
              min_wait_hours: 336,
              source: 'manual',
            },
          ],
        });
        return HttpResponse.json(envelope(settings));
      }),
      http.delete(`${API}/think-twice/settings/category-waits/:id`, () => {
        writes.push('DELETE');
        settings = makeSettings();
        return HttpResponse.json(envelope(settings));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/think-twice/settings', { user: signedIn() });
    await findPageHeading('Cooling-off rules');
    const card = await screen.findByRole('region', { name: 'Wait by category' });
    expect(within(card).getByText('No category minimums yet.')).toBeInTheDocument();
    await user.selectOptions(await within(card).findByLabelText('Category'), 'Gadgets');
    await user.selectOptions(within(card).getByLabelText('Wait at least'), '14 days');
    await user.click(within(card).getByRole('button', { name: 'Save category minimum' }));
    expect(await within(card).findByText('At least 14 days')).toBeInTheDocument();

    await user.click(
      within(card).getByRole('button', { name: 'Remove the minimum wait for Gadgets' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Remove this category minimum?' });
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }));
    await waitFor(() => {
      expect(within(card).getByText('No category minimums yet.')).toBeInTheDocument();
    });
    expect(writes).toEqual(['PUT {"min_wait_hours":336,"source":"manual"}', 'DELETE']);
  });
});
