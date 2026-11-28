import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  MEERA,
  MONEY_GROUP,
  makeBalances,
  makeSettlement,
  makeSuggestions,
  serveMoneyGroup,
} from '@/tests/groupMoneyFixtures';
import { IOU_ID, makeIouDetail } from '@/tests/lendBorrowFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { Settlement } from '../types';

const PATH = `/groups/${MONEY_GROUP}/balances`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function serveBalances(settlements: Settlement[] = [makeSettlement()]) {
  server.use(
    http.get(`${API}/groups/:id/balances`, () => HttpResponse.json(envelope(makeBalances()))),
    http.get(`${API}/groups/:id/settlement-suggestions`, () =>
      HttpResponse.json(envelope(makeSuggestions())),
    ),
    http.get(`${API}/groups/:id/settlements`, () => HttpResponse.json(envelope(settlements))),
  );
}

describe('GroupBalancesPage: Move to Lend & Borrow', () => {
  it('moves a pair balance involving me to a shared IOU that the other member confirms', async () => {
    serveMoneyGroup();
    serveBalances();
    const requests: { body: unknown; key: string | null }[] = [];
    let calls = 0;
    server.use(
      http.post(`${API}/lend-borrow/group-conversions`, async ({ request }) => {
        requests.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        calls += 1;
        if (calls === 1) {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [
                {
                  message: 'too much',
                  code: 'amount_exceeds_group_balance',
                  params: { max_minor: '30000', currency: 'INR' },
                },
              ],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(
          envelope(makeIouDetail({ status: 'pending_confirmation', origin: 'group_conversion' })),
          { status: 201 },
        );
      }),
      http.get(`${API}/lend-borrow/ious/:id`, () =>
        HttpResponse.json(
          envelope(
            makeIouDetail({
              status: 'pending_confirmation',
              origin: 'group_conversion',
              group_id: MONEY_GROUP,
            }),
          ),
        ),
      ),
    );
    const user = userEvent.setup();
    const { container, router } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Balances');
    const debts = await screen.findByRole('region', { name: 'Who owes whom' });
    const meera = within(debts).getByText('Meera Rao owes you').closest('li')!;
    await expectNoAxeViolations(container);

    await user.click(within(meera).getByRole('button', { name: 'Move to Lend & Borrow' }));
    const dialog = await screen.findByRole('dialog', { name: 'Move to Lend & Borrow' });
    expect(
      within(dialog).getByText('The ₹300.00 between you and Meera Rao continues as a shared loan.'),
    ).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText(/Amount to move/), '400');
    await user.click(within(dialog).getByRole('button', { name: 'Send for confirmation' }));
    expect(
      await within(dialog).findByText(
        'This is more than the balance between you two: at most ₹300.00.',
      ),
    ).toBeInTheDocument();

    await user.clear(within(dialog).getByLabelText(/Amount to move/));
    await user.click(within(dialog).getByRole('button', { name: 'Send for confirmation' }));
    await findPageHeading('Money lent to Rohan Mehta');
    expect(router.state.location.pathname).toBe(`/lend-borrow/ious/${IOU_ID}`);
    expect(requests.map((request) => request.body)).toEqual([
      { group_id: MONEY_GROUP, other_user_id: MEERA, amount: '400.00' },
      { group_id: MONEY_GROUP, other_user_id: MEERA },
    ]);
    // The same draft keeps its key until it succeeds.
    expect(requests[0]!.key).toBe(requests[1]!.key);
  });

  it('marks a settlement moved to Lend & Borrow and links to the IOU', async () => {
    serveMoneyGroup();
    serveBalances([
      makeSettlement({ status: 'confirmed', converted_to_iou: true, iou_id: IOU_ID }),
    ]);
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('Balances');
    const badge = await screen.findByRole('link', { name: 'Moved to Lend & Borrow' });
    expect(badge).toHaveAttribute('href', `/lend-borrow/ious/${IOU_ID}`);
  });
});
