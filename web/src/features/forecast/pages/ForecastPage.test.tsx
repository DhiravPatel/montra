import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { RouterProvider, createMemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { AppProviders } from '@/app/providers/AppProviders';
import { routes } from '@/app/router/routes';
import { CSRF_COOKIE } from '@/shared/api/csrf';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeCard, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeForecast, makeItem, makeSafe } from '@/tests/forecastFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { createTestQueryClient, renderRoute } from '@/tests/render';
import type { CashForecast, WhatIfInput } from '../types';

const user = () => makeUser({ onboarding_completed: true });

/** The first lazy route load can be slow when many test files run at once. */
function pageHeading(name: string) {
  return screen.findByRole('heading', { level: 1, name }, { timeout: 10_000 });
}
const ONLY_SCHEDULED =
  'Only scheduled and planned items are counted; everyday spending is not predicted.';

function serveForecast(forecast: CashForecast = makeForecast()) {
  testBackend.accounts = [makeAccount(), makeCard()];
  const queries: URLSearchParams[] = [];
  server.use(
    http.get(`${API}/forecast`, ({ request }) => {
      queries.push(new URL(request.url).searchParams);
      return HttpResponse.json(envelope(forecast));
    }),
  );
  return queries;
}

async function openForecast() {
  const result = renderRoute('/forecast', { user: user() });
  await pageHeading('Forecast');
  await screen.findByTestId('safe-to-spend-INR');
  return { ...result, u: userEvent.setup() };
}

describe('ForecastPage', () => {
  it('shows safe to spend with its window, the formula and every counted item one click away', async () => {
    const queries = serveForecast();
    const { u, container } = await openForecast();
    // No horizon or pending choice sent: the saved settings apply.
    expect(queries[0]?.has('horizon_days')).toBe(false);
    expect(queries[0]?.has('include_pending')).toBe(false);
    const hero = screen.getByTestId('safe-to-spend-INR');
    expect(within(hero).getByText('Safe to spend · INR')).toBeVisible();
    expect(within(hero).getByText('₹1,000.00')).toBeVisible();
    expect(within(hero).getByText(/^Before your next income on /)).toBeVisible();
    const formula = within(hero).getByTestId('safe-formula-INR');
    expect(formula).not.toBeVisible();
    const toggle = within(hero).getByRole('button', {
      name: 'Show how this is worked out (INR)',
    });
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await u.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    expect(formula).toBeVisible();
    expect(formula).toHaveTextContent('₹7,000.00 − ₹4,000.00 − ₹2,000.00 = ₹1,000.00');
    expect(within(hero).getByText(/^Window: /)).toBeVisible();
    expect(within(hero).getByRole('heading', { name: 'Spending accounts' })).toBeVisible();
    expect(within(hero).getByText('Buffer ₹2,000.00')).toBeVisible();
    expect(within(hero).getByRole('heading', { name: '1 outflow counted' })).toBeVisible();
    expect(within(hero).getByRole('link', { name: 'School fees' })).toHaveAttribute(
      'href',
      '/forecast/planned',
    );
    expect(screen.getByTestId('only-scheduled')).toHaveTextContent(ONLY_SCHEDULED);
    await expectNoAxeViolations(container);
  });

  it('says "Short by X before <date>" and works the shortfall into the formula', async () => {
    serveForecast(
      makeForecast({
        safe_to_spend: [
          makeSafe({
            amount: money('0.00'),
            short: true,
            short_by: money('500.00'),
            balance: money('5500.00'),
          }),
        ],
      }),
    );
    const { u } = await openForecast();
    const hero = screen.getByTestId('safe-to-spend-INR');
    expect(within(hero).getByTestId('safe-short-INR')).toHaveTextContent(
      'Short by ₹500.00 before Dec 1, 2026',
    );
    // The amount is never shown as a negative headline.
    expect(within(hero).queryByText('₹0.00')).not.toBeInTheDocument();
    await u.click(within(hero).getByRole('button', { name: /Show how this is worked out/ }));
    expect(within(hero).getByTestId('safe-formula-INR')).toHaveTextContent(
      '₹5,500.00 − ₹4,000.00 − ₹2,000.00 = -₹500.00',
    );
  });

  it('explains when no income is scheduled in the horizon', async () => {
    serveForecast(
      makeForecast({
        safe_to_spend: [
          makeSafe({
            no_income_in_horizon: true,
            next_income_on: undefined,
            window_to: '2026-12-21',
          }),
        ],
      }),
    );
    await openForecast();
    expect(
      within(screen.getByTestId('safe-to-spend-INR')).getByText(
        'No income is scheduled in the next 30 days, so everything up to Dec 21, 2026 is counted.',
      ),
    ).toBeVisible();
  });

  it('shows the chart’s day-by-day table with low days marked in words, and the low stretch', async () => {
    serveForecast();
    const { u, container } = await openForecast();
    const lowDays = screen.getByTestId('low-days');
    expect(within(lowDays).getByText('2 low days')).toBeVisible();
    expect(lowDays).toHaveTextContent('The first is Nov 23, 2026.');
    expect(screen.getByText(/\(2 days\): lowest ₹1,000\.00 on/)).toBeVisible();
    const figure = screen.getByRole('figure', { name: 'Projected balance of Wallet' });
    expect(within(figure).getByText(/^Wallet: ₹5,000\.00 today, ₹1,000\.00 on/)).toBeVisible();
    expect(within(figure).getByText(/2 days are under the buffer\./)).toBeVisible();
    await u.click(within(figure).getByRole('button', { name: 'Show as table' }));
    const table = within(figure).getByRole('table', { name: 'Day by day: Wallet' });
    const rows = within(table).getAllByRole('row').slice(1);
    expect(rows).toHaveLength(4);
    expect(within(rows[0]!).getByText('OK')).toBeVisible();
    expect(within(rows[0]!).getByText('No change')).toBeVisible();
    expect(within(rows[2]!).getByText('Low: under the buffer')).toBeVisible();
    expect(within(rows[2]!).getByText('-₹4,000.00')).toBeVisible();
    expect(within(rows[3]!).getByText('Low: under the buffer')).toBeVisible();
    // A card has no buffer and is never low.
    await u.selectOptions(screen.getByRole('combobox', { name: 'Show' }), 'HDFC Credit');
    expect(screen.getByText('Cards and loans have no buffer')).toBeVisible();
    const cardTable = screen.getByRole('table', { name: 'Day by day: HDFC Credit' });
    expect(within(cardTable).queryByText('Low: under the buffer')).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('groups counted items by week with estimates labelled, and lists the excluded with their count', async () => {
    serveForecast();
    await openForecast();
    expect(screen.getByRole('heading', { name: 'Counted items (2)' })).toBeVisible();
    const week1 = screen.getByRole('region', { name: 'Week of Nov 16, 2026' });
    const week2 = screen.getByRole('region', { name: 'Week of Nov 23, 2026' });
    expect(within(week1).getByRole('link', { name: 'School fees' })).toBeVisible();
    expect(within(week1).queryByText('Electricity')).not.toBeInTheDocument();
    expect(within(week2).getByRole('link', { name: 'Electricity' })).toHaveAttribute(
      'href',
      '/planning/bills/b1',
    );
    expect(within(week2).getByText('estimate, last amount')).toBeVisible();
    expect(within(week2).getByText(/taken from your default account/)).toBeVisible();
    expect(within(week2).getByText('-₹1,200.00')).toBeVisible();
    expect(screen.getByRole('heading', { name: 'Not counted (1)' })).toBeVisible();
    expect(screen.getByTestId('excluded-count')).toHaveTextContent(
      '1 item is not counted in the totals.',
    );
    expect(screen.getByText('Music')).toBeVisible();
    expect(screen.getAllByText('Amount unknown').length).toBeGreaterThan(0);
    // The sentence is said at the top and again in the notes.
    expect(screen.getAllByText(ONLY_SCHEDULED)).toHaveLength(2);
    expect(
      screen.getByText('Currencies are kept separate and never added together.'),
    ).toBeVisible();
  });

  it('switches an item off as a what-if (nothing saved), counts it again, and Reset restores the forecast', async () => {
    serveForecast();
    const bodies: WhatIfInput[] = [];
    server.use(
      http.post(`${API}/forecast/what-if`, async ({ request }) => {
        const body = (await request.json()) as WhatIfInput;
        bodies.push(body);
        const off = body.off ?? [];
        return HttpResponse.json(
          envelope(
            makeForecast({
              what_if: true,
              items: off.includes('planned:rent')
                ? [makeForecast().items[1] ?? makeItem()]
                : makeForecast().items,
              excluded: off.includes('planned:rent')
                ? [
                    ...makeForecast().excluded,
                    {
                      key: 'planned:rent',
                      source_kind: 'planned',
                      label: 'School fees',
                      due_on: '2026-11-23',
                      direction: 'out',
                      reason: 'switched_off',
                      amount: money('4000.00'),
                    },
                  ]
                : makeForecast().excluded,
              safe_to_spend: [makeSafe({ amount: money('5000.00'), outflows: money('0.00') })],
            }),
          ),
        );
      }),
    );
    const { u } = await openForecast();
    expect(screen.queryByTestId('what-if-banner')).not.toBeInTheDocument();
    await u.click(screen.getByRole('button', { name: 'Switch off: School fees' }));
    const banner = await screen.findByTestId('what-if-banner');
    expect(within(banner).getByText('What-if: nothing is saved')).toBeVisible();
    expect(
      await within(banner).findByText(/^Switched off: 1\. Hypothetical items: 0\./),
    ).toBeVisible();
    await vi.waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Counted items (1)' })).toBeVisible();
    });
    expect(bodies[0]).toEqual({
      horizon_days: 30,
      include_pending: true,
      off: ['planned:rent'],
      add: [],
    });
    expect(within(screen.getByTestId('safe-to-spend-INR')).getByText('₹5,000.00')).toBeVisible();
    expect(screen.getByText('Switched off in this what-if')).toBeVisible();
    // Switched-off items are not in the excluded count.
    expect(screen.getByTestId('excluded-count')).toHaveTextContent('1 item is not counted');

    await u.click(screen.getByRole('button', { name: 'Count again: School fees' }));
    await vi.waitFor(() => {
      expect(screen.queryByTestId('what-if-banner')).not.toBeInTheDocument();
    });

    await u.click(screen.getByRole('button', { name: 'Switch off: School fees' }));
    await screen.findByTestId('what-if-banner');
    await vi.waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Counted items (1)' })).toBeVisible();
    });
    await u.click(screen.getByRole('button', { name: 'Reset' }));
    expect(screen.queryByTestId('what-if-banner')).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Counted items (2)' })).toBeVisible();
    expect(within(screen.getByTestId('safe-to-spend-INR')).getByText('₹1,000.00')).toBeVisible();
    expect(screen.queryByText('Switched off in this what-if')).not.toBeInTheDocument();
  });

  it('adds a hypothetical item to the what-if', async () => {
    serveForecast();
    const bodies: WhatIfInput[] = [];
    server.use(
      http.post(`${API}/forecast/what-if`, async ({ request }) => {
        bodies.push((await request.json()) as WhatIfInput);
        return HttpResponse.json(envelope(makeForecast({ what_if: true })));
      }),
    );
    const { u } = await openForecast();
    await u.click(screen.getByRole('button', { name: 'Add a hypothetical item' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add a hypothetical item' });
    await u.click(within(dialog).getByRole('button', { name: 'Add to the what-if' }));
    expect(within(dialog).getByText('Enter a label.')).toBeVisible();
    await u.type(within(dialog).getByRole('textbox', { name: /^Label/ }), 'New phone');
    await u.type(within(dialog).getByRole('textbox', { name: /^Amount/ }), '3000');
    await u.click(within(dialog).getByRole('button', { name: 'Add to the what-if' }));
    const banner = await screen.findByTestId('what-if-banner');
    expect(await within(banner).findByText(/Hypothetical items: 1\./)).toBeVisible();
    await vi.waitFor(() => {
      expect(bodies).toHaveLength(1);
    });
    expect(bodies[0]?.add).toEqual([
      {
        label: 'New phone',
        date: '2026-11-21',
        direction: 'out',
        amount: '3000.00',
        account_id: makeForecast().accounts[0]?.account_id,
      },
    ]);
    expect(screen.getByRole('button', { name: 'Remove: New phone' })).toBeVisible();
  });

  it('shows an empty state linking to Accounts when there are no accounts', async () => {
    serveForecast(
      makeForecast({
        has_accounts: false,
        accounts: [],
        currencies: [],
        items: [],
        safe_to_spend: [],
      }),
    );
    const { container } = renderRoute('/forecast', { user: user() });
    await pageHeading('Forecast');
    expect(await screen.findByRole('heading', { name: 'No accounts to forecast' })).toBeVisible();
    expect(screen.getByRole('link', { name: 'Go to Accounts' })).toHaveAttribute(
      'href',
      '/accounts',
    );
    await expectNoAxeViolations(container);
  });

  it('shows an error state and loads again on retry', async () => {
    testBackend.accounts = [makeAccount()];
    let calls = 0;
    server.use(
      http.get(`${API}/forecast`, () => {
        calls += 1;
        return calls === 1
          ? HttpResponse.json(errorBody({ code: 'INTERNAL' }), { status: 500 })
          : HttpResponse.json(envelope(makeForecast()));
      }),
    );
    renderRoute('/forecast', { user: user() });
    await pageHeading('Forecast');
    expect(await screen.findByText('We couldn’t load your forecast')).toBeVisible();
    await userEvent.setup().click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByTestId('safe-to-spend-INR')).toBeVisible();
  });

  it('asks for the chosen horizon when it changes', async () => {
    const queries = serveForecast();
    const { u } = await openForecast();
    await u.click(screen.getByRole('radio', { name: '60 days' }));
    await vi.waitFor(() => {
      expect(queries.some((query) => query.get('horizon_days') === '60')).toBe(true);
    });
  });

  it('renders in Hindi', async () => {
    serveForecast();
    testBackend.user = user();
    document.cookie = `${CSRF_COOKIE}=csrf-cookie-token; path=/`;
    const router = createMemoryRouter(routes, { initialEntries: ['/forecast'] });
    render(
      <AppProviders queryClient={createTestQueryClient()} language="hi">
        <RouterProvider router={router} />
      </AppProviders>,
    );
    expect(await screen.findByRole('heading', { level: 1, name: 'पूर्वानुमान' })).toBeVisible();
    expect(await screen.findByText('ख़र्च के लिए सुरक्षित · INR')).toBeVisible();
    expect(
      screen.getAllByText(
        'सिर्फ़ तय और योजना वाली चीज़ें गिनी जाती हैं; रोज़ के ख़र्च का अनुमान नहीं लगाया जाता।',
      ).length,
    ).toBeGreaterThan(0);
    expect(screen.queryByText(ONLY_SCHEDULED)).not.toBeInTheDocument();
  });
});
