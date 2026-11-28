import { http, HttpResponse } from 'msw';
import type {
  YearReviewExplanation,
  YearReviewOverview,
  YearReviewPeriod,
  YearReviewRecap,
  YearReviewSettings,
} from '@/features/year-in-review/types';
import { API, envelope, errorBody } from './fixtures';
import { server } from './msw/server';

const inr = (amount: string) => ({
  amount,
  amount_minor: Math.round(Number(amount) * 100),
  currency: 'INR',
});
const usd = (amount: string) => ({
  amount,
  amount_minor: Math.round(Number(amount) * 100),
  currency: 'USD',
});

export function makePeriod(overrides: Partial<YearReviewPeriod> = {}): YearReviewPeriod {
  return {
    key: '2025',
    kind: 'calendar_year',
    year: 2025,
    label: '2025',
    from: '2025-01-01',
    to: '2025-12-31',
    available_from: '2025-12-01',
    complete: true,
    ...overrides,
  };
}

export function makeYearReviewSettings(
  overrides: Partial<YearReviewSettings> = {},
): YearReviewSettings {
  return {
    yearly_notification: true,
    monthly_notification: false,
    dashboard_pinned: false,
    version: 0,
    ...overrides,
  };
}

export function makeYearReviewOverview(
  overrides: Partial<YearReviewOverview> = {},
): YearReviewOverview {
  return {
    today: '2026-11-19',
    timezone: 'Asia/Kolkata',
    has_data: true,
    featured: makePeriod({
      key: '2026-10',
      kind: 'month',
      year: 2026,
      month: 10,
      label: 'October 2026',
      from: '2026-10-01',
      to: '2026-10-31',
      available_from: '2026-11-01',
    }),
    years: [makePeriod()],
    financial_years: [
      makePeriod({
        key: 'FY2025',
        kind: 'financial_year',
        label: 'FY 2025-26',
        from: '2025-04-01',
        to: '2026-03-31',
        available_from: '2026-03-01',
      }),
    ],
    months: [
      makePeriod({
        key: '2026-10',
        kind: 'month',
        year: 2026,
        month: 10,
        label: 'October 2026',
        from: '2026-10-01',
        to: '2026-10-31',
        available_from: '2026-11-01',
      }),
      makePeriod({
        key: '2026-09',
        kind: 'month',
        year: 2026,
        month: 9,
        label: 'September 2026',
        from: '2026-09-01',
        to: '2026-09-30',
        available_from: '2026-10-01',
      }),
    ],
    next_year_opens_on: '2026-12-01',
    in_season: false,
    dashboard_card: false,
    settings: makeYearReviewSettings(),
    ...overrides,
  };
}

const RULES: Readonly<Record<string, [YearReviewExplanation['section'], string]>> = {
  money_in: ['money', 'Server rule: income dated in the period.'],
  money_out: ['money', 'Server rule: net spending.'],
  savings_rate: ['money', 'Server rule: savings rate.'],
  top_categories: ['top_categories', 'Server rule: top categories.'],
  top_merchants: ['top_merchants', 'Server rule: top merchants.'],
  biggest_month: ['months', 'Server rule: biggest month.'],
  quietest_month: ['months', 'Server rule: quietest month.'],
  no_spend_days: ['no_spend', 'Server rule: no-spend days.'],
  longest_streak: ['no_spend', 'Server rule: longest streak.'],
  goals_reached: ['goals', 'Server rule: goals reached.'],
  kept: ['think_twice', 'Server rule: kept.'],
  group_expenses: ['groups', 'Server rule: group expenses.'],
  settle_ups: ['groups', 'Server rule: settle-ups.'],
};

/** Names and amounts the share card must never show unless amounts are turned on. */
export const PRIVATE_TEXT = [
  'Groceries',
  'Rent',
  'Big Bazaar',
  'Landlord',
  '₹',
  '$',
  'INR',
  'USD',
  '600,000',
  '6,00,000',
  '462,000',
  '4,62,000',
  '120.00',
];

/**
 * A 2025 recap with eight visible sections. `subscriptions` carries data
 * but is not listed in `sections`, so it must stay hidden.
 */
export function makeRecap(overrides: Partial<YearReviewRecap> = {}): YearReviewRecap {
  const sections: YearReviewRecap['sections'] = [
    'money',
    'top_categories',
    'top_merchants',
    'months',
    'no_spend',
    'goals',
    'think_twice',
    'groups',
  ];
  return {
    period: makePeriod(),
    timezone: 'Asia/Kolkata',
    generated_at: '2026-11-19T10:00:00Z',
    reimbursement_view: 'net',
    sections,
    money: [
      {
        currency: 'INR',
        money_in: inr('600000.00'),
        money_out: inr('462000.00'),
        net: inr('138000.00'),
        savings_rate_bp: 2300,
        transaction_count: 120,
      },
      {
        currency: 'USD',
        money_in: usd('0.00'),
        money_out: usd('120.00'),
        net: usd('-120.00'),
        transaction_count: 2,
      },
    ],
    top_categories: [
      {
        rank: 1,
        currency: 'INR',
        name: 'Rent',
        amount: inr('240000.00'),
        share_bp: 5195,
        count: 12,
      },
      {
        rank: 2,
        currency: 'INR',
        name: 'Groceries',
        amount: inr('96000.00'),
        share_bp: 2078,
        count: 48,
      },
    ],
    top_merchants: [
      { rank: 1, currency: 'INR', name: 'Landlord', amount: inr('240000.00'), count: 12 },
      { rank: 2, currency: 'INR', name: 'Big Bazaar', amount: inr('60000.00'), count: 30 },
    ],
    months: [
      {
        currency: 'INR',
        months_with_spending: 12,
        biggest: { month: '2025-03', amount: inr('62000.00') },
        quietest: { month: '2025-08', amount: inr('21000.00') },
      },
    ],
    no_spend: {
      days: 41,
      tracked_days: 365,
      spend_days: 324,
      no_spend_bp: 1123,
      longest_streak: 12,
      streak_from: '2025-02-03',
      streak_to: '2025-02-14',
      counted_from: '2025-01-01',
      counted_to: '2025-12-31',
    },
    goals: { count: 3 },
    think_twice: { items: 5, kept: [inr('18500.00')] },
    groups: { expenses_split: 14, settle_ups: 8 },
    subscriptions: { cost: [inr('7200.00')], payments: 12, subscriptions: 2, cancelled: 2 },
    how_we_counted: Object.entries(RULES).map(([figure, [section, rule]]) => ({
      figure: figure as YearReviewExplanation['figure'],
      section,
      rule,
      source: '/analytics/cash-flow',
    })),
    ...overrides,
  };
}

/** Serves the overview, recaps by period and settings writes (state the test can change). */
export function serveYearInReview(
  overview: YearReviewOverview = makeYearReviewOverview(),
  recaps: Record<string, YearReviewRecap> = { '2025': makeRecap() },
) {
  const state = { overview, recaps, puts: [] as unknown[] };
  server.use(
    http.get(`${API}/year-in-review`, () => HttpResponse.json(envelope(state.overview))),
    http.get(`${API}/year-in-review/recaps/:period`, ({ params }) => {
      const recap = state.recaps[String(params.period)];
      if (!recap) {
        return HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            message: 'This recap is not available yet.',
            details: [
              {
                message: 'This recap is not available yet.',
                code: 'recap_not_available',
                params: { available_from: '2026-12-01' },
              },
            ],
          }),
          { status: 422 },
        );
      }
      return HttpResponse.json(envelope(recap));
    }),
    http.put(`${API}/year-in-review/settings`, async ({ request }) => {
      const body = (await request.json()) as YearReviewSettings;
      state.puts.push(body);
      const next = { ...body, version: body.version + 1 };
      state.overview = { ...state.overview, settings: next };
      return HttpResponse.json(envelope(next));
    }),
  );
  return state;
}
