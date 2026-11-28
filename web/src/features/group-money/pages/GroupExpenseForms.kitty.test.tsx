import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { EXPENSE_ID, ME, MEERA, MONEY_GROUP, makeExpenseDetail } from '@/tests/groupMoneyFixtures';
import { KITTY_ID, inr, makeKitty, makeKittyDetail, serveKitty } from '@/tests/kittyFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const NEW = `/groups/${MONEY_GROUP}/expenses/new`;
const DETAIL = `/groups/${MONEY_GROUP}/expenses/${EXPENSE_ID}`;
const RAVI_LABEL = 'Ravi Kumar (@ravi)';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

/** The kitty has Asha and Meera in it; Ravi is in the group but not in the kitty. */
function serveKittyWithoutRavi() {
  const detail = makeKittyDetail();
  serveKitty({
    ...detail,
    members: detail.members.map((member) =>
      member.person.name === 'Ravi Kumar' ? { ...member, in_kitty: false } : member,
    ),
  });
}

function shortfall(canAdvance: boolean) {
  return HttpResponse.json(
    errorBody({
      code: 'DOMAIN_RULE_VIOLATION',
      message: 'The kitty does not have enough cash.',
      details: [
        {
          code: 'kitty_insufficient_funds',
          message: 'The kitty does not have enough cash.',
          params: {
            available: '1200.00',
            shortfall: '800.00',
            currency: 'INR',
            can_advance: canAdvance ? 'true' : 'false',
            kitty_id: KITTY_ID,
          },
        },
      ],
    }),
    { status: 422 },
  );
}

const kittyPaid = () =>
  makeExpenseDetail({
    payers: [],
    paid_by_kitty: {
      kitty_id: KITTY_ID,
      name: 'Goa trip',
      amount: inr('2000.00'),
      advance: inr('800.00'),
    },
  });

describe('Kitty-paid group expenses', () => {
  it('opens with “Paid by: Kitty” from the kitty, with its members as participants', async () => {
    serveKittyWithoutRavi();
    const user = userEvent.setup();
    const { container } = renderRoute(`${NEW}?kitty=${KITTY_ID}`, { user: signedIn() });
    await findPageHeading('Add a shared expense');
    const paidBy = await screen.findByLabelText('Paid by');
    await waitFor(() => {
      expect(paidBy).toHaveValue(`kitty:${KITTY_ID}`);
    });
    expect(within(paidBy).getByRole('option', { name: 'Kitty — Goa trip' })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('checkbox', { name: RAVI_LABEL })).not.toBeChecked();
    });
    await user.type(screen.getByLabelText('Description'), 'Fuel');
    await expectNoAxeViolations(container);
  });

  it('asks the holder whether they paid the shortfall and resends it as an advance', async () => {
    serveKittyWithoutRavi();
    const bodies: Record<string, unknown>[] = [];
    const keys: (string | null)[] = [];
    server.use(
      http.post(`${API}/groups/:id/expenses`, async ({ request }) => {
        bodies.push((await request.json()) as Record<string, unknown>);
        keys.push(request.headers.get('Idempotency-Key'));
        if (bodies.length === 1) return shortfall(true);
        return HttpResponse.json(envelope(kittyPaid()), { status: 201 });
      }),
      http.get(`${API}/groups/:id/expenses/:expenseId`, () =>
        HttpResponse.json(envelope(kittyPaid())),
      ),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`${NEW}?kitty=${KITTY_ID}`, { user: signedIn() });
    await findPageHeading('Add a shared expense');
    await waitFor(() => {
      expect(screen.getByRole('checkbox', { name: RAVI_LABEL })).not.toBeChecked();
    });
    await user.type(screen.getByLabelText('Description'), 'Fuel');
    await user.type(screen.getByLabelText('Amount'), '2000');
    await user.click(screen.getByRole('button', { name: 'Add expense' }));

    const dialog = await screen.findByRole('dialog', {
      name: 'The kitty only has ₹1,200.00. Did you pay the extra ₹800.00 yourself?',
    });
    expect(bodies[0]).toMatchObject({ payer_kitty_id: KITTY_ID, amount: '2000.00' });
    expect(bodies[0]).not.toHaveProperty('payers');
    expect(bodies[0]?.participants).toEqual([{ user_id: ME }, { user_id: MEERA }]);
    expect(
      within(dialog).getByRole('link', { name: 'No, record a contribution first' }),
    ).toHaveAttribute('href', `/groups/${MONEY_GROUP}/kitties/${KITTY_ID}?tab=contributions`);

    await user.click(within(dialog).getByRole('button', { name: 'Yes, I paid it' }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(DETAIL);
    });
    expect(bodies[1]).toEqual({ ...bodies[0], kitty_advance: true });
    expect(keys[1]).toBe(keys[0]);
    expect(await screen.findByText('Goa trip')).toBeInTheDocument();
    expect(screen.getByText('The holder’s advance:')).toBeInTheDocument();
  });

  it('refuses a member when the kitty is short and offers a top-up request', async () => {
    serveKitty(makeKittyDetail({ my_role: 'member' }));
    server.use(
      http.get(`${API}/groups/:id/kitties`, () =>
        HttpResponse.json(envelope([makeKitty({ my_role: 'member' })])),
      ),
      http.post(`${API}/groups/:id/expenses`, () => shortfall(false)),
    );
    const user = userEvent.setup();
    renderRoute(NEW, { user: signedIn() });
    await findPageHeading('Add a shared expense');
    await user.type(await screen.findByLabelText('Description'), 'Fuel');
    await user.type(screen.getByLabelText('Amount'), '2000');
    await user.selectOptions(await screen.findByLabelText('Paid by'), `kitty:${KITTY_ID}`);
    await user.click(screen.getByRole('button', { name: 'Add expense' }));

    const dialog = await screen.findByRole('dialog', {
      name: 'The kitty doesn’t have enough cash',
    });
    expect(
      within(dialog).getByText(
        'The kitty only has ₹1,200.00; it is ₹800.00 short. Ask for a top-up first.',
      ),
    ).toBeInTheDocument();
    // The shortcut opens the kitty's top-up request directly.
    expect(within(dialog).getByRole('link', { name: 'Request top-up' })).toHaveAttribute(
      'href',
      `/groups/${MONEY_GROUP}/kitties/${KITTY_ID}?open=top-up`,
    );
    expect(within(dialog).queryByRole('button', { name: 'Yes, I paid it' })).toBeNull();
  });

  it('offers only open kitties the person is in', async () => {
    serveKitty();
    server.use(
      http.get(`${API}/groups/:id/kitties`, () =>
        HttpResponse.json(
          envelope([
            makeKitty(),
            makeKitty({
              id: 'aaaaaaaa-0000-4000-8000-000000000009',
              name: 'Not mine',
              my_role: 'viewer',
            }),
            makeKitty({
              id: 'aaaaaaaa-0000-4000-8000-000000000008',
              name: 'Closing',
              state: 'closing',
            }),
          ]),
        ),
      ),
    );
    renderRoute(NEW, { user: signedIn() });
    await findPageHeading('Add a shared expense');
    const paidBy = await screen.findByLabelText('Paid by');
    expect(
      await within(paidBy).findByRole('option', { name: 'Kitty — Goa trip' }),
    ).toBeInTheDocument();
    expect(within(paidBy).queryByRole('option', { name: 'Kitty — Not mine' })).toBeNull();
    expect(within(paidBy).queryByRole('option', { name: 'Kitty — Closing' })).toBeNull();
  });

  it('shows a kitty badge and the advance on a kitty-paid expense', async () => {
    serveKitty();
    server.use(
      http.get(`${API}/groups/:id/expenses/:expenseId`, () =>
        HttpResponse.json(envelope(kittyPaid())),
      ),
    );
    const { container } = renderRoute(DETAIL, { user: signedIn() });
    expect(await screen.findByRole('link', { name: 'Goa trip' })).toHaveAttribute(
      'href',
      `/groups/${MONEY_GROUP}/kitties/${KITTY_ID}`,
    );
    // The group tab "Kitty" and the badge.
    expect(screen.getAllByText('Kitty')).toHaveLength(2);
    expect(screen.getByText('The holder’s advance:')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });
});
