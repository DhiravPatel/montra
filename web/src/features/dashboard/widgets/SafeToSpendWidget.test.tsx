import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeSummary as makeDashboardSummary, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeSafe, makeSummary } from '@/tests/forecastFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function onlySafeToSpend(answer: () => Response) {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [
    { key: 'safe_to_spend', position: 0, visible: true, settings: {} },
    { key: 'balances', position: 1, visible: true, settings: {} },
  ];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
    http.get(`${API}/forecast/safe-to-spend`, answer),
  );
}

function serve(summary: ReturnType<typeof makeSummary>) {
  onlySafeToSpend(() => HttpResponse.json(envelope(summary)));
}

async function openCard() {
  const result = renderRoute('/dashboard', { user: returning() });
  await screen.findByRole('heading', { level: 1, name: 'Home' }, { timeout: 10_000 });
  const card = await screen.findByRole('region', { name: 'Safe to spend' });
  return { ...result, card };
}

describe('SafeToSpendWidget', () => {
  it('shows safe to spend per currency with its window, low days, excluded count and a link to the forecast', async () => {
    serve(makeSummary());
    const { card, container } = await openCard();
    expect(await within(card).findByText('₹1,000.00')).toBeVisible();
    expect(within(card).getByText('Before your next income on Dec 1, 2026.')).toBeVisible();
    expect(within(card).getByText('2 low days ahead, from Nov 23, 2026')).toBeVisible();
    expect(within(card).getByText('1 item not counted')).toBeVisible();
    expect(
      within(card).getByText(
        'Only scheduled and planned items are counted; everyday spending is not predicted.',
      ),
    ).toBeVisible();
    expect(within(card).getByRole('link', { name: 'Open the forecast' })).toHaveAttribute(
      'href',
      '/forecast',
    );
    await expectNoAxeViolations(container);
  });

  it('says "Short by X before <date>" instead of a negative amount', async () => {
    serve(
      makeSummary({
        safe_to_spend: [
          makeSafe({ amount: money('0.00'), short: true, short_by: money('750.00') }),
        ],
        low_days: 0,
        first_low_on: undefined,
        excluded_count: 0,
      }),
    );
    const { card } = await openCard();
    expect(await within(card).findByText('Short by ₹750.00 before Dec 1, 2026')).toBeVisible();
    expect(within(card).queryByText('₹0.00')).not.toBeInTheDocument();
    expect(within(card).getByText('No low days in the next 30 days')).toBeVisible();
  });

  it('links to Accounts when there is nothing to forecast', async () => {
    serve(makeSummary({ has_accounts: false, safe_to_spend: [], low_days: 0, excluded_count: 0 }));
    const { card } = await openCard();
    expect(await within(card).findByText('No accounts to forecast')).toBeVisible();
    expect(within(card).getByRole('link', { name: 'Add an account' })).toHaveAttribute(
      'href',
      '/accounts',
    );
  });

  it('shows an error with retry', async () => {
    let calls = 0;
    onlySafeToSpend(() => {
      calls += 1;
      return calls === 1
        ? HttpResponse.json(errorBody({ code: 'INTERNAL' }), { status: 500 })
        : HttpResponse.json(envelope(makeSummary()));
    });
    const { card } = await openCard();
    expect(await within(card).findByText('We couldn’t load safe to spend')).toBeVisible();
    await userEvent.setup().click(within(card).getByRole('button', { name: 'Try again' }));
    expect(await within(card).findByText('₹1,000.00')).toBeVisible();
  });
});
