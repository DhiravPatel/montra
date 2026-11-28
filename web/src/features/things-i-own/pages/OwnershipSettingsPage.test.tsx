import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { CATEGORY_GROCERIES, makeCategory } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeOwnershipSettings } from '@/tests/thingsIOwnFixtures';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('OwnershipSettingsPage', () => {
  it('saves the prompt threshold and chosen categories with the version', async () => {
    testBackend.categories = [
      makeCategory({ id: CATEGORY_GROCERIES, name: 'Electronics', kind: 'expense' }),
    ];
    const bodies: unknown[] = [];
    server.use(
      http.get(`${API}/owned-items/settings`, () =>
        HttpResponse.json(envelope(makeOwnershipSettings())),
      ),
      http.put(`${API}/owned-items/settings`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(
          envelope(
            makeOwnershipSettings({
              version: 2,
              category_rule: 'chosen',
              category_ids: [CATEGORY_GROCERIES],
            }),
          ),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/things-i-own/settings', { user: signedIn() });
    await findPageHeading('Things I own settings');
    expect(
      await screen.findByText(
        'Categories named Electronics, Appliances, Furniture, Vehicles, and their subcategories.',
      ),
    ).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('radio', { name: /Categories I choose/ }));
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Choose at least one category.')).toBeInTheDocument();
    expect(bodies).toHaveLength(0);

    await user.click(await screen.findByRole('checkbox', { name: /Electronics/ }));
    await user.clear(screen.getByLabelText(/^At or above/));
    await user.type(screen.getByLabelText(/^At or above/), '10000');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Settings saved')).toBeInTheDocument();
    expect(bodies).toEqual([
      {
        version: 1,
        prompt_enabled: true,
        prompt_threshold: '10000.00',
        prompt_currency: 'INR',
        category_rule: 'chosen',
        category_ids: [CATEGORY_GROCERIES],
      },
    ]);
  });

  it('reloads after a change made elsewhere', async () => {
    let version = 1;
    server.use(
      http.get(`${API}/owned-items/settings`, () =>
        HttpResponse.json(envelope(makeOwnershipSettings({ version }))),
      ),
      http.put(`${API}/owned-items/settings`, () => {
        version = 2;
        return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
      }),
    );
    const user = userEvent.setup();
    renderRoute('/things-i-own/settings', { user: signedIn() });
    await findPageHeading('Things I own settings');
    await user.click(await screen.findByRole('checkbox', { name: /Suggest tracking/ }));
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(
      await screen.findByText(
        'Your settings changed somewhere else. We’ve reloaded them; check them and save again.',
      ),
    ).toBeInTheDocument();
  });
});
