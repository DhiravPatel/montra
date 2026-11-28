import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { money } from '@/tests/financeFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  fromNow,
  ITEM_HEADPHONES,
  ITEM_LAMP,
  makeSummary,
  makeWishlistItem,
} from '@/tests/thinkTwiceFixtures';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function summaryHandler(summary = makeSummary()) {
  return http.get(`${API}/think-twice/summary`, () => HttpResponse.json(envelope(summary)));
}

describe('ThinkTwicePage', () => {
  it('lists waiting items with a countdown and the price change, and the honest kept summary', async () => {
    const tabs: string[] = [];
    server.use(
      summaryHandler(makeSummary({ kept_this_month: [money('4500.00'), money('20.00', 'USD')] })),
      http.get(`${API}/think-twice/items`, ({ request }) => {
        tabs.push(new URL(request.url).searchParams.get('tab') ?? '');
        return HttpResponse.json({
          data: [makeWishlistItem()],
          meta: { request_id: 'r', timestamp: '2026-11-17T06:00:00Z' },
        });
      }),
    );
    renderRoute('/think-twice', { user: signedIn() });
    await findPageHeading('Think Twice');

    const card = (await screen.findByRole('link', { name: 'Noise-cancelling headphones' })).closest(
      'article',
    );
    expect(card).not.toBeNull();
    const item = within(card!);
    expect(screen.getByRole('link', { name: 'Noise-cancelling headphones' })).toHaveAttribute(
      'href',
      `/think-twice/items/${ITEM_HEADPHONES}`,
    );
    expect(item.getByText('₹18,800.00')).toBeInTheDocument();
    expect(item.getByText('₹1,200.00 less since you added it')).toBeInTheDocument();
    expect(item.getByText('Decide in 2 days 4 hours')).toBeInTheDocument();
    expect(item.getByText('Waiting')).toBeInTheDocument();

    // Kept is per currency (never added together) and labelled honestly.
    const summary = screen.getByRole('region', { name: 'At a glance' });
    expect(within(summary).getByText('₹4,500.00')).toBeInTheDocument();
    expect(within(summary).getByText('$20.00')).toBeInTheDocument();
    expect(
      within(summary).getByText(
        'Kept is money you decided not to spend on items you listed. It is not counted as income or savings anywhere else.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Waiting' })).toHaveAttribute('aria-current', 'page');
    expect(tabs).toEqual(['waiting']);

    await expectNoAxeViolations();
  });

  it('switches tabs through the address and shows each tab’s empty state', async () => {
    const tabs: string[] = [];
    server.use(
      summaryHandler(),
      http.get(`${API}/think-twice/items`, ({ request }) => {
        const tab = new URL(request.url).searchParams.get('tab') ?? '';
        tabs.push(tab);
        const items =
          tab === 'decide'
            ? [
                makeWishlistItem({
                  id: ITEM_LAMP,
                  name: 'Desk lamp',
                  status: 'ready_to_decide',
                  wait_ends_at: fromNow(-60_000),
                }),
              ]
            : [];
        return HttpResponse.json({ data: items, meta: { request_id: 'r', timestamp: 't' } });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute('/think-twice?tab=skipped', { user: signedIn() });
    await findPageHeading('Think Twice');
    expect(await screen.findByText('Nothing skipped yet')).toBeInTheDocument();

    await user.click(screen.getByRole('link', { name: 'Decide' }));
    expect(await screen.findByRole('link', { name: 'Desk lamp' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Decide now' })).toHaveAttribute(
      'href',
      `/think-twice/items/${ITEM_LAMP}/decide`,
    );
    expect(router.state.location.search).toBe('?tab=decide');
    expect(tabs).toEqual(['skipped', 'decide']);
  });

  it('offers a first item from the empty waiting tab', async () => {
    server.use(
      summaryHandler(makeSummary({ ready_to_decide: 0, waiting: 0, kept_this_month: [] })),
      http.get(`${API}/think-twice/items`, () =>
        HttpResponse.json({ data: [], meta: { request_id: 'r', timestamp: 't' } }),
      ),
    );
    renderRoute('/think-twice', { user: signedIn() });
    expect(await screen.findByText('Nothing is waiting')).toBeInTheDocument();
    const links = screen.getAllByRole('link', { name: 'Add an item' });
    expect(links.every((link) => link.getAttribute('href') === '/think-twice/new')).toBe(true);
    expect(screen.getByRole('link', { name: 'Asked for my opinion' })).toHaveAttribute(
      'href',
      '/think-twice/buddy',
    );
  });

  it('explains a failed load and retries', async () => {
    let calls = 0;
    server.use(
      summaryHandler(),
      http.get(`${API}/think-twice/items`, () => {
        calls += 1;
        if (calls === 1) {
          return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 });
        }
        return HttpResponse.json({
          data: [makeWishlistItem()],
          meta: { request_id: 'r', timestamp: 't' },
        });
      }),
    );
    const user = userEvent.setup();
    renderRoute('/think-twice', { user: signedIn() });
    expect(await screen.findByText('We couldn’t load your items')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Try again' }));
    expect(
      await screen.findByRole('link', { name: 'Noise-cancelling headphones' }),
    ).toBeInTheDocument();
  });

  it('flags a bought item with a possible purchase found, linking to the item', async () => {
    const bought = {
      status: 'bought' as const,
      bought_at: '2026-11-17T06:00:00Z',
      decided_at: '2026-11-17T06:00:00Z',
      decision_price: money('18800.00'),
    };
    server.use(
      summaryHandler(makeSummary({ possible_purchases: 1 })),
      http.get(`${API}/think-twice/items`, () =>
        HttpResponse.json({
          data: [
            makeWishlistItem({ ...bought, possible_purchases: 1 }),
            makeWishlistItem({ ...bought, id: ITEM_LAMP, name: 'Desk lamp' }),
          ],
          meta: { request_id: 'r', timestamp: 't' },
        }),
      ),
    );
    const { container } = renderRoute('/think-twice?tab=bought', { user: signedIn() });
    await findPageHeading('Think Twice');
    const headphones = (
      await screen.findByRole('link', { name: 'Noise-cancelling headphones' })
    ).closest('article');
    expect(
      within(headphones!).getByRole('link', {
        name: 'Possible purchase found: check and link it',
      }),
    ).toHaveAttribute('href', `/think-twice/items/${ITEM_HEADPHONES}`);
    // Nothing found for the lamp: no prompt.
    const lamp = screen.getByRole('link', { name: 'Desk lamp' }).closest('article');
    expect(within(lamp!).queryByText(/possible purchase/i)).not.toBeInTheDocument();
    // The summary points at the Bought tab.
    const summary = screen.getByRole('region', { name: 'At a glance' });
    expect(
      within(summary).getByRole('link', {
        name: '1 possible purchase found: check and link it',
      }),
    ).toHaveAttribute('href', '/think-twice?tab=bought');
    await expectNoAxeViolations(container);
  });
});
