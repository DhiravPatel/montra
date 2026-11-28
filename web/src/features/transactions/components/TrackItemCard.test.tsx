import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { TX_GROCERIES, makeTransaction, money } from '@/tests/financeFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

function transactionHandlers(transaction = makeTransaction()) {
  return [
    http.get(`${API}/transactions/:id`, () => HttpResponse.json(envelope(transaction))),
    http.get(`${API}/transactions/:id/audit`, () => HttpResponse.json(envelope([]))),
    http.get(`${API}/transactions/:id/attachments`, () => HttpResponse.json(envelope([]))),
  ];
}

describe('TrackItemCard (transaction page)', () => {
  it('suggests tracking a large purchase, says why, and can be dismissed for good', async () => {
    let show = true;
    const prompts: string[] = [];
    const dismissals: unknown[] = [];
    server.use(
      ...transactionHandlers(),
      http.get(`${API}/owned-items/track-prompt`, ({ request }) => {
        prompts.push(new URL(request.url).searchParams.get('transaction_id') ?? '');
        return HttpResponse.json(
          envelope({
            show,
            reason: show ? 'eligible' : 'dismissed',
            threshold: money('5000.00'),
            category_name: 'Electronics',
            existing_items: [],
          }),
        );
      }),
      http.post(`${API}/owned-items/track-prompt/dismissals`, async ({ request }) => {
        dismissals.push(await request.json());
        show = false;
        return HttpResponse.json(envelope({}));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/transactions/${TX_GROCERIES}`, { user: signedIn() });
    await findPageHeading(/.+/);
    const card = await screen.findByRole('region', { name: 'Track warranty?' });
    expect(prompts[0]).toBe(TX_GROCERIES);
    expect(within(card).getByRole('link', { name: 'Track this item' })).toHaveAttribute(
      'href',
      `/things-i-own/new?transaction_id=${TX_GROCERIES}`,
    );
    await user.click(within(card).getByRole('button', { name: 'Why am I seeing this' }));
    expect(
      within(card).getByText(
        'This expense is ₹5,000.00 or more and its category, Electronics, is one you track purchases in.',
      ),
    ).toBeVisible();
    await expectNoAxeViolations(container);

    await user.click(within(card).getByRole('button', { name: 'Don’t ask again for this' }));
    expect(await screen.findByText('We won’t ask again for this expense')).toBeInTheDocument();
    expect(dismissals).toEqual([{ transaction_id: TX_GROCERIES }]);
    await waitFor(() => {
      expect(screen.queryByRole('region', { name: 'Track warranty?' })).not.toBeInTheDocument();
    });
    // "Track this item" stays available on every own expense.
    expect(screen.getByRole('link', { name: 'Track this item' })).toHaveAttribute(
      'href',
      `/things-i-own/new?transaction_id=${TX_GROCERIES}`,
    );
  });

  it('shows nothing extra when the rule does not match, but keeps “Track this item”', async () => {
    server.use(...transactionHandlers());
    renderRoute(`/transactions/${TX_GROCERIES}`, { user: signedIn() });
    expect(await screen.findByRole('link', { name: 'Track this item' })).toHaveAttribute(
      'href',
      `/things-i-own/new?transaction_id=${TX_GROCERIES}`,
    );
    expect(screen.queryByRole('region', { name: 'Track warranty?' })).not.toBeInTheDocument();
  });
});
