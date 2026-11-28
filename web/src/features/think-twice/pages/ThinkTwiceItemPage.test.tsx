import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { money } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  FRIEND_RAVI,
  ITEM_HEADPHONES,
  makeItemDetail,
  TX_PURCHASE,
} from '@/tests/thinkTwiceFixtures';

const ITEM_URL = `${API}/think-twice/items/${ITEM_HEADPHONES}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('ThinkTwiceItemPage', () => {
  it('shows the price history and confirms “buy now anyway” as an impulse purchase', async () => {
    let item = makeItemDetail();
    const buys: unknown[] = [];
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(item))),
      http.post(`${ITEM_URL}/buy`, async ({ request }) => {
        buys.push(await request.json());
        item = makeItemDetail({
          status: 'bought',
          impulse: true,
          bought_at: '2026-11-17T06:00:00Z',
          decided_at: '2026-11-17T06:00:00Z',
          decision_price: money('18800.00'),
          regret_due_on: '2026-12-17',
          version: 4,
        });
        return HttpResponse.json(envelope(item));
      }),
      http.get(`${ITEM_URL}/purchase-matches`, () => HttpResponse.json(envelope([]))),
    );
    const user = userEvent.setup();
    renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, { user: signedIn() });
    await findPageHeading('Noise-cancelling headphones');

    const history = screen.getByRole('region', { name: 'Price history' });
    expect(within(history).getAllByRole('listitem')).toHaveLength(2);
    expect(within(history).getByText('₹20,000.00')).toBeInTheDocument();
    expect(within(history).getByText(/when added/)).toBeInTheDocument();
    expect(within(history).getByText('₹1,200.00 less since you added it')).toBeInTheDocument();
    const link = screen.getByRole('link', { name: /shop\.example\.com/ });
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');

    await expectNoAxeViolations();

    await user.click(screen.getByRole('button', { name: 'Buy now anyway' }));
    const dialog = await screen.findByRole('dialog', { name: 'Buy before the wait ends?' });
    expect(within(dialog).getByText('You set a 7-day wait. Buy now?')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Buy now' }));

    expect(await screen.findByText('Marked as bought (impulse)')).toBeInTheDocument();
    expect(buys).toEqual([{ version: 3, confirm_impulse: true }]);
    expect(await screen.findAllByText('Bought before the wait ended')).not.toHaveLength(0);
    expect(screen.getByRole('region', { name: 'Worth it?' })).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'The purchase' })).toBeInTheDocument();
  });

  it('asks one friend, sharing the “why” only when chosen', async () => {
    testBackend.people = [
      {
        user_id: FRIEND_RAVI,
        display_name: 'Ravi',
        username: 'ravi',
        connection: 'friend',
        blocked_by_me: false,
        muted: false,
      },
    ];
    let item = makeItemDetail();
    const asks: unknown[] = [];
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(item))),
      http.post(`${ITEM_URL}/buddy`, async ({ request }) => {
        asks.push(await request.json());
        item = makeItemDetail({
          version: 4,
          buddy: {
            request_id: 'f6f6f6f6-0000-4000-8000-000000000001',
            user_id: FRIEND_RAVI,
            display_name: 'Ravi',
            party_kind: 'named',
            share_reason: true,
            share_decision: false,
            status: 'pending',
            asked_at: '2026-11-17T06:00:00Z',
          },
        });
        return HttpResponse.json(envelope(item));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, { user: signedIn() });
    await findPageHeading('Noise-cancelling headphones');
    const card = screen.getByRole('region', { name: 'A friend’s opinion' });
    await user.click(await within(card).findByRole('button', { name: 'Ask for their opinion' }));
    expect(await within(card).findByText('Choose a friend to ask.')).toBeInTheDocument();

    await user.selectOptions(within(card).getByLabelText('Friend'), 'Ravi (@ravi)');
    await user.click(within(card).getByLabelText(/Share why I want it/));
    await user.click(within(card).getByRole('button', { name: 'Ask for their opinion' }));
    expect(
      await within(card).findByText('You asked Ravi. Waiting for their answer.'),
    ).toBeInTheDocument();
    expect(asks).toEqual([{ version: 3, buddy_user_id: FRIEND_RAVI, share_reason: true }]);
  });

  it('shows a friend’s answer to the owner only', async () => {
    server.use(
      http.get(ITEM_URL, () =>
        HttpResponse.json(
          envelope(
            makeItemDetail({
              buddy: {
                request_id: 'f6f6f6f6-0000-4000-8000-000000000001',
                user_id: FRIEND_RAVI,
                display_name: 'Ravi',
                party_kind: 'named',
                share_reason: false,
                share_decision: false,
                status: 'answered',
                answer: 'no',
                comment: 'Your old pair is fine',
                asked_at: '2026-11-16T06:00:00Z',
                answered_at: '2026-11-16T08:00:00Z',
              },
            }),
          ),
        ),
      ),
    );
    renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, { user: signedIn() });
    await findPageHeading('Noise-cancelling headphones');
    const card = screen.getByRole('region', { name: 'A friend’s opinion' });
    expect(within(card).getByText('👎 No, skip it')).toBeInTheDocument();
    expect(within(card).getByText('Your old pair is fine')).toBeInTheDocument();
    expect(within(card).getByText('Only you see this answer.')).toBeInTheDocument();
    expect(within(card).getByText('They see the name, price and link.')).toBeInTheDocument();
  });

  it('links the matching purchase and answers the regret check for a bought item', async () => {
    let item = makeItemDetail({
      status: 'bought',
      bought_at: '2026-11-17T06:00:00Z',
      decided_at: '2026-11-17T06:00:00Z',
      decision_price: money('18800.00'),
      regret_due_on: '2026-12-17',
      version: 5,
    });
    const writes: { path: string; body: unknown }[] = [];
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(item))),
      http.get(`${ITEM_URL}/purchase-matches`, () =>
        HttpResponse.json(
          envelope([
            {
              transaction_id: TX_PURCHASE,
              local_date: '2026-11-18',
              amount: money('18500.00'),
              merchant_name: 'Sound Store',
              reason_codes: ['amount_within_10_percent', 'merchant_matches', 'within_14_days'],
            },
          ]),
        ),
      ),
      http.post(`${ITEM_URL}/link`, async ({ request }) => {
        writes.push({ path: 'link', body: await request.json() });
        item = { ...item, linked_transaction_id: TX_PURCHASE, version: 6 };
        return HttpResponse.json(envelope(item));
      }),
      http.post(`${ITEM_URL}/review`, async ({ request }) => {
        writes.push({ path: 'review', body: await request.json() });
        item = {
          ...item,
          status: 'reviewed',
          review: {
            answer: 'worth_it',
            note: 'Use them daily',
            reviewed_at: '2026-11-18T06:00:00Z',
          },
          version: 7,
        };
        return HttpResponse.json(envelope(item));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, { user: signedIn() });
    await findPageHeading('Noise-cancelling headphones');

    const purchase = screen.getByRole('region', { name: 'The purchase' });
    expect(
      await within(purchase).findByText(/Amount within 10 % · Same shop · Within 14 days/),
    ).toBeInTheDocument();
    await user.click(
      within(purchase).getByRole('button', { name: 'Link this purchase: Sound Store' }),
    );
    expect(await within(purchase).findByText('The purchase is linked.')).toBeInTheDocument();
    expect(within(purchase).getByRole('link', { name: 'Open the transaction' })).toHaveAttribute(
      'href',
      `/transactions/${TX_PURCHASE}`,
    );

    const review = screen.getByRole('region', { name: 'Worth it?' });
    await user.click(within(review).getByRole('radio', { name: 'Worth it' }));
    await user.type(within(review).getByLabelText(/^Note/), 'Use them daily');
    await user.click(within(review).getByRole('button', { name: 'Save answer' }));
    expect(await screen.findByText(/^Answered on /)).toBeInTheDocument();
    expect(writes).toEqual([
      { path: 'link', body: { version: 5, transaction_id: TX_PURCHASE } },
      { path: 'review', body: { version: 6, answer: 'worth_it', note: 'Use them daily' } },
    ]);
  });

  it('reopens a skipped item after confirming, and reloads on a stale version', async () => {
    let item = makeItemDetail({
      status: 'skipped',
      decided_at: '2026-11-17T06:00:00Z',
      decision_price: money('18800.00'),
      kept: money('18800.00'),
      version: 5,
    });
    let calls = 0;
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(item))),
      http.post(`${ITEM_URL}/reopen`, () => {
        calls += 1;
        if (calls === 1) {
          item = { ...item, version: 6 };
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        item = makeItemDetail({ status: 'ready_to_decide', version: 7 });
        return HttpResponse.json(envelope(item));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, { user: signedIn() });
    await findPageHeading('Noise-cancelling headphones');
    const kept = screen.getByRole('region', { name: 'Kept' });
    expect(within(kept).getByText('₹18,800.00')).toBeInTheDocument();

    await user.click(within(kept).getByRole('button', { name: 'Reopen the decision' }));
    let dialog = await screen.findByRole('dialog', { name: 'Reopen this decision?' });
    await user.click(within(dialog).getByRole('button', { name: 'Reopen' }));
    expect(
      await within(dialog).findByText(
        'This item changed somewhere else. We’ve reloaded it; try again.',
      ),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));

    await user.click(
      within(screen.getByRole('region', { name: 'Kept' })).getByRole('button', {
        name: 'Reopen the decision',
      }),
    );
    dialog = await screen.findByRole('dialog', { name: 'Reopen this decision?' });
    await user.click(within(dialog).getByRole('button', { name: 'Reopen' }));
    await waitFor(() => {
      expect(screen.getAllByText('Ready to decide').length).toBeGreaterThan(0);
    });
    expect(calls).toBe(2);
  });

  it('says “not found” for an item that is not yours', async () => {
    server.use(
      http.get(ITEM_URL, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, { user: signedIn() });
    expect(await screen.findByText('Item not found')).toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('turns a bought item into a tracked item, then links to it', async () => {
    const owned = 'e5e5e5e5-0000-4000-8000-000000000001';
    let item = makeItemDetail({
      status: 'bought',
      bought_at: '2026-11-17T06:00:00Z',
      decided_at: '2026-11-17T06:00:00Z',
      regret_due_on: '2026-12-17',
      linked_transaction_id: TX_PURCHASE,
    });
    server.use(http.get(ITEM_URL, () => HttpResponse.json(envelope(item))));
    const first = renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, { user: signedIn() });
    await findPageHeading('Noise-cancelling headphones');
    expect(screen.getByRole('link', { name: 'Track this item' })).toHaveAttribute(
      'href',
      `/things-i-own/new?wishlist_item_id=${ITEM_HEADPHONES}`,
    );
    expect(screen.queryByRole('link', { name: 'View in Things I own' })).not.toBeInTheDocument();
    first.unmount();

    item = { ...item, owned_item_id: owned };
    renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, { user: signedIn() });
    await findPageHeading('Noise-cancelling headphones');
    expect(screen.getByRole('link', { name: 'View in Things I own' })).toHaveAttribute(
      'href',
      `/things-i-own/items/${owned}`,
    );
    expect(screen.queryByRole('link', { name: 'Track this item' })).not.toBeInTheDocument();
  });

  it('offers no tracking before the item is bought', async () => {
    server.use(http.get(ITEM_URL, () => HttpResponse.json(envelope(makeItemDetail()))));
    renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, { user: signedIn() });
    await findPageHeading('Noise-cancelling headphones');
    expect(screen.queryByRole('link', { name: 'Track this item' })).not.toBeInTheDocument();
  });
});
