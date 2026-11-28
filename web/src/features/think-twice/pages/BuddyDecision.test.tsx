import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { WishlistBuddy } from '@/features/think-twice/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  BUDDY_REQUEST,
  FRIEND_RAVI,
  ITEM_HEADPHONES,
  makeBuddyRequest,
  makeItemDetail,
} from '@/tests/thinkTwiceFixtures';

/*
 * Think Twice buddies (spec §4.5 B, §4.6): the owner may share their
 * decision with the friend they asked (who then sees only "still waiting",
 * "bought" or "skipped"), and every person is shown by party kind: their
 * name, "Deleted member" or "Montra member".
 */

const ITEM_URL = `${API}/think-twice/items/${ITEM_HEADPHONES}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function buddy(overrides: Partial<WishlistBuddy> = {}): WishlistBuddy {
  return {
    request_id: 'f6f6f6f6-0000-4000-8000-000000000001',
    user_id: FRIEND_RAVI,
    display_name: 'Ravi',
    party_kind: 'named',
    share_reason: false,
    share_decision: false,
    status: 'pending',
    asked_at: '2026-11-16T06:00:00Z',
    ...overrides,
  };
}

async function openItem() {
  const user = userEvent.setup();
  const result = renderRoute(`/think-twice/items/${ITEM_HEADPHONES}`, { user: signedIn() });
  await findPageHeading('Noise-cancelling headphones');
  return { user, ...result, card: screen.getByRole('region', { name: 'A friend’s opinion' }) };
}

describe('Share my decision (owner)', () => {
  it('shares the decision with the item’s version, says what the friend sees, and reloads when stale', async () => {
    let item = makeItemDetail({ buddy: buddy() });
    let reads = 0;
    const writes: unknown[] = [];
    server.use(
      http.get(ITEM_URL, () => {
        reads += 1;
        return HttpResponse.json(envelope(item));
      }),
      http.put(`${ITEM_URL}/buddy/share-decision`, async ({ request }) => {
        const body = (await request.json()) as { share_decision: boolean; version: number };
        writes.push(body);
        if (writes.length === 2) {
          // Changed somewhere else meanwhile: the screen reloads the item.
          item = { ...item, version: 5 };
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        item = {
          ...item,
          version: item.version + 1,
          buddy: buddy({
            share_decision: body.share_decision,
            ...(body.share_decision ? { shared_decision: 'waiting' as const } : {}),
          }),
        };
        return HttpResponse.json(envelope(item));
      }),
    );
    const { user, card, container } = await openItem();
    const share = within(card).getByRole('checkbox', { name: 'Share my decision with Ravi' });
    expect(share).not.toBeChecked();
    expect(
      within(card).getByText(
        'Ravi sees only whether you’re still waiting, bought it or skipped it, nothing else.',
      ),
    ).toBeInTheDocument();
    expect(within(card).queryByText(/^Ravi sees:/)).not.toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(share);
    expect(await within(card).findByText('Ravi sees: Still waiting')).toBeInTheDocument();
    expect(
      within(card).getByRole('checkbox', { name: 'Share my decision with Ravi' }),
    ).toBeChecked();
    expect(await screen.findByText('Your decision is shared')).toBeInTheDocument();

    // Turning it off with a stale version: explained, and the item is reloaded.
    const before = reads;
    await user.click(within(card).getByRole('checkbox', { name: 'Share my decision with Ravi' }));
    expect(
      await within(card).findByText(
        'This item changed somewhere else. We’ve reloaded it; try again.',
      ),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(reads).toBeGreaterThan(before);
    });
    expect(writes).toEqual([
      { version: 3, share_decision: true },
      { version: 4, share_decision: false },
    ]);
    await waitFor(() => {
      expect(
        within(card).getByRole('checkbox', { name: 'Share my decision with Ravi' }),
      ).toBeChecked();
    });
  });

  it('asks a friend and shares the decision only when “Also share my decision” is ticked', async () => {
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
          buddy: buddy({ share_decision: true, shared_decision: 'waiting' }),
        });
        return HttpResponse.json(envelope(item));
      }),
    );
    const { user, card } = await openItem();
    await user.selectOptions(await within(card).findByLabelText('Friend'), 'Ravi (@ravi)');
    const also = within(card).getByRole('checkbox', { name: 'Also share my decision' });
    expect(also).not.toBeChecked();
    expect(
      within(card).getByText(
        'Your friend sees only “still waiting”, “bought” or “skipped”, nothing else. You can change this later.',
      ),
    ).toBeInTheDocument();
    await user.click(also);
    await user.click(within(card).getByRole('button', { name: 'Ask for their opinion' }));
    expect(
      await within(card).findByText('You asked Ravi. Waiting for their answer.'),
    ).toBeInTheDocument();
    expect(asks).toEqual([{ version: 3, buddy_user_id: FRIEND_RAVI, share_decision: true }]);
    expect(within(card).getByText('Ravi sees: Still waiting')).toBeInTheDocument();
  });

  it.each([
    ['named', 'Ravi', 'You asked Ravi. Waiting for their answer.'],
    ['deleted', undefined, 'You asked Deleted member. Waiting for their answer.'],
    ['montra_user', undefined, 'You asked Montra member. Waiting for their answer.'],
  ] as const)('names a %s buddy by party kind', async (kind, name, text) => {
    server.use(
      http.get(ITEM_URL, () =>
        HttpResponse.json(
          envelope(
            makeItemDetail({
              buddy: buddy({ party_kind: kind, display_name: name }),
            }),
          ),
        ),
      ),
    );
    const { card } = await openItem();
    expect(within(card).getByText(text)).toBeInTheDocument();
    expect(within(card).queryByText(/Your friend/)).not.toBeInTheDocument();
    // Nobody is left to share the decision with once the account is gone.
    const toggle = within(card).queryByRole('checkbox', { name: /^Share my decision with/ });
    const gone = within(card).queryByText(
      'This person deleted their Montra account, so your decision isn’t shared with anyone.',
    );
    if (kind === 'deleted') {
      expect(toggle).not.toBeInTheDocument();
      expect(gone).toBeInTheDocument();
    } else {
      expect(toggle).toBeInTheDocument();
      expect(gone).not.toBeInTheDocument();
    }
  });

  it('explains a refused share once the buddy deleted their account', async () => {
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(makeItemDetail({ buddy: buddy() })))),
      http.put(`${ITEM_URL}/buddy/share-decision`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ message: 'x', code: 'buddy_account_deleted' }],
          }),
          { status: 422 },
        ),
      ),
    );
    const { user, card } = await openItem();
    await user.click(within(card).getByRole('checkbox', { name: 'Share my decision with Ravi' }));
    expect(
      await within(card).findByText(
        'This person deleted their Montra account, so there is nobody to share your decision with.',
      ),
    ).toBeInTheDocument();
  });
});

describe('The buddy’s view', () => {
  it('shows the owner’s decision only while they share it', async () => {
    let request = makeBuddyRequest({ decision: 'bought' });
    server.use(
      http.get(`${API}/think-twice/buddy-requests/${BUDDY_REQUEST}`, () =>
        HttpResponse.json(envelope(request)),
      ),
    );
    const first = renderRoute(`/think-twice/buddy/${BUDDY_REQUEST}`, { user: signedIn() });
    await findPageHeading('Meera wants your opinion');
    const item = screen.getByRole('region', { name: 'Standing desk' });
    expect(within(item).getByText('Their decision: Bought')).toBeInTheDocument();
    await expectNoAxeViolations(first.container);
    first.unmount();

    // Not shared (any more): nothing about a decision at all.
    request = makeBuddyRequest();
    renderRoute(`/think-twice/buddy/${BUDDY_REQUEST}`, { user: signedIn() });
    await findPageHeading('Meera wants your opinion');
    expect(screen.queryByText(/Their decision/)).not.toBeInTheDocument();
    expect(screen.queryByText(/Still waiting|Skipped/)).not.toBeInTheDocument();
  });

  it('names the person who asked by party kind, in the inbox and on the question', async () => {
    server.use(
      http.get(`${API}/think-twice/buddy-requests`, () =>
        HttpResponse.json(
          envelope([
            makeBuddyRequest({ decision: 'skipped' }),
            makeBuddyRequest({
              id: 'b2b2b2b2-0000-4000-8000-000000000002',
              owner_party_kind: 'deleted',
              owner_display_name: undefined,
              item: { name: 'Bike helmet', price: makeBuddyRequest().item.price },
            }),
            makeBuddyRequest({
              id: 'b2b2b2b2-0000-4000-8000-000000000003',
              owner_party_kind: 'montra_user',
              owner_display_name: undefined,
              item: { name: 'Tent', price: makeBuddyRequest().item.price },
            }),
          ]),
        ),
      ),
      http.get(`${API}/think-twice/buddy-requests/b2b2b2b2-0000-4000-8000-000000000002`, () =>
        HttpResponse.json(
          envelope(
            makeBuddyRequest({
              id: 'b2b2b2b2-0000-4000-8000-000000000002',
              owner_party_kind: 'deleted',
              owner_display_name: undefined,
            }),
          ),
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/think-twice/buddy', { user: signedIn() });
    await findPageHeading('Asked for my opinion');
    expect(await screen.findByText('Meera asks:')).toBeInTheDocument();
    expect(screen.getByText('Deleted member asks:')).toBeInTheDocument();
    expect(screen.getByText('Montra member asks:')).toBeInTheDocument();
    expect(screen.getAllByText(/^Their decision:/)).toHaveLength(1);
    expect(screen.getByText('Their decision: Skipped')).toBeInTheDocument();

    await user.click(screen.getByRole('link', { name: 'Bike helmet' }));
    await findPageHeading('Deleted member wants your opinion');
  });
});
