import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { ENVELOPE_GROCERIES, makeDrawer } from '@/tests/cashDrawerFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { ACCOUNT_CASH, makeAccount, makeSummary, money } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function onlyCashDrawer() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'cash_drawer', position: 0, visible: true, settings: {} }];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
  );
}

describe('CashDrawerWidget', () => {
  it('shows each drawer with last counted and its envelopes', async () => {
    onlyCashDrawer();
    server.use(
      http.get(`${API}/cash-drawer`, () =>
        HttpResponse.json(
          envelope([
            makeDrawer({
              last_counted_at: '2026-11-04T08:00:00Z',
              envelopes: [
                {
                  id: ENVELOPE_GROCERIES,
                  name: 'Groceries',
                  color: '#2E7D32',
                  balance: money('400.00'),
                  negative: false,
                },
              ],
              unassigned: money('600.00'),
            }),
          ]),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Cash Drawer' });
    expect(await within(card).findByRole('link', { name: 'Wallet' })).toHaveAttribute(
      'href',
      `/accounts/${ACCOUNT_CASH}/cash`,
    );
    expect(within(card).getByText(/Last counted/)).toBeInTheDocument();
    expect(within(card).getByText('Groceries')).toBeInTheDocument();
    expect(within(card).getByText(/₹600\.00/)).toBeInTheDocument();
    expect(within(card).getByRole('link', { name: 'Count Wallet' })).toHaveAttribute(
      'href',
      `/accounts/${ACCOUNT_CASH}/cash/count`,
    );
    await expectNoAxeViolations();
  });

  it('offers a cash account when there is none, and retries a failed load', async () => {
    onlyCashDrawer();
    let calls = 0;
    server.use(
      http.get(`${API}/cash-drawer`, () => {
        calls += 1;
        return calls === 1
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(envelope([]));
      }),
    );
    const u = userEvent.setup();
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Cash Drawer' });
    expect(await within(card).findByText('We couldn’t load your cash drawers')).toBeInTheDocument();
    await u.click(within(card).getByRole('button', { name: /Try again|Retry/ }));
    expect(await within(card).findByText('No cash account yet')).toBeInTheDocument();
    await expectNoAxeViolations();
  });
});
