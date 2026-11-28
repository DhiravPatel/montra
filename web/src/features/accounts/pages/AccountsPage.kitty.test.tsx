import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { ACCOUNT_CASH, makeAccount } from '@/tests/financeFixtures';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { KITTY_2, KITTY_ID, MONEY_GROUP, inr } from '@/tests/kittyFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

describe('AccountsPage — kitty money held for others (spec §1.7)', () => {
  it('shows it under the account the holder chose, and separately when none was chosen', async () => {
    testBackend.accounts = [makeAccount()];
    server.use(
      http.get(`${API}/kitties/held`, () =>
        HttpResponse.json(
          envelope([
            {
              account_id: ACCOUNT_CASH,
              currency: 'INR',
              held_for_others: inr('8000.00'),
              cash_on_hand: inr('12000.00'),
              kitties: [
                {
                  kitty_id: KITTY_ID,
                  group_id: MONEY_GROUP,
                  name: 'Goa trip',
                  held_for_others: inr('6000.00'),
                  cash_on_hand: inr('9000.00'),
                },
                {
                  kitty_id: KITTY_2,
                  group_id: MONEY_GROUP,
                  name: 'House kitty',
                  held_for_others: inr('2000.00'),
                  cash_on_hand: inr('3000.00'),
                },
              ],
            },
            {
              currency: 'INR',
              held_for_others: inr('500.00'),
              cash_on_hand: inr('700.00'),
              kitties: [
                {
                  kitty_id: 'aaaaaaaa-0000-4000-8000-000000000003',
                  group_id: MONEY_GROUP,
                  name: 'Office party',
                  held_for_others: inr('500.00'),
                  cash_on_hand: inr('700.00'),
                },
              ],
            },
          ]),
        ),
      ),
    );
    const { container } = renderRoute('/accounts', {
      user: makeUser({ onboarding_completed: true }),
    });
    await findPageHeading('Accounts');
    const cash = await screen.findByRole('region', { name: 'Cash' });
    expect(
      await within(cash).findByText('Held for others: ₹8,000.00 across 2 kitties'),
    ).toBeInTheDocument();
    expect(within(cash).getByRole('link', { name: 'Goa trip' })).toHaveAttribute(
      'href',
      `/groups/${MONEY_GROUP}/kitties/${KITTY_ID}`,
    );
    expect(screen.getByText('Held for others: ₹500.00 across 1 kitty')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Office party' })).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });
});
