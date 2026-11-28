import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeSummary as makeDashboardSummary } from '@/tests/financeFixtures';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function money(amount: string, currency = 'INR') {
  return { amount, amount_minor: Math.round(Number(amount) * 100), currency };
}

function parts(currency: string, total: string) {
  const zero = money('0.00', currency);
  return {
    currency,
    accounts_assets: money(total, currency),
    accounts_liabilities: zero,
    accounts_net: money(total, currency),
    holdings: zero,
    recorded_owed_to_me: zero,
    recorded_i_owe: zero,
    claims_receivable: zero,
    total: money(total, currency),
  };
}

function timeline(currencies: ReturnType<typeof parts>[]) {
  const point = { date: '2026-11-18', live: true, currencies };
  return {
    from: '2026-10-20',
    to: '2026-11-18',
    points: [point],
    current: point,
    rule_code: 'no_double_counting',
    rule: 'x',
    recorded_label_code: 'recorded_not_guaranteed',
    recorded_label: 'x',
  };
}

function onlyNetWorth() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'net_worth', position: 0, visible: true, settings: {} }];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
  );
}

describe('NetWorthWidget', () => {
  it('shows today’s net worth per currency, never added together', async () => {
    onlyNetWorth();
    server.use(
      http.get(`${API}/net-worth`, () =>
        HttpResponse.json(envelope(timeline([parts('INR', '259500.00'), parts('USD', '120.00')]))),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Net worth' });
    expect(await within(card).findByText(/^₹2,?59,?500\.00$/)).toBeInTheDocument();
    expect(within(card).getByText('USD')).toBeInTheDocument();
    expect(within(card).getByText(/recorded, not guaranteed/)).toBeInTheDocument();
    expect(within(card).getByRole('link', { name: 'See the net-worth timeline' })).toHaveAttribute(
      'href',
      '/net-worth',
    );
    await expectNoAxeViolations();
  });

  it('shows an empty state with nothing to add up', async () => {
    onlyNetWorth();
    server.use(http.get(`${API}/net-worth`, () => HttpResponse.json(envelope(timeline([])))));
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    expect(await screen.findByText('Nothing to add up yet')).toBeInTheDocument();
  });

  it('shows an error with a retry', async () => {
    onlyNetWorth();
    server.use(
      http.get(`${API}/net-worth`, () =>
        HttpResponse.json({ error: { code: 'INTERNAL', message: 'x' } }, { status: 500 }),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    expect(await screen.findByText('We couldn’t load your net worth')).toBeInTheDocument();
  });
});
