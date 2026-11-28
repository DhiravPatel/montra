import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it } from 'vitest';
import type { Insight } from '@/features/insights/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { insightPage, makeInsight } from '@/tests/insightsFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { shellHandlers } from '@/tests/searchFixtures';

const SUB_NETFLIX = 'a1a1a1a1-0000-4000-8000-000000000001';
const SUB_PRIME = 'a1a1a1a1-0000-4000-8000-000000000002';
const CAT_ENT = 'a1a1a1a1-0000-4000-8000-000000000003';
const TX_PREMIUM = 'a1a1a1a1-0000-4000-8000-000000000004';
const CAT_INSURANCE = 'a1a1a1a1-0000-4000-8000-000000000005';

const money = (amount: string, currency = 'INR') => ({
  amount,
  amount_minor: Math.round(Number(amount) * 100),
  currency,
});

/** The overlapping-subscriptions suggestion as the API sends it (round 9). */
function overlapInsight(): Insight {
  return makeInsight({
    id: 'a1a1a1a1-0000-4000-8000-0000000000aa',
    kind: 'savings',
    subtype: 'overlapping_subscriptions',
    severity: 'info',
    title: '2 Entertainment subscriptions may overlap',
    body: 'English body',
    message_code: 'overlapping_subscriptions',
    rule_code: '2_renewing_subscriptions_same_category',
    message_params: {
      category_id: CAT_ENT,
      category_name: 'Entertainment',
      count: 2,
      monthly_total: money('773.92'),
      cheapest_name: 'Prime',
      cheapest_subscription_id: SUB_PRIME,
      monthly: money('124.92'),
      six_months: money('749.50'),
      twelve_months: money('1499.00'),
    },
    evidence: {
      category_id: CAT_ENT,
      subscription_ids: [SUB_NETFLIX, SUB_PRIME],
      count: 2,
      monthly_total: '773.92 INR',
      monthly: '124.92 INR',
      amounts: { monthly_total: money('773.92'), monthly: money('124.92') },
      rule: 'at least 2 renewing subscriptions in the same category and currency',
      scope: CAT_ENT,
    },
    period_start: undefined,
    period_end: undefined,
    savings: {
      projection: 'saving',
      monthly: money('124.92'),
      horizon: [
        { months: 1, amount: money('124.92') },
        { months: 6, amount: money('749.50') },
        { months: 12, amount: money('1499.00') },
      ],
      calculation: {
        inputs: [
          {
            code: 'subscription_price',
            amount: money('649.00'),
            ref: { type: 'subscription', id: SUB_NETFLIX },
            params: { name: 'Netflix', billing_frequency: 'monthly' },
          },
          {
            code: 'subscription_price',
            amount: money('1499.00'),
            ref: { type: 'subscription', id: SUB_PRIME },
            params: { name: 'Prime', billing_frequency: 'yearly' },
          },
        ],
        steps: [
          {
            code: 'monthly_equivalent',
            op: 'multiply_ratio',
            operands: [money('1499.00')],
            numerator: 1,
            denominator: 12,
            result: money('124.92'),
            params: { name: 'Prime' },
          },
          {
            code: 'monthly_total',
            op: 'sum',
            operands: [money('649.00'), money('124.92')],
            result: money('773.92'),
          },
          {
            code: 'saving',
            op: 'minimum',
            operands: [money('649.00'), money('124.92')],
            result: money('124.92'),
          },
        ],
        rates: [
          {
            base: money('1499.00'),
            numerator: 1,
            denominator: 12,
            ref: { type: 'subscription', id: SUB_PRIME },
          },
        ],
        result: money('124.92'),
        rounding: 'half_away_from_zero',
      },
      assumptions: [
        { code: 'cancel_cheapest_only', params: { name: 'Prime' } },
        { code: 'not_guaranteed' },
        { code: 'same_currency_only', params: { currency: 'INR' } },
      ],
      trade_offs: [
        { code: 'lose_access_to_service', params: { name: 'Prime' } },
        { code: 'cancellation_fees_unknown' },
      ],
    },
    evidence_refs: [
      { type: 'category', id: CAT_ENT },
      { type: 'subscription', id: SUB_NETFLIX },
      { type: 'subscription', id: SUB_PRIME },
    ],
  });
}

/** An off-season premium with its seasonality note. */
function seasonalInsight(): Insight {
  return makeInsight({
    id: 'a1a1a1a1-0000-4000-8000-0000000000bb',
    title: 'Unusually large Insurance expense',
    message_params: {
      transaction_id: TX_PREMIUM,
      label: 'Car insurance',
      category_id: CAT_INSURANCE,
      category_name: 'Insurance',
      local_date: '2026-11-10',
      amount: money('12500.00'),
      baseline_median: money('500.00'),
      ratio: '25.0',
      history_count: 13,
      window_months: 6,
    },
    seasonality: {
      code: 'no_seasonal_pattern',
      params: {
        years_compared: 1,
        window_days: 30,
        compared: money('12500.00'),
        reference_months: ['2025-11'],
      },
    },
    evidence_refs: [
      { type: 'transaction', id: TX_PREMIUM },
      { type: 'category', id: CAT_INSURANCE },
    ],
  });
}

function backend(insights: Insight[]) {
  server.use(
    http.get(`${API}/insights`, () => HttpResponse.json(insightPage(insights))),
    http.get(`${API}/insights/mutes`, () => HttpResponse.json(envelope([]))),
  );
}

describe('Insight savings and "why am I seeing this"', () => {
  beforeEach(() => {
    server.use(...shellHandlers());
  });

  it('shows the horizon, calculation, assumptions and trade-offs with exact money', async () => {
    backend([overlapInsight()]);
    const user = userEvent.setup();
    renderRoute('/insights', { user: makeUser({ onboarding_completed: true }) });
    await findPageHeading('Insights');
    const item = await screen.findByRole('article', {
      name: '2 Entertainment subscriptions may overlap',
    });
    expect(within(item).getByText(/cancelling even the cheapest \(Prime\)/)).toBeInTheDocument();

    await user.click(within(item).getByRole('button', { name: 'The numbers behind this' }));
    expect(within(item).getByRole('heading', { name: 'Estimated saving' })).toBeInTheDocument();
    const horizon = within(item).getByRole('table', { name: 'Over 1, 6 and 12 months' });
    const rows = within(horizon).getAllByRole('row');
    expect(rows.map((row) => row.textContent)).toEqual([
      'PeriodAmount',
      '1 month₹124.92',
      '6 months₹749.50',
      '12 months₹1,499.00',
    ]);
    expect(within(item).getByText('Prime price (yearly)')).toBeInTheDocument();
    expect(within(item).getByText('Monthly equivalent of Prime')).toBeInTheDocument();
    const steps = within(item)
      .getAllByRole('listitem')
      .map((li) => li.textContent);
    expect(steps).toContain(
      'Monthly equivalent of PrimeMultiply by a ratio: ₹1,499.00 × 1 ÷ 12 = ₹124.92',
    );
    expect(steps).toContain('SavingSmallest: ₹649.00, ₹124.92 = ₹124.92');
    expect(
      within(item).getByText('Only the cheapest one, Prime, is cancelled'),
    ).toBeInTheDocument();
    expect(within(item).getByText('You lose access to Prime')).toBeInTheDocument();
    expect(within(item).getByText('₹1,499.00 × number of months × 1 ÷ 12')).toBeInTheDocument();

    await user.click(within(item).getByRole('button', { name: 'Why am I seeing this?' }));
    expect(within(item).getByText('Subscriptions that may overlap')).toBeInTheDocument();
    // Named in the facts and again in "why am I seeing this".
    expect(
      within(item).getAllByText(
        'At least 2 renewing subscriptions in the same category and currency',
      ),
    ).toHaveLength(2);
    expect(within(item).getByRole('link', { name: 'Subscription: Prime' })).toHaveAttribute(
      'href',
      `/subscriptions/${SUB_PRIME}`,
    );
    expect(within(item).getByRole('link', { name: 'Category: Entertainment' })).toBeInTheDocument();
    // Feedback and actions are unchanged.
    expect(within(item).getByRole('button', { name: /^Dismiss:/ })).toBeInTheDocument();
    expect(within(item).getByRole('group', { name: 'Was this useful?' })).toBeInTheDocument();

    await expectNoAxeViolations();
  });

  it('notes seasonality and links the evidence of an anomaly', async () => {
    backend([seasonalInsight()]);
    const user = userEvent.setup();
    renderRoute('/insights', { user: makeUser({ onboarding_completed: true }) });
    await findPageHeading('Insights');
    const item = await screen.findByRole('article', { name: 'Unusually large Insurance expense' });
    await user.click(within(item).getByRole('button', { name: 'Why am I seeing this?' }));
    expect(
      within(item).getByText('Compared with the same time in the previous 1 year: nothing similar'),
    ).toBeInTheDocument();
    expect(within(item).getByText('Compared with: November 2025')).toBeInTheDocument();
    expect(
      within(item).getByRole('link', { name: 'Transaction: record a1a1a1a1' }),
    ).toHaveAttribute('href', `/transactions/${TX_PREMIUM}`);
    // No savings block on an anomaly.
    await user.click(within(item).getByRole('button', { name: 'The numbers behind this' }));
    expect(within(item).queryByRole('table', { name: 'Over 1, 6 and 12 months' })).toBeNull();

    await expectNoAxeViolations();
  });
});
