import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser, meta } from '@/tests/fixtures';
import { makeTransaction, money } from '@/tests/financeFixtures';
import {
  EVENT_NEHA,
  GIFT_WEDDING,
  makeEvent,
  makeEventDetail,
  makeFamily,
  makeGift,
  makeRegister,
  makeSuggestion,
} from '@/tests/giftRegisterFixtures';
import type { Gift } from '@/features/gift-register/types';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function registerHandlers() {
  return [
    http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
    http.get(`${API}/gift-register/registers`, () => HttpResponse.json(envelope([]))),
  ];
}

const TX_SHAGUN = '77777777-7777-4777-8777-7777777777a1';
const TX_VOIDED = '77777777-7777-4777-8777-7777777777a2';
const TX_LINKED = '77777777-7777-4777-8777-7777777777a3';

/** The gift given at Neha’s wedding, as the event page lists it. */
function givenGift(overrides: Partial<Gift> = {}): Gift {
  return makeGift({
    direction: 'given',
    amount: money('2301.00'),
    gift_date: '2026-12-12',
    event: {
      id: EVENT_NEHA,
      title: 'Neha’s wedding',
      event_type: 'wedding',
      event_date: '2026-12-12',
      side: 'theirs',
    },
    ...overrides,
  });
}

/** The event page with these gifts (voided ones are listed; totals leave them out). */
function eventWith(gifts: () => Gift[]) {
  return http.get(`${API}/gift-register/events/${EVENT_NEHA}`, () =>
    HttpResponse.json(
      envelope(makeEventDetail({ ...makeEvent({ given_count: 1 }), gifts: gifts() })),
    ),
  );
}

describe('GiftEventPage', () => {
  it('shows the reciprocity card as a record (never owe, due or debt) and why the suggestion', async () => {
    server.use(
      ...registerHandlers(),
      http.get(`${API}/gift-register/events/${EVENT_NEHA}`, () =>
        HttpResponse.json(envelope(makeEventDetail())),
      ),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    await findPageHeading('Neha’s wedding');
    const card = await screen.findByTestId('reciprocity-card');
    expect(within(card).getByText('This is a record, not money owed.')).toBeInTheDocument();
    expect(within(card).getByText('Housewarming')).toBeInTheDocument();
    expect(within(card).getAllByText('estimated').length).toBeGreaterThan(0);
    expect(card.textContent).not.toMatch(/\b(owe|due|debt)\b/i);

    // Why this number: every step of the calculation.
    const why = screen.getByRole('button', { name: 'Why this number' });
    expect(why).toHaveAttribute('aria-expanded', 'false');
    await user.click(why);
    const steps = screen.getByRole('list', { name: 'Why this number' });
    expect(within(steps).getAllByRole('listitem')).toHaveLength(4);
    expect(within(steps).getByText(/They last gave ₹2,101.00 at Our wedding/)).toBeInTheDocument();
    expect(within(steps).getByText('Suggested: ₹2,301.00')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('pre-fills Mark given with the planned amount and sends it idempotently', async () => {
    const posts: { body: unknown; key: string | null }[] = [];
    server.use(
      ...registerHandlers(),
      http.get(`${API}/gift-register/events/${EVENT_NEHA}`, () =>
        HttpResponse.json(envelope(makeEventDetail())),
      ),
      http.post(`${API}/gift-register/events/${EVENT_NEHA}/mark-given`, async ({ request }) => {
        posts.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        return HttpResponse.json(
          envelope(
            makeEventDetail({
              ...makeEvent({ given_count: 1, version: 4 }),
              gifts: [
                makeGift({
                  direction: 'given',
                  amount: { amount: '2301.00', amount_minor: 230100, currency: 'INR' },
                }),
              ],
            }),
          ),
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    await findPageHeading('Neha’s wedding');
    await user.click(screen.getByRole('button', { name: 'Mark given' }));
    const dialog = await screen.findByRole('dialog', { name: 'Mark given' });
    expect(within(dialog).getByLabelText(/^Amount given/)).toHaveValue('2301.00');
    await user.click(within(dialog).getByRole('button', { name: 'Save as given' }));
    await waitFor(() => {
      expect(posts).toHaveLength(1);
    });
    expect(posts[0]?.body).toEqual({ version: 3, amount: '2301.00', currency: 'INR' });
    expect(posts[0]?.key).toMatch(/^web-/);
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Mark given' })).not.toBeInTheDocument();
    });
  });

  it('links an existing expense when marking given: only eligible transactions are offered', async () => {
    const posts: unknown[] = [];
    const txQueries: URLSearchParams[] = [];
    const giftQueries: URLSearchParams[] = [];
    const shagun = makeTransaction({
      id: TX_SHAGUN,
      description: 'Shagun for Neha',
      merchant: undefined,
      amount: money('2301.00'),
    });
    server.use(
      ...registerHandlers(),
      http.get(`${API}/gift-register/events/${EVENT_NEHA}`, () =>
        HttpResponse.json(envelope(makeEventDetail())),
      ),
      // Your gifts that count, with the transactions they already link.
      http.get(`${API}/gift-register/gifts`, ({ request }) => {
        giftQueries.push(new URL(request.url).searchParams);
        return HttpResponse.json({
          data: [givenGift({ linked_transaction_id: TX_LINKED })],
          meta: meta(),
        });
      }),
      http.get(`${API}/transactions`, ({ request }) => {
        txQueries.push(new URL(request.url).searchParams);
        return HttpResponse.json({
          data: [
            shagun,
            makeTransaction({
              id: TX_VOIDED,
              description: 'Voided payment',
              merchant: undefined,
              status: 'voided',
            }),
            makeTransaction({ id: TX_LINKED, description: 'Already linked', merchant: undefined }),
          ],
          meta: meta(),
        });
      }),
      http.get(`${API}/transactions/${TX_SHAGUN}`, () => HttpResponse.json(envelope(shagun))),
      http.post(`${API}/gift-register/events/${EVENT_NEHA}/mark-given`, async ({ request }) => {
        posts.push(await request.json());
        return HttpResponse.json(envelope(makeEventDetail({ gifts: [givenGift()] })));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    await findPageHeading('Neha’s wedding');
    await user.click(screen.getByRole('button', { name: 'Mark given' }));
    const dialog = await screen.findByRole('dialog', { name: 'Mark given' });
    await user.click(
      within(dialog).getByRole('radio', { name: /Link an expense I already recorded/ }),
    );
    // Nothing picked yet.
    await user.click(within(dialog).getByRole('button', { name: 'Save as given' }));
    expect(await within(dialog).findByText('Choose a transaction to link.')).toBeInTheDocument();
    expect(posts).toEqual([]);

    await user.click(within(dialog).getByRole('button', { name: 'Choose a transaction' }));
    const picker = await screen.findByRole('dialog', { name: 'Link an expense' });
    expect(await within(picker).findByRole('radio', { name: /Shagun for Neha/ })).toBeVisible();
    await waitFor(() => {
      expect(
        within(picker).queryByRole('radio', { name: /Already linked/ }),
      ).not.toBeInTheDocument();
    });
    expect(within(picker).queryByRole('radio', { name: /Voided payment/ })).not.toBeInTheDocument();
    expect(txQueries[0]?.get('type')).toBe('expense');
    expect(txQueries[0]?.get('currency')).toBe('INR');
    expect(giftQueries[0]?.get('status')).toBe('active');
    expect(giftQueries[0]?.get('direction')).toBe('given');

    await user.click(within(picker).getByRole('radio', { name: /Shagun for Neha/ }));
    await user.click(within(picker).getByRole('button', { name: 'Link this transaction' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Link an expense' })).not.toBeInTheDocument();
    });
    expect(within(dialog).getByText('Shagun for Neha')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Save as given' }));
    await waitFor(() => {
      expect(posts).toHaveLength(1);
    });
    expect(posts[0]).toEqual({
      version: 3,
      amount: '2301.00',
      currency: 'INR',
      link_transaction_id: TX_SHAGUN,
    });
  });

  it('edits a gift; a stale edit reloads the latest version and saves again', async () => {
    let gift = givenGift({ version: 1 });
    const patches: unknown[] = [];
    server.use(
      ...registerHandlers(),
      eventWith(() => [gift]),
      http.get(`${API}/gift-register/events`, () =>
        HttpResponse.json({ data: [makeEvent()], meta: meta() }),
      ),
      http.patch(`${API}/gift-register/gifts/${GIFT_WEDDING}`, async ({ request }) => {
        const body = (await request.json()) as { version: number };
        patches.push(body);
        if (body.version !== gift.version) {
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        gift = { ...gift, version: gift.version + 1, note: 'From both of us' };
        return HttpResponse.json(envelope(gift));
      }),
      http.get(`${API}/gift-register/gifts/${GIFT_WEDDING}`, () =>
        HttpResponse.json(envelope(gift)),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    await findPageHeading('Neha’s wedding');
    await user.click(
      await screen.findByRole('button', { name: 'Edit: Given to Sharma family, ₹2,301.00' }),
    );
    let dialog = await screen.findByRole('dialog', { name: 'Edit gift' });
    expect(within(dialog).getByLabelText(/^Amount/)).toHaveValue('2301.00');
    // Meanwhile the co-editor changed the amount.
    gift = { ...gift, version: 2, amount: money('2501.00') };
    await user.type(within(dialog).getByLabelText(/^Note/), 'From both of us');
    await user.click(within(dialog).getByRole('button', { name: 'Save changes' }));

    expect(await within(dialog).findByText('This gift changed somewhere else')).toBeInTheDocument();
    expect(within(dialog).getByLabelText(/^Amount/)).toHaveValue('2501.00');
    expect(within(dialog).getByLabelText(/^Note/)).toHaveValue('');
    expect(patches[0]).toEqual({ version: 1, note: 'From both of us' });

    dialog = screen.getByRole('dialog', { name: 'Edit gift' });
    await user.type(within(dialog).getByLabelText(/^Note/), 'From both of us');
    await user.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Edit gift' })).not.toBeInTheDocument();
    });
    expect(patches[1]).toEqual({ version: 2, note: 'From both of us' });
    expect(await screen.findByText('Gift saved')).toBeInTheDocument();
  });

  it('moves a gift to a newly typed family: the card is created once, then the gift patched', async () => {
    const gift = givenGift({ version: 1 });
    const familyPosts: { body: unknown; key: string | null }[] = [];
    const patches: unknown[] = [];
    const NEW_FAMILY = 'e2e2e2e2-0000-4000-8000-0000000000ff';
    server.use(
      ...registerHandlers(),
      eventWith(() => [gift]),
      http.get(`${API}/gift-register/events`, () =>
        HttpResponse.json({ data: [makeEvent()], meta: meta() }),
      ),
      // No active card has that name yet.
      http.get(`${API}/gift-register/families`, () => HttpResponse.json(envelope([]))),
      http.post(`${API}/gift-register/families`, async ({ request }) => {
        familyPosts.push({
          body: await request.json(),
          key: request.headers.get('Idempotency-Key'),
        });
        return HttpResponse.json(
          envelope({
            ...makeFamily({ id: NEW_FAMILY, name: 'Gupta parivar' }),
            can_delete: true,
            events: [],
            reciprocity: makeEventDetail().reciprocity,
          }),
          { status: 201 },
        );
      }),
      http.patch(`${API}/gift-register/gifts/${GIFT_WEDDING}`, async ({ request }) => {
        patches.push(await request.json());
        return HttpResponse.json(envelope({ ...gift, version: 2 }));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    await user.click(
      await screen.findByRole('button', { name: 'Edit: Given to Sharma family, ₹2,301.00' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Edit gift' });
    const family = within(dialog).getByRole('combobox', { name: /^Given to/ });
    await user.clear(family);
    await user.type(family, 'Gupta parivar');
    await user.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await waitFor(() => {
      expect(patches).toHaveLength(1);
    });
    expect(familyPosts).toHaveLength(1);
    expect(familyPosts[0]?.body).toEqual({ name: 'Gupta parivar', register_id: gift.register_id });
    expect(familyPosts[0]?.key).toMatch(/^web-/);
    expect(patches[0]).toEqual({ version: 1, family_id: NEW_FAMILY });
  });

  it('voids a gift with a reason (kept, marked voided) and restores it', async () => {
    let gift = givenGift({ version: 1 });
    const voids: unknown[] = [];
    const restores: unknown[] = [];
    server.use(
      ...registerHandlers(),
      eventWith(() => [gift]),
      http.post(`${API}/gift-register/gifts/${GIFT_WEDDING}/void`, async ({ request }) => {
        voids.push(await request.json());
        gift = {
          ...gift,
          version: 2,
          voided: true,
          voided_at: '2026-11-18T09:00:00Z',
          voided_by: { kind: 'you' },
          void_reason: 'Entered twice',
        };
        return HttpResponse.json(envelope(gift));
      }),
      http.post(`${API}/gift-register/gifts/${GIFT_WEDDING}/restore`, async ({ request }) => {
        restores.push(await request.json());
        gift = givenGift({ version: 3 });
        return HttpResponse.json(envelope(gift));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    await findPageHeading('Neha’s wedding');
    const name = 'Given to Sharma family, ₹2,301.00';
    await user.click(await screen.findByRole('button', { name: `Void: ${name}` }));
    const dialog = await screen.findByRole('dialog', { name: 'Void this gift?' });
    expect(within(dialog).getByText(/stays in the history/)).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText(/^Reason/), 'Entered twice');
    await user.click(within(dialog).getByRole('button', { name: 'Void gift' }));
    await waitFor(() => {
      expect(voids).toEqual([{ version: 1, reason: 'Entered twice' }]);
    });
    expect(await screen.findByText('Gift voided. It stays in the history.')).toBeInTheDocument();
    // Still listed, marked voided with its reason, and counted nowhere.
    const restore = await screen.findByRole('button', { name: `Restore: ${name}` });
    expect(screen.getByText('Voided')).toBeInTheDocument();
    expect(screen.getByText('Reason: Entered twice')).toBeInTheDocument();
    expect(screen.getByText(/^Voided by you on/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: `Edit: ${name}` })).not.toBeInTheDocument();
    await waitFor(() => {
      expect(restore).toHaveFocus();
    });
    await expectNoAxeViolations(container);

    await user.click(restore);
    await waitFor(() => {
      expect(restores).toEqual([{ version: 2 }]);
    });
    expect(await screen.findByText('Gift restored. It counts again.')).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: `Edit: ${name}` })).toBeInTheDocument();
    expect(screen.queryByText('Voided')).not.toBeInTheDocument();
  });

  it('explains why a voided gift cannot be restored (its transaction is linked again)', async () => {
    const gift = givenGift({
      voided: true,
      voided_at: '2026-11-18T09:00:00Z',
      voided_by: { kind: 'co_editor', display_name: 'Ravi' },
      version: 2,
    });
    server.use(
      ...registerHandlers(),
      eventWith(() => [gift]),
      http.post(`${API}/gift-register/gifts/${GIFT_WEDDING}/restore`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [{ code: 'transaction_already_linked', message: 'Linked.' }],
          }),
          { status: 409 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    expect(await screen.findByText(/^Voided by Ravi on/)).toBeInTheDocument();
    await user.click(
      screen.getByRole('button', { name: 'Restore: Given to Sharma family, ₹2,301.00' }),
    );
    expect(
      await screen.findByText('This transaction is already linked to another gift.'),
    ).toBeInTheDocument();
  });

  it('gives an event its own rule, shows its working, and goes back to the register’s rule', async () => {
    let detail = makeEventDetail();
    const patches: Record<string, unknown>[] = [];
    server.use(
      ...registerHandlers(),
      http.get(`${API}/gift-register/events/${EVENT_NEHA}`, () =>
        HttpResponse.json(envelope(detail)),
      ),
      http.patch(`${API}/gift-register/events/${EVENT_NEHA}`, async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        patches.push(body);
        const own = body.rule_override as typeof detail.rule_override;
        detail = makeEventDetail({
          ...makeEvent({ version: detail.version + 1 }),
          ...(own ? { rule_override: own } : {}),
          suggestion: makeSuggestion(
            own
              ? {
                  rule: own,
                  rule_source: 'event',
                  basis: 'average',
                  steps: [
                    {
                      code: 'average',
                      text: 'Average',
                      count: 2,
                      sum: money('3202.00'),
                      amount: money('1601.00'),
                    },
                    { code: 'result', text: 'Suggested', amount: money('1601.00') },
                  ],
                  amount: money('1601.00'),
                }
              : {},
          ),
        });
        return HttpResponse.json(envelope(detail));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    await findPageHeading('Neha’s wedding');
    expect(
      screen.getByText('Your rule: What they last gave + 10 %, with shagun rounding'),
    ).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Edit' }));
    let dialog = await screen.findByRole('dialog', { name: 'Edit event' });
    expect(within(dialog).getByRole('radio', { name: /Use my register’s rule/ })).toBeChecked();
    await user.click(
      within(dialog).getByRole('radio', { name: /Use a different rule for this event/ }),
    );
    // It starts from the register's rule.
    expect(
      within(dialog).getByRole('radio', { name: /What they last gave \+ a percentage/ }),
    ).toBeChecked();
    expect(within(dialog).getByLabelText(/^Percentage to add/)).toHaveValue('10');
    await user.click(within(dialog).getByRole('radio', { name: /Average of what they gave/ }));
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(patches).toHaveLength(1);
    });
    expect(patches[0]?.rule_override).toEqual({
      kind: 'average',
      percent: 0,
      shagun_rounding: true,
    });
    expect(patches[0]?.clear).toEqual(['notes']);
    expect(
      await screen.findByText('This event’s rule: Average of what they gave, with shagun rounding'),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Why this number' }));
    const steps = screen.getByRole('list', { name: 'Why this number' });
    expect(within(steps).getByText('Suggested: ₹1,601.00')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Edit' }));
    dialog = await screen.findByRole('dialog', { name: 'Edit event' });
    expect(
      within(dialog).getByRole('radio', { name: /Use a different rule for this event/ }),
    ).toBeChecked();
    await user.click(within(dialog).getByRole('radio', { name: /Use my register’s rule/ }));
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(patches).toHaveLength(2);
    });
    expect(patches[1]?.rule_override).toBeUndefined();
    expect(patches[1]?.clear).toEqual(['notes', 'rule_override']);
  });

  it('reloads the event when an edit is stale', async () => {
    let detail = makeEventDetail();
    const patches: { version: number; title: string }[] = [];
    server.use(
      ...registerHandlers(),
      http.get(`${API}/gift-register/events/${EVENT_NEHA}`, () =>
        HttpResponse.json(envelope(detail)),
      ),
      http.patch(`${API}/gift-register/events/${EVENT_NEHA}`, async ({ request }) => {
        const body = (await request.json()) as { version: number; title: string };
        patches.push(body);
        if (body.version !== detail.version) {
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        detail = makeEventDetail({
          ...makeEvent({ version: detail.version + 1, title: body.title }),
        });
        return HttpResponse.json(envelope(detail));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    await findPageHeading('Neha’s wedding');
    await user.click(screen.getByRole('button', { name: 'Edit' }));
    const dialog = await screen.findByRole('dialog', { name: 'Edit event' });
    // Renamed elsewhere meanwhile.
    detail = makeEventDetail({ ...makeEvent({ version: 4, title: 'Neha and Arjun’s wedding' }) });
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(
      await within(dialog).findByText('This event changed somewhere else'),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText(/^Name of the event/)).toHaveValue(
      'Neha and Arjun’s wedding',
    );
    expect(patches[0]?.version).toBe(3);
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(patches[1]?.version).toBe(4);
    });
  });

  it('shows a condolence quietly with suggestions off', async () => {
    server.use(
      ...registerHandlers(),
      http.get(`${API}/gift-register/events/${EVENT_NEHA}`, () =>
        HttpResponse.json(
          envelope(
            makeEventDetail({
              ...makeEvent({
                event_type: 'condolence',
                quiet: true,
                suggestions_enabled: false,
                title: 'Prayer meet',
              }),
              suggestion: makeSuggestion({
                available: false,
                amount: undefined,
                reason_code: 'suggestions_off',
                steps: [],
              }),
            }),
          ),
        ),
      ),
    );
    renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    await findPageHeading('Prayer meet');
    expect(screen.getByText(/A condolence: shown quietly/)).toBeInTheDocument();
    expect(screen.getByText('Suggestions are off for this event.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Why this number' })).not.toBeInTheDocument();
  });

  it('answers not found for an event outside your registers', async () => {
    server.use(
      ...registerHandlers(),
      http.get(`${API}/gift-register/events/${EVENT_NEHA}`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/gifts/events/${EVENT_NEHA}`, { user: signedIn() });
    expect(await screen.findByText('This event was not found')).toBeInTheDocument();
  });
});
