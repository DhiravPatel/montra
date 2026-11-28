import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeOwnedDetail, OWNED_PHONE } from '@/tests/thingsIOwnFixtures';

const ITEM_URL = `${API}/owned-items/${OWNED_PHONE}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function estimatedItem() {
  return makeOwnedDetail({
    usage_settings: { method: 'estimated', estimate_count: 5, estimate_period: 'week' },
  });
}

describe('OwnedItemEditPage', () => {
  it('shows the current usage settings and sends only what changed, clearing with None and 0', async () => {
    const patches: unknown[] = [];
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(estimatedItem()))),
      http.get(`${API}/owned-items/rooms`, () => HttpResponse.json(envelope(['Bedroom']))),
      http.patch(ITEM_URL, async ({ request }) => {
        patches.push(await request.json());
        return HttpResponse.json(envelope(estimatedItem()));
      }),
    );
    const user = userEvent.setup();
    const { container, router } = renderRoute(`/things-i-own/items/${OWNED_PHONE}/edit`, {
      user: signedIn(),
    });
    await findPageHeading('Edit item');
    expect(await screen.findByRole('radio', { name: /^Estimated frequency/ })).toBeChecked();
    expect(screen.getByLabelText('About how many times')).toHaveValue('5');
    expect(screen.getByLabelText('Every')).toHaveValue('week');
    expect(screen.getByRole('radio', { name: '10 days' })).toBeChecked();
    expect(screen.getByLabelText(/^Warranty \(months\)/)).toHaveValue('12');
    await expectNoAxeViolations(container);

    await user.clear(screen.getByLabelText('About how many times'));
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Use a whole number from 1 to 1,000.')).toBeInTheDocument();
    expect(patches).toHaveLength(0);

    await user.type(screen.getByLabelText('About how many times'), '3');
    await user.click(screen.getByRole('radio', { name: 'None' }));
    await user.clear(screen.getByLabelText(/^Warranty \(months\)/));
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await findPageHeading('Pixel phone');
    expect(router.state.location.pathname).toBe(`/things-i-own/items/${OWNED_PHONE}`);
    expect(patches).toEqual([
      { version: 3, return_window_days: 0, warranty_months: 0, usage_estimate_count: 3 },
    ]);
  });

  it('sends the whole estimate when switching to estimated uses', async () => {
    const patches: unknown[] = [];
    const item = makeOwnedDetail({ usage_settings: { method: 'check_ins' } });
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(item))),
      http.get(`${API}/owned-items/rooms`, () => HttpResponse.json(envelope([]))),
      http.patch(ITEM_URL, async ({ request }) => {
        patches.push(await request.json());
        return HttpResponse.json(envelope(item));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/things-i-own/items/${OWNED_PHONE}/edit`, { user: signedIn() });
    await findPageHeading('Edit item');
    expect(await screen.findByRole('radio', { name: /^Check-ins/ })).toBeChecked();
    await user.click(screen.getByRole('radio', { name: /^Estimated frequency/ }));
    await user.type(screen.getByLabelText('About how many times'), '2');
    await user.selectOptions(screen.getByLabelText('Every'), 'day');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await findPageHeading('Pixel phone');
    expect(patches).toEqual([
      {
        version: 3,
        usage_method: 'estimated',
        usage_estimate_count: 2,
        usage_estimate_period: 'day',
      },
    ]);
  });

  it('reloads after a change made elsewhere', async () => {
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(estimatedItem()))),
      http.get(`${API}/owned-items/rooms`, () => HttpResponse.json(envelope([]))),
      http.patch(ITEM_URL, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/things-i-own/items/${OWNED_PHONE}/edit`, { user: signedIn() });
    await findPageHeading('Edit item');
    await user.clear(await screen.findByLabelText('What is it?'));
    await user.type(screen.getByLabelText('What is it?'), 'Pixel 9 phone');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(
      await screen.findByText('This item changed somewhere else. We’ve reloaded it.'),
    ).toBeInTheDocument();
  });
});
