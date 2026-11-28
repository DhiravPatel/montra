import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  KITTY_ID,
  MONEY_GROUP,
  SETTLEMENT_ID,
  asha,
  inr,
  makeClosePlan,
  makeKittyDetail,
  meera,
  memberPermissions,
  memberView,
  serveKitty,
} from '@/tests/kittyFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const PATH = `/groups/${MONEY_GROUP}/kitties/${KITTY_ID}/close`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('KittyClosePage', () => {
  it('previews a rule and expands each person’s arithmetic; the plan sums to zero', async () => {
    serveKitty();
    const rules: string[] = [];
    server.use(
      http.get(`${API}/kitties/:id/close-plan`, ({ request }) => {
        const rule = new URL(request.url).searchParams.get('rule') ?? '';
        rules.push(rule);
        return HttpResponse.json(
          envelope(
            rule === 'return_equally' ? makeClosePlan({ rule: 'return_equally' }) : makeClosePlan(),
          ),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Close plan');
    expect(await screen.findByText('You return to Meera Rao')).toBeInTheDocument();
    expect(screen.getByText('Ravi Kumar pays you')).toBeInTheDocument();
    expect(screen.getByTestId('plan-sum')).toHaveTextContent('₹0.00');

    await user.click(screen.getByRole('button', { name: 'How Meera Rao’s amount was worked out' }));
    const steps = screen.getByLabelText('Arithmetic for Meera Rao');
    expect(within(steps).getByText('₹10,000.00')).toBeInTheDocument();
    expect(within(steps).getAllByText('+₹9,000.00').length).toBeGreaterThanOrEqual(3);
    expect(within(steps).getByText('Share of expenses')).toBeInTheDocument();
    expect(within(steps).getByText('Ends up with')).toBeInTheDocument();

    await user.click(screen.getByRole('radio', { name: /Return equally/ }));
    await waitFor(() => {
      expect(rules).toContain('return_equally');
    });
    await expectNoAxeViolations(container);
  });

  it('closes with the chosen rule after a confirmation', async () => {
    const update = serveKitty();
    server.use(
      http.get(`${API}/kitties/:id/close-plan`, () => HttpResponse.json(envelope(makeClosePlan()))),
    );
    let body: unknown = null;
    server.use(
      http.post(`${API}/kitties/:id/close`, async ({ request }) => {
        body = await request.json();
        const next = makeKittyDetail({
          state: 'closing',
          close_plan: makeClosePlan({ frozen: true }),
          settlements: [
            {
              id: SETTLEMENT_ID,
              kind: 'refund',
              payer: asha(),
              payee: meera(),
              amount: inr('9000.00'),
              method: 'cash',
              status: 'proposed',
              version: 1,
              can_report: true,
              can_confirm: false,
              can_waive: false,
              can_move: false,
              move_needs_rate: false,
            },
          ],
        });
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Close plan');
    await user.click(await screen.findByRole('button', { name: 'Close kitty' }));
    const dialog = await screen.findByRole('dialog', { name: 'Close this kitty?' });
    await user.click(within(dialog).getByRole('button', { name: 'Close kitty' }));
    expect(await screen.findByText('Settle-ups')).toBeInTheDocument();
    expect(body).toEqual({ version: 4, rule: 'return_by_usage' });
    expect(screen.getByRole('button', { name: 'I’ve paid' })).toBeInTheDocument();
  });

  it('hides what others put in from members (privacy)', async () => {
    serveKitty();
    const plan = makeClosePlan();
    const ravi = plan.lines[2];
    if (ravi) {
      delete ravi.contributed;
      delete ravi.shares;
      delete ravi.adjustments;
    }
    server.use(http.get(`${API}/kitties/:id/close-plan`, () => HttpResponse.json(envelope(plan))));
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await user.click(
      await screen.findByRole('button', { name: 'How Ravi Kumar’s amount was worked out' }),
    );
    const steps = screen.getByLabelText('Arithmetic for Ravi Kumar');
    expect(within(steps).queryByText('Put in')).not.toBeInTheDocument();
    expect(
      screen.getByText('What they put in and used is shown only to them, the holder and admins.'),
    ).toBeInTheDocument();
  });

  it('lets a member decline the treat, which sends the plan back to rule selection', async () => {
    const treat = memberView({
      state: 'closing',
      close_rule: 'donate',
      treat_description: 'Farewell dinner',
      close_plan: makeClosePlan({ rule: 'donate', frozen: true }),
      permissions: { ...memberPermissions, can_approve_treat: true, can_decline_treat: true },
    });
    const update = serveKitty(treat);
    server.use(
      http.get(`${API}/kitties/:id/close-plan`, () => HttpResponse.json(envelope(makeClosePlan()))),
    );
    let body: unknown = null;
    server.use(
      http.post(`${API}/kitties/:id/decline-treat`, async ({ request }) => {
        body = await request.json();
        const next = memberView({
          state: 'closing',
          close_rule: 'donate',
          close_awaiting_rule: true,
          close_round: 1,
          version: 5,
        });
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Close plan');
    expect(await screen.findByText('Farewell dinner')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Approve' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Decline' }));
    const dialog = await screen.findByRole('dialog', { name: 'Decline the treat?' });
    await user.click(within(dialog).getByRole('button', { name: 'Decline' }));
    expect(
      await screen.findByText('Treat declined. The holder or an admin chooses another rule.'),
    ).toBeInTheDocument();
    expect(body).toEqual({ version: 4 });
    expect(await screen.findByText('This kitty needs a close rule')).toBeInTheDocument();
    expect(
      screen.getByText(
        'The holder or a group admin chooses how the kitty closes. Nothing new can be spent meanwhile.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Close kitty' })).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('lets the holder choose the rule again while the plan waits for one', async () => {
    const update = serveKitty(
      makeKittyDetail({
        state: 'closing',
        close_rule: 'donate',
        close_awaiting_rule: true,
        close_round: 2,
      }),
    );
    server.use(
      http.get(`${API}/kitties/:id/close-plan`, () => HttpResponse.json(envelope(makeClosePlan()))),
    );
    let body: unknown = null;
    server.use(
      http.post(`${API}/kitties/:id/close`, async ({ request }) => {
        body = await request.json();
        const next = makeKittyDetail({
          state: 'closing',
          close_plan: makeClosePlan({ frozen: true }),
          close_round: 3,
        });
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Close plan');
    expect(await screen.findByText('This kitty needs a close rule')).toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: /Return by usage/ }));
    await user.click(await screen.findByRole('button', { name: 'Close kitty' }));
    const dialog = await screen.findByRole('dialog', { name: 'Close with this rule instead?' });
    await user.click(within(dialog).getByRole('button', { name: 'Close kitty' }));
    await waitFor(() => {
      expect(body).toEqual({ version: 4, rule: 'return_by_usage' });
    });
  });

  it('explains that a treat waits for a new holder when the holder deleted their account', async () => {
    serveKitty(
      makeKittyDetail({ state: 'closing', close_rule: 'donate', close_awaiting_rule: true }),
    );
    server.use(
      http.get(`${API}/kitties/:id/close-plan`, () => HttpResponse.json(envelope(makeClosePlan()))),
      http.post(`${API}/kitties/:id/close`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ message: 'deleted', code: 'kitty_holder_deleted', params: {} }],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Close plan');
    await user.click(await screen.findByRole('radio', { name: /Donate or treat/ }));
    await user.type(await screen.findByLabelText('What the leftover pays for'), 'Dinner');
    await user.click(screen.getByRole('button', { name: 'Close kitty' }));
    const dialog = await screen.findByRole('dialog', { name: 'Close with this rule instead?' });
    await user.click(within(dialog).getByRole('button', { name: 'Close kitty' }));
    expect(
      await screen.findByText(
        'The holder deleted their account. Ask another member to take over before choosing a treat.',
      ),
    ).toBeInTheDocument();
  });

  it('asks for the rate when a kitty in another currency donates', async () => {
    const update = serveKitty(makeKittyDetail({ currency: 'USD', group_currency: 'INR' }));
    server.use(
      http.get(`${API}/kitties/:id/close-plan`, () => HttpResponse.json(envelope(makeClosePlan()))),
      http.get(`${API}/fx/convert`, () =>
        HttpResponse.json(
          envelope({
            from: { amount: '1.00', amount_minor: 100, currency: 'USD' },
            to: { amount: '83.25', amount_minor: 8325, currency: 'INR' },
            policy: 'current',
            rounding_delta: '0',
            rate: {
              base: 'USD',
              quote: 'INR',
              rate: '83.25',
              source: 'ecb',
              as_of: '2026-11-17T16:00:00Z',
              inverted: false,
            },
          }),
        ),
      ),
    );
    let body: unknown = null;
    server.use(
      http.post(`${API}/kitties/:id/close`, async ({ request }) => {
        body = await request.json();
        const next = makeKittyDetail({ state: 'closing', close_rule: 'donate' });
        update(next);
        return HttpResponse.json(envelope(next));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Close plan');
    await user.click(await screen.findByRole('radio', { name: /Donate or treat/ }));
    await user.type(await screen.findByLabelText('What the leftover pays for'), 'Pizza night');
    const rate = await screen.findByLabelText('Rate (INR per 1 USD)');
    await waitFor(() => {
      expect(rate).toHaveValue('83.25');
    });
    await user.clear(rate);
    await user.type(rate, '83.5');
    await user.click(screen.getByRole('button', { name: 'Close kitty' }));
    const dialog = await screen.findByRole('dialog', { name: 'Close this kitty?' });
    await user.click(within(dialog).getByRole('button', { name: 'Close kitty' }));
    await waitFor(() => {
      expect(body).toEqual({
        version: 4,
        rule: 'donate',
        treat_description: 'Pizza night',
        fx_rate: '83.5',
      });
    });
  });
});
