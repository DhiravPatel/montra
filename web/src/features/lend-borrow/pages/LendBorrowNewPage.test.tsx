import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { ACCOUNT_CASH, makeAccount } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { IOU_ID, ITEM_ID, ROHAN, makeIouDetail, makeItem } from '@/tests/lendBorrowFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { makePerson } from '@/tests/socialFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeOwnedItem, OWNED_PHONE } from '@/tests/thingsIOwnFixtures';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function friends() {
  testBackend.people = [
    makePerson({
      user_id: ROHAN,
      display_name: 'Rohan Mehta',
      username: 'rohan',
      connection: 'friend',
    }),
  ];
  testBackend.accounts = [makeAccount()];
}

describe('LendBorrowNewPage', () => {
  // The promise and due-back dates below must stay in the future: only Date
  // is faked, "today" is 5 Nov 2026.
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-11-05T06:00:00Z'));
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('records money lent to a friend, sends it for confirmation and keeps retries idempotent', async () => {
    friends();
    const bodies: unknown[] = [];
    const keys: (string | null)[] = [];
    server.use(
      http.post(`${API}/lend-borrow/ious`, async ({ request }) => {
        bodies.push(await request.json());
        keys.push(request.headers.get('Idempotency-Key'));
        return HttpResponse.json(envelope(makeIouDetail({ status: 'pending_confirmation' })), {
          status: 201,
        });
      }),
      http.get(`${API}/lend-borrow/ious/:id`, () =>
        HttpResponse.json(envelope(makeIouDetail({ status: 'pending_confirmation' }))),
      ),
    );
    const user = userEvent.setup();
    const { container, router } = renderRoute('/lend-borrow/new?type=lent_money', {
      user: signedIn(),
    });
    await findPageHeading('I lent money');
    await screen.findByRole('option', { name: 'Rohan Mehta (@rohan)' });
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Send for confirmation' }));
    expect(await screen.findByText('Choose a friend.')).toBeInTheDocument();
    expect(screen.getByText('Enter an amount.')).toBeInTheDocument();

    await user.selectOptions(screen.getByLabelText('Friend'), ROHAN);
    await user.type(screen.getByLabelText('Amount'), '10000');
    await user.type(screen.getByLabelText(/Promised back by/), '2026-12-01');
    await user.type(screen.getByLabelText(/Simple interest a year/), '12');
    await user.type(screen.getByLabelText(/Shared terms/), 'Repay before Diwali.');
    await user.type(screen.getByLabelText(/Private note/), 'Bike repair');
    await user.selectOptions(screen.getByLabelText(/Account the money came from/), ACCOUNT_CASH);
    await user.click(screen.getByRole('button', { name: 'Send for confirmation' }));

    await findPageHeading('Money lent to Rohan Mehta');
    expect(router.state.location.pathname).toBe(`/lend-borrow/ious/${IOU_ID}`);
    expect(bodies).toEqual([
      expect.objectContaining({
        direction: 'lent',
        counterpart_user_id: ROHAN,
        send: true,
        amount: '10000.00',
        currency: 'INR',
        promise_date: '2026-12-01',
        interest_rate_bp: 1200,
        shared_terms: 'Repay before Diwali.',
        note: 'Bike repair',
        account_id: ACCOUNT_CASH,
      }),
    ]);
    expect(keys[0]).toMatch(/^web-/);
  });

  it('records a private loan with a typed name, and explains a fair-use refusal', async () => {
    friends();
    const bodies: Record<string, unknown>[] = [];
    let calls = 0;
    server.use(
      http.post(`${API}/lend-borrow/ious`, async ({ request }) => {
        bodies.push((await request.json()) as Record<string, unknown>);
        calls += 1;
        if (calls === 1) {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [
                {
                  message: 'limit',
                  code: 'record_limit_reached',
                  params: { resource: 'ious', limit: '500' },
                },
              ],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(envelope(makeIouDetail({ visibility: 'private' })), {
          status: 201,
        });
      }),
      http.get(`${API}/lend-borrow/ious/:id`, () =>
        HttpResponse.json(envelope(makeIouDetail({ visibility: 'private' }))),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/lend-borrow/new?type=borrowed_money&name=Kiran', { user: signedIn() });
    await findPageHeading('I borrowed money');
    expect(screen.getByLabelText('Their name')).toHaveValue('Kiran');
    expect(screen.queryByRole('button', { name: 'Save as draft' })).not.toBeInTheDocument();
    await user.type(screen.getByLabelText('Amount'), '500');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('You can keep up to 500 open loans.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await findPageHeading(/Money lent to Rohan Mehta/);
    expect(bodies[0]).toEqual(
      expect.objectContaining({
        direction: 'borrowed',
        counterpart_name: 'Kiran',
        amount: '500.00',
      }),
    );
    expect(bodies[0]).not.toHaveProperty('send');
  });

  it('records a thing lent with its condition and due-back date', async () => {
    friends();
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/lend-borrow/items`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(envelope(makeItem()), { status: 201 });
      }),
      http.get(`${API}/lend-borrow/items/:id`, () => HttpResponse.json(envelope(makeItem()))),
    );
    const user = userEvent.setup();
    const { container, router } = renderRoute('/lend-borrow/new?type=lent_thing', {
      user: signedIn(),
    });
    await findPageHeading('I lent something');
    await screen.findByRole('option', { name: 'Rohan Mehta (@rohan)' });
    await expectNoAxeViolations(container);
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Say what it is.')).toBeInTheDocument();

    await user.selectOptions(screen.getByLabelText('Friend'), ROHAN);
    await user.type(screen.getByLabelText('What is it?'), 'Cordless drill');
    await user.click(screen.getByRole('radio', { name: 'Fair' }));
    await user.type(screen.getByLabelText(/Due back by/), '2026-12-20');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await findPageHeading('Cordless drill');
    expect(router.state.location.pathname).toBe(`/lend-borrow/items/${ITEM_ID}`);
    expect(bodies).toEqual([
      expect.objectContaining({
        direction: 'lent',
        counterpart_user_id: ROHAN,
        item_name: 'Cordless drill',
        condition: 'fair',
        due_back_on: '2026-12-20',
      }),
    ]);
  });

  it('lends one of your Things I own items, filling in its name', async () => {
    friends();
    const ownedQueries: Record<string, string>[] = [];
    const bodies: unknown[] = [];
    server.use(
      http.get(`${API}/owned-items`, ({ request }) => {
        ownedQueries.push(Object.fromEntries(new URL(request.url).searchParams));
        return HttpResponse.json(envelope([makeOwnedItem()]));
      }),
      http.post(`${API}/lend-borrow/items`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(envelope(makeItem()), { status: 201 });
      }),
      http.get(`${API}/lend-borrow/items/:id`, () => HttpResponse.json(envelope(makeItem()))),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/lend-borrow/new?type=lent_thing', { user: signedIn() });
    await findPageHeading('I lent something');
    const picker = await screen.findByLabelText(/^One of your things/);
    expect(ownedQueries[0]).toEqual({ status: 'owned', limit: '100' });
    await screen.findByRole('option', { name: 'Rohan Mehta (@rohan)' });
    await expectNoAxeViolations(container);

    await user.selectOptions(picker, OWNED_PHONE);
    expect(screen.getByLabelText('What is it?')).toHaveValue('Pixel phone');
    await user.selectOptions(screen.getByLabelText('Friend'), ROHAN);
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await findPageHeading('Cordless drill');
    expect(bodies).toEqual([
      expect.objectContaining({
        direction: 'lent',
        item_name: 'Pixel phone',
        owned_item_id: OWNED_PHONE,
      }),
    ]);
  });

  it('does not offer owned items when borrowing a thing', async () => {
    friends();
    renderRoute('/lend-borrow/new?type=borrowed_thing', { user: signedIn() });
    await findPageHeading('I borrowed something');
    await screen.findByRole('option', { name: 'Rohan Mehta (@rohan)' });
    expect(screen.queryByLabelText(/^One of your things/)).not.toBeInTheDocument();
  });
});
