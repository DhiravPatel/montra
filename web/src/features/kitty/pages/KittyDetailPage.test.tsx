import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  CONTRIBUTION_ID,
  HANDOVER_ID,
  KITTY_ID,
  SETTLEMENT_ID,
  asha,
  inr,
  MONEY_GROUP,
  makeKittyDetail,
  memberPermissions,
  memberView,
  meera,
  RAVI,
  ravi,
  serveKitty,
} from '@/tests/kittyFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const PATH = `/groups/${MONEY_GROUP}/kitties/${KITTY_ID}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('KittyDetailPage', () => {
  it('shows cash on hand with its breakdown and the holder’s actions', async () => {
    serveKitty();
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Goa trip');
    expect(screen.getByTestId('cash-on-hand')).toHaveTextContent('₹12,000.00');
    await user.click(screen.getByRole('button', { name: 'How this was worked out' }));
    expect(screen.getByText('Kitty expenses')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Count cash' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Hand over' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Close kitty' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: /Contributions/ })).toHaveAttribute(
      'aria-selected',
      'false',
    );
    await expectNoAxeViolations(container);
  });

  it('lets the asked holder accept holding the kitty', async () => {
    const update = serveKitty(
      memberView({
        state: 'draft',
        holder: { user_id: makeUser().id, name: 'Asha Rao' },
        holder_accepted: false,
        permissions: { ...memberView().permissions, can_accept_holding: true },
      }),
    );
    let body: unknown = null;
    server.use(
      http.post(`${API}/kitties/:id/accept-holding`, async ({ request }) => {
        body = await request.json();
        const next = makeKittyDetail({ state: 'collecting' });
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    expect(await screen.findByText('You’ve been asked to hold this kitty')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Accept holding' }));
    expect(await screen.findByText('You’re holding this kitty')).toBeInTheDocument();
    expect(body).toEqual({ version: 4 });
  });

  it('shows members “waiting for the holder” and hides who has not paid', async () => {
    serveKitty(
      memberView({
        state: 'draft',
        holder_accepted: false,
        start_requested: true,
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    expect(await screen.findByText('Waiting for Meera Rao to accept')).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Members' }));
    expect(await screen.findByRole('table')).toBeInTheDocument();
    expect(screen.queryByText('Not yet paid')).not.toBeInTheDocument();
    // Your own pledge shows; other people's never do.
    const meeraRow = screen.getByRole('row', { name: /Meera Rao/ });
    expect(within(meeraRow).getAllByText('—')).toHaveLength(2);
    expect(screen.getByText('2 of 3 have paid')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('shows the holder who has not paid', async () => {
    serveKitty();
    renderRoute(`${PATH}?tab=members`, { user: signedIn() });
    expect(await screen.findByText('Not yet paid')).toBeInTheDocument();
    const list = screen.getByText('Only the holder and admins see this list.').closest('section');
    expect(list ?? document.body).toHaveTextContent('Ravi Kumar');
    expect(screen.getByRole('columnheader', { name: 'Pledged' })).toBeInTheDocument();
  });

  it('confirms a reported contribution from the To confirm list', async () => {
    const update = serveKitty();
    let confirmed: unknown = null;
    server.use(
      http.post(`${API}/kitties/:id/contributions/:cid/confirm`, async ({ request, params }) => {
        expect(params.cid).toBe(CONTRIBUTION_ID);
        confirmed = await request.json();
        const next = makeKittyDetail({ to_confirm: 0, contributions: [] });
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`${PATH}?tab=contributions`, { user: signedIn() });
    expect(await screen.findByText('To confirm')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Confirm received' }));
    const dialog = await screen.findByRole('dialog', { name: 'Confirm you received it' });
    await expectNoAxeViolations(container);
    await user.click(within(dialog).getByRole('button', { name: 'Confirm received' }));
    expect(await screen.findByText('Contribution confirmed')).toBeInTheDocument();
    expect(confirmed).toEqual({ version: 1 });
  });

  it('reports a payment in another currency with the rate used', async () => {
    serveKitty(memberView({ state: 'active' }));
    let sent: unknown = null;
    let key: string | null = null;
    server.use(
      http.post(`${API}/kitties/:id/contributions`, async ({ request }) => {
        sent = await request.json();
        key = request.headers.get('Idempotency-Key');
        return HttpResponse.json(envelope(memberView()), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Goa trip');
    await user.click(screen.getByRole('button', { name: 'I’ve paid' }));
    const dialog = await screen.findByRole('dialog', { name: 'I’ve paid' });
    await user.click(within(dialog).getByRole('checkbox', { name: 'Paid in another currency' }));
    await user.selectOptions(within(dialog).getByLabelText('Currency paid'), 'USD');
    await user.type(within(dialog).getByLabelText('Amount paid'), '50');
    await user.type(within(dialog).getByLabelText('Rate (INR per 1 USD)'), '83.25');
    await user.click(within(dialog).getByRole('button', { name: 'Report payment' }));
    await waitFor(() => {
      expect(sent).not.toBeNull();
    });
    expect(sent).toMatchObject({
      original_currency: 'USD',
      original_amount: '50.00',
      fx_rate: '83.25',
      method: 'cash',
    });
    expect(sent).not.toHaveProperty('amount');
    expect(key).toMatch(/^web-/);
  });

  it('asks why when a cash count differs and records it as unexplained', async () => {
    serveKitty();
    const bodies: unknown[] = [];
    server.use(
      http.get(`${API}/cash-denominations`, () =>
        HttpResponse.json(
          envelope({ currency: 'INR', denominations: [], exponent: 2, has_defaults: true }),
        ),
      ),
      http.post(`${API}/kitties/:id/cash-counts`, async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        bodies.push(body);
        if (!body.reason) {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [
                {
                  message: 'differs',
                  code: 'kitty_count_differs',
                  params: {
                    expected: '12000.00',
                    counted: '11500.00',
                    difference: '-500.00',
                    currency: 'INR',
                  },
                },
              ],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(envelope(makeKittyDetail()), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Goa trip');
    await user.click(screen.getByRole('button', { name: 'Count cash' }));
    const dialog = await screen.findByRole('dialog', { name: 'Count the cash' });
    await user.click(within(dialog).getByRole('radio', { name: 'As a total' }));
    await user.type(within(dialog).getByLabelText('Total counted'), '11500');
    await user.click(within(dialog).getByRole('button', { name: 'Check count' }));
    expect(
      await within(dialog).findByText('The count differs from cash on hand'),
    ).toBeInTheDocument();
    expect(within(dialog).getByText('-₹500.00')).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Record count' }));
    expect(await screen.findByText('Count recorded')).toBeInTheDocument();
    expect(bodies[1]).toEqual({
      counted: '11500.00',
      reason: 'unexplained',
      treatment: 'holder_absorbs',
    });
  });

  it('answers not found for a kitty the person may not see', async () => {
    serveKitty();
    server.use(
      http.get(`${API}/kitties/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND', message: 'Not found.' }), {
          status: 404,
        }),
      ),
    );
    renderRoute(PATH, { user: signedIn() });
    expect(await screen.findByText('Kitty not found')).toBeInTheDocument();
  });

  it('names the holder in the badge', async () => {
    serveKitty(memberView());
    renderRoute(PATH, { user: signedIn() });
    expect(await screen.findByText(`Held by ${meera().name}`)).toBeInTheDocument();
  });
  it('lets the new holder accept a handover with the amount actually received', async () => {
    const handover = {
      id: HANDOVER_ID,
      from: meera(),
      to: asha(),
      status: 'pending' as const,
      replacement: false,
      expected: inr('12000.00'),
      version: 1,
      created_at: '2026-11-15T09:00:00Z',
    };
    const update = serveKitty(memberView({ pending_handover: handover, handovers: [handover] }));
    let body: unknown = null;
    server.use(
      http.post(`${API}/kitties/:id/handovers/:handoverId/accept`, async ({ request }) => {
        body = await request.json();
        const next = makeKittyDetail();
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    expect(
      await screen.findByText('Meera Rao wants to hand this kitty over to you'),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Accept handover' }));
    const dialog = await screen.findByRole('dialog', { name: 'Take over the kitty' });
    const received = within(dialog).getByLabelText('Amount you received');
    await user.clear(received);
    await user.type(received, '11800');
    await expectNoAxeViolations(container);
    await user.click(within(dialog).getByRole('button', { name: 'Accept handover' }));
    expect(await screen.findByText('You’re now the holder')).toBeInTheDocument();
    expect(body).toEqual({ version: 1, received: '11800.00' });
  });

  it('lets a group admin choose a new holder when the holder deleted their account', async () => {
    const gone = { ...meera(), name: 'Deleted member', deleted: true };
    const update = serveKitty(
      memberView({ holder: gone, permissions: { ...memberPermissions, can_replace_holder: true } }),
    );
    const posts: { body: unknown; key: string | null }[] = [];
    server.use(
      http.post(`${API}/kitties/:id/handovers`, async ({ request }) => {
        posts.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        const handover = {
          id: HANDOVER_ID,
          from: gone,
          to: ravi(),
          status: 'pending' as const,
          replacement: true,
          requested_by: asha(),
          version: 1,
          created_at: '2026-11-17T09:00:00Z',
        };
        const next = memberView({
          holder: gone,
          pending_handover: handover,
          handovers: [handover],
          permissions: {
            ...memberPermissions,
            can_replace_holder: true,
            can_cancel_handover: true,
          },
        });
        update(next);
        return HttpResponse.json(envelope(next), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    expect(await screen.findByText('The holder deleted their Montra account')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Choose a new holder' }));
    const dialog = await screen.findByRole('dialog', { name: 'Choose a new holder' });
    expect(within(dialog).getByText(/attributed to the deleted member/)).toBeInTheDocument();
    const select = within(dialog).getByLabelText('New holder');
    // The deleted holder is not offered; the admin may choose themselves.
    expect(within(select).queryByRole('option', { name: 'Meera Rao' })).not.toBeInTheDocument();
    expect(within(select).getByRole('option', { name: 'Asha Rao' })).toBeInTheDocument();
    await user.selectOptions(select, RAVI);
    await expectNoAxeViolations(container);
    await user.click(within(dialog).getByRole('button', { name: 'Ask them' }));
    expect(await screen.findByText('Handover requested')).toBeInTheDocument();
    expect(posts).toHaveLength(1);
    expect(posts[0]?.body).toEqual({ to_user_id: RAVI });
    expect(posts[0]?.key).toBeTruthy();
    // The admin waits for the new holder and may cancel the replacement.
    expect(
      await screen.findByText('Waiting for Ravi Kumar to accept the handover'),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Cancel handover' })).toBeInTheDocument();
  });

  it('tells a plain member that an admin can choose a new holder', async () => {
    serveKitty(memberView({ holder: { ...meera(), name: 'Deleted member', deleted: true } }));
    renderRoute(PATH, { user: signedIn() });
    expect(await screen.findByText('A group admin can choose a new holder.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Choose a new holder' })).not.toBeInTheDocument();
  });

  it('lets the new holder accept a replacement without an amount received', async () => {
    const handover = {
      id: HANDOVER_ID,
      from: { ...meera(), name: 'Deleted member', deleted: true },
      to: asha(),
      status: 'pending' as const,
      replacement: true,
      requested_by: ravi(),
      version: 1,
      created_at: '2026-11-15T09:00:00Z',
    };
    const update = serveKitty(
      memberView({ holder: handover.from, pending_handover: handover, handovers: [handover] }),
    );
    let body: unknown = null;
    server.use(
      http.post(`${API}/kitties/:id/handovers/:handoverId/accept`, async ({ request }) => {
        body = await request.json();
        const next = makeKittyDetail();
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    expect(
      await screen.findByText('You’ve been asked to take over this kitty'),
    ).toBeInTheDocument();
    // Nobody but the admin who asked can cancel it.
    expect(screen.queryByRole('button', { name: 'Cancel handover' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Accept handover' }));
    const dialog = await screen.findByRole('dialog', { name: 'Take over the kitty' });
    expect(within(dialog).queryByLabelText('Amount you received')).not.toBeInTheDocument();
    expect(within(dialog).getByText(/nothing is handed to you/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Accept handover' }));
    expect(await screen.findByText('You’re now the holder')).toBeInTheDocument();
    expect(body).toEqual({ version: 1 });
  });

  it('confirms a settle-up the holder received while the kitty is closing', async () => {
    const settlement = {
      id: SETTLEMENT_ID,
      kind: 'top_up' as const,
      payer: ravi(),
      payee: asha(),
      amount: inr('1000.00'),
      method: 'upi' as const,
      status: 'user_reported_paid' as const,
      version: 2,
      can_report: false,
      can_confirm: true,
      can_waive: false,
      can_move: false,
      move_needs_rate: false,
    };
    const update = serveKitty(makeKittyDetail({ state: 'closing', settlements: [settlement] }));
    let body: unknown = null;
    server.use(
      http.post(`${API}/kitties/:id/settlements/:settlementId/confirm`, async ({ request }) => {
        body = await request.json();
        const next = makeKittyDetail({
          state: 'closed',
          settlements: [{ ...settlement, status: 'confirmed', version: 3, can_confirm: false }],
        });
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Confirm received' }));
    const dialog = await screen.findByRole('dialog', { name: 'Confirm you received it' });
    await user.click(within(dialog).getByRole('button', { name: 'Confirm received' }));
    expect(await screen.findByText('Settle-up confirmed')).toBeInTheDocument();
    expect(body).toMatchObject({ version: 2 });
    expect(await screen.findByText('This kitty is closed')).toBeInTheDocument();
  });

  it('opens the top-up request directly from the expense form’s shortcut', async () => {
    serveKitty(memberView({ permissions: { ...memberPermissions, can_request_top_up: true } }));
    renderRoute(`${PATH}?open=top-up`, { user: signedIn() });
    expect(await screen.findByRole('dialog', { name: /top-up/i })).toBeInTheDocument();
  });

  it('offers the missed expense as a kitty-paid expense when a count differs', async () => {
    serveKitty();
    server.use(
      http.get(`${API}/cash-denominations`, () =>
        HttpResponse.json(
          envelope({ currency: 'INR', denominations: [], exponent: 2, has_defaults: true }),
        ),
      ),
      http.post(`${API}/kitties/:id/cash-counts`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [
              {
                message: 'differs',
                code: 'kitty_count_differs',
                params: {
                  expected: '12000.00',
                  counted: '11500.00',
                  difference: '-500.00',
                  currency: 'INR',
                },
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Goa trip');
    await user.click(screen.getByRole('button', { name: 'Count cash' }));
    const dialog = await screen.findByRole('dialog', { name: 'Count the cash' });
    await user.click(within(dialog).getByRole('radio', { name: 'As a total' }));
    await user.type(within(dialog).getByLabelText('Total counted'), '11500');
    await user.click(within(dialog).getByRole('button', { name: 'Check count' }));
    await user.click(
      await within(dialog).findByRole('radio', { name: 'An expense wasn’t recorded' }),
    );
    expect(within(dialog).getByRole('link', { name: 'Add the missed expense' })).toHaveAttribute(
      'href',
      `/groups/${MONEY_GROUP}/expenses/new?kitty=${KITTY_ID}`,
    );
  });

  it('asks for the rate before moving a position out of a kitty in another currency', async () => {
    const update = serveKitty(
      memberView({
        currency: 'USD',
        group_currency: 'INR',
        permissions: { ...memberPermissions, move_needs_rate: true },
      }),
    );
    let body: unknown = null;
    server.use(
      http.get(`${API}/fx/convert`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND', details: [] }), { status: 404 }),
      ),
      http.post(`${API}/kitties/:id/move-position`, async ({ request }) => {
        body = await request.json();
        const next = memberView({ currency: 'USD', group_currency: 'INR', version: 5 });
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Goa trip');
    await user.click(screen.getByRole('button', { name: 'Move my position to group balances' }));
    const dialog = await screen.findByRole('dialog', {
      name: 'Move your position into group balances?',
    });
    expect(
      await within(dialog).findByText('Montra has no USD to INR rate. Enter the rate you use.'),
    ).toBeInTheDocument();
    await user.click(
      within(dialog).getByRole('button', { name: 'Move my position to group balances' }),
    );
    expect(within(dialog).getByText('Enter the rate.')).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText('Rate (INR per 1 USD)'), '83.5');
    await user.click(
      within(dialog).getByRole('button', { name: 'Move my position to group balances' }),
    );
    await waitFor(() => {
      expect(body).toEqual({ version: 4, fx_rate: '83.5' });
    });
  });
});
