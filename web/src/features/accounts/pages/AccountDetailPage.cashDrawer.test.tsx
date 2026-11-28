import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { Account } from '@/shared/finance/types';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { ACCOUNT_CASH, makeAccount, makeTransaction } from '@/tests/financeFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

function detailHandlers(account: Account) {
  return [
    http.get(`${API}/accounts/:id`, () => HttpResponse.json(envelope(account))),
    http.get(`${API}/accounts/:id/balance`, () =>
      HttpResponse.json(
        envelope({
          account_id: account.id,
          as_of: '2026-11-04',
          balance: account.balance,
          balance_source: 'calculated',
          verified: false,
          history: [{ date: '2026-11-04', balance: account.balance }],
        }),
      ),
    ),
    http.get(`${API}/accounts/:id/transactions`, () =>
      HttpResponse.json(
        envelope([makeTransaction({ account_id: account.id, account_name: account.name })]),
      ),
    ),
  ];
}

describe('AccountDetailPage — Cash Drawer (spec §7.3 A.1)', () => {
  it('counts cash in one tap from an active cash account, next to its drawer', async () => {
    server.use(...detailHandlers(makeAccount()));
    renderRoute(`/accounts/${ACCOUNT_CASH}`, { user: signedIn() });
    await findPageHeading('Wallet');
    const manage = screen.getByRole('region', { name: 'Manage' });
    expect(within(manage).getByRole('link', { name: 'Count cash' })).toHaveAttribute(
      'href',
      `/accounts/${ACCOUNT_CASH}/cash/count`,
    );
    expect(within(manage).getByRole('link', { name: 'Cash Drawer' })).toHaveAttribute(
      'href',
      `/accounts/${ACCOUNT_CASH}/cash`,
    );
  });

  it('offers no count on an archived cash account or one shared with you', async () => {
    server.use(...detailHandlers(makeAccount({ status: 'archived' })));
    const archived = renderRoute(`/accounts/${ACCOUNT_CASH}`, { user: signedIn() });
    await findPageHeading('Wallet');
    expect(screen.queryByRole('link', { name: 'Count cash' })).not.toBeInTheDocument();
    archived.unmount();

    server.use(...detailHandlers(makeAccount({ owned: false })));
    renderRoute(`/accounts/${ACCOUNT_CASH}`, { user: signedIn() });
    await findPageHeading('Wallet');
    expect(screen.queryByRole('link', { name: 'Count cash' })).not.toBeInTheDocument();
  });
});
