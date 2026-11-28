import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser, meta } from '@/tests/fixtures';
import { makeIncome, money } from '@/tests/financeFixtures';
import {
  FAMILY_SHARMA,
  makeEvent,
  makeEventDetail,
  makeFamily,
  makeGift,
  makeRegister,
} from '@/tests/giftRegisterFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const NEW_EVENT = 'e3e3e3e3-0000-4000-8000-0000000000ee';
const TX_INCOME = '77777777-7777-4777-8777-7777777777b1';
const TX_OTHER_LINKED = '77777777-7777-4777-8777-7777777777b2';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

/** The register, its events, the family autocomplete and the family card opened after saving. */
function baseHandlers() {
  return [
    http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
    http.get(`${API}/gift-register/events`, () =>
      HttpResponse.json({ data: [makeEvent()], meta: meta() }),
    ),
    http.get(`${API}/gift-register/families`, ({ request }) => {
      const q = (new URL(request.url).searchParams.get('q') ?? '').toLowerCase();
      return HttpResponse.json(
        envelope([makeFamily()].filter((f) => f.name.toLowerCase().includes(q))),
      );
    }),
    http.get(`${API}/gift-register/families/:id`, () =>
      HttpResponse.json(
        envelope({
          ...makeFamily(),
          can_delete: false,
          events: [],
          reciprocity: makeEventDetail().reciprocity,
        }),
      ),
    ),
  ];
}

describe('GiftAddPage', () => {
  it('creates an event inline (idempotently) and picks it for the gift', async () => {
    const eventPosts: { body: unknown; key: string | null }[] = [];
    const giftPosts: unknown[] = [];
    server.use(
      ...baseHandlers(),
      http.post(`${API}/gift-register/events`, async ({ request }) => {
        eventPosts.push({
          body: await request.json(),
          key: request.headers.get('Idempotency-Key'),
        });
        return HttpResponse.json(
          envelope(
            makeEventDetail({
              ...makeEvent({
                id: NEW_EVENT,
                title: 'Diwali at the Sharmas',
                event_type: 'festival',
                event_date: '2026-11-01',
              }),
            }),
          ),
          { status: 201 },
        );
      }),
      http.post(`${API}/gift-register/gifts`, async ({ request }) => {
        giftPosts.push(await request.json());
        return HttpResponse.json(envelope(makeGift({ direction: 'given' })), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    const { container, router } = renderRoute('/gifts/new', { user: signedIn() });
    await findPageHeading('Record a gift');
    await user.type(await screen.findByRole('combobox', { name: /^Given to/ }), 'Sharm');
    await user.click(await screen.findByRole('option', { name: /Sharma family/ }));

    const toggle = screen.getByRole('button', { name: 'New event' });
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await user.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    const panel = screen.getByRole('group', { name: 'New event' });
    const title = within(panel).getByLabelText(/^Name of the event/);
    await waitFor(() => {
      expect(title).toHaveFocus();
    });
    await expectNoAxeViolations(container);
    // Their event by default for a gift given, hosted by the gift's family.
    expect(within(panel).getByLabelText(/^Whose event is it/)).toHaveValue('theirs');
    expect(within(panel).getByRole('combobox', { name: /^Host family/ })).toHaveValue(
      'Sharma family',
    );
    // Enter in its fields creates the event, never the gift.
    await user.keyboard('{Enter}');
    expect(await within(panel).findByText('Name the event.')).toBeInTheDocument();
    expect(giftPosts).toEqual([]);

    await user.type(title, 'Diwali at the Sharmas');
    await user.selectOptions(within(panel).getByLabelText(/^Event type/), 'Festival');
    const date = within(panel).getByLabelText(/^Event date/);
    await user.clear(date);
    await user.type(date, '2026-11-01');
    await user.click(within(panel).getByRole('button', { name: 'Create event' }));
    await waitFor(() => {
      expect(eventPosts).toHaveLength(1);
    });
    expect(eventPosts[0]?.body).toEqual({
      title: 'Diwali at the Sharmas',
      event_type: 'festival',
      event_date: '2026-11-01',
      side: 'theirs',
      host_family_id: FAMILY_SHARMA,
    });
    expect(eventPosts[0]?.key).toMatch(/^web-/);
    // Picked for the gift (and focused), the panel closed.
    const eventSelect = await screen.findByLabelText(/^Event/, { selector: 'select' });
    await waitFor(() => {
      expect(eventSelect).toHaveValue(NEW_EVENT);
    });
    expect(eventSelect).toHaveFocus();
    expect(screen.queryByRole('group', { name: 'New event' })).not.toBeInTheDocument();

    await user.type(screen.getByLabelText(/^Amount/), '1101');
    await user.click(screen.getByRole('button', { name: 'Save gift' }));
    await waitFor(() => {
      expect(giftPosts).toHaveLength(1);
    });
    expect(giftPosts[0]).toEqual({
      direction: 'given',
      kind: 'cash',
      family_id: FAMILY_SHARMA,
      event_id: NEW_EVENT,
      amount: '1101.00',
      currency: 'INR',
    });
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/gifts/families/${FAMILY_SHARMA}`);
    });
  });

  it('links an existing income to a gift received: incomes in the gift’s currency only', async () => {
    const txQueries: URLSearchParams[] = [];
    const giftQueries: URLSearchParams[] = [];
    const giftPosts: unknown[] = [];
    const income = makeIncome({
      id: TX_INCOME,
      description: 'Cash from Verma ji',
      amount: money('501.00'),
    });
    server.use(
      ...baseHandlers(),
      http.get(`${API}/gift-register/gifts`, ({ request }) => {
        giftQueries.push(new URL(request.url).searchParams);
        return HttpResponse.json({
          data: [makeGift({ linked_transaction_id: TX_OTHER_LINKED })],
          meta: meta(),
        });
      }),
      http.get(`${API}/transactions`, ({ request }) => {
        txQueries.push(new URL(request.url).searchParams);
        return HttpResponse.json({
          data: [
            income,
            makeIncome({ id: TX_OTHER_LINKED, description: 'Linked to another gift' }),
          ],
          meta: meta(),
        });
      }),
      http.get(`${API}/transactions/${TX_INCOME}`, () => HttpResponse.json(envelope(income))),
      http.post(`${API}/gift-register/gifts`, async ({ request }) => {
        giftPosts.push(await request.json());
        return HttpResponse.json(envelope(makeGift()), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute('/gifts/new', { user: signedIn() });
    await findPageHeading('Record a gift');
    await user.click(await screen.findByRole('radio', { name: 'I received' }));
    await user.type(screen.getByRole('combobox', { name: /^Received from/ }), 'Verma ji');
    await user.type(screen.getByLabelText(/^Amount/), '501');
    expect(screen.getByRole('group', { name: 'Deposit' })).toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: /Link an income I already recorded/ }));
    await user.click(screen.getByRole('button', { name: 'Choose a transaction' }));
    const picker = await screen.findByRole('dialog', { name: 'Link an income' });
    expect(within(picker).getByText(/Your incomes in INR/)).toBeInTheDocument();
    expect(await within(picker).findByRole('radio', { name: /Cash from Verma ji/ })).toBeVisible();
    await waitFor(() => {
      expect(
        within(picker).queryByRole('radio', { name: /Linked to another gift/ }),
      ).not.toBeInTheDocument();
    });
    expect(txQueries[0]?.get('type')).toBe('income');
    expect(txQueries[0]?.get('currency')).toBe('INR');
    expect(giftQueries[0]?.get('direction')).toBe('received');
    expect(giftQueries[0]?.get('status')).toBe('active');
    await user.click(within(picker).getByRole('radio', { name: /Cash from Verma ji/ }));
    await user.click(within(picker).getByRole('button', { name: 'Link this transaction' }));
    expect(await screen.findByText('Cash from Verma ji')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Save gift' }));
    await waitFor(() => {
      expect(giftPosts).toHaveLength(1);
    });
    expect(giftPosts[0]).toEqual({
      direction: 'received',
      kind: 'cash',
      family_name: 'Verma ji',
      amount: '501.00',
      currency: 'INR',
      link_transaction_id: TX_INCOME,
    });
  });

  it('asks for the transaction or the account the chosen payment needs', async () => {
    const giftPosts: unknown[] = [];
    server.use(
      ...baseHandlers(),
      http.get(`${API}/gift-register/gifts`, () => HttpResponse.json({ data: [], meta: meta() })),
      http.post(`${API}/gift-register/gifts`, async ({ request }) => {
        giftPosts.push(await request.json());
        return HttpResponse.json(envelope(makeGift()), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute('/gifts/new', { user: signedIn() });
    await findPageHeading('Record a gift');
    await user.type(await screen.findByRole('combobox', { name: /^Given to/ }), 'Kapoor parivar');
    await user.type(screen.getByLabelText(/^Amount/), '1101');
    await user.click(screen.getByRole('radio', { name: /Record a new payment/ }));
    await user.click(screen.getByRole('button', { name: 'Save gift' }));
    expect(await screen.findByText('Choose an account.')).toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: /Link an expense I already recorded/ }));
    await user.click(screen.getByRole('button', { name: 'Save gift' }));
    expect(await screen.findByText('Choose a transaction to link.')).toBeInTheDocument();
    expect(giftPosts).toEqual([]);
    // Not recording the money needs neither.
    await user.click(screen.getByRole('radio', { name: /Don’t record it/ }));
    await user.click(screen.getByRole('button', { name: 'Save gift' }));
    await waitFor(() => {
      expect(giftPosts).toEqual([
        {
          direction: 'given',
          kind: 'cash',
          family_name: 'Kapoor parivar',
          amount: '1101.00',
          currency: 'INR',
        },
      ]);
    });
  });
});
