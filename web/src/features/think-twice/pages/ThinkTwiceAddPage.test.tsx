import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { CATEGORY_GROCERIES, makeCategory, money } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { ITEM_HEADPHONES, makeItemDetail, makeWaitPreview } from '@/tests/thinkTwiceFixtures';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('ThinkTwiceAddPage', () => {
  it('shows the rule’s wait live and asks before a shorter wait, then adds idempotently', async () => {
    testBackend.categories = [makeCategory({ name: 'Gadgets', system_key: undefined })];
    const previews: string[] = [];
    const posts: { body: unknown; key: string | null }[] = [];
    server.use(
      http.get(`${API}/think-twice/wait-preview`, ({ request }) => {
        previews.push(new URL(request.url).search);
        return HttpResponse.json(envelope(makeWaitPreview()));
      }),
      http.post(`${API}/think-twice/items`, async ({ request }) => {
        posts.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        return HttpResponse.json(envelope(makeItemDetail()), { status: 201 });
      }),
      http.get(`${API}/think-twice/items/${ITEM_HEADPHONES}`, () =>
        HttpResponse.json(envelope(makeItemDetail())),
      ),
    );
    const user = userEvent.setup();
    const { router } = renderRoute('/think-twice/new', { user: signedIn() });
    await findPageHeading('Add to Think Twice');
    expect(
      await screen.findByText('Enter a price to see how long you’ll wait.'),
    ).toBeInTheDocument();

    await user.type(await screen.findByLabelText('What do you want?'), 'Desk lamp');
    await user.type(screen.getByLabelText(/^Price/), '4500');
    await user.selectOptions(screen.getByLabelText(/^Category/), 'Gadgets');
    expect(await screen.findByText('Your cooling-off rule: wait 3 days.')).toBeInTheDocument();
    expect(screen.getByText(/^You’ll decide on /)).toBeInTheDocument();
    expect(screen.getByText('Items from ₹1,000.00 wait 3 days.')).toBeInTheDocument();
    await waitFor(() => {
      expect(previews.at(-1)).toBe(`?price=4500.00&currency=INR&category_id=${CATEGORY_GROCERIES}`);
    });

    await expectNoAxeViolations();

    // A shorter wait than the rule: confirmed in a dialog before anything is sent.
    await user.selectOptions(
      screen.getByLabelText('How long to wait'),
      '1 day (shorter than my rule)',
    );
    await user.click(screen.getByRole('button', { name: 'Add and start waiting' }));
    const dialog = await screen.findByRole('dialog', { name: 'Wait less than your rule?' });
    expect(
      within(dialog).getByText(
        'You chose to wait 1 day, which is shorter than your rule of 3 days. Wait less anyway?',
      ),
    ).toBeInTheDocument();
    expect(posts).toHaveLength(0);
    await user.click(within(dialog).getByRole('button', { name: 'Yes, wait less' }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/think-twice/items/${ITEM_HEADPHONES}`);
    });
    expect(posts).toHaveLength(1);
    const last = posts.at(-1);
    expect(last?.body).toEqual({
      name: 'Desk lamp',
      price: '4500.00',
      currency: 'INR',
      category_id: CATEGORY_GROCERIES,
      wait_hours: 24,
      confirm_shorter_wait: true,
    });
    expect(last?.key).toMatch(/^web-/);
  });

  it('asks the person to choose a wait when there is no exchange rate, and discloses rates used', async () => {
    const bodies: unknown[] = [];
    server.use(
      http.get(`${API}/think-twice/wait-preview`, ({ request }) => {
        const currency = new URL(request.url).searchParams.get('currency');
        if (currency === 'JPY') {
          return HttpResponse.json(
            envelope({ basis: { rules_currency: 'INR', category_raised: false, no_rate: true } }),
          );
        }
        return HttpResponse.json(
          envelope(
            makeWaitPreview({
              rule_hours: 168,
              basis: {
                rules_currency: 'INR',
                compared_price: money('16623.40'),
                rate: {
                  base: 'USD',
                  quote: 'INR',
                  rate: '83.117',
                  source: 'ecb',
                  as_of: '2026-11-16T00:00:00Z',
                  inverted: false,
                },
                tier_min: money('10000.00'),
                tier_wait_hours: 168,
                category_raised: false,
                no_rate: false,
              },
            }),
          ),
        );
      }),
      http.post(`${API}/think-twice/items`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(envelope(makeItemDetail()), { status: 201 });
      }),
      http.get(`${API}/think-twice/items/${ITEM_HEADPHONES}`, () =>
        HttpResponse.json(envelope(makeItemDetail())),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/think-twice/new', { user: signedIn() });
    await findPageHeading('Add to Think Twice');
    await user.type(await screen.findByLabelText('What do you want?'), 'Camera');
    await user.selectOptions(screen.getByLabelText('Currency'), 'USD');
    await user.type(screen.getByLabelText(/^Price/), '200');
    expect(await screen.findByText('Your cooling-off rule: wait 7 days.')).toBeInTheDocument();
    expect(
      screen.getByText('Compared as ₹16,623.40 in INR (your rules currency) using this rate:'),
    ).toBeInTheDocument();
    expect(screen.getByText('1 USD = 83.117 INR')).toBeInTheDocument();

    await user.selectOptions(screen.getByLabelText('Currency'), 'JPY');
    expect(await screen.findByText('Choose how long to wait')).toBeInTheDocument();
    expect(
      screen.getByText(
        'There’s no exchange rate from JPY to INR yet, so your price tiers can’t be applied. Choose how long to wait below.',
      ),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Add and start waiting' }));
    expect(await screen.findByText('Choose how long to wait.')).toBeInTheDocument();
    expect(bodies).toHaveLength(0);

    await user.selectOptions(screen.getByLabelText('How long to wait'), '7 days');
    await user.click(screen.getByRole('button', { name: 'Add and start waiting' }));
    await waitFor(() => {
      expect(bodies).toEqual([{ name: 'Camera', price: '200', currency: 'JPY', wait_hours: 168 }]);
    });
  });

  it('accepts https links only', async () => {
    server.use(
      http.get(`${API}/think-twice/wait-preview`, () =>
        HttpResponse.json(envelope(makeWaitPreview())),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/think-twice/new', { user: signedIn() });
    await findPageHeading('Add to Think Twice');
    await user.type(await screen.findByLabelText('What do you want?'), 'Lamp');
    await user.type(screen.getByLabelText(/^Price/), '900');
    await user.type(screen.getByLabelText(/^Link/), 'http://shop.example.com/lamp');
    await user.click(screen.getByRole('button', { name: 'Add and start waiting' }));
    expect(await screen.findByText('Enter an https link (https://…).')).toBeInTheDocument();
  });

  it('explains the open-items limit', async () => {
    server.use(
      http.get(`${API}/think-twice/wait-preview`, () =>
        HttpResponse.json(envelope(makeWaitPreview())),
      ),
      http.post(`${API}/think-twice/items`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [
              {
                message: 'Limit.',
                code: 'record_limit_reached',
                params: { resource: 'wishlist_items', limit: '300' },
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/think-twice/new', { user: signedIn() });
    await findPageHeading('Add to Think Twice');
    await user.type(await screen.findByLabelText('What do you want?'), 'Lamp');
    await user.type(screen.getByLabelText(/^Price/), '900');
    await screen.findByText('Your cooling-off rule: wait 3 days.');
    await user.click(screen.getByRole('button', { name: 'Add and start waiting' }));
    expect(
      await screen.findByText(
        'You can have up to 300 items waiting or ready to decide. Decide on or remove one first.',
      ),
    ).toBeInTheDocument();
  });
});
