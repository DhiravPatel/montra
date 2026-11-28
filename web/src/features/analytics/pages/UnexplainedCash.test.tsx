import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  makeCashFlowReport,
  makeCategoryReport,
  makeExpensesReport,
  makeIncomeReport,
  totals,
} from '@/tests/analyticsFixtures';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { money, starterCategories } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function serve(path: string, body: unknown) {
  return http.get(`${API}${path}`, () => HttpResponse.json(envelope(body)));
}

function categoriesHandlers(report = makeCategoryReport()) {
  return [
    serve('/analytics/categories', report),
    serve('/analytics/expenses', makeExpensesReport()),
    serve('/analytics/income', makeIncomeReport()),
  ];
}

/**
 * Unexplained cash from cash counts (spec §7.3 A.4, §7.7): its own line per
 * currency, never part of spending, net cash flow or any category.
 */
describe('Analytics — unexplained cash', () => {
  it('shows it as its own line on cash flow, per currency, without changing spending', async () => {
    const report = makeCashFlowReport();
    const [inr, usd] = report.totals;
    server.use(
      serve('/analytics/cash-flow', {
        ...report,
        totals: [
          // Only a count's unexplained difference (extra cash): no transactions.
          {
            ...totals('EUR', {
              income: '0.00',
              gross: '0.00',
              net: '0.00',
              flow: '0.00',
              count: 0,
            }),
            unexplained_cash: money('-15.50', 'EUR'),
          },
          { ...inr, unexplained_cash: money('220.00') },
          usd,
        ],
      }),
    );
    renderRoute('/analytics', { user: returning() });
    await findPageHeading('Analytics');

    const inrBlock = await screen.findByRole('region', { name: 'In INR' });
    expect(within(inrBlock).getByText('Unexplained cash')).toBeInTheDocument();
    expect(within(inrBlock).getByText('₹220.00 missing')).toBeInTheDocument();
    expect(
      within(inrBlock).getByText(
        'Cash missing or found at a cash count, with no explanation. It is not spending and is not in any category.',
      ),
    ).toBeInTheDocument();
    // Spending and net cash flow are the API's, untouched by it.
    expect(within(inrBlock).getByText('₹2,149.50')).toBeInTheDocument();
    expect(within(inrBlock).getByText('+₹47,850.50')).toBeInTheDocument();

    // A currency with only unexplained cash still shows that line (and nothing else).
    const eur = screen.getByRole('region', { name: 'In EUR' });
    expect(within(eur).getByText('€15.50 extra')).toBeInTheDocument();
    expect(within(eur).queryByText('Income')).not.toBeInTheDocument();
    expect(within(eur).queryByRole('figure')).not.toBeInTheDocument();

    const usdBlock = screen.getByRole('region', { name: 'In USD' });
    expect(within(usdBlock).queryByText('Unexplained cash')).not.toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('is not an empty period when unexplained cash is the only figure', async () => {
    server.use(
      serve(
        '/analytics/cash-flow',
        makeCashFlowReport({
          totals: [
            {
              ...totals('INR', {
                income: '0.00',
                gross: '0.00',
                net: '0.00',
                flow: '0.00',
                count: 0,
              }),
              unexplained_cash: money('70.00'),
            },
          ],
          series: [],
        }),
      ),
    );
    renderRoute('/analytics', { user: returning() });
    await findPageHeading('Analytics');
    expect(await screen.findByText('₹70.00 missing')).toBeInTheDocument();
    expect(screen.queryByText('No income or spending in this period')).not.toBeInTheDocument();
  });

  it('lists it below the spending ranking, outside every category', async () => {
    testBackend.categories = starterCategories();
    server.use(
      ...categoriesHandlers(
        makeCategoryReport({ unexplained_cash: [money('220.00'), money('-5.00', 'USD')] }),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/analytics?view=categories', { user: returning() });
    await findPageHeading('Analytics');

    const card = await screen.findByRole('region', { name: 'Spending by category' });
    const inr = await within(card).findByRole('region', { name: 'In INR' });
    expect(within(inr).getByText('₹220.00 missing')).toBeInTheDocument();
    const figure = within(inr).getByRole('figure', { name: 'Spending by category in INR' });
    expect(within(figure).queryByText(/Unexplained|missing/)).not.toBeInTheDocument();
    await user.click(within(figure).getByRole('button', { name: 'Show as table' }));
    const table = within(figure).getByRole('table', { name: 'Spending by category in INR' });
    expect(within(table).queryByText(/Unexplained|missing/)).not.toBeInTheDocument();
    // The ranking is the API's: the largest category is still Groceries.
    expect(figure).toHaveAccessibleDescription(
      'Your largest spending category was Groceries: ₹1,250.50, 58.2% of your spending.',
    );

    const usd = within(card).getByRole('region', { name: 'In USD' });
    expect(within(usd).getByText('$5.00 extra')).toBeInTheDocument();
    // The breakdown card (the other cards of this view repeat their own currency sections).
    await expectNoAxeViolations(card);
  });

  it('shows a currency whose only figure is unexplained cash, and never on income', async () => {
    testBackend.categories = starterCategories();
    server.use(
      ...categoriesHandlers(
        makeCategoryReport({ categories: [], unexplained_cash: [money('100.00')] }),
      ),
    );
    renderRoute('/analytics?view=categories', { user: returning() });
    await findPageHeading('Analytics');
    const card = await screen.findByRole('region', { name: 'Spending by category' });
    const inr = await within(card).findByRole('region', { name: 'In INR' });
    expect(within(inr).getByText('No spending in this period')).toBeInTheDocument();
    expect(within(inr).getByText('₹100.00 missing')).toBeInTheDocument();
  });

  it('ignores it on the income breakdown', async () => {
    testBackend.categories = starterCategories();
    server.use(
      ...categoriesHandlers(
        makeCategoryReport({ kind: 'income', unexplained_cash: [money('100.00')] }),
      ),
    );
    renderRoute('/analytics?view=categories&kind=income', { user: returning() });
    await findPageHeading('Analytics');
    await screen.findByRole('region', { name: 'Income by category' });
    expect(screen.queryByText('₹100.00 missing')).not.toBeInTheDocument();
  });
});
